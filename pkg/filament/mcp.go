package filament

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/mcp"
	"github.com/hmmdlthf/golaravel/pkg/mcp/oauth"
	"github.com/hmmdlthf/golaravel/pkg/ratelimit"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

// MCPOptions configures a panel's AI connector (Panel.MCP): the MCP server
// at <panel>/mcp, its OAuth sign-in at <panel>/oauth/... and discovery.
type MCPOptions struct {
	// Store keeps AI connections (golaravel mcp/oauth: SQLStore or
	// MemoryStore). Share one store between panels. Required.
	Store oauth.Store
	// SignInSecret signs the short-lived cookie of the connect and
	// approval pages (at least 32 random bytes, the same on every
	// instance, e.g. derived from the app key). Required.
	SignInSecret []byte
	// User loads a connection's user on every call; an error refuses the
	// call (deleted or disabled user). nil uses the panel's web-session
	// user loader (WebSessionsUsing); one of them is required.
	User func(ctx *Context, userID string) (auth.Authenticatable, error)

	// Providers add module tools. Their handlers get the panel Context with
	// FromContext(ctx).
	Providers []mcp.Provider
	// Resources adds the tools of resources marked .MCP(): <slug>_list and
	// <slug>_get, and the ones that change data they opted in to.
	Resources bool
	// SettingsPermission adds settings_get and settings_update for the
	// tenant settings page (Panel.Features), standing for this permission.
	// The settings that decide what AI apps may do are never included.
	SettingsPermission string
	// ChangeFailed is told when a tool that changes a resource's records
	// failed, with the call's Context. The response is still HTTP 200, so
	// an app that runs each request in a database transaction must roll it
	// back here.
	ChangeFailed func(ctx *Context)
	// Scopes offered when connecting; default read and write.
	Scopes []string

	// Enabled is checked when connecting and on every request; an error
	// (e.g. "the AI connector is not in your plan") is shown and refuses.
	Enabled func(ctx *Context) error
	// Authorize replaces the default check of a tool's Ability (the
	// panel's roles, else the user's HasPermission).
	Authorize func(ctx *Context, t *mcp.Tool) bool
	// Audit receives every tool call (see activitylog.MCPAudit).
	Audit func(ctx *Context, c *mcp.Caller, rec mcp.CallRecord)
	// RateLimit per connection; default 60 calls a minute and 1000 an hour.
	RateLimit MCPRateLimit

	Confirm     mcp.ConfirmPolicy
	Approvals   mcp.ApprovalStore // default in memory; share one for several instances
	Sessions    mcp.SessionStore  // default in memory; mcp.NewRedisSessions for several instances
	ToolTimeout time.Duration
	// Instructions for the model; default names the panel and suggests me.
	Instructions string
	Logger       *slog.Logger
	// Delegate adds the tools of client workspaces the user has delegated
	// access to (partner panels).
	Delegate *MCPDelegate
	// AllowAIChanges lets AI apps change data on panels without a
	// permission system (no Panel.Roles, users without AIPermissionUser).
	// With one, AI change is set per role.
	AllowAIChanges bool
	// Alias is a short connector path for the host's main panel, e.g.
	// "/mcp". Tokens then work at both URLs; serve it with MountMCPAlias.
	Alias string
}

// MCPRateLimit limits tool calls per connection.
type MCPRateLimit struct {
	PerMinute int
	PerHour   int
	Disabled  bool
}

type panelMCP struct {
	o   MCPOptions
	as  *oauth.Server
	srv *mcp.Server

	tools          []mcp.Tool // every registered tool
	areas          map[string]*aiArea
	areaOrder      []string
	clientTools    map[string]bool   // delegated client tools (MCPDelegate)
	toolResource   map[string]string // resource tool -> resource slug
	resourceLabels map[string]string // resource slug -> plural name
}

// MCP gives the panel an AI connector: AI apps (Claude, ChatGPT, Gemini,
// Cursor) connect at <panel>/mcp, the user signs in with the panel's own
// sign-in (and two-factor) and allows access, and every call runs as that
// user in this panel: same tenant, roles, policies and features. Call it
// before the panel is mounted.
func (p *Panel) MCP(o MCPOptions) *Panel {
	if o.Store == nil || len(o.SignInSecret) < 32 {
		panic("filament: MCPOptions.Store and a SignInSecret of at least 32 bytes are required")
	}
	if o.RateLimit.PerMinute <= 0 {
		o.RateLimit.PerMinute = 60
	}
	if o.RateLimit.PerHour <= 0 {
		o.RateLimit.PerHour = 1000
	}
	if len(o.Scopes) == 0 {
		o.Scopes = []string{mcp.ScopeRead, mcp.ScopeWrite}
	}
	p.mcp = &panelMCP{o: o}
	return p
}

// MCPServer is the panel's MCP server (nil before Mount or without MCP),
// e.g. to approve requests from an app's own page.
func (p *Panel) MCPServer() *mcp.Server {
	if p.mcp == nil {
		return nil
	}
	return p.mcp.srv
}

// MCPAuth is the panel's OAuth server (nil before Mount or without MCP):
// static tokens, Prune.
func (p *Panel) MCPAuth() *oauth.Server {
	if p.mcp == nil {
		return nil
	}
	return p.mcp.as
}

// MCPPath is the connector's path, <panel>/mcp.
func (p *Panel) MCPPath() string { return strings.TrimRight(p.path, "/") + "/mcp" }

type gcCtxKey struct{}

const ctxMCPCaller = "filament_mcp_caller"

// mcpUser loads userID with the configured loader.
func (p *Panel) mcpUser(ctx *Context, userID string) (auth.Authenticatable, error) {
	switch {
	case p.mcp.o.User != nil:
		return p.mcp.o.User(ctx, userID)
	case p.sessionUsers != nil:
		return p.sessionUsers(ctx, userID)
	}
	return nil, errors.New("filament: MCPOptions.User is not set")
}

// mcpContext builds a panel Context for r from a copy of the request's
// GoLaravel context (so it stays valid after the request), asking for
// tenant when the panel resolves tenants itself.
func (p *Panel) mcpContext(r *http.Request, tenant string) *Context {
	gc, _ := r.Context().Value(gcCtxKey{}).(*gcontext.Context)
	var cp *gcontext.Context
	if gc != nil {
		cp = gc.Copy()
	} else {
		cp = gcontext.NewContext()
		cp.Reset(discardResponse{h: http.Header{}}, r)
	}
	if tenant != "" && p.tenancyEnabled() && p.tenantConfig.HeaderName != "" {
		r = r.Clone(r.Context())
		r.Header.Set(p.tenantConfig.HeaderName, tenant)
	}
	cp.Request = r
	return NewContext(cp, p)
}

type discardResponse struct{ h http.Header }

func (d discardResponse) Header() http.Header         { return d.h }
func (d discardResponse) Write(b []byte) (int, error) { return len(b), nil }
func (d discardResponse) WriteHeader(int)             {}

// signInAs sets user on ctx and checks they may use the panel for tenant
// ("" = whatever the request resolves). It returns why not.
func (p *Panel) signInAs(ctx *Context, user auth.Authenticatable, tenant string) error {
	ctx.Set(auth.ContextUserKey, user)
	if p.tenancyEnabled() {
		p.ResolveTenant(ctx)
	}
	unverified, unverifiedErr := p.emailUnverified(ctx, user)
	switch {
	case user == nil:
		return errors.New("you are not signed in")
	case DelegationOf(ctx) != nil:
		return errors.New("delegated access cannot be used by AI apps")
	case unverifiedErr != nil:
		return errors.New("your email address could not be checked right now, please try again")
	case unverified:
		return errors.New("verify your email address first")
	case p.roles != nil && !p.hasPanelAccess(ctx):
		return errors.New("you have no access to this panel")
	case p.canAccess != nil && !p.canAccess(ctx):
		return errors.New("you have no access to this panel")
	case tenant != "" && ctx.Tenant() != tenant:
		return errors.New("you no longer have access to this workspace")
	}
	return nil
}

// MCPCaller returns the AI connection behind ctx when the request came
// through the panel's connector (for audit trails), else nil.
func MCPCaller(ctx *Context) *mcp.Caller {
	if ctx == nil {
		return nil
	}
	if v, ok := ctx.Get(ctxMCPCaller); ok {
		c, _ := v.(*mcp.Caller)
		return c
	}
	return nil
}

func callerCtx(c *mcp.Caller) *Context {
	if c == nil || c.Values == nil {
		return nil
	}
	ctx, _ := c.Values["filament.ctx"].(*Context)
	return ctx
}

// valuesFrom is a call's context (deadline, cancellation) that also
// carries the panel request's values (tenant, features memo, Context).
type valuesFrom struct {
	context.Context
	vals context.Context
}

func (v valuesFrom) Value(k any) any {
	if x := v.vals.Value(k); x != nil {
		return x
	}
	return v.Context.Value(k)
}

// forCall is a copy of the connection's Context for one tool call, under
// the call's deadline.
func forCall(base *Context, callCtx context.Context) *Context {
	gc := base.Context.Copy()
	cp := &Context{Context: gc, panel: base.panel, tenant: base.tenant}
	merged := valuesFrom{Context: callCtx, vals: base.Request.Context()}
	gc.Request = base.Request.WithContext(context.WithValue(merged, filamentCtxKey{}, cp))
	return cp
}

func (p *Panel) buildMCP() {
	m := p.mcp
	o := m.o
	m.as = oauth.New(oauth.Options{
		Store: o.Store, ResourcePath: p.MCPPath(), Base: strings.TrimRight(p.path, "/"), Panel: p.id, Scopes: o.Scopes,
		AliasPaths: aliasPaths(o.Alias),
		SignIn:     p.mcpSignIn,
		Areas: func(r *http.Request, id *oauth.Identity) ([]oauth.Area, string) {
			ctx := p.mcpContext(r, id.TenantID)
			u, err := p.mcpUser(ctx, id.UserID)
			if err != nil || p.signInAs(ctx, u, id.TenantID) != nil {
				return nil, ""
			}
			if !p.AIEnabled(ctx) {
				return nil, "AI is switched off for your role here: the app will only see who you are. Ask an admin to turn it on."
			}
			areas := p.aiAreasFor(ctx)
			if len(areas) == 0 {
				return nil, "Your role gives AI apps nothing to work with here yet: the app will only see who you are."
			}
			return areas, ""
		},
		Brand: func(r *http.Request) oauth.Brand { return p.oauthBrand(p.mcpContext(r, "")) },
		Enabled: func(ctx context.Context, id *oauth.Identity) error {
			if o.Enabled == nil {
				return nil
			}
			r, _ := ctx.Value(reqKey{}).(*http.Request)
			if r == nil {
				return nil
			}
			fctx := p.mcpContext(r, id.TenantID)
			u, err := p.mcpUser(fctx, id.UserID)
			if err != nil {
				return err
			}
			if err := p.signInAs(fctx, u, id.TenantID); err != nil {
				return err
			}
			return o.Enabled(fctx)
		},
		ClientIP: func(r *http.Request) string {
			if gc, ok := r.Context().Value(gcCtxKey{}).(*gcontext.Context); ok {
				return gc.ClientIP()
			}
			return oauth.ClientIP(r)
		},
		Logger: o.Logger,
	})

	m.srv = mcp.NewServer(mcp.Options{
		Authenticate: p.mcpAuthenticate,
		Authorize: func(ctx context.Context, c *mcp.Caller, t *mcp.Tool) bool {
			fctx := callerCtx(c)
			if fctx == nil {
				return false
			}
			return p.aiToolAllowed(fctx, c, t)
		},
		Refusal: func(ctx context.Context, c *mcp.Caller, t *mcp.Tool) string {
			return p.aiRefusal(callerCtx(c), c, t)
		},
		Enabled: func(ctx context.Context, c *mcp.Caller) error {
			if o.Enabled == nil {
				return nil
			}
			return o.Enabled(callerCtx(c))
		},
		Info: func(r *http.Request, c *mcp.Caller) mcp.ServerInfo { return p.mcpInfo(callerCtx(c)) },
		Audit: func(ctx context.Context, c *mcp.Caller, rec mcp.CallRecord) {
			if o.Audit != nil {
				if fctx := callerCtx(c); fctx != nil {
					o.Audit(fctx, c, rec)
				}
			}
		},
		ToolTimeout: o.ToolTimeout,
		Confirm:     o.Confirm,
		Approvals:   o.Approvals,
		ApprovalURL: func(r *http.Request, c *mcp.Caller, a *mcp.Approval) string {
			return mcp.RequestOrigin(r) + p.MCPPath() + "/approvals/" + a.ID
		},
		Sessions: o.Sessions,
		Logger:   o.Logger,
	})

	tools, paths := p.mcpToolList()
	m.toolResource, m.resourceLabels, m.clientTools = map[string]string{}, map[string]string{}, map[string]bool{}
	for name, path := range paths {
		if slug, ok := strings.CutPrefix(path, "/api/resources/"); ok {
			m.toolResource[name] = slug
		}
	}
	for _, res := range p.resources {
		m.resourceLabels[res.Slug()] = res.GetPluralModelName()
	}
	for _, t := range tools {
		if !t.Annotations.ReadOnly && t.Ability == "" {
			panic("filament: AI tool " + t.Name + " changes data but names no permission (Tool.Ability)")
		}
	}
	if o.Delegate != nil {
		for _, t := range p.delegateTools(o.Delegate) {
			if t.Name != o.Delegate.listTool() {
				m.clientTools[t.Name] = true
			}
			tools = append(tools, t)
		}
	}
	for i := range tools {
		tools[i] = p.wrapTool(tools[i])
	}
	m.tools = tools
	p.buildAIAreas(tools)
	var resources []mcp.Resource
	for _, pr := range o.Providers {
		resources = append(resources, pr.MCPResources()...)
	}
	m.srv.Register(mcp.Set{Tools: tools, Resources: resources})
}

// mcpToolList is the panel's own tools, unwrapped, with the panel path
// each one stands for (for delegated access's refused paths).
func (p *Panel) mcpToolList() ([]mcp.Tool, map[string]string) {
	var tools []mcp.Tool
	paths := map[string]string{}
	tools = append(tools, p.mcpBuiltinTools()...)
	resources := p.mcp == nil || p.mcp.o.Resources
	if resources {
		for _, res := range p.resources {
			if mr, ok := res.(interface{ mcpTools(p *Panel) []mcp.Tool }); ok {
				for _, t := range mr.mcpTools(p) {
					paths[t.Name] = "/api/resources/" + res.Slug()
					tools = append(tools, t)
				}
			}
		}
	}
	if p.mcp != nil && p.mcp.o.SettingsPermission != "" && p.tenantSettingsOn() {
		for _, t := range p.mcpSettingsTools() {
			paths[t.Name] = "/api/" + p.tenantSettings.slug()
			tools = append(tools, t)
		}
	}
	if p.mcp != nil {
		for _, pr := range p.mcp.o.Providers {
			tools = append(tools, pr.MCPTools()...)
		}
	}
	for _, t := range tools {
		if paths[t.Name] == "" {
			paths[t.Name] = "/mcp/tools/" + t.Name
		}
	}
	return tools, paths
}

// mcpAllows reports whether c may use t in ctx: ability (or the app's
// Authorize) and the tool's own Allow.
func (p *Panel) mcpAllows(ctx *Context, c *mcp.Caller, t *mcp.Tool) bool {
	if !p.aiToolAllowed(ctx, c, t) {
		return false
	}
	return t.Allow == nil || t.Allow(ctx.GoContext(), c)
}

// mcpAbility: no ability, or the panel's roles allow it, or the user's own
// permission check does.
func (p *Panel) mcpAbility(ctx *Context, ability string) bool {
	if ability == "" {
		return true
	}
	if p.roles != nil {
		return p.UserCan(ctx, ability)
	}
	if u, ok := ctx.User().(interface{ HasPermission(string) bool }); ok {
		return u.HasPermission(ability)
	}
	return false
}

// mcpAuthenticate checks the bearer token, then rebuilds the panel
// Context for its user and tenant, so a user who lost access, a role or
// their workspace loses the matching tools on the next call.
func (p *Panel) mcpAuthenticate(r *http.Request) (*mcp.Caller, error) {
	c, err := p.mcp.as.Authenticate(r)
	if err != nil {
		return nil, err
	}
	ctx := p.mcpContext(r, c.TenantID)
	user, err := p.mcpUser(ctx, c.UserID())
	if err != nil || user == nil {
		return nil, errors.New("this account cannot be used")
	}
	if err := p.signInAs(ctx, user, c.TenantID); err != nil {
		return nil, err
	}
	c.User = user
	c.Values["filament.ctx"] = ctx
	ctx.Set(ctxMCPCaller, c)
	return c, nil
}

// wrapTool runs a tool with the rate limit and its own copy of the
// panel Context under the call's deadline.
func (p *Panel) wrapTool(t mcp.Tool) mcp.Tool {
	h := t.Handle
	rl := p.mcp.o.RateLimit
	t.Handle = func(ctx context.Context, c *mcp.Caller, args mcp.Args) (mcp.Result, error) {
		base := callerCtx(c)
		if base == nil {
			return mcp.Error("not signed in"), nil
		}
		if !rl.Disabled {
			for _, l := range []struct {
				n   int
				w   time.Duration
				key string
			}{{rl.PerMinute, time.Minute, "m"}, {rl.PerHour, time.Hour, "h"}} {
				res, err := ratelimit.Hit("gofilament:mcp:"+c.TokenID+":"+l.key, l.n, l.w)
				if err == nil && !res.Allowed {
					return mcp.Error(fmt.Sprintf("Too many calls from this connection; wait %d seconds and try again.", int(res.RetryAfter.Seconds())+1)), nil
				}
			}
		}
		fctx := forCall(base, ctx)
		return h(fctx.Request.Context(), c, args)
	}
	return t
}

func (p *Panel) oauthBrand(ctx *Context) oauth.Brand {
	b := p.BrandFor(ctx)
	out := oauth.Brand{Name: b.Name, LogoURL: b.LogoURL, IconURL: firstSet(b.IconURL, b.FaviconURL), PrimaryColor: b.PrimaryColor}
	if out.PrimaryColor == "" {
		if pal, ok := p.colors["primary"]; ok {
			out.PrimaryColor = pal[600]
		}
	}
	return out
}

func firstSet(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func (p *Panel) mcpInfo(ctx *Context) mcp.ServerInfo {
	b := p.BrandFor(ctx)
	info := mcp.ServerInfo{Name: b.Name, Title: b.Name, Version: p.version, Instructions: p.mcp.o.Instructions}
	if info.Version == "" {
		info.Version = "1.0.0"
	}
	if icon := firstSet(b.IconURL, b.FaviconURL, b.LogoURL); icon != "" {
		if !strings.HasPrefix(icon, "http") && ctx != nil && ctx.Request != nil {
			icon = mcp.RequestOrigin(ctx.Request) + icon
		}
		info.Icons = []mcp.Icon{{Src: icon}}
	}
	if info.Instructions == "" {
		info.Instructions = fmt.Sprintf("Tools for %s. Call me first to see who is signed in, the workspace, language and currency. "+
			"List tools return {items, next_cursor, total}; pass next_cursor for more.", b.Name)
	}
	return info
}

type reqKey struct{}

// mountMCP serves the connector, its OAuth server and discovery.
func (p *Panel) mountMCP(r *router.Router) {
	p.buildMCP()
	m := p.mcp
	as, srv := m.as, m.srv
	wrap := mcpWrap
	base := strings.TrimRight(p.path, "/")
	r.GET(as.ProtectedResourcePath(), wrap(as.ServeProtectedResource))
	r.GET(as.AuthServerMetadataPath(), wrap(as.ServeAuthServerMetadata))
	if base != "" {
		r.GET(base+"/.well-known/oauth-authorization-server", wrap(as.ServeAuthServerMetadata))
	}
	r.POST(as.EndpointPath("register"), wrap(as.ServeRegister))
	r.GET(as.EndpointPath("authorize"), wrap(as.ServeAuthorize))
	r.POST(as.EndpointPath("authorize"), wrap(as.ServeAuthorize))
	r.POST(as.EndpointPath("token"), wrap(as.ServeToken))
	r.POST(as.EndpointPath("revoke"), wrap(as.ServeRevoke))

	mcpPath := p.MCPPath()
	r.POST(mcpPath, wrap(srv.ServeHTTP))
	r.GET(mcpPath, wrap(srv.ServeHTTP))
	r.DELETE(mcpPath, wrap(srv.ServeHTTP))
	r.GET(mcpPath+"/approvals/:id", wrap(p.serveApproval))
	r.POST(mcpPath+"/approvals/:id", wrap(p.serveApproval))

	p.mountMCPAPI(r)
	if !p.IsFlutter() {
		p.mountMCPPages(r)
		p.addAIAppsMenuItem()
	}
}

// addAIAppsMenuItem puts "AI apps" in the web user menu, before Sign Out.
func (p *Panel) addAIAppsMenuItem() {
	items := p.userMenu.items
	for _, it := range items {
		if it.URL == "/ai-apps" {
			return
		}
	}
	item := UserMenuItem{Label: "AI apps", URL: "/ai-apps", Icon: "heroicon-sparkles"}
	at := len(items)
	for i, it := range items {
		if it.URL == "/logout" {
			at = i
		}
	}
	p.userMenu.items = append(items[:at:at], append([]UserMenuItem{item}, items[at:]...)...)
}

func aliasPaths(alias string) []string {
	if alias == "" {
		return nil
	}
	return []string{"/" + strings.Trim(alias, "/")}
}

// mcpWrap adapts a connector handler to GoLaravel, giving it the request's
// GoLaravel context (for the panel Context).
func mcpWrap(fn http.HandlerFunc) gcontext.HandlerFunc {
	return func(c *gcontext.Context) error {
		ctx := context.WithValue(c.Request.Context(), gcCtxKey{}, c)
		req := c.Request.WithContext(ctx)
		req = req.WithContext(context.WithValue(ctx, reqKey{}, req))
		fn(&c.Response, req)
		return nil
	}
}

// MountMCPAlias serves the short connector URL path (e.g. "/mcp") for the
// panel pick chooses for the request's host (the platform panel on the
// base domain, the workspace panel on a workspace host): the MCP server,
// its protected resource metadata and the authorization server metadata
// at the host root. The panel must have MCPOptions.Alias set to path and
// be mounted first. Hosts where pick returns nil answer 404.
//
//	filament.MountMCPAlias(app.Router, "/mcp", func(c *gcontext.Context) *filament.Panel {
//		if tenancy.FromContext(c) != nil {
//			return tenantPanel
//		}
//		return platformPanel
//	})
func MountMCPAlias(r *router.Router, path string, pick func(c *gcontext.Context) *Panel) {
	path = "/" + strings.Trim(path, "/")
	serve := func(fn func(p *Panel) http.HandlerFunc) gcontext.HandlerFunc {
		return func(c *gcontext.Context) error {
			p := pick(c)
			if p == nil || p.mcp == nil || p.mcp.as == nil || "/"+strings.Trim(p.mcp.o.Alias, "/") != path {
				return c.JSON(http.StatusNotFound, map[string]string{"error": "no AI connector here"})
			}
			return mcpWrap(fn(p))(c)
		}
	}
	mcpHandler := serve(func(p *Panel) http.HandlerFunc { return p.mcp.srv.ServeHTTP })
	r.POST(path, mcpHandler)
	r.GET(path, mcpHandler)
	r.DELETE(path, mcpHandler)
	r.GET("/.well-known/oauth-protected-resource"+path, serve(func(p *Panel) http.HandlerFunc { return p.mcp.as.ServeProtectedResource }))
	r.GET("/.well-known/oauth-authorization-server", serve(func(p *Panel) http.HandlerFunc { return p.mcp.as.ServeAuthServerMetadata }))
}
