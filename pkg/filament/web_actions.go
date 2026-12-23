package filament

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/golaravel/gofilament/pkg/forms"
)

// webActionURL is the web-engine URL of a row action: GET shows the
// confirmation (and the action's form), POST runs its Handle runner.
func webActionURL(basePath, id, name string) string {
	if id == "" { // header action
		return fmt.Sprintf("%s/actions/%s", basePath, url.PathEscape(name))
	}
	return fmt.Sprintf("%s/%s/actions/%s", basePath, url.PathEscape(id), url.PathEscape(name))
}

// fromView reports whether a row action page was opened from the record's
// view page (?from=view): its Cancel and its result go back there.
func fromView(ctx *Context, id string) bool {
	return id != "" && ctx.Request != nil && ctx.Request.URL.Query().Get("from") == "view"
}

// viewActionsHTML is the record's runnable row actions, as buttons for its
// view page header. Each opens the action's confirm / form page, which
// comes back to the view page.
func (r *BaseResource[T]) viewActionsHTML(ctx *Context, basePath, id string, record T) string {
	withSelf(ctx)
	tbl := r.table(ctx)
	if tbl == nil {
		return ""
	}
	var sb strings.Builder
	for _, a := range tbl.GetActions() {
		if !a.IsRunnable() || !a.IsAvailable(ctx.GoContext(), record) {
			continue
		}
		btn := "btn-secondary"
		if c := a.GetColor(); c == "primary" || c == "danger" || c == "success" {
			btn = "btn-" + c
		}
		fmt.Fprintf(&sb, `<a href="%s?from=view" class="btn %s"%s>%s</a>`+"\n    ",
			html.EscapeString(webActionURL(basePath, id, a.GetName())), btn,
			guideAttr("view."+r.slug+"."+a.GetName()), html.EscapeString(a.GetLabel()))
	}
	return sb.String()
}

// handleActionPage renders the confirm / form page of a runnable row action.
func (r *BaseResource[T]) handleActionPage(ctx *Context, basePath, id, name string, status int, errMsg string, state map[string]any) error {
	pg, err := r.actionPage(ctx, basePath, id, name)
	if err != nil {
		return actionPageError(ctx, err)
	}
	pg.errMsg, pg.state = errMsg, state
	return pg.render(ctx, status)
}

func (r *BaseResource[T]) actionPage(ctx *Context, basePath, id, name string) (actionPage, error) {
	_, action, err := r.findForAction(ctx, id, name)
	if err != nil {
		return actionPage{}, err
	}
	heading := action.GetModalHeading()
	if heading == "" {
		heading = action.GetLabel()
	}
	desc := action.GetModalDescription()
	if desc == "" {
		desc = fmt.Sprintf("Run “%s” on this %s?", action.GetLabel(), r.modelName)
		if id == "" {
			desc = fmt.Sprintf("Run “%s”?", action.GetLabel())
		}
	}
	pg := actionPage{
		heading: heading, desc: desc, label: action.GetLabel(), color: action.GetColor(),
		url: webActionURL(basePath, id, name), back: basePath, backLabel: "Back to list", cancel: basePath,
		// walkthrough marks: action.<slug>.<action>.<field>, .run and .cancel
		mark: "action." + r.slug + "." + name, fields: action.FormComponents,
	}
	if fromView(ctx, id) {
		pg.url += "?from=view"
		pg.cancel = basePath + "/" + url.PathEscape(id)
	}
	return pg, nil
}

// actionPage is the confirm / form page of an action.
type actionPage struct {
	heading, desc, label, color string
	url                         string // runs the action
	back, backLabel, cancel     string
	mark                        string // walkthrough marks ("" for none)
	fields                      func() []forms.Component
	errMsg                      string
	state                       map[string]any
}

func (pg actionPage) form(ctx *Context, state map[string]any, changed []string) string {
	form := forms.New()
	if pg.fields != nil {
		form.Schema(pg.fields()...)
	}
	form.Action(html.EscapeString(pg.url)).Method("POST").LiveUpdates()
	if state != nil {
		applyLive(form, state, changed)
	}
	gctx := ctx.GoContext()
	if pg.mark != "" {
		gctx = forms.WithGuidePrefix(gctx, pg.mark)
	}
	return form.Render(gctx)
}

func (pg actionPage) render(ctx *Context, status int) error {
	errHTML := ""
	if pg.errMsg != "" {
		errHTML = fmt.Sprintf(`<div class="filament-alert filament-alert-danger" role="alert" style="margin-bottom: 1rem; padding: 0.75rem; border-radius: 0.5rem; background: #fef2f2; color: #b91c1c;">%s</div>`, html.EscapeString(pg.errMsg))
	}
	btnClass := "btn-primary"
	if pg.color == "danger" || pg.color == "success" {
		btnClass = "btn-" + pg.color
	}
	cancelMark, runMark := "", ""
	if pg.mark != "" {
		cancelMark, runMark = guideAttr(pg.mark+".cancel"), guideAttr(pg.mark+".run")
	}
	return ctx.Panel().renderShell(ctx, status, pg.heading, fmt.Sprintf(`
<div class="filament-header">
  <div>
    <h1 class="filament-title">%s</h1>
    <p class="filament-description">%s</p>
  </div>
  <a href="%s" class="btn btn-secondary">%s</a>
</div>
<div class="filament-card">
  %s
  %s
  %s
  <div style="margin-top: 1.5rem; display: flex; justify-content: flex-end; gap: 0.75rem;">
    <a href="%s" class="btn btn-secondary"%s>Cancel</a>
    <button type="submit" form="filament-form" class="btn %s"%s>%s</button>
  </div>
</div>`,
		html.EscapeString(pg.heading), html.EscapeString(pg.desc), html.EscapeString(pg.back), pg.backLabel,
		errHTML, pg.form(ctx, pg.state, nil), ctx.Panel().csrfHiddenInput(ctx.Context, "filament-form"),
		html.EscapeString(pg.cancel), cancelMark, btnClass, runMark, html.EscapeString(pg.label)))
}

// live answers a live request with the action's form. The action does not run.
func (pg actionPage) live(ctx *Context) error {
	var comps []forms.Component
	if pg.fields != nil {
		comps = pg.fields()
	}
	data, changed, _ := readLiveForm(ctx, comps)
	return liveAnswer(ctx, changed, func(changed []string) string { return pg.form(ctx, data, changed) })
}

// handleActionRun runs a row action submitted from its confirm page.
func (r *BaseResource[T]) handleActionRun(ctx *Context, basePath, id, name string) error {
	if !ctx.Panel().VerifyCSRF(ctx.Context) {
		return ctx.String(http.StatusForbidden, "403 Forbidden: CSRF token mismatch")
	}
	if isLiveRequest(ctx) {
		pg, err := r.actionPage(ctx, basePath, id, name)
		if err != nil {
			return actionPageError(ctx, err)
		}
		return pg.live(ctx)
	}
	_ = ctx.Request.ParseMultipartForm(32 << 20)
	data := forms.ParseFormData(ctx.Request.PostForm)
	delete(data, CSRFFormField)
	message, noticed, err := r.invokeAction(ctx, id, name, data)
	back := basePath
	if fromView(ctx, id) {
		back = basePath + "/" + url.PathEscape(id)
	}
	if err != nil {
		var conflict *ActionConflictError
		if errors.As(err, &conflict) {
			// someone else got there first: back to the list, with a notice
			ctx.Panel().flashNotice(ctx.Context, noticeWarning, conflict.Message)
			return ctx.Redirect(http.StatusSeeOther, back)
		}
		if errors.Is(err, ErrActionUnavailable) || errors.Is(err, ErrForbidden) {
			return actionPageError(ctx, err)
		}
		return r.handleActionPage(ctx, basePath, id, name, http.StatusUnprocessableEntity, err.Error(), data)
	}
	if noticed {
		// the action's message for this run: shown once on the list
		ctx.Panel().flashNotice(ctx.Context, noticeInfo, message)
	}
	return ctx.Redirect(http.StatusSeeOther, back)
}

func actionPageError(ctx *Context, err error) error {
	switch {
	case errors.Is(err, ErrForbidden):
		return ctx.String(http.StatusForbidden, "403 Forbidden: Access denied")
	case errors.Is(err, ErrActionUnavailable):
		return ctx.String(http.StatusUnprocessableEntity, "422: %s", err.Error())
	default:
		return ctx.String(http.StatusNotFound, "404 Not Found: %v", err)
	}
}
