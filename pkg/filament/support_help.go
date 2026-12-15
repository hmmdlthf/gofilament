package filament

import (
	"context"
	"errors"
	"net/http"
	"sync"

	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/router"
	gosupport "github.com/golaravel/golaravel/pkg/support"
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
	if n, ok := u.(interface{ GetName() string }); ok && n.GetName() != "" {
		id.UserName = n.GetName()
	}
	if e, ok := u.(interface{ GetEmail() string }); ok {
		id.UserEmail = e.GetEmail()
	}
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), panelContextKey{}, ctx))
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
	gosupport.Mount(r.Group("", cors), p.helpChatURL, svc, gosupport.Options{User: p.helpIdentity, SkipBroadcast: !first})
}
