package filament

import (
	"errors"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/icons"
	"github.com/golaravel/gofilament/pkg/tables"
)

// relationWebForms is implemented by relation managers with New and Edit
// forms on the web panel (BaseRelationManager). childID is the
// related record, "" for a new one.
type relationWebForms interface {
	webForm(ctx *Context, basePath, parentID, childID string) error
	webSave(ctx *Context, basePath, parentID, childID string) error
}

// ctxRelationReadOnly marks a parent record the user may see but not
// change: its relation tables have no New, Edit or Delete.
const ctxRelationReadOnly = "filament.relation_read_only"

// ctxRelationFromView marks relations shown on the parent's view page.
const ctxRelationFromView = "filament.relation_from_view"

func ctxFlag(ctx *Context, key string) bool {
	v, _ := ctx.Get(key)
	on, _ := v.(bool)
	return on
}

// relationReturn is the parent record's page to go back to: the view page
// when the user came from there (?from=view), else the edit page.
func relationReturn(ctx *Context, basePath, parentID string) string {
	page := basePath + "/" + url.PathEscape(parentID)
	if !fromView(ctx, parentID) {
		page += "/edit"
	}
	if q := relationListState(ctx, ""); len(q) > 0 {
		page += "?" + q.Encode()
	}
	return page
}

// relationParam begins the query parameters that hold the search, sort and
// page of the relation tables on a parent record's page.
const relationParam = "rel_"

// relationListState is the search, sort and page of the relation tables on
// the page, without those of the table whose parameters begin with except.
func relationListState(ctx *Context, except string) url.Values {
	q := url.Values{}
	if ctx.Request == nil {
		return q
	}
	for k, vs := range ctx.Request.URL.Query() {
		if !strings.HasPrefix(k, relationParam) {
			continue
		}
		if name, own := strings.CutPrefix(k, except); own && except != "" && slices.Contains([]string{"search", "sort", "direction", "page"}, name) {
			continue
		}
		q[k] = vs
	}
	return q
}

// relationRefused answers a web request the parent record does not allow.
func relationRefused(ctx *Context, err error) error {
	if errors.Is(err, ErrForbidden) {
		return ctx.String(http.StatusForbidden, "403 Forbidden: Access denied")
	}
	return ctx.String(http.StatusNotFound, "404 Not Found")
}

// webFormURL is where the form of a related record is shown (GET) and
// saved (POST); it remembers the page it was opened from.
func (rm *BaseRelationManager[T]) webFormURL(ctx *Context, prefix, childID string) string {
	u := prefix + "/create"
	if childID != "" {
		u = prefix + "/" + url.PathEscape(childID) + "/edit"
	}
	return u + fromSuffix(ctx)
}

// fromSuffix keeps ?from=view on the links and forms of a relation shown
// on the parent's view page, and the state of the page's relation tables.
func fromSuffix(ctx *Context) string {
	if ctx.Request == nil {
		return ""
	}
	q := relationListState(ctx, "")
	if ctx.Request.URL.Query().Get("from") == "view" || ctxFlag(ctx, ctxRelationFromView) {
		q.Set("from", "view")
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

// formIDAttr matches the attributes that name an element by its id.
var formIDAttr = regexp.MustCompile(`(\s)(id|for|list|aria-labelledby|aria-describedby)="([^"]+)"`)

// scopeFormIDs gives a rendered form and its fields ids of their own, so
// several forms can share a page: labels and Save buttons find an element
// by its id. Escaped values hold no quotes, so only markup matches.
func scopeFormIDs(formHTML, formID string) string {
	out := formIDAttr.ReplaceAllStringFunc(formHTML, func(attr string) string {
		m := formIDAttr.FindStringSubmatch(attr)
		id := formID
		if m[3] != "filament-form" {
			id += "_" + m[3]
		}
		return m[1] + m[2] + `="` + id + `"`
	})
	return strings.ReplaceAll(out, "'filament-form'", "'"+formID+"'")
}

// relationFormID is the id of a related record's form on the parent page.
func (rm *BaseRelationManager[T]) relationFormID(childID string) string {
	if childID == "" {
		return html.EscapeString("form_rel_" + rm.relationship + "_create")
	}
	return html.EscapeString("form_rel_" + rm.relationship + "_edit_" + childID)
}

func (rm *BaseRelationManager[T]) renderForm(ctx *Context, action, formID string, state map[string]any, version string, errs map[string]string, liveFields ...string) string {
	form := forms.New()
	if rm.formBuilder != nil {
		form = rm.formBuilder(form)
	}
	form.Action(html.EscapeString(action)).Method("POST").LiveUpdates()
	if state != nil {
		applyLive(form, state, liveFields)
	}
	if errs != nil {
		form.SetErrors(errs)
	}
	return scopeFormIDs(withVersionField(form.Render(ctx.GoContext()), version), formID)
}

// modalHTML is a closed dialog with a form. The browser script opens it
// from any link to openURL.
func modalHTML(id, openURL, heading, formHTML, formID, save string) string {
	id, heading = html.EscapeString(id), html.EscapeString(heading)
	return fmt.Sprintf(`
<div id="%s" class="modal-backdrop" style="display: none;" data-modal-for="%s">
  <div class="modal-content" role="dialog" aria-modal="true" aria-label="%s">
    <div class="modal-header">
      <h3 class="filament-card-title">%s</h3>
      <button type="button" class="filament-icon-btn" data-modal-close title="Close" aria-label="Close">%s</button>
    </div>
    <div class="modal-body">
      %s
    </div>
    <div class="modal-footer">
      <button type="button" class="btn btn-secondary" data-modal-close>Cancel</button>
      <button type="submit" form="%s" class="btn btn-primary">%s</button>
    </div>
  </div>
</div>`, id, html.EscapeString(openURL), heading, heading, icons.SVG("close"), formHTML, formID, save)
}

// Render produces the interactive in-place relation table and modals.
func (rm *BaseRelationManager[T]) Render(ctx *Context, parentBasePath, parentID string) string {
	withSelf(ctx)
	withRelationParent(ctx, parentID)

	tbl := tables.New[T]()
	if rm.tableBuilder != nil {
		tbl = rm.tableBuilder(tbl)
	}
	tbl.WithContext(ctx.GoContext())
	if rm.idExtractor != nil {
		tbl.RecordID(rm.idExtractor)
	}

	records, total := rm.loadRows(ctx, tbl, parentBasePath, parentID)

	prefix := rm.prefix(parentBasePath, parentID)
	readOnly := ctxFlag(ctx, ctxRelationReadOnly)
	mayCreate := rm.onCreate != nil && !readOnly
	mayUpdate := rm.onUpdate != nil && !readOnly
	mayDelete := rm.onDelete != nil && !readOnly

	// Edit opens the record's dialog, Delete asks first
	var actions []*tables.TableAction[T]
	if mayUpdate {
		actions = append(actions, tables.EditAction[T]().URL(func(rec T) string {
			return rm.webFormURL(ctx, prefix, rm.extractID(rec))
		}))
	}
	if mayDelete {
		actions = append(actions, tables.DeleteAction[T]().URL(func(rec T) string {
			return prefix + "/" + url.PathEscape(rm.extractID(rec)) + "/delete" + fromSuffix(ctx)
		}))
	}
	tbl.Actions(actions...)

	var modals strings.Builder
	newButton := ""
	if mayCreate {
		action, formID := rm.webFormURL(ctx, prefix, ""), rm.relationFormID("")
		modals.WriteString(modalHTML("modal_rel_"+rm.relationship+"_create", action, "New "+rm.title,
			rm.renderForm(ctx, action, formID, nil, "", nil), formID, "Create Record"))
		newButton = fmt.Sprintf(`<a href="%s" class="btn btn-primary" style="font-size: 0.8125rem; padding: 0.375rem 0.75rem;">+ New %s</a>`,
			html.EscapeString(action), html.EscapeString(rm.title))
	}
	if mayUpdate {
		for _, rec := range records {
			id := rm.extractID(rec)
			if id == "" {
				continue
			}
			action, formID := rm.webFormURL(ctx, prefix, id), rm.relationFormID(id)
			modals.WriteString(modalHTML("modal_rel_"+rm.relationship+"_edit_"+id, action, "Edit "+rm.title,
				rm.renderForm(ctx, action, formID, formValues(rm.DescribeForm(ctx), rec), rm.RecordVersion(rec), nil), formID, "Save Changes"))
		}
	}

	return fmt.Sprintf(`
<div class="filament-card relation-manager-box" style="margin-top: 1.5rem;">
  <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 1rem; border-bottom: 1px solid var(--gf-line); padding-bottom: 0.75rem;">
    <div>
      <h3 style="font-size: 1.125rem; font-weight: 600; color: var(--gf-text);">%s</h3>
      <span style="font-size: 0.75rem; color: var(--gf-muted); font-weight: 500;">%d related records</span>
    </div>
    <div>%s</div>
  </div>
  %s
  %s
</div>`, html.EscapeString(rm.title), total, newButton, tbl.Render(prefix), modals.String())
}

// relationPageSize is the rows a relation table shows at a time, as in the
// Flutter admin.
const relationPageSize = 50

// loadRows fills the table with the page, search and sort that the address
// of the parent record's page asks for.
func (rm *BaseRelationManager[T]) loadRows(ctx *Context, tbl *tables.Table[T], parentBasePath, parentID string) ([]T, int) {
	param := relationParam + rm.relationship + "_"
	pageURL := parentBasePath + "/" + url.PathEscape(parentID)
	if !ctxFlag(ctx, ctxRelationFromView) {
		pageURL += "/edit"
	}
	tbl.Embed(pageURL, param, relationListState(ctx, param))

	var q url.Values
	if ctx.Request != nil {
		q = ctx.Request.URL.Query()
	}
	search, sortCol, dir := q.Get(param+"search"), "", "asc"
	for _, col := range tbl.GetColumns() {
		if col.GetName() == q.Get(param+"sort") { // only the table's own columns
			sortCol = col.GetName()
		}
	}
	if sortCol != "" && q.Get(param+"direction") == "desc" {
		dir = "desc"
	}
	page, _ := strconv.Atoi(q.Get(param + "page"))
	page = max(page, 1)

	var records []T
	total := 0
	if rm.onList != nil {
		var err error
		records, total, err = rm.onList(ctx, parentID, search, sortCol, dir, page, relationPageSize)
		if last := max(1, (total+relationPageSize-1)/relationPageSize); err == nil && len(records) == 0 && page > last {
			// that page is gone, such as after deleting its last row
			page = last
			records, total, err = rm.onList(ctx, parentID, search, sortCol, dir, page, relationPageSize)
		}
		if err != nil {
			records, total = nil, 0
		}
	}
	tbl.SetData(records, total, page, relationPageSize, search, sortCol, dir, nil)
	return records, total
}

// findForWeb loads the related record for its edit form: with OnFind, else
// from the rows OnList gives.
func (rm *BaseRelationManager[T]) findForWeb(ctx *Context, parentID, childID string) (T, error) {
	var zero T
	if rm.onFind != nil {
		return rm.onFind(ctx, parentID, childID)
	}
	if rm.onList != nil {
		// the record may be on any page of the table
		for page, seen := 1, 0; ; page++ {
			records, total, err := rm.onList(ctx, parentID, "", "", "asc", page, relationPageSize)
			if err != nil {
				return zero, err
			}
			for _, rec := range records {
				if rm.extractID(rec) == childID {
					return rec, nil
				}
			}
			if seen += len(records); len(records) == 0 || seen >= total {
				break
			}
		}
	}
	return zero, errors.New("record not found")
}

// webForm shows the form of a related record as a page: what the New and
// Edit links open where the browser script does not run.
func (rm *BaseRelationManager[T]) webForm(ctx *Context, basePath, parentID, childID string) error {
	withSelf(ctx)
	withRelationParent(ctx, parentID)
	if childID == "" {
		if rm.onCreate == nil {
			return ctx.String(http.StatusMethodNotAllowed, "%s", ErrRelationCreateUnavailable.Error())
		}
		return rm.webFormPage(ctx, http.StatusOK, basePath, parentID, "", nil, "", nil)
	}
	if rm.onUpdate == nil {
		return ctx.String(http.StatusMethodNotAllowed, "%s", ErrRelationUpdateUnavailable.Error())
	}
	rec, err := rm.findForWeb(ctx, parentID, childID)
	if err != nil {
		return ctx.String(http.StatusNotFound, "Record not found")
	}
	return rm.webFormPage(ctx, http.StatusOK, basePath, parentID, childID, formValues(rm.DescribeForm(ctx), rec), rm.RecordVersion(rec), nil)
}

// webSave creates (childID "") or updates a related record from its web
// form. A refused save shows the form again with what was entered.
func (rm *BaseRelationManager[T]) webSave(ctx *Context, basePath, parentID, childID string) error {
	withSelf(ctx)
	withRelationParent(ctx, parentID)
	if isLiveRequest(ctx) { // nothing is saved
		data, changed, version := readLiveForm(ctx, rm.formComponents())
		return liveAnswer(ctx, changed, func(changed []string) string {
			return rm.renderForm(ctx, rm.webFormURL(ctx, rm.prefix(basePath, parentID), childID), rm.relationFormID(childID), data, version, nil, changed...)
		})
	}
	data, _, err := readFormData(ctx, rm.uploadResource(), rm.scope(), rm.formComponents())
	delete(data, CSRFFormField)
	version := ""
	if v, ok := data[VersionField].(string); ok {
		version = v
	}
	entered := maps.Clone(data) // the handlers rewrite file values
	if err == nil {
		if childID == "" {
			err = rm.HandleCreate(ctx, parentID, data)
		} else {
			err = rm.HandleUpdate(ctx, parentID, childID, data)
		}
	}
	if err == nil {
		return ctx.Redirect(http.StatusSeeOther, relationReturn(ctx, basePath, parentID))
	}
	status := errorStatus(err, http.StatusInternalServerError)
	var verr *forms.ValidationError
	var conflict *EditConflictError
	if errors.As(err, &verr) {
		status = http.StatusUnprocessableEntity
	} else if errors.As(err, &conflict) {
		status, version = http.StatusConflict, conflict.Current
	}
	delete(entered, VersionField)
	return rm.webFormPage(ctx, status, basePath, parentID, childID, entered, version, err)
}

func (rm *BaseRelationManager[T]) prefix(basePath, parentID string) string {
	return fmt.Sprintf("%s/%s/relations/%s", basePath, url.PathEscape(parentID), rm.relationship)
}

// uploadResource is the slug of the parent resource, for UploadsUsing.
func (rm *BaseRelationManager[T]) uploadResource() string {
	return strings.TrimSuffix(rm.scope(), "."+rm.relationship)
}

func (rm *BaseRelationManager[T]) webFormPage(ctx *Context, status int, basePath, parentID, childID string, state map[string]any, version string, err error) error {
	heading, save, btn := "New "+rm.title, "Create Record", "btn-primary"
	if childID != "" {
		heading, save = "Edit "+rm.title, "Save Changes"
	}
	alert := ""
	var errs map[string]string
	if err != nil {
		message := html.EscapeString(err.Error())
		var verr *forms.ValidationError
		var conflict *EditConflictError
		if errors.As(err, &verr) {
			errs = verr.Errors
		} else if errors.As(err, &conflict) {
			message = "<strong>Someone else changed this record after you opened it.</strong> Your changes are below and were not saved. Cancel to see the other changes, or save again to overwrite them."
			save, btn = "Overwrite", "btn-danger"
		}
		alert = `<div class="badge badge-danger mb-4" role="alert" style="margin-bottom: 1rem;">` + message + `</div>`
	}
	formID := rm.relationFormID(childID)
	back := html.EscapeString(relationReturn(ctx, basePath, parentID))
	return ctx.Panel().renderShell(ctx, status, heading, fmt.Sprintf(`
<div class="filament-header">
  <div><h1 class="filament-title">%s</h1></div>
  <a href="%s" class="btn btn-secondary">Back</a>
</div>
%s
<div class="filament-card filament-form-card">
  %s
  <div class="filament-form-actions">
    <a href="%s" class="btn btn-secondary">Cancel</a>
    <button type="submit" form="%s" class="btn %s">%s</button>
  </div>
</div>`, html.EscapeString(heading), back, alert,
		rm.renderForm(ctx, rm.webFormURL(ctx, rm.prefix(basePath, parentID), childID), formID, state, version, errs),
		back, formID, btn, save))
}

// saveRelationForm saves a posted form of a relation manager that is not a
// BaseRelationManager and brings its own markup.
func saveRelationForm(ctx *Context, rel RelationManager, basePath, parentID, childID string) error {
	_ = ctx.Request.ParseMultipartForm(32 << 20)
	data := forms.ParseFormData(ctx.Request.PostForm)
	var err error
	if childID == "" {
		err = rel.HandleCreate(ctx, parentID, data)
	} else {
		err = rel.HandleUpdate(ctx, parentID, childID, data)
	}
	if err != nil {
		return ctx.String(errorStatus(err, http.StatusInternalServerError), "The related record was not saved: %v", err)
	}
	return ctx.Redirect(http.StatusSeeOther, relationReturn(ctx, basePath, parentID))
}
