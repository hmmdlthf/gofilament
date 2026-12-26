package filament

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/icons"
	"github.com/golaravel/gofilament/pkg/tables"
)

// relationWebActions is implemented by relation managers whose own actions
// run on the web panel (BaseRelationManager). childID is "" for a header
// action, which runs on the parent record.
type relationWebActions interface {
	webAction(ctx *Context, basePath, parentID, childID, name string) error
	webRunAction(ctx *Context, basePath, parentID, childID, name string) error
	webBulk(ctx *Context, basePath, parentID, name string) error
}

// The bulk actions a relation table can run.
const (
	bulkDelete = "delete_bulk"
	bulkExport = "export_bulk"
)

// webActions leaves the actions that work in a relation table: the table's
// own that run or open a link, then Edit and Delete.
func (rm *BaseRelationManager[T]) webActions(ctx *Context, tbl *tables.Table[T], prefix string) {
	readOnly := ctxFlag(ctx, ctxRelationReadOnly)
	// Edit opens the record's dialog, Delete asks first
	edit := tables.EditAction[T]()
	del := tables.DeleteAction[T]()
	mayUpdate := rm.onUpdate != nil && !readOnly
	mayDelete := rm.onDelete != nil && !readOnly

	var actions []*tables.TableAction[T]
	for _, a := range tbl.GetActions() {
		switch {
		case a.IsLink() || a.IsRunnable() && (!readOnly || rm.readOnlyActions):
			actions = append(actions, a)
			mayUpdate = mayUpdate && a.GetName() != edit.GetName()
			mayDelete = mayDelete && a.GetName() != del.GetName()
		case a.IsRunnable():
		case a.GetName() == edit.GetName():
			own := *a // the app may share it between requests
			edit = &own
		case a.GetName() == del.GetName():
			own := *a
			del = &own
		}
	}
	if mayUpdate {
		actions = append(actions, edit.URL(func(rec T) string {
			return rm.webFormURL(ctx, prefix, rm.extractID(rec))
		}))
	}
	if mayDelete {
		actions = append(actions, del.URL(func(rec T) string {
			return prefix + "/" + url.PathEscape(rm.extractID(rec)) + "/delete" + fromSuffix(ctx)
		}))
	}
	tbl.Actions(actions...)

	var bulk []*tables.BulkActionDef
	for _, b := range tbl.GetBulkActions() {
		if rm.bulkWorks(b.GetName()) && (b.GetName() == bulkExport || !readOnly) {
			bulk = append(bulk, b)
		}
	}
	tbl.BulkActions(bulk...)
	// New and the RelationActions are in the box's header; a relation has no
	// addresses for the table's own header actions
	tbl.HeaderActions()
	tbl.ActionQuery(returnQuery(ctx))
}

func (rm *BaseRelationManager[T]) bulkWorks(name string) bool {
	return name == bulkDelete && rm.onDelete != nil || name == bulkExport && rm.onList != nil
}

// headerButtons are the RelationActions the user may run on the parent.
func (rm *BaseRelationManager[T]) headerButtons(ctx *Context, prefix, parentID string) string {
	if ctxFlag(ctx, ctxRelationReadOnly) {
		return ""
	}
	var sb strings.Builder
	for _, a := range rm.headerActions {
		if !a.allowed(ctx, parentID) {
			continue
		}
		btn, icon := "btn-secondary", ""
		if a.color == "primary" || a.color == "danger" || a.color == "success" {
			btn = "btn-" + a.color
		}
		if a.icon != "" && icons.Has(a.icon) {
			icon = icons.SVG(a.icon)
		}
		fmt.Fprintf(&sb, `<a href="%s" class="btn %s" style="font-size: 0.8125rem; padding: 0.375rem 0.75rem;">%s%s</a>`,
			html.EscapeString(webActionURL(prefix, "", a.name)+fromSuffix(ctx)), btn, icon, html.EscapeString(a.text()))
	}
	return sb.String()
}

// webActionPage is the confirm / form page of a row or header action.
func (rm *BaseRelationManager[T]) webActionPage(ctx *Context, basePath, parentID, childID, name string) (actionPage, error) {
	withSelf(ctx)
	withRelationParent(ctx, parentID)
	back := relationReturn(ctx, basePath, parentID)
	pg := actionPage{
		url:  webActionURL(rm.prefix(basePath, parentID), childID, name) + fromSuffix(ctx),
		back: back, backLabel: "Back", cancel: back,
	}
	if childID == "" {
		for _, a := range rm.headerActions {
			if a.name == name && a.allowed(ctx, parentID) {
				pg.heading, pg.desc, pg.label, pg.color = a.heading, a.description, a.text(), a.color
			}
		}
		if pg.label == "" {
			return pg, ErrActionUnavailable
		}
	} else {
		_, a, err := rm.findRowAction(ctx, parentID, childID, name)
		if err != nil {
			return pg, err
		}
		pg.heading, pg.desc, pg.label, pg.color = a.GetModalHeading(), a.GetModalDescription(), a.GetLabel(), a.GetColor()
		pg.fields = a.FormComponents
	}
	if pg.heading == "" {
		pg.heading = pg.label
	}
	if pg.desc == "" {
		pg.desc = fmt.Sprintf("Run “%s”?", pg.label)
	}
	return pg, nil
}

func (rm *BaseRelationManager[T]) webAction(ctx *Context, basePath, parentID, childID, name string) error {
	pg, err := rm.webActionPage(ctx, basePath, parentID, childID, name)
	if err != nil {
		return actionPageError(ctx, err)
	}
	return pg.render(ctx, http.StatusOK)
}

// webRunAction runs an action submitted from its page and comes back to the
// parent record.
func (rm *BaseRelationManager[T]) webRunAction(ctx *Context, basePath, parentID, childID, name string) error {
	if !ctx.Panel().VerifyCSRF(ctx.Context) {
		return ctx.String(http.StatusForbidden, "403 Forbidden: CSRF token mismatch")
	}
	pg, err := rm.webActionPage(ctx, basePath, parentID, childID, name)
	if err != nil {
		return actionPageError(ctx, err)
	}
	if isLiveRequest(ctx) {
		return pg.live(ctx)
	}
	_ = ctx.Request.ParseMultipartForm(32 << 20)
	data := forms.ParseFormData(ctx.Request.PostForm)
	delete(data, CSRFFormField)
	kind, message := noticeInfo, ""
	if childID == "" {
		message, err = rm.InvokeHeaderAction(ctx, parentID, name)
	} else {
		message, err = rm.InvokeRowAction(ctx, parentID, childID, name, data)
	}
	var conflict *ActionConflictError
	switch {
	case errors.As(err, &conflict): // someone else got there first
		kind, message = noticeWarning, conflict.Message
	case errors.Is(err, ErrActionUnavailable) || errors.Is(err, ErrForbidden):
		return actionPageError(ctx, err)
	case err != nil:
		pg.errMsg, pg.state = err.Error(), data
		return pg.render(ctx, http.StatusUnprocessableEntity)
	}
	ctx.Panel().flashNotice(ctx.Context, kind, message)
	return ctx.Redirect(http.StatusSeeOther, pg.back)
}

// webBulk runs a bulk action on the ticked related records.
func (rm *BaseRelationManager[T]) webBulk(ctx *Context, basePath, parentID, name string) error {
	withSelf(ctx)
	withRelationParent(ctx, parentID)
	declared := false
	if tbl := limitRelationTable(ctx, rm.GetTable()); tbl != nil {
		tbl.WithContext(ctx.GoContext())
		for _, b := range tbl.GetBulkActions() {
			declared = declared || b.GetName() == name
		}
	}
	if !declared || !rm.bulkWorks(name) {
		return ctx.String(http.StatusNotFound, "404 Not Found: this bulk action is not available")
	}
	ids := ctx.Request.PostForm["selected_ids[]"]
	back := relationReturn(ctx, basePath, parentID)
	if len(ids) == 0 {
		return ctx.Redirect(http.StatusSeeOther, back)
	}
	if name == bulkExport {
		return rm.exporter(parentID).handleExport(ctx, ids...)
	}
	for i, id := range ids {
		if err := rm.HandleDelete(ctx, parentID, id); err != nil {
			ctx.Panel().flashNotice(ctx.Context, noticeWarning, fmt.Sprintf("%d of %d deleted. %v", i, len(ids), err))
			break
		}
	}
	return ctx.Redirect(http.StatusSeeOther, back)
}

// exporter is a resource with the related records of one parent, for the
// export of its list.
func (rm *BaseRelationManager[T]) exporter(parentID string) *BaseResource[T] {
	r := NewResource[T](rm.relationship).PluralModelName(rm.title).RecordID(rm.extractID).Table(rm.tableBuilder)
	return r.OnList(func(ctx *Context, search, sort, dir string, page, perPage int, _ map[string]string) ([]T, int, error) {
		return rm.onList(ctx, parentID, search, sort, dir, page, perPage)
	})
}
