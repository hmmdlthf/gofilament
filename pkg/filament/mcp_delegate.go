package filament

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/mcp"
)

// MCPDelegate gives a partner panel's AI connector the tools of the client
// workspaces its user has delegated access to: clients_list (ListTool), and every tool
// of the workspace panel as <Prefix><tool> with a required "workspace"
// argument. Each call runs in the workspace panel as the delegate, exactly
// like a delegated session there (DelegatedAccess): the grant's role, its
// tenant, RefusePaths and the workspace's own Enabled check apply. No grant,
// an expired grant or a refused tool is a tool error. Calls are audited in
// the partner panel (its Audit) and in the workspace panel (the target's
// Audit).
type MCPDelegate struct {
	// Target is the workspace panel; it needs DelegatedAccess (and its
	// tools come from its own MCP options, or its resources marked .MCP()).
	Target *Panel
	// Prefix of the client tools; default "client_".
	Prefix string
	// Grants returns the signed-in partner user's delegations (active or
	// not: expired ones are skipped).
	Grants func(ctx *Context) ([]*Delegation, error)
	// Prepare sets up the workspace Context for the delegation, for apps
	// that resolve the tenant themselves (by host); optional.
	Prepare func(ctx *Context, d *Delegation) error
	// ListTool names the tool that lists the workspaces; default
	// "clients_list".
	ListTool string
	// Label is what the workspaces are to the user, for the tools' titles
	// and area; default "Client" (area "Clients").
	Label string
	// Tools picks the workspace panel's tools to offer; nil offers all.
	Tools func(t *mcp.Tool) bool
	// Always offers the tools to a user without an active grant too, when
	// it returns true: AI apps read the tool list when they connect, so
	// tools that only appear once a workspace exists would be missed. A
	// call still needs an active grant.
	Always func(ctx *Context) bool
	// AlwaysTools limits Always to some of the workspace panel's tools; the
	// others need an active grant that allows them. nil is all of them.
	AlwaysTools func(t *mcp.Tool) bool
}

const ctxDelegateCache = "filament_mcp_delegate_cache"

func (m *MCPDelegate) prefix() string {
	if m.Prefix == "" {
		return "client_"
	}
	return m.Prefix
}

func (m *MCPDelegate) listTool() string { return firstNonEmpty(m.ListTool, "clients_list") }

func (m *MCPDelegate) label() string { return firstNonEmpty(m.Label, "Client") }

func (m *MCPDelegate) always(ctx *Context) bool {
	return ctx != nil && m.Always != nil && m.Always(ctx)
}

// alwaysTool is always for one of the workspace panel's tools.
func (m *MCPDelegate) alwaysTool(ctx *Context, t *mcp.Tool) bool {
	return m.always(ctx) && (m.AlwaysTools == nil || m.AlwaysTools(t))
}

// activeGrants are the user's unexpired grants, one per tenant and role: a
// user may hold several roles in a workspace, and each tool runs with the
// first that allows it.
func (m *MCPDelegate) activeGrants(ctx *Context) []*Delegation {
	if ctx == nil || m.Grants == nil {
		return nil
	}
	gs, err := m.Grants(ctx)
	if err != nil {
		return nil
	}
	now := time.Now()
	var out []*Delegation
	seen := map[string]bool{}
	for _, d := range gs {
		if d == nil || d.TenantID == "" || d.Role == "" || !now.Before(d.ExpiresAt) || seen[d.TenantID+"\x1f"+d.Role] {
			continue
		}
		seen[d.TenantID+"\x1f"+d.Role] = true
		out = append(out, d)
	}
	return out
}

// grantsFor are the active grants of one workspace, named by its key or its
// name. A key wins over a name, and two workspaces of one name are never
// mixed: the first is used.
func (m *MCPDelegate) grantsFor(ctx *Context, workspace string) []*Delegation {
	ws := strings.TrimSpace(workspace)
	if ws == "" {
		return nil
	}
	grants := m.activeGrants(ctx)
	tenant := ""
	for _, d := range grants {
		if d.TenantID == ws {
			tenant = ws
			break
		}
		if tenant == "" && d.TenantName != "" && strings.EqualFold(d.TenantName, ws) {
			tenant = d.TenantID
		}
	}
	var out []*Delegation
	for _, d := range grants {
		if tenant != "" && d.TenantID == tenant {
			out = append(out, d)
		}
	}
	return out
}

// delegateContext is the workspace panel's Context for d, as the delegate,
// for a request to the panel path path.
func (target *Panel) delegateContext(partner *Context, d *Delegation, prepare func(*Context, *Delegation) error, path string) (*Context, error) {
	if target.delegation == nil || (target.roles == nil && target.delegation.User == nil) {
		return nil, errors.New("delegated access is not enabled in the client workspace")
	}
	r := partner.Request.Clone(partner.Request.Context())
	r.URL.Path = strings.TrimRight(target.path, "/") + path
	if target.tenancyEnabled() && target.tenantConfig.HeaderName != "" {
		r.Header.Set(target.tenantConfig.HeaderName, d.TenantID)
	}
	gc := partner.Context.Copy()
	gc.Request = r
	for _, k := range []string{auth.ContextUserKey, ctxPermissions, ctxBrand, ctxDelegation, ctxMCPCaller, "filament_tenant_record", "current_tenant", ctxDelegateCache} {
		gc.Set(k, nil)
	}
	ctx := NewContext(gc, target)
	ctx.Set(ctxDelegation, d)
	if target.tenancyEnabled() {
		ctx.setTenantInstance(&TenantItem{Key: d.TenantID, Name: firstNonEmpty(d.TenantName, d.TenantID)})
	} else {
		ctx.SetTenant(d.TenantID)
	}
	if prepare != nil {
		if err := prepare(ctx, d); err != nil {
			return nil, err
		}
	}
	var user auth.Authenticatable = &DelegatedUser{Delegation: d}
	if target.delegation.User != nil {
		u, err := target.delegation.User(ctx, d)
		if err != nil || u == nil {
			return nil, errors.New("your access to this client workspace cannot be used")
		}
		user = u
	}
	ctx.Set(auth.ContextUserKey, user)
	if target.delegationRefused(ctx) {
		return nil, errors.New("your delegated access doesn't cover this")
	}
	if target.mcp != nil && target.mcp.o.Enabled != nil {
		if err := target.mcp.o.Enabled(ctx); err != nil {
			return nil, err
		}
	}
	return ctx, nil
}

// asCaller is c acting in the workspace context ctx.
func asCaller(c *mcp.Caller, ctx *Context, d *Delegation) *mcp.Caller {
	tc := *c
	tc.Values = maps.Clone(c.Values)
	if tc.Values == nil {
		tc.Values = map[string]any{}
	}
	tc.Values["filament.ctx"] = ctx
	tc.Values["delegation"] = d
	delete(tc.Values, "areas_off") // the partner connection's areas are checked on the partner panel
	tc.TenantID = d.TenantID
	tc.User = ctx.User()
	ctx.Set(ctxMCPCaller, &tc)
	return &tc
}

func (p *Panel) delegateTools(m *MCPDelegate) []mcp.Tool {
	if m.Target == nil || m.Grants == nil {
		panic("filament: MCPDelegate needs a Target panel and Grants")
	}
	target := m.Target
	prefix, listTool, label := m.prefix(), m.listTool(), m.label()
	lower := strings.ToLower(label)
	tools := []mcp.Tool{{
		Name:        listTool,
		Title:       label + " workspaces",
		Group:       label + "s",
		Description: "The " + lower + " workspaces you have delegated access to, with your role and when it ends. Use a workspace key with the " + prefix + "* tools. Changes nothing.",
		Annotations: mcp.Annotations{ReadOnly: true},
		Allow: func(ctx context.Context, c *mcp.Caller) bool {
			return m.always(callerCtx(c)) || len(m.activeGrants(callerCtx(c))) > 0
		},
		Handle: func(ctx context.Context, c *mcp.Caller, _ mcp.Args) (mcp.Result, error) {
			items := []map[string]any{}
			for _, d := range m.activeGrants(FromContext(ctx)) {
				items = append(items, map[string]any{"workspace": d.TenantID, "name": firstNonEmpty(d.TenantName, d.TenantID),
					"role": d.Role, "expires_at": d.ExpiresAt, "on_behalf_of": d.OnBehalfOf})
			}
			return mcp.JSON(map[string]any{"items": items, "total": len(items)}), nil
		},
	}}

	targetTools, paths := target.mcpToolList()
	for _, t := range targetTools {
		t := t
		if m.Tools != nil && !m.Tools(&t) {
			continue
		}
		path := paths[t.Name]
		// The workspace context for listing, built once per request and grant.
		cached := func(partner *Context, d *Delegation) *Context {
			key := d.TenantID + "\x1f" + d.Role + "\x1f" + path
			cache, _ := partner.Get(ctxDelegateCache)
			mm, _ := cache.(map[string]*Context)
			if mm == nil {
				mm = map[string]*Context{}
				partner.Set(ctxDelegateCache, mm)
			}
			if ctx, ok := mm[key]; ok {
				return ctx
			}
			ctx, _ := target.delegateContext(partner, d, m.Prepare, path)
			mm[key] = ctx
			return ctx
		}
		input := mcp.Schema{"type": "object", "properties": map[string]any{}}
		for k, v := range t.Input {
			input[k] = v
		}
		props := map[string]any{}
		if old, ok := input["properties"].(map[string]any); ok {
			maps.Copy(props, old)
		} else if old, ok := input["properties"].(map[string]mcp.Schema); ok {
			for k, v := range old {
				props[k] = v
			}
		}
		props["workspace"] = mcp.String(label + " workspace key from " + listTool)
		input["properties"] = props
		var req []string
		switch r := t.Input["required"].(type) {
		case []string:
			req = append(req, r...)
		case []any:
			for _, x := range r {
				req = append(req, fmt.Sprint(x))
			}
		}
		input["required"] = append(req, "workspace")

		ct := mcp.Tool{
			Name:        prefix + t.Name,
			Group:       label + "s",
			Title:       strings.TrimSpace(label + ": " + firstNonEmpty(t.Title, t.Name)),
			Description: t.Description + " Runs in a " + lower + " workspace (pass workspace from " + listTool + ") with the access you have there.",
			Input:       input,
			Output:      t.Output,
			Annotations: t.Annotations,
			Confirm:     t.Confirm,
			Allow: func(ctx context.Context, c *mcp.Caller) bool {
				partner := callerCtx(c)
				if m.alwaysTool(partner, &t) {
					return true
				}
				for _, d := range m.activeGrants(partner) {
					if tctx := cached(partner, d); tctx != nil && target.mcpAllows(tctx, asCaller(c, tctx, d), &t) {
						return true
					}
				}
				return false
			},
			Summary: func(a mcp.Args) string {
				s := ""
				if t.Summary != nil {
					s = t.Summary(a)
				}
				return strings.TrimSpace(firstNonEmpty(s, "Run "+t.Name) + " in " + lower + " workspace " + a.String("workspace"))
			},
			Handle: func(ctx context.Context, c *mcp.Caller, a mcp.Args) (mcp.Result, error) {
				partner := FromContext(ctx)
				ws := a.String("workspace")
				grants := m.grantsFor(partner, ws)
				if len(grants) == 0 {
					return mcp.Error(fmt.Sprintf("You have no active access to workspace %q.", ws), "call "+listTool+" for the workspaces you can use"), nil
				}
				var (
					tctx    *Context
					tc      *mcp.Caller
					refused error
					entered bool
				)
				for _, d := range grants {
					dctx, err := target.delegateContext(partner, d, m.Prepare, path)
					if err != nil {
						refused = err
						continue
					}
					entered = true
					if dc := asCaller(c, dctx, d); target.mcpAllows(dctx, dc, &t) {
						tctx, tc = dctx, dc
						break
					}
				}
				if tctx == nil {
					if refused != nil && !entered {
						return mcp.Error(refused.Error() + "."), nil
					}
					return mcp.Error(fmt.Sprintf("Your access in %s doesn't allow %s.", firstNonEmpty(grants[0].TenantName, grants[0].TenantID), t.Name)), nil
				}
				args := maps.Clone(a)
				delete(args, "workspace")
				fc := forCall(tctx, ctx)
				start := time.Now()
				res, err := t.Handle(fc.Request.Context(), tc, args)
				if target.mcp != nil && target.mcp.o.Audit != nil {
					rec := mcp.CallRecord{Tool: t.Name, Arguments: args, Outcome: mcp.OutcomeOK, StartedAt: start, Duration: time.Since(start)}
					if t.Summary != nil {
						rec.Summary = t.Summary(args)
					}
					switch {
					case err != nil:
						rec.Outcome, rec.Error = mcp.OutcomeError, err.Error()
					case res.IsError:
						rec.Outcome = mcp.OutcomeError
					}
					target.mcp.o.Audit(fc, tc, rec)
				}
				return res, err
			},
		}
		tools = append(tools, ct)
	}
	return tools
}
