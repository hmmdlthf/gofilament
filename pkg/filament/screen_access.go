package filament

import (
	"context"

	"github.com/golaravel/gofilament/pkg/tables"
)

// ScreenLevel is how far a user may use one screen (Panel.ScreenAccess).
type ScreenLevel int

const (
	// ScreenHidden: the screen isn't in the menu and answers 403.
	ScreenHidden ScreenLevel = iota
	// ScreenReadOnly: the user sees the records and may export them, but
	// can't add, change or delete any, nor run an action.
	ScreenReadOnly
	// ScreenFull: as without ScreenAccess.
	ScreenFull
)

// ScreenAccess limits each user's screens. fn is asked, for every request,
// how far the signed-in user may use the resource or page with a slug. It
// only ever takes away: a screen's own Can* checks, the panel's roles and
// feature gates still apply.
//
//	panel.ScreenAccess(func(ctx *filament.Context, slug string) filament.ScreenLevel {
//	    if isOwner(ctx) || slug == "help" {
//	        return filament.ScreenFull
//	    }
//	    return levelOf(ctx, slug)
//	})
//
// Read-only screens keep the view action and exports. Every other action,
// links included (a link may open or pay something), is left out, unless it
// is marked with TableAction.ReadOnly. Actions on the rows of a relation need
// ScreenFull on the resource too, and the resource's tools for AI apps follow
// the same rule.
//
// Pages (Page, FlutterPage, Report) are only hidden or shown: a page that
// changes something asks AccessTo itself. Dashboard widgets and AI tools the
// app adds are not screens: use their Visible or Allow with AccessTo.
//
// Pages of other types must have a CanAccess of their own.
func (p *Panel) ScreenAccess(fn func(ctx *Context, slug string) ScreenLevel) *Panel {
	p.screenAccess = fn
	return p
}

// AccessTo is how far the signed-in user may use the screen with slug:
// ScreenFull without Panel.ScreenAccess.
func (p *Panel) AccessTo(ctx *Context, slug string) ScreenLevel {
	if p == nil || p.screenAccess == nil {
		return ScreenFull
	}
	if ctx == nil {
		return ScreenHidden
	}
	return p.screenAccess(ctx, slug)
}

// screenLimited is implemented by the screens ScreenAccess can limit.
type screenLimited interface {
	limitScreen(p *Panel)
}

// limitScreens puts the rule on every screen, once.
func (p *Panel) limitScreens() {
	if p.screenAccess == nil || p.screensLimited {
		return
	}
	p.screensLimited = true
	for _, res := range p.resources {
		if s, ok := res.(screenLimited); ok {
			s.limitScreen(p)
		}
	}
	for _, pg := range p.pages {
		if s, ok := pg.(screenLimited); ok {
			s.limitScreen(p)
		}
	}
}

func alsoAny(rule, own func(ctx *Context) bool) func(ctx *Context) bool {
	return func(ctx *Context) bool { return rule(ctx) && (own == nil || own(ctx)) }
}

func alsoRecord[T any](rule func(ctx *Context) bool, own func(ctx *Context, record T) bool) func(ctx *Context, record T) bool {
	return func(ctx *Context, record T) bool { return rule(ctx) && (own == nil || own(ctx, record)) }
}

func (r *BaseResource[T]) limitScreen(p *Panel) {
	see := func(ctx *Context) bool { return p.AccessTo(ctx, r.slug) >= ScreenReadOnly }
	change := func(ctx *Context) bool { return p.AccessTo(ctx, r.slug) >= ScreenFull }
	r.canViewAny = alsoAny(see, r.canViewAny)
	r.canView = alsoRecord(see, r.canView)
	r.canCreate = alsoAny(change, r.canCreate)
	r.canEdit = alsoRecord(change, r.canEdit)
	r.canDelete = alsoRecord(change, r.canDelete)
	r.canDeleteAny = alsoAny(change, r.canDeleteAny)
	if r.tableBuilder == nil {
		return
	}
	build := r.tableBuilder
	r.tableBuilder = func(t *tables.Table[T]) *tables.Table[T] {
		if t = build(t); t == nil {
			return nil
		}
		return t.LimitActions(func(ctx context.Context) bool { return change(FromContext(ctx)) })
	}
}

func (pg *Page) limitScreen(p *Panel) {
	pg.canAccess = alsoAny(func(ctx *Context) bool { return p.AccessTo(ctx, pg.slug) >= ScreenReadOnly }, pg.canAccess)
}

func (f *FlutterPageDef) limitScreen(p *Panel) {
	f.visible = alsoAny(func(ctx *Context) bool { return p.AccessTo(ctx, f.info.ID) >= ScreenReadOnly }, f.visible)
}

func (rp *Report[T]) limitScreen(p *Panel) { rp.page.limitScreen(p) }

// ctxScreenReadOnly marks a request about the related rows of a resource the
// user may only see (ScreenReadOnly): the rows' actions are left out, also
// those of a relation with ActionsOnReadOnlyParents.
const ctxScreenReadOnly = "filament.screen_read_only"

func limitRelationTable[T any](ctx *Context, t *tables.Table[T]) *tables.Table[T] {
	if t == nil || ctx == nil || ctx.Context == nil || !ctxFlag(ctx, ctxScreenReadOnly) {
		return t
	}
	return t.LimitActions(func(context.Context) bool { return false })
}
