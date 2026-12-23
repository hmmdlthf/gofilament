package filament

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/guide"
	"github.com/hmmdlthf/golaravel/pkg/router"
	gosupport "github.com/hmmdlthf/golaravel/pkg/support"
)

// EscalateTo names the panel that receives this panel's live support
// escalations. TenantAdminSupport(id) sets the same target.
func (p *Panel) EscalateTo(panelID string) *Panel {
	p.supportEscalationTarget = panelID
	return p
}

// GetEscalationTarget returns the panel escalations go to, or "" when the
// service default applies.
func (p *Panel) GetEscalationTarget() string {
	return p.supportEscalationTarget
}

var (
	supportPanelsMu sync.RWMutex
	supportPanels   = map[string]*Panel{}
)

// registerSupportPanel records a support panel by ID. A later registration of
// the same ID replaces the earlier one.
func registerSupportPanel(p *Panel) {
	supportPanelsMu.Lock()
	supportPanels[p.id] = p
	supportPanelsMu.Unlock()
}

// SupportParent is the support service's parent hook: the escalation target of
// the ticket's own panel, or "" so the service default applies.
func SupportParent(ctx context.Context, t *gosupport.Ticket) string {
	if t == nil || t.PanelID == "" {
		return ""
	}
	supportPanelsMu.RLock()
	p := supportPanels[t.PanelID]
	supportPanelsMu.RUnlock()
	if p == nil {
		return ""
	}
	return p.GetEscalationTarget()
}

// installSupportParent sets SupportParent as the service's parent hook.
func installSupportParent(svc *gosupport.Service) {
	svc.SetParent(SupportParent)
}

// errHelpSignedOut tells the help chat that the request has no panel user it
// may serve; the chat answers 401.
var errHelpSignedOut = errors.New("filament: the help chat needs a signed-in panel user")

// panelContextKey keys the panel *Context that helpIdentity stores in the
// request's context.Context.
type panelContextKey struct{}

// panelContextFrom returns the panel context helpIdentity stored in ctx.
func panelContextFrom(ctx context.Context) (*Context, bool) {
	if ctx == nil {
		return nil, false
	}
	pc, ok := ctx.Value(panelContextKey{}).(*Context)
	return pc, ok && pc != nil
}

// helpIdentity is the help chat's user: the panel's signed-in user, under the
// same access rules as the rest of the panel API. Under <panel>/api only a
// bearer token signs in; a session cookie is ignored. It writes no response:
// with no user, or access refused, it returns an error and the chat answers
// 401.
//
// The user key carries the panel ID, so the same identifier in two panels
// (two user tables) is two help-chat users with separate tickets.
func (p *Panel) helpIdentity(c *gcontext.Context) (*gosupport.Identity, error) {
	ctx := p.resolveUser(c)
	if p.accessRefusal(c, ctx) != nil {
		return nil, errHelpSignedOut
	}
	u := ctx.User()
	if u == nil || u.GetAuthIdentifier() == "" {
		return nil, errHelpSignedOut
	}
	id := &gosupport.Identity{
		UserKey:  p.ID() + ":" + u.GetAuthIdentifier(),
		UserName: u.GetAuthIdentifier(),
		TenantID: ctx.Tenant(),
		PanelID:  p.ID(),
	}
	name, email := UserLabel(u)
	if name != "" {
		id.UserName = name
	}
	id.UserEmail = email
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), panelContextKey{}, ctx))
	if strings.HasSuffix(c.Request.URL.Path, "/events") {
		// The live updates stay open as long as the chat does. The user was
		// the last thing read from the request's database session: end it, or
		// every open chat would hold a transaction and its connection.
		if s := database.SessionFromContext(c.Request.Context()); s != nil {
			if err := s.Commit(); err != nil {
				return nil, err
			}
		}
	}
	return id, nil
}

// defaultSupportService is the service the help chat mounts; tests replace it.
var defaultSupportService = gosupport.GetDefaultService

var (
	helpMountsMu sync.Mutex
	helpMounts   = map[*gosupport.Service]bool{}
)

// firstHelpMount reports whether no panel has mounted the help chat on svc
// yet, and records that one has. Only the first mount broadcasts the
// service's events, so each event goes out once.
func firstHelpMount(svc *gosupport.Service) bool {
	helpMountsMu.Lock()
	defer helpMountsMu.Unlock()
	if helpMounts[svc] {
		return false
	}
	helpMounts[svc] = true
	return true
}

// mountHelp serves GoLaravel's help chat at <panel path>/api/help, with the
// panel API's CORS headers, when the panel has support on and there is a
// default support service. It records the panel for escalations and, on the
// service's first mount, installs the escalation hook.
func (p *Panel) mountHelp(r *router.Router) {
	if !p.IsSupportEnabled() {
		return
	}
	svc := defaultSupportService()
	if svc == nil {
		return
	}
	registerSupportPanel(p)
	first := firstHelpMount(svc)
	if first {
		installSupportParent(svc)
	}
	p.helpChatURL = p.path + "/api/help"

	// The same CORS treatment as the rest of the panel API: every response
	// carries the headers, and any path under the mount answers preflight.
	cors := func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		return nil
	}
	r.OPTIONS(p.helpChatURL+"/*path", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		return c.NoContent(http.StatusNoContent)
	})
	api := r.Group("", cors)
	gosupport.Mount(api, p.helpChatURL, svc, gosupport.Options{User: p.helpIdentity, SkipBroadcast: !first})

	// The guide's preflight is answered by the catch-all above.
	if p.supportGuide != nil {
		p.helpGuideURL = p.helpChatURL + "/guide"
		guide.Mount(api, p.helpGuideURL, p.supportGuide, guide.Options{User: p.helpIdentity})
	}

	// A web panel's own pages use the cookie-signed mount at <panel>/help.
	if !p.IsFlutter() {
		p.mountWebHelp(r, svc)
	}
}

// SupportGuide mounts g, GoLaravel's walkthrough guide, at
// <panel path>/api/help/guide next to the help chat, and sends its URL to the
// Flutter client as support.guide_url. It is mounted only when the chat is,
// and only when called before the panel is registered: the routes are mounted
// at registration, so a later call mounts nothing.
//
// The app builds one guide for the support service, with the screens of its
// panels and the panels' own rule for who may open them:
//
//	g, err := guide.New(guide.Config{
//		Support: svc,
//		Screens: filament.GuideScreens(admin, shop),
//		CanOpen: filament.GuideCanOpen,
//		...
//	})
//	admin.SupportGuide(g)
func (p *Panel) SupportGuide(g *guide.Guide) *Panel {
	p.supportGuide = g
	return p
}

// panelBase is the panel path without a trailing slash; "" for a root panel.
func (p *Panel) panelBase() string {
	return strings.TrimRight(p.path, "/")
}

// GuideScreens lists the walkthrough screens of the panels, for
// guide.Config.Screens: each panel's dashboard, each resource's list and,
// when the resource has a form, its create form, and each Flutter page.
// Record view and edit screens are not listed.
//
// Whether a user may see a resource or page depends on the request, so
// every resource is listed here and GuideCanOpen decides per user.
func GuideScreens(panels ...*Panel) []guide.Screen {
	var out []guide.Screen
	for _, p := range panels {
		base, id := p.panelBase(), p.ID()
		out = append(out, guide.Screen{
			Key: id + ".dashboard", Title: "Dashboard", Path: base + "/",
			About: "The " + id + " panel's dashboard.", Panel: id,
		})
		for _, res := range p.resources {
			slug, plural := res.Slug(), res.GetPluralModelName()
			out = append(out, guide.Screen{
				Key: id + ".resources." + slug, Title: plural, Path: base + "/resources/" + slug,
				About: "The " + plural + " list.", Panel: id,
			})
			if f, ok := res.(interface{ hasForm() bool }); ok && f.hasForm() {
				model := res.GetModelName()
				out = append(out, guide.Screen{
					Key: id + ".resources." + slug + ".new", Title: "New " + model, Path: base + "/resources/" + slug + "/new",
					About: "The form that creates a " + model + ".", Panel: id,
				})
			}
		}
		for _, pg := range p.pages {
			fp, ok := pg.(FlutterPager)
			if !ok {
				continue // the Flutter admin opens only Flutter pages
			}
			info := fp.FlutterPage()
			out = append(out, guide.Screen{
				Key: id + ".pages." + info.ID, Title: pg.Title(), Path: base + "/pages/" + info.ID,
				About: "The " + pg.Title() + " page.", Panel: id,
			})
		}
	}
	return out
}

// GuideCanOpen is the guide's CanOpen rule for panel screens
// (guide.Config.CanOpen). It asks the panel whose context helpIdentity stored
// in ctx, with the checks the schema uses:
//   - a resource list: the resource is in the schema (a navigation item for
//     the user and its feature gate on)
//   - a create form: the same, and the user may create (canCreateIn)
//   - a Flutter page: the page is in the schema's client_pages
//   - the dashboard: always
//
// A screen of another panel is refused. Without a panel context only the
// dashboard of the viewer's own panel may be opened.
func GuideCanOpen(ctx context.Context, v guide.Viewer, s guide.Screen) bool {
	pc, ok := panelContextFrom(ctx)
	if !ok {
		return s.Panel != "" && s.Panel == viewerPanel(v) && s.Key == s.Panel+".dashboard"
	}
	p := pc.Panel()
	if p == nil || s.Panel != p.ID() {
		return false
	}
	rest, ok := strings.CutPrefix(s.Path, p.panelBase()+"/")
	if !ok {
		return false
	}
	parts := strings.Split(rest, "/")
	switch {
	case rest == "":
		return true
	case len(parts) == 2 && parts[0] == "resources":
		return resourceListed(pc, p.resourceBySlug(parts[1]))
	case len(parts) == 3 && parts[0] == "resources" && parts[2] == "new":
		return resourceListed(pc, p.resourceBySlug(parts[1])) && p.canCreateIn(pc, parts[1])
	case len(parts) == 2 && parts[0] == "pages":
		for _, pg := range p.pages {
			if fp, ok := pg.(FlutterPager); ok && fp.FlutterPage().ID == parts[1] {
				return clientPageVisible(pc, pg)
			}
		}
	}
	return false
}

// viewerPanel is the panel of the ticket or identity asking.
func viewerPanel(v guide.Viewer) string {
	switch {
	case v.Ticket != nil:
		return v.Ticket.PanelID
	case v.Identity != nil:
		return v.Identity.PanelID
	}
	return ""
}

// resourceListed reports whether the schema lists the resource for the user.
func resourceListed(ctx *Context, res ResourceInterface) bool {
	return res != nil && res.NavigationItem(ctx) != nil && gateAllows(ctx, res)
}
