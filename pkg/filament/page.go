package filament

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"strings"

	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/router"
)

// RenderPage writes content inside the panel layout: head, theme, sidebar and
// top bar. It is what resource screens use, for a page of your own. The
// content is HTML and is written as given; escape what came from people.
//
// RenderPage does not check access. Call AuthorizeAccess first, or build the
// page with NewPage, which does.
func (p *Panel) RenderPage(ctx *Context, status int, title, content string) error {
	return p.renderPanelPage(ctx, status, title, content)
}

// CSRFField returns the hidden "_token" input for a form that posts to the
// panel.
func (p *Panel) CSRFField(ctx *Context) string {
	return p.csrfHiddenInput(ctx.Context, "")
}

// PageHandler answers one request of a Page. The context is signed in and
// allowed to see the page.
type PageHandler func(ctx *Context) error

// PageContent returns the HTML of a Page's body.
type PageContent func(ctx *Context) (string, error)

// ErrResponded is what a PageContent returns when it has written the
// response itself, such as a file download asked for with ?export=: the
// page layout is then not written after it.
var ErrResponded = errors.New("filament: the page wrote its own response")

type pageRoute struct {
	method, sub string
	handler     PageHandler
}

// Page is a panel page of your own: a report, a tool, a settings screen. It
// is shown inside the panel layout at <panel>/<slug>, and every route of it
// runs the panel's access checks (sign-in, panel access, CanAccess, and the
// CSRF token on anything but GET) before your code.
//
//	panel.Page(filament.NewPage("revenue", "Revenue").
//	    Icon("heroicon-chart-bar").Group("Reports").
//	    Content(func(ctx *filament.Context) (string, error) {
//	        return widgets.NewStat("Earned", "1,200").Render(ctx), nil
//	    }))
type Page struct {
	slug, title, navLabel, icon, group string
	description                        string
	sort                               int
	hidden                             bool
	canAccess                          func(ctx *Context) bool
	permission                         string
	feature                            Condition
	content                            PageContent
	header                             func(ctx *Context) string
	routes                             []pageRoute
}

// NewPage starts a page served at <panel>/<slug>.
func NewPage(slug, title string) *Page {
	return &Page{slug: strings.Trim(slug, "/"), title: title, icon: "heroicon-document-text"}
}

// ID returns the page's slug.
func (pg *Page) ID() string { return pg.slug }

// Title returns the page's title.
func (pg *Page) Title() string { return pg.title }

// Slug returns the path of the page below the panel.
func (pg *Page) Slug() string { return pg.slug }

// Description sets the line under the title.
func (pg *Page) Description(d string) *Page { pg.description = d; return pg }

// NavigationLabel sets the sidebar label. It defaults to the title.
func (pg *Page) NavigationLabel(l string) *Page { pg.navLabel = l; return pg }

// Icon sets the sidebar icon.
func (pg *Page) Icon(i string) *Page { pg.icon = i; return pg }

// Group puts the page in a sidebar group.
func (pg *Page) Group(g string) *Page { pg.group = g; return pg }

// Sort orders the page within its group.
func (pg *Page) Sort(n int) *Page { pg.sort = n; return pg }

// HiddenFromNavigation keeps the page out of the sidebar. It stays reachable
// by its address, such as a detail page that other pages link to.
func (pg *Page) HiddenFromNavigation() *Page { pg.hidden = true; return pg }

// CanAccess decides who may open the page. Others get 403 and don't see it
// in the sidebar.
func (pg *Page) CanAccess(fn func(ctx *Context) bool) *Page { pg.canAccess = fn; return pg }

// Permission requires a role permission (see Panel.Roles) to open the page.
func (pg *Page) Permission(perm string) *Page { pg.permission = perm; return pg }

// RequiresFeature shows the page only while the condition holds.
func (pg *Page) RequiresFeature(c Condition) *Page { pg.feature = c; return pg }

// FeatureGate implements FeatureGated.
func (pg *Page) FeatureGate() Condition { return pg.feature }

// Content sets what GET <panel>/<slug> shows under the page header.
func (pg *Page) Content(fn PageContent) *Page { pg.content = fn; return pg }

// HeaderActions adds HTML, such as buttons, at the end of the page header.
func (pg *Page) HeaderActions(fn func(ctx *Context) string) *Page { pg.header = fn; return pg }

// Get adds a GET route below the page: sub "/:id" answers
// <panel>/<slug>/:id. The handler writes the response itself, with
// pg.Render for a page in the panel layout or ctx.JSON / ctx.HTML for a
// fragment.
func (pg *Page) Get(sub string, h PageHandler) *Page {
	pg.routes = append(pg.routes, pageRoute{http.MethodGet, sub, h})
	return pg
}

// Post adds a POST route below the page. The CSRF token (Panel.CSRFField in
// the form, or the X-CSRF-TOKEN header) is checked before the handler runs.
func (pg *Page) Post(sub string, h PageHandler) *Page {
	pg.routes = append(pg.routes, pageRoute{http.MethodPost, sub, h})
	return pg
}

// URL returns the page's address in a panel.
func (pg *Page) URL(p *Panel) string {
	return strings.TrimRight(p.GetPath(), "/") + "/" + pg.slug
}

// Render writes body under the page's header, inside the panel layout. Use
// it from Get and Post handlers; title "" keeps the page's own.
func (pg *Page) Render(ctx *Context, title, body string) error {
	if title == "" {
		title = pg.title
	}
	return ctx.Panel().RenderPage(ctx, http.StatusOK, title, pg.headerHTML(ctx, title)+body)
}

func (pg *Page) headerHTML(ctx *Context, title string) string {
	desc := ""
	if pg.description != "" {
		desc = fmt.Sprintf(`<p class="filament-description">%s</p>`, html.EscapeString(pg.description))
	}
	actions := ""
	if pg.header != nil {
		actions = fmt.Sprintf(`<div class="filament-page-actions" style="display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap;">%s</div>`, pg.header(ctx))
	}
	return fmt.Sprintf(`<div class="filament-header"><div><h1 class="filament-title">%s</h1>%s</div>%s</div>`,
		html.EscapeString(title), desc, actions)
}

func (pg *Page) allowed(ctx *Context) bool {
	if !pg.feature.Allows(ctx) {
		return false
	}
	if pg.permission != "" && !ctx.Panel().UserCan(ctx, pg.permission) {
		return false
	}
	return pg.canAccess == nil || pg.canAccess(ctx)
}

// NavigationItem implements PageInterface.
func (pg *Page) NavigationItem(ctx *Context) *NavigationItem {
	if pg.hidden || !pg.allowed(ctx) {
		return nil
	}
	label := pg.navLabel
	if label == "" {
		label = pg.title
	}
	return &NavigationItem{Label: label, Icon: pg.icon, Group: pg.group, Sort: pg.sort}
}

// RegisterRoutes implements PageInterface.
func (pg *Page) RegisterRoutes(p *Panel, r *router.Router) {
	base := pg.URL(p)
	guard := func(h PageHandler, post bool) func(c *gcontext.Context) error {
		return func(c *gcontext.Context) error {
			ctx, err := p.AuthorizeAccess(c)
			if err != nil {
				return err
			}
			if !pg.allowed(ctx) {
				return c.String(http.StatusForbidden, "403 Forbidden")
			}
			if post && !p.VerifyCSRF(c) {
				return c.String(http.StatusForbidden, "403 Forbidden: the form has expired, reload the page and try again.")
			}
			return h(ctx)
		}
	}
	r.GET(base, guard(func(ctx *Context) error {
		body := ""
		if pg.content != nil {
			var err error
			if body, err = pg.content(ctx); errors.Is(err, ErrResponded) {
				return nil
			} else if err != nil {
				return err
			}
		}
		return pg.Render(ctx, "", body)
	}, false))
	for _, rt := range pg.routes {
		path := base + "/" + strings.TrimLeft(rt.sub, "/")
		if rt.method == http.MethodPost {
			r.POST(path, guard(rt.handler, true))
		} else {
			r.GET(path, guard(rt.handler, false))
		}
	}
}
