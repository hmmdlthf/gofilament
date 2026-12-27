package filament

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	neturl "net/url"
	"reflect"
	"strings"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"

	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

type filamentCtxKey struct{}

// FromContext returns the panel request context carried by a standard
// context, so code that only receives a context.Context (action handlers,
// option loaders) can reach the signed-in user and the panel.
func FromContext(ctx context.Context) *Context {
	c, _ := ctx.Value(filamentCtxKey{}).(*Context)
	return c
}

// withSelf makes ctx.GoContext() carry ctx itself.
func withSelf(ctx *Context) {
	if ctx != nil && ctx.Context != nil && ctx.Request != nil && FromContext(ctx.Request.Context()) == nil {
		ctx.Request = ctx.Request.WithContext(context.WithValue(ctx.Request.Context(), filamentCtxKey{}, ctx))
	}
}

// ErrActionUnavailable is returned when an action does not exist, is hidden
// for the record or the user may not run it.
var ErrActionUnavailable = errors.New("This action is not available for this record")

// table builds the resource's table for a request. Feature-gated columns
// and actions are checked against ctx (all of them are hidden when ctx is
// nil).
func (r *BaseResource[T]) table(ctx *Context) *tables.Table[T] {
	if r.tableBuilder == nil {
		return nil
	}
	tbl := r.buildTable(ctx, tables.New[T]())
	if tbl != nil && ctx != nil {
		withSelf(ctx) // gates and links may ask who is signed in
		tbl.WithContext(ctx.GoContext())
	}
	return tbl
}

// SerializeList prepares list rows for clients: it adds context-aware
// column values (ValueUsing), and, for rows whose JSON lacks the keys a
// client reads, the row's id under "id" (the id row_meta is keyed by) and
// each column's value under the column's name. Rows that already carry
// those keys are answered as the records marshal.
func (r *BaseResource[T]) SerializeList(ctx *Context, records any) any {
	withSelf(ctx)
	tbl := r.table(ctx)
	if tbl == nil {
		return records
	}
	list, ok := records.([]T)
	if !ok {
		return records
	}
	changed := tbl.HasContextColumns()
	out := make([]map[string]any, 0, len(list))
	goCtx := ctx.GoContext()
	for _, rec := range list {
		raw, err := json.Marshal(rec)
		if err != nil {
			continue
		}
		var m map[string]any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&m); err != nil || m == nil {
			m = map[string]any{}
		}
		for k, v := range tbl.ContextColumnValues(goCtx, rec) {
			m[k] = v
		}
		if r.addClientKeys(goCtx, tbl, rec, m) {
			changed = true
		}
		out = append(out, m)
	}
	if !changed {
		return records
	}
	return out
}

// addClientKeys fills in what a client can't read from a serialized row:
// "id" when the row has no id key, and the value of each column whose name
// is not a key of the row (zero values, recordings and computed columns
// whose text row_meta display already carries are left out). It reports
// whether it added anything.
func (r *BaseResource[T]) addClientKeys(goCtx context.Context, tbl *tables.Table[T], rec T, m map[string]any) bool {
	added := false
	var display map[string]string
	if !hasAnyKey(m, "id", "ID", "uuid") {
		id := ""
		if r.idExtractor != nil {
			id = r.idExtractor(rec)
		} else {
			id = tbl.ExtractRecordID(rec)
		}
		if id != "" {
			m["id"] = id
			added = true
		}
	}
	for _, col := range tbl.GetColumns() {
		name := col.GetName()
		if name == "" || clientReads(m, name) {
			continue
		}
		// recordings are fetched on demand, never sent in the list
		if _, isAudio := col.(interface{ AudioSource(T, any) (string, string) }); isAudio {
			continue
		}
		if hc, ok := col.(interface{ HasComputedValue() bool }); ok && hc.HasComputedValue() {
			// row_meta display carries the text when it differs from the
			// field; the field is only needed when they match
			if display == nil {
				display = tbl.DisplayValues(goCtx, rec)
				if display == nil {
					display = map[string]string{}
				}
			}
			if _, shown := display[name]; shown {
				continue
			}
		}
		v := tbl.ExtractFieldValue(rec, name)
		if v == nil {
			continue
		}
		if reflect.ValueOf(v).IsZero() {
			continue
		}
		m[name] = v
		added = true
	}
	return added
}

func hasAnyKey(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

// clientReads reports whether a client finds a column's value in a row: the
// name is a key, or a dotted name walks nested objects.
func clientReads(m map[string]any, name string) bool {
	if _, ok := m[name]; ok {
		return true
	}
	if !strings.Contains(name, ".") {
		return false
	}
	var cur any = m
	for _, part := range strings.Split(name, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		if cur, ok = obj[part]; !ok {
			return false
		}
	}
	return true
}

// RowMeta reports, for each record of a list page, which edit / delete and
// custom actions the user can use on it.
func (r *BaseResource[T]) RowMeta(ctx *Context, records any) map[string]map[string]any {
	list, ok := records.([]T)
	if !ok || len(list) == 0 {
		return nil
	}
	withSelf(ctx)
	tbl := r.table(ctx)
	var custom []*tables.TableAction[T]
	if tbl != nil {
		for _, a := range tbl.GetActions() {
			if a.IsRunnable() || a.IsLink() {
				custom = append(custom, a)
			}
		}
	}
	out := make(map[string]map[string]any, len(list))
	for _, rec := range list {
		id := ""
		if r.idExtractor != nil {
			id = r.idExtractor(rec)
		} else if tbl != nil {
			id = tbl.ExtractRecordID(rec)
		}
		if id == "" {
			continue
		}
		actions := []string{}
		var links map[string]string
		for _, a := range custom {
			if !a.IsAvailable(ctx.GoContext(), rec) {
				continue
			}
			if a.IsLink() {
				u := a.LinkFor(rec)
				if u == "" {
					continue
				}
				if links == nil {
					links = map[string]string{}
				}
				links[a.GetName()] = u
			}
			actions = append(actions, a.GetName())
		}
		meta := map[string]any{
			"update":  r.onUpdate != nil && (r.canEdit == nil || r.canEdit(ctx, rec)),
			"delete":  r.onDelete != nil && (r.canDelete == nil || r.canDelete(ctx, rec)),
			"actions": actions,
		}
		if links != nil {
			meta["links"] = links
		}
		if tbl != nil {
			// image columns hold storage paths; clients need links
			if urls := tbl.ImageURLs(rec); urls != nil {
				meta["images"] = urls
			}
		}
		if tbl != nil {
			if display := columnWords(ctx, r.Slug(), tbl, rec, tbl.DisplayValues(ctx.GoContext(), rec)); len(display) > 0 {
				meta["display"] = display
			}
			// recordings are fetched on demand: send the link, never the data
			if audio := tbl.AudioColumns(rec); len(audio) > 0 && ctx.Panel() != nil {
				resPath := ctx.Panel().GetPath() + "/api/resources/" + r.Slug()
				links := make(map[string]map[string]string, len(audio))
				for name, sm := range audio {
					links[name] = map[string]string{"url": recordAudioURL(resPath, id, name, -1), "mime": sm[1]}
				}
				meta["audio"] = links
			}
		}
		if r.versionOf != nil {
			meta["version"] = r.versionOf(rec)
		}
		if r.IsSoftDeletesEnabled() {
			trashed := r.checkIsTrashed(rec)
			meta["trashed"] = trashed
			if trashed {
				// a trashed record can only be restored or deleted for good
				meta["update"], meta["delete"], meta["actions"] = false, false, []string{}
				meta["restore"] = r.onRestore != nil && r.mayRestore(ctx, id)
				meta["force_delete"] = r.onForceDelete != nil && r.mayForceDelete(ctx, id)
			}
		}
		out[id] = meta
	}
	return out
}

// RecordRow returns the row meta (update, delete, available actions...) of
// one record, or nil when it has none.
func (r *BaseResource[T]) RecordRow(ctx *Context, record any) map[string]any {
	rec, ok := record.(T)
	if !ok {
		return nil
	}
	for _, meta := range r.RowMeta(ctx, []T{rec}) {
		return meta
	}
	return nil
}

func (r *BaseResource[T]) findForAction(ctx *Context, id, name string) (T, *tables.TableAction[T], error) {
	var zero T
	withSelf(ctx)
	tbl := r.table(ctx)
	if tbl == nil {
		return zero, nil, ErrActionUnavailable
	}
	if id == "" {
		// a header action: runs on the list, not on a record
		action := findHeaderAction(tbl, name)
		if action == nil || !action.IsAvailable(ctx.GoContext(), zero) {
			return zero, nil, ErrActionUnavailable
		}
		return zero, action, nil
	}
	action := tbl.FindAction(name)
	if action == nil || !action.IsRunnable() {
		return zero, nil, ErrActionUnavailable
	}
	if r.onFind == nil {
		return zero, nil, ErrActionUnavailable
	}
	record, err := r.onFind(ctx, id)
	if err != nil {
		return zero, nil, err
	}
	if r.canView != nil && !r.canView(ctx, record) {
		return zero, nil, ErrForbidden
	}
	if !action.IsAvailable(ctx.GoContext(), record) {
		return zero, nil, ErrActionUnavailable
	}
	return record, action, nil
}

// DescribeActionForm returns the form of a row action for a record.
func (r *BaseResource[T]) DescribeActionForm(ctx *Context, id, name string) (map[string]any, error) {
	_, action, err := r.findForAction(ctx, id, name)
	if err != nil {
		return nil, err
	}
	dto := action.ToDTO()
	return map[string]any{
		"mode":      "action",
		"action":    dto,
		"schema":    forms.Describe(ctx.GoContext(), action.FormComponents()),
		"state":     map[string]any{},
		"abilities": map[string]bool{"run": true},
	}, nil
}

// InvokeAction runs a row action on a record and returns the message to
// show: the action's ActionNotice for this run, else its SuccessMessage.
func (r *BaseResource[T]) InvokeAction(ctx *Context, id, name string, data map[string]any) (string, error) {
	msg, _, err := r.invokeAction(ctx, id, name, data)
	return msg, err
}

// invokeAction runs InvokeAction; noticed reports that the message is the
// Handle's ActionNotice.
func (r *BaseResource[T]) invokeAction(ctx *Context, id, name string, data map[string]any) (msg string, noticed bool, err error) {
	record, action, err := r.findForAction(ctx, id, name)
	if err != nil {
		return "", false, err
	}
	if comps := action.FormComponents(); comps != nil {
		if data, err = forms.Validate(ctx.GoContext(), comps, data, true); err != nil {
			return "", false, err
		}
	}
	if err := action.Run(ctx.GoContext(), record, data); err != nil {
		if notice, ok := actionNotice(err); ok {
			return notice, true, nil
		}
		return "", false, err
	}
	msg = action.GetSuccessMessage()
	if msg == "" {
		msg = action.GetLabel() + " done"
	}
	return msg, false, nil
}

// findHeaderAction returns a runnable header action of the table.
func findHeaderAction[T any](tbl *tables.Table[T], name string) *tables.TableAction[T] {
	for _, a := range tbl.GetHeaderActions() {
		if a.GetName() == name && a.IsRunnable() {
			return a
		}
	}
	return nil
}

// headerActionsFor keeps the header actions the user may use: runnable ones
// pass their Visible / Authorize checks (with no record).
func headerActionsFor[T any](ctx *Context, all []*tables.TableAction[T]) []*tables.TableAction[T] {
	var zero T
	out := make([]*tables.TableAction[T], 0, len(all))
	for _, a := range all {
		if a.IsRunnable() && !a.IsAvailable(ctx.GoContext(), zero) {
			continue
		}
		out = append(out, a)
	}
	return out
}

type actionInvoker interface {
	DescribeActionForm(ctx *Context, id, name string) (map[string]any, error)
	InvokeAction(ctx *Context, id, name string, data map[string]any) (string, error)
}

func (p *Panel) actionStatus(err error) int {
	if errors.Is(err, ErrActionUnavailable) {
		return http.StatusUnprocessableEntity
	}
	return http.StatusNotFound
}

// registerActionRoutes mounts the row action endpoints of a resource.
func (p *Panel) registerActionRoutes(r *router.Router, res ResourceInterface, resPath string, preflight gcontext.HandlerFunc) {
	invoker, ok := res.(actionInvoker)
	if !ok {
		return
	}
	path := resPath + "/:id/actions/:action"

	// GET .../{id}/actions/{action}/form
	r.OPTIONS(path+"/form", preflight)
	r.GET(path+"/form", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		payload, err := invoker.DescribeActionForm(ctx, c.Param("id"), c.Param("action"))
		if err != nil {
			return p.apiErrorStatus(c, err, p.actionStatus(err))
		}
		return c.JSON(http.StatusOK, payload)
	})

	// Header actions run on the list: .../actions/{action}[/form]
	hpath := resPath + "/actions/:action"
	r.OPTIONS(hpath+"/form", preflight)
	r.GET(hpath+"/form", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		payload, err := invoker.DescribeActionForm(ctx, "", c.Param("action"))
		if err != nil {
			return p.apiErrorStatus(c, err, p.actionStatus(err))
		}
		return c.JSON(http.StatusOK, payload)
	})
	r.OPTIONS(hpath, preflight)
	r.POST(hpath, func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		message, err := invoker.InvokeAction(ctx, "", c.Param("action"), parseRequestData(c))
		if err != nil {
			return p.apiErrorStatus(c, err, p.actionStatus(err))
		}
		return c.JSON(http.StatusOK, map[string]any{"success": true, "message": message})
	})

	// POST .../{id}/actions/{action}
	r.OPTIONS(path, preflight)
	r.POST(path, func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		message, err := invoker.InvokeAction(ctx, c.Param("id"), c.Param("action"), parseRequestData(c))
		if err != nil {
			return p.apiErrorStatus(c, err, p.actionStatus(err))
		}
		return c.JSON(http.StatusOK, map[string]any{"success": true, "message": message})
	})
}

// CurrencyUsing sets the currency code shown on money columns that do not
// name one (for example the tenant's currency).
func (p *Panel) CurrencyUsing(fn func(ctx *Context) string) *Panel {
	p.currencyResolver = fn
	return p
}

// recordAudioURL is the API link to a record's recording: the audio endpoint
// of the resource at resPath. index picks one of several recordings when it
// is not negative. id and name are escaped for use in a path.
func recordAudioURL(resPath, id, name string, index int) string {
	u := fmt.Sprintf("%s/%s/audio/%s", resPath, neturl.PathEscape(id), neturl.PathEscape(name))
	if index >= 0 {
		u += fmt.Sprintf("?index=%d", index)
	}
	return u
}
