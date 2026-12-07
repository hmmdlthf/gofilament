package filament

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/mcp"
	"github.com/golaravel/golaravel/pkg/mcp/oauth"
	"github.com/golaravel/golaravel/pkg/router"
)

// mountMCPAPI serves the JSON API behind the Connect AI, Connected apps
// and AI requests pages, for the signed-in user of the panel:
//
//	GET    <panel>/api/mcp                         connector URL, connections, pending requests
//	POST   <panel>/api/mcp/tokens                  {label, scopes, expires_in_days} -> secret once
//	DELETE <panel>/api/mcp/connections/{id}
//	GET    <panel>/api/mcp/approvals
//	POST   <panel>/api/mcp/approvals/{id}/approve  (or /reject)
func (p *Panel) mountMCPAPI(r *router.Router) {
	base := strings.TrimRight(p.path, "/") + "/api/mcp"
	pre := func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		return c.NoContent(http.StatusNoContent)
	}
	for _, path := range []string{base, base + "/tokens", base + "/connections/:id", base + "/approvals", base + "/approvals/:id/:decision"} {
		// (PUT connections/:id changes a connection's areas)
		r.OPTIONS(path, pre)
	}
	handle := func(fn func(c *gcontext.Context, ctx *Context, userID string) error) gcontext.HandlerFunc {
		return func(c *gcontext.Context) error {
			p.setCorsHeaders(c)
			ctx, err := p.AuthorizeAccess(c)
			if err != nil {
				return err
			}
			u := ctx.User()
			if u == nil {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Sign in first."})
			}
			if DelegationOf(ctx) != nil || ImpersonatorID(ctx) != "" {
				return c.JSON(http.StatusForbidden, map[string]string{"error": "Use your own account to manage AI apps."})
			}
			return fn(c, ctx, u.GetAuthIdentifier())
		}
	}

	r.GET(base, handle(func(c *gcontext.Context, ctx *Context, uid string) error {
		conns, err := p.mcpConnections(ctx, uid)
		if err != nil {
			return p.apiError(c, err)
		}
		pending, _ := p.mcp.srv.Approvals().Pending(ctx.GoContext(), mcp.ApprovalFilter{UserID: uid, TenantID: ctx.Tenant(), Audience: p.mcp.as.Audience(ctx.Request)})
		out := map[string]any{
			"url":         p.mcp.as.Audience(ctx.Request),
			"enabled":     true,
			"scopes":      p.mcp.o.Scopes,
			"connections": conns,
			"pending":     len(pending),
			"ai_enabled":  p.AIEnabled(ctx),
			"areas":       nonNilAreas(p.aiAreasFor(ctx)),
		}
		if p.mcp.o.Enabled != nil {
			if err := p.mcp.o.Enabled(ctx); err != nil {
				out["enabled"], out["disabled_reason"] = false, err.Error()
			}
		}
		return c.JSON(http.StatusOK, out)
	}))

	r.POST(base+"/tokens", handle(func(c *gcontext.Context, ctx *Context, uid string) error {
		if p.mcp.o.Enabled != nil {
			if err := p.mcp.o.Enabled(ctx); err != nil {
				return c.JSON(http.StatusForbidden, map[string]string{"error": err.Error()})
			}
		}
		var in struct {
			Label         string   `json:"label"`
			Scopes        []string `json:"scopes"`
			ExpiresInDays int      `json:"expires_in_days"`
			AreasOff      []string `json:"areas_off"`
		}
		if err := c.BindJSON(&in); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Send JSON {label, scopes, expires_in_days}."})
		}
		if in.ExpiresInDays < 0 || in.ExpiresInDays > 366 {
			return c.JSON(http.StatusUnprocessableEntity, map[string]string{"error": "Expiry must be 1 to 366 days, or 0 for never."})
		}
		for _, s := range in.Scopes {
			if !slices.Contains(p.mcp.o.Scopes, s) {
				return c.JSON(http.StatusUnprocessableEntity, map[string]string{"error": "Unknown access " + s + "."})
			}
		}
		st := oauth.StaticToken{
			Identity: oauth.Identity{UserID: uid, TenantID: ctx.Tenant()},
			Audience: p.mcp.as.Audience(ctx.Request), Scopes: in.Scopes, Label: in.Label,
			AreasOff: p.knownAreas(in.AreasOff),
		}
		if in.ExpiresInDays > 0 {
			st.ExpiresAt = time.Now().Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour)
		}
		secret, t, err := p.mcp.as.CreateStaticToken(ctx.GoContext(), st)
		if err != nil {
			return p.apiError(c, err)
		}
		return c.JSON(http.StatusCreated, map[string]any{"token": secret, "connection": connectionJSON(t), "url": st.Audience})
	}))

	r.DELETE(base+"/connections/:id", handle(func(c *gcontext.Context, ctx *Context, uid string) error {
		t, err := p.mcp.as.Store().Token(ctx.GoContext(), c.Param("id"))
		if err != nil || t.UserID != uid || t.Panel != p.id || t.TenantID != ctx.Tenant() {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "Connection not found."})
		}
		if err := p.mcp.as.Store().RevokeToken(ctx.GoContext(), t.ID, time.Now()); err != nil {
			return p.apiError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"success": true})
	}))

	r.PUT(base+"/connections/:id", handle(func(c *gcontext.Context, ctx *Context, uid string) error {
		var in struct {
			AreasOff []string `json:"areas_off"`
		}
		if err := c.BindJSON(&in); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Send JSON {areas_off}."})
		}
		t, err := p.mcp.as.Store().Token(ctx.GoContext(), c.Param("id"))
		if err != nil || t.UserID != uid || t.Panel != p.id || t.TenantID != ctx.Tenant() || !t.RevokedAt.IsZero() {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "Connection not found."})
		}
		if err := p.mcp.as.SetAreasOff(ctx.GoContext(), t.ID, uid, p.knownAreas(in.AreasOff)); err != nil {
			return p.apiError(c, err)
		}
		t, _ = p.mcp.as.Store().Token(ctx.GoContext(), t.ID)
		return c.JSON(http.StatusOK, map[string]any{"connection": connectionJSON(t)})
	}))

	r.GET(base+"/approvals", handle(func(c *gcontext.Context, ctx *Context, uid string) error {
		list, err := p.mcp.srv.Approvals().Pending(ctx.GoContext(), mcp.ApprovalFilter{UserID: uid, TenantID: ctx.Tenant(), Audience: p.mcp.as.Audience(ctx.Request)})
		if err != nil {
			return p.apiError(c, err)
		}
		out := make([]map[string]any, 0, len(list))
		for _, a := range list {
			out = append(out, map[string]any{
				"id": a.ID, "app": a.ClientName, "tool": a.Tool, "summary": a.Summary,
				"arguments": mcp.SummarizeArgs(a.Arguments, 80), "created_at": a.CreatedAt, "expires_at": a.ExpiresAt,
			})
		}
		return c.JSON(http.StatusOK, map[string]any{"data": out})
	}))

	r.POST(base+"/approvals/:id/:decision", handle(func(c *gcontext.Context, ctx *Context, uid string) error {
		a, err := p.mcp.srv.Approvals().Get(ctx.GoContext(), c.Param("id"))
		if err != nil || a.UserID != uid || a.TenantID != ctx.Tenant() || a.Audience != p.mcp.as.Audience(ctx.Request) {
			return c.JSON(http.StatusNotFound, map[string]string{"error": "Request not found."})
		}
		switch c.Param("decision") {
		case "approve":
			err = p.mcp.srv.Approve(ctx.GoContext(), a.ID, uid)
		case "reject":
			err = p.mcp.srv.Reject(ctx.GoContext(), a.ID, uid)
		default:
			return c.JSON(http.StatusNotFound, map[string]string{"error": "Use approve or reject."})
		}
		if errors.Is(err, mcp.ErrApprovalNotPending) {
			return c.JSON(http.StatusConflict, map[string]string{"error": "This request was already decided or expired."})
		}
		if err != nil {
			return p.apiError(c, err)
		}
		return c.JSON(http.StatusOK, map[string]any{"success": true})
	}))
}

func (p *Panel) mcpConnections(ctx *Context, uid string) ([]map[string]any, error) {
	toks, err := p.mcp.as.Store().Tokens(ctx.GoContext(), oauth.TokenFilter{UserID: uid, TenantID: ctx.Tenant(), ActiveOnly: true})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(toks))
	for _, t := range toks {
		if t.Panel == p.id {
			out = append(out, connectionJSON(t))
		}
	}
	return out, nil
}

func connectionJSON(t *oauth.Token) map[string]any {
	areasOff := t.AreasOff
	if areasOff == nil {
		areasOff = []string{}
	}
	m := map[string]any{
		"id": t.ID, "app": t.ClientName, "access": t.Scopes, "static": t.Static(),
		"created_at": t.CreatedAt, "last_ip": t.LastIP, "areas_off": areasOff,
	}
	if !t.LastUsedAt.IsZero() {
		m["last_used_at"] = t.LastUsedAt
	}
	if t.Static() && !t.AccessExpiresAt.IsZero() {
		m["expires_at"] = t.AccessExpiresAt
	} else if !t.Static() {
		m["expires_at"] = t.RefreshExpiresAt
	}
	return m
}

// knownAreas keeps the panel's area keys from a client's list.
func (p *Panel) knownAreas(keys []string) []string {
	var out []string
	for _, k := range keys {
		if _, ok := p.mcp.areas[k]; ok && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

func nonNilAreas(a []oauth.Area) []oauth.Area {
	if a == nil {
		return []oauth.Area{}
	}
	return a
}
