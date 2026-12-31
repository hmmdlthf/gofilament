package filament

import (
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"
	"github.com/hmmdlthf/golaravel/pkg/session"
)

// Delegated sessions: someone from outside the panel (a partner's user, an
// MSP technician) works in one tenant of the panel, with one role, until
// the access ends — Microsoft's GDAP, for example. They act as themselves:
// the audit log records who they are and on whose behalf, and a banner
// says so on every page.
//
// The app grants the access and signs a token for it (partners.Manager
// does); the panel only verifies the token. A web session starts at
// <panel>/delegate?token=…; API and Flutter requests send the token in the
// X-Delegation-Token header. Verify runs on every request, so revoking or
// expiring the access ends the session at once.
//
// The delegate's permissions are the role's permissions in the panel's
// role store (Panel.Roles), never role management. Apps with their own
// users and permissions set DelegatedAccess.User instead: it returns the
// app's user for the delegate, scoped to the role, and Panel.Roles is not
// needed.
//
// Flutter panels: the link redirects to <panel>/?delegation=<token>; the
// Flutter admin keeps the token, sends it on every API request, shows the
// banner from /api/me and ends the session with POST /api/delegation/end.

// Delegation is one delegated access: who acts, for whom, where and how.
type Delegation struct {
	// ID is the app's grant id.
	ID string `json:"id"`
	// UserID, UserName and UserEmail identify the person acting.
	UserID    string `json:"user_id"`
	UserName  string `json:"user_name"`
	UserEmail string `json:"user_email,omitempty"`
	// OnBehalfOf is the organisation they act for ("Acme Partners Ltd").
	OnBehalfOf string `json:"on_behalf_of"`
	// TenantID and TenantName are the one tenant they may open.
	TenantID   string `json:"tenant_id"`
	TenantName string `json:"tenant_name,omitempty"`
	// Role is a role of the panel's role store; its permissions are all
	// the delegate gets.
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
}

// DelegatedAccess configures delegated sessions.
type DelegatedAccess struct {
	// Verify checks a token and returns the delegation it grants, or an
	// error when the token is invalid, expired or revoked. Required.
	Verify func(ctx *Context, token string) (*Delegation, error)
	// OnStart and OnEnd are told when a web session starts and when the
	// delegate ends it (for the app's own audit log).
	OnStart func(ctx *Context, d *Delegation)
	OnEnd   func(ctx *Context, d *Delegation)
	// ReturnURL is where the delegate goes after ending the session
	// (their own panel, say); default the panel's login page.
	ReturnURL string
	// User returns the app's own user for the delegate, for apps whose
	// permissions live in their own users (ShieldUser) rather than in
	// Panel.Roles. It must carry only the delegation's role's permissions
	// and none that manage users or roles. An error refuses the request
	// (as an invalid token does). Optional: by default the delegate is a
	// DelegatedUser with the role's permissions from Panel.Roles.
	User func(ctx *Context, d *Delegation) (auth.Authenticatable, error)
	// RefusePaths are more path prefixes under the panel a delegate may
	// never open (e.g. "/api/resources/users"), besides the account,
	// role and impersonation pages that are always refused.
	RefusePaths []string
	// Refuse decides per delegation instead of RefusePaths, for apps with
	// more than one kind of delegate: it is asked for the path under the
	// panel and returns true to refuse it. The account, role and
	// impersonation pages are refused before it is asked.
	Refuse func(ctx *Context, d *Delegation, path string) bool
}

// DelegatedUser is the signed-in user of a delegated session.
type DelegatedUser struct {
	Delegation *Delegation
}

// GetAuthIdentifier is "delegate:<user id>", so it never matches a user of
// the panel.
func (u *DelegatedUser) GetAuthIdentifier() string { return "delegate:" + u.Delegation.UserID }

// GetName is "Pat Lee (Acme Partners)".
func (u *DelegatedUser) GetName() string {
	return strings.TrimSpace(u.Delegation.UserName + " (" + u.Delegation.OnBehalfOf + ")")
}

// GetEmail is the delegate's own email.
func (u *DelegatedUser) GetEmail() string { return u.Delegation.UserEmail }

const (
	sessDelegation = "_filament_delegation"
	ctxDelegation  = "filament_delegation"
	// DelegationHeader carries a delegation token on API requests.
	DelegationHeader = "X-Delegation-Token"
)

// DelegatedAccess turns on delegated sessions. Needs Panel.Roles (the
// delegate's permissions are a role's), and Panel.Sessions (or the app's
// session middleware) for web sessions.
func (p *Panel) DelegatedAccess(cfg DelegatedAccess) *Panel {
	p.delegation = &cfg
	return p
}

// DelegateURL is the link that starts a web delegated session.
func (p *Panel) DelegateURL(token string) string {
	return p.path + "/delegate?token=" + token
}

// DelegationOf returns the delegation of a delegated session, or nil.
func DelegationOf(ctx *Context) *Delegation {
	if ctx == nil {
		return nil
	}
	if v, ok := ctx.Get(ctxDelegation); ok {
		if d, ok := v.(*Delegation); ok {
			return d
		}
	}
	return nil
}

// verifyDelegation checks a token: Verify, the expiry, and that the panel
// can restrict the delegate (its roles, or the app's User).
func (p *Panel) verifyDelegation(ctx *Context, token string) (*Delegation, error) {
	if p.delegation == nil || p.delegation.Verify == nil || (p.roles == nil && p.delegation.User == nil) {
		return nil, fmt.Errorf("delegated access is not enabled")
	}
	d, err := p.delegation.Verify(ctx, token)
	if err != nil {
		return nil, err
	}
	if d == nil || d.TenantID == "" || d.Role == "" || d.UserID == "" || !time.Now().Before(d.ExpiresAt) {
		return nil, fmt.Errorf("the delegated access has ended")
	}
	return d, nil
}

// resolveDelegation signs in a delegate from the header (API) or the
// session (web). It reports whether it did.
func (p *Panel) resolveDelegation(c *gcontext.Context, ctx *Context) bool {
	if p.delegation == nil {
		return false
	}
	token := ""
	sess := session.FromContext(c)
	if p.isAPIRequest(c) {
		token = c.Header(DelegationHeader)
	} else if sess != nil {
		token = sess.GetString(sessDelegation)
	}
	if token == "" {
		return false
	}
	d, err := p.verifyDelegation(ctx, token)
	if err != nil {
		if sess != nil && !p.isAPIRequest(c) {
			sess.Forget(sessDelegation) // ended or revoked: back to signing in
		}
		return false
	}
	ctx.Set(ctxDelegation, d)
	if p.tenancyEnabled() {
		ctx.setTenantInstance(&TenantItem{Key: d.TenantID, Name: firstNonEmpty(d.TenantName, d.TenantID)})
	}
	var user auth.Authenticatable = &DelegatedUser{Delegation: d}
	if p.delegation.User != nil {
		u, err := p.delegation.User(ctx, d)
		if err != nil || u == nil {
			ctx.Set(ctxDelegation, nil)
			return false
		}
		user = u
	}
	c.Set(auth.ContextUserKey, user)
	return true
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// delegationRefused reports a request a delegate may not make: another
// tenant than theirs, or account and role management.
func (p *Panel) delegationRefused(ctx *Context) bool {
	d := DelegationOf(ctx)
	if d == nil {
		return false
	}
	if p.tenancyEnabled() {
		if k := p.requestedTenantKey(ctx); k != "" && k != d.TenantID {
			return true
		}
	} else if t := ctx.Tenant(); t != "" && t != d.TenantID {
		// the app resolves the tenant itself (by host, say): it must be theirs
		return true
	}
	if ctx.Request == nil {
		return false
	}
	path := strings.TrimPrefix(ctx.Request.URL.Path, strings.TrimRight(p.path, "/"))
	if path == settingsPath && ctx.Request.Method == http.MethodGet {
		return false // how the panel looks on this device
	}
	refused := []string{"/profile", "/api/account", "/roles", "/api/roles", "/impersonate"}
	if p.delegation.Refuse == nil {
		refused = append(refused, p.delegation.RefusePaths...)
	}
	for _, pre := range refused {
		if strings.HasPrefix(path, pre) {
			return true
		}
	}
	return p.delegation.Refuse != nil && p.delegation.Refuse(ctx, d, path)
}

// delegatePermissions are the permissions of the delegation's role in its
// tenant, without role management.
func (p *Panel) delegatePermissions(ctx *Context, d *Delegation) map[string]bool {
	roles, _ := p.roles.store.ListRoles(ctx.GoContext())
	perms := permsOf(roles, []RoleBinding{{UserID: "delegate:" + d.UserID, Role: d.Role, Panel: p.id, Tenant: d.TenantID}}, p.id, d.TenantID)
	delete(perms, PermManageRoles)
	delete(perms, PermAssignRoles)
	if perms["*"] {
		// "*" would include role management: grant every permission but those
		delete(perms, "*")
		for perm := range p.AllPermissions() {
			if perm != PermManageRoles && perm != PermAssignRoles {
				perms[perm] = true
			}
		}
	}
	return perms
}

func (p *Panel) mountDelegationRoutes(r *router.Router) {
	if p.delegation == nil || p.delegation.Verify == nil {
		return
	}
	start := func(c *gcontext.Context) error {
		sess := session.FromContext(c)
		if sess == nil {
			return c.String(http.StatusNotFound, "Not found")
		}
		ctx := NewContext(c, p)
		token := c.Request.URL.Query().Get("token")
		if token == "" {
			token = c.Request.FormValue("token")
		}
		d, err := p.verifyDelegation(ctx, token)
		if err != nil {
			return c.String(http.StatusForbidden, "This access link is no longer valid. Ask for access again.")
		}
		_ = auth.Logout(c) // a delegated session is never mixed with a panel user's
		if sess = session.FromContext(c); sess == nil {
			return c.String(http.StatusServiceUnavailable, "Sign-in is unavailable right now.")
		}
		sess.Put(sessDelegation, token)
		log.Printf("filament: %s (%s) opened tenant %s of panel %s as %s", d.UserID, d.OnBehalfOf, d.TenantID, p.id, d.Role)
		if p.delegation.OnStart != nil {
			ctx.Set(ctxDelegation, d)
			p.delegation.OnStart(ctx, d)
		}
		return c.Redirect(http.StatusSeeOther, p.path)
	}
	start = p.guardUnsafeGET("Open the customer's panel", "You will act in this account with the access it gave you. Every action is recorded.", start)
	if p.GetEngine() == EngineFlutter {
		// The Flutter admin signs in with tokens, not the session: hand it
		// the token, which it sends as X-Delegation-Token from then on. The
		// app asks the delegate to confirm before it uses the token, so the
		// redirect itself changes nothing (no cross-site guard needed).
		start = func(c *gcontext.Context) error {
			ctx := NewContext(c, p)
			token := c.Request.URL.Query().Get("token")
			if token == "" {
				token = c.Request.FormValue("token")
			}
			d, err := p.verifyDelegation(ctx, token)
			if err != nil {
				return c.String(http.StatusForbidden, "This access link is no longer valid. Ask for access again.")
			}
			log.Printf("filament: %s (%s) opened tenant %s of panel %s as %s", d.UserID, d.OnBehalfOf, d.TenantID, p.id, d.Role)
			if p.delegation.OnStart != nil {
				ctx.Set(ctxDelegation, d)
				p.delegation.OnStart(ctx, d)
			}
			return c.Redirect(http.StatusSeeOther, strings.TrimRight(p.path, "/")+"/?delegation="+url.QueryEscape(token))
		}
	}
	r.GET(p.path+"/delegate", start)
	r.POST(p.path+"/delegate", start)

	leave := func(c *gcontext.Context) error {
		ctx := p.resolveUser(c)
		d := DelegationOf(ctx)
		if sess := session.FromContext(c); sess != nil {
			sess.Forget(sessDelegation)
		}
		if d != nil && p.delegation.OnEnd != nil {
			p.delegation.OnEnd(ctx, d)
		}
		return c.Redirect(http.StatusSeeOther, firstNonEmpty(p.delegation.ReturnURL, p.path+"/login"))
	}
	leave = p.guardUnsafeGET("End the session", "Stop acting in this account?", leave)
	r.GET(p.path+"/delegate-leave", leave)
	r.POST(p.path+"/delegate-leave", leave)

	// API (Flutter): end the session; the client forgets its token and
	// goes to return_url.
	api := strings.TrimRight(p.path, "/") + "/api/delegation/end"
	r.OPTIONS(api, func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		return c.NoContent(http.StatusNoContent)
	})
	r.POST(api, func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		ctx := p.resolveUser(c)
		d := DelegationOf(ctx)
		if d == nil {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthenticated"})
		}
		if p.delegation.OnEnd != nil {
			p.delegation.OnEnd(ctx, d)
		}
		return c.JSON(http.StatusOK, map[string]string{"return_url": firstNonEmpty(p.delegation.ReturnURL, p.path+"/login")})
	})
}

// delegationInfo is what /api/me tells the Flutter admin about a delegated
// session (for its banner).
func (p *Panel) delegationInfo(d *Delegation) map[string]any {
	return map[string]any{
		"id": d.ID, "user_name": d.UserName, "user_email": d.UserEmail, "on_behalf_of": d.OnBehalfOf,
		"tenant_id": d.TenantID, "tenant_name": d.TenantName, "role": d.Role,
		"expires_at": d.ExpiresAt.UTC().Format(time.RFC3339),
		"return_url": firstNonEmpty(p.delegation.ReturnURL, p.path+"/login"),
	}
}

// delegationBannerHTML is shown on every page of a delegated session.
func (p *Panel) delegationBannerHTML(ctx *Context) string {
	d := DelegationOf(ctx)
	if d == nil {
		return ""
	}
	return fmt.Sprintf(`<div class="filament-delegation-banner" role="status" style="display: flex; gap: 0.75rem; align-items: center; padding: 0.375rem 0.75rem; background: #e0e7ff; color: #3730a3; border-radius: 0.5rem; font-size: 0.8125rem;">Acting as <strong>%s</strong> for <strong>%s</strong> · role %s · until %s <form method="POST" action="%s/delegate-leave" style="margin: 0;">%s<button type="submit" class="btn btn-secondary btn-sm">End session</button></form></div>`,
		html.EscapeString(d.UserName), html.EscapeString(d.OnBehalfOf), html.EscapeString(d.Role),
		html.EscapeString(d.ExpiresAt.Format("2 Jan 2006 15:04")), p.path, p.csrfHiddenInput(ctx.Context, ""))
}
