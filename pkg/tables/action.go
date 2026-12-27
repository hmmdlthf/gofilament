package tables

import (
	"context"
	"fmt"
	"github.com/golaravel/gofilament/pkg/icons"
	"html"
	neturl "net/url"

	"github.com/golaravel/gofilament/pkg/forms"
)

// TableAction represents an interactive operation on a single row or header.
type TableAction[T any] struct {
	name                 string
	label                string
	icon                 string
	color                string // primary, danger, warning, secondary
	requiresConfirmation bool
	modalHeading         string
	modalDescription     string
	visibleFunc          func(record T) bool
	visibleCtxFunc       func(ctx context.Context, record T) bool
	urlFunc              func(record T) string
	href                 string // a header action that opens a page (LinkTo)
	handler              func(record T) error

	runner         ActionHandler[T]
	formBuilder    func(f *forms.Form) *forms.Form
	authorize      func(ctx context.Context, record T) bool
	successMessage string
	gate           func(ctx context.Context) bool
	readOnly       bool // see ReadOnly
	// refreshOnReturn: a link action opens its URL in a new tab (web) or
	// the system browser (apps), and the list reloads when the user comes
	// back, e.g. from a gateway's onboarding or checkout.
	refreshOnReturn bool
}

func Action[T any](name string) *TableAction[T] {
	return &TableAction[T]{
		name:  name,
		label: name,
		color: "secondary",
	}
}

func ViewAction[T any]() *TableAction[T] {
	return &TableAction[T]{
		name:  "view",
		label: "View",
		icon:  "heroicon-eye",
		color: "secondary",
	}
}

func EditAction[T any]() *TableAction[T] {
	return &TableAction[T]{
		name:  "edit",
		label: "Edit",
		icon:  "heroicon-pencil-square",
		color: "primary",
	}
}

func ImportAction[T any](name ...string) *TableAction[T] {
	actName := "import"
	if len(name) > 0 && name[0] != "" {
		actName = name[0]
	}
	return &TableAction[T]{
		name:  actName,
		label: "Import",
		icon:  "heroicon-arrow-up-tray",
		color: "secondary",
	}
}

func ExportAction[T any](name ...string) *TableAction[T] {
	actName := "export"
	if len(name) > 0 && name[0] != "" {
		actName = name[0]
	}
	return &TableAction[T]{
		readOnly: true,
		name:     actName,
		label:    "Export",
		icon:     "heroicon-arrow-down-tray",
		color:    "secondary",
	}
}

func DeleteAction[T any]() *TableAction[T] {
	return &TableAction[T]{
		name:                 "delete",
		label:                "Delete",
		icon:                 "heroicon-trash",
		color:                "danger",
		requiresConfirmation: true,
		modalHeading:         "Delete Record",
		modalDescription:     "Are you sure you want to delete this record?",
	}
}

// RestoreAction creates an action to restore a soft-deleted record back to active state.
func RestoreAction[T any]() *TableAction[T] {
	return &TableAction[T]{
		name:                 "restore",
		label:                "Restore",
		icon:                 "heroicon-arrow-uturn-left",
		color:                "success",
		requiresConfirmation: true,
		modalHeading:         "Restore Record",
		modalDescription:     "Are you sure you want to restore this record back to active status?",
	}
}

// ForceDeleteAction creates an action to permanently purge a soft-deleted record.
func ForceDeleteAction[T any]() *TableAction[T] {
	return &TableAction[T]{
		name:                 "force-delete",
		label:                "Force Delete",
		icon:                 "heroicon-trash",
		color:                "danger",
		requiresConfirmation: true,
		modalHeading:         "Permanently Delete Record",
		modalDescription:     "Are you sure you want to permanently delete this record? This action CANNOT be undone.",
	}
}

// LinkTo makes a header action open url in a new tab, such as a page of help.
// It is for HeaderActions: an action of a row or of ticked rows uses URL,
// which knows the record.
func (a *TableAction[T]) LinkTo(url string) *TableAction[T] {
	a.href = url
	return a
}

func (a *TableAction[T]) GetName() string {
	return a.name
}

func (a *TableAction[T]) GetLabel() string {
	return a.label
}

func (a *TableAction[T]) Label(l string) *TableAction[T] {
	a.label = l
	return a
}

func (a *TableAction[T]) Icon(i string) *TableAction[T] {
	a.icon = i
	return a
}

func (a *TableAction[T]) Color(c string) *TableAction[T] {
	a.color = c
	return a
}

func (a *TableAction[T]) RequiresConfirmation(req ...bool) *TableAction[T] {
	a.requiresConfirmation = len(req) == 0 || req[0]
	return a
}

func (a *TableAction[T]) URL(fn func(record T) string) *TableAction[T] {
	a.urlFunc = fn
	return a
}

// RefreshOnReturn makes a link action (URL) open in a new tab, or the
// system browser in the apps, and reload the list when the user returns to
// it: for flows that finish elsewhere, like a gateway's onboarding.
func (a *TableAction[T]) RefreshOnReturn(on ...bool) *TableAction[T] {
	a.refreshOnReturn = len(on) == 0 || on[0]
	return a
}

// RefreshesOnReturn reports whether the list reloads when the user returns
// from the action's link.
func (a *TableAction[T]) RefreshesOnReturn() bool { return a.refreshOnReturn }

func (a *TableAction[T]) Action(fn func(record T) error) *TableAction[T] {
	a.handler = fn
	return a
}

func (a *TableAction[T]) Visible(fn func(record T) bool) *TableAction[T] {
	a.visibleFunc = fn
	return a
}

// VisibleUsing restricts visibility using the request context and record.
func (a *TableAction[T]) VisibleUsing(fn func(ctx context.Context, record T) bool) *TableAction[T] {
	a.visibleCtxFunc = fn
	return a
}

func (a *TableAction[T]) IsVisible(record T) bool {
	if a.visibleFunc == nil {
		return true
	}
	return a.visibleFunc(record)
}

func (a *TableAction[T]) Render(record T, recordID string, basePath string) string {
	return a.render(record, recordID, basePath, "")
}

// render is Render with a query for the page that runs the action.
func (a *TableAction[T]) render(record T, recordID, basePath, query string) string {
	url := fmt.Sprintf("%s/%s/%s", basePath, recordID, a.name)
	if a.name == "view" { // the record's page; there is no <id>/view route
		url = fmt.Sprintf("%s/%s", basePath, recordID)
	} else if a.name == "restore" {
		url = fmt.Sprintf("%s/restore?id=%s", basePath, recordID)
	} else if a.name == "force-delete" {
		url = fmt.Sprintf("%s/force-delete?id=%s", basePath, recordID)
	}
	runnable := a.runner != nil && a.urlFunc == nil
	if runnable {
		// Opens the panel's confirm / form page, which POSTs (with a CSRF
		// token) to the same URL to run the Handle runner.
		url = fmt.Sprintf("%s/%s/actions/%s", basePath, neturl.PathEscape(recordID), neturl.PathEscape(a.name)) + query
	}
	if a.urlFunc != nil {
		url = a.urlFunc(record)
	}

	btnClass := "btn-secondary"
	if a.color == "primary" {
		btnClass = "btn-primary"
	} else if a.color == "danger" {
		btnClass = "btn-danger"
	} else if a.color == "success" {
		btnClass = "btn-success"
	}

	confirmAttr := ""
	if a.requiresConfirmation && !runnable {
		confirmAttr = fmt.Sprintf(`data-text="%s" onclick="return confirm(this.dataset.text)"`, html.EscapeString(a.modalDescription))
	}
	if a.refreshOnReturn && a.urlFunc != nil {
		// New tab; reload this page once the user comes back to it.
		reload := `window.addEventListener('focus',function(){location.reload()},{once:true});`
		if a.requiresConfirmation {
			confirmAttr = fmt.Sprintf(`target="_blank" rel="noopener" data-text="%s" onclick="if(!confirm(this.dataset.text))return false;%s"`, html.EscapeString(a.modalDescription), reload)
		} else {
			confirmAttr = `target="_blank" rel="noopener" onclick="` + reload + `"`
		}
	}

	label := html.EscapeString(a.label)
	if icon := a.rowIcon(); icon != "" {
		return fmt.Sprintf(`<a href="%s" class="btn %s btn-sm btn-icon" title="%s" %s>%s<span class="sr-only">%s</span></a>`,
			html.EscapeString(url), btnClass, label, confirmAttr, icon, label)
	}
	return fmt.Sprintf(`<a href="%s" class="btn %s btn-sm" %s>%s</a>`,
		html.EscapeString(url), btnClass, confirmAttr, label)
}

// rowIcon is the picture a row shows for the action, its label as the
// tooltip, as in the Flutter admin. An action without an icon of its own
// shows its label.
func (a *TableAction[T]) rowIcon() string {
	switch a.name {
	case "view":
		return icons.SVG("visibility")
	case "edit":
		return icons.SVG("edit")
	case "delete":
		return icons.SVG("delete")
	case "restore":
		return icons.SVG("restore_from_trash")
	case "force-delete":
		return icons.SVG("delete_forever")
	}
	if a.icon != "" && icons.Has(a.icon) {
		return icons.SVG(a.icon)
	}
	return ""
}

// ----------------------------------------------------
// Bulk Actions
// ----------------------------------------------------

type BulkActionDef struct {
	name                 string
	label                string
	icon                 string
	color                string
	requiresConfirmation bool
	formats              []string
	readOnly             bool // see ReadOnly
	gate                 func(ctx context.Context) bool
	urlFunc              func(ctx context.Context, ids []string) (string, error)
}

func BulkAction(name string) *BulkActionDef {
	return &BulkActionDef{
		name:  name,
		label: name,
		color: "secondary",
	}
}

func DeleteBulkAction() *BulkActionDef {
	return &BulkActionDef{
		name:                 "delete_bulk",
		label:                "Delete Selected",
		color:                "danger",
		requiresConfirmation: true,
	}
}

// EditBulkAction opens the bulk edit page (Resource.BulkEditable).
func EditBulkAction() *BulkActionDef {
	return &BulkActionDef{name: "edit_bulk", label: "Change Selected", color: "secondary"}
}

func ExportBulkAction() *BulkActionDef {
	return &BulkActionDef{
		readOnly: true,
		name:     "export_bulk",
		label:    "Export Selected",
		color:    "secondary",
	}
}

// RestoreBulkAction restores all selected soft-deleted records.
func RestoreBulkAction() *BulkActionDef {
	return &BulkActionDef{
		name:                 "restore_bulk",
		label:                "Restore Selected",
		color:                "success",
		requiresConfirmation: true,
	}
}

// ForceDeleteBulkAction permanently purges all selected soft-deleted records.
func ForceDeleteBulkAction() *BulkActionDef {
	return &BulkActionDef{
		name:                 "force_delete_bulk",
		label:                "Force Delete Selected",
		color:                "danger",
		requiresConfirmation: true,
	}
}

func (b *BulkActionDef) GetName() string {
	return b.name
}

func (b *BulkActionDef) GetLabel() string {
	return b.label
}

func (b *BulkActionDef) Formats(formats ...string) *BulkActionDef {
	b.formats = formats
	return b
}

func (b *BulkActionDef) Label(l string) *BulkActionDef {
	b.label = l
	return b
}

func (b *BulkActionDef) Icon(i string) *BulkActionDef {
	b.icon = i
	return b
}

// URL makes the bulk action open a page about the selected records, such as
// one print page for several orders. fn gets their IDs as the client sent
// them and returns the address; an error is shown to the user. It changes no
// records, so seeing the list is enough to use it; add RequiresFeature for a
// further permission. fn must check that the user may see the records.
func (b *BulkActionDef) URL(fn func(ctx context.Context, ids []string) (string, error)) *BulkActionDef {
	b.urlFunc = fn
	return b
}

// IsLink reports whether the bulk action opens a page (set with URL).
func (b *BulkActionDef) IsLink() bool { return b.urlFunc != nil }

// LinkFor returns the page to open for the selected records.
func (b *BulkActionDef) LinkFor(ctx context.Context, ids []string) (string, error) {
	return b.urlFunc(ctx, ids)
}

func (b *BulkActionDef) Render() string {
	btnClass := "btn-secondary"
	if b.color == "danger" {
		btnClass = "btn-danger"
	} else if b.color == "success" {
		btnClass = "btn-success"
	}
	confirmAttr := ""
	if b.IsLink() { // the list stays; its page opens beside it
		confirmAttr = `formtarget="_blank"`
	}
	if b.requiresConfirmation {
		confirmAttr = `data-text="Are you sure you want to perform this action on selected records?" onclick="return confirm(this.dataset.text)"`
	}
	icon := ""
	if b.icon != "" && icons.Has(b.icon) {
		icon = icons.SVG(b.icon)
	}
	return fmt.Sprintf(`<button type="submit" name="bulk_action" value="%s" class="btn %s btn-sm" %s>%s%s</button>`,
		b.name, btnClass, confirmAttr, icon, html.EscapeString(b.label))
}
