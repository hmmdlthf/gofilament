package filament

import (
	"fmt"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/mcp"
	"github.com/hmmdlthf/golaravel/pkg/mcp/oauth"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

// aiAppSteps are short how-to steps per AI app, shown on Connect AI.
var aiAppSteps = []struct{ App, Steps string }{
	{"Claude (claude.ai and the desktop app)", "Settings → Connectors → Add custom connector. Paste the URL, then sign in here when asked."},
	{"ChatGPT", "Settings → Connectors (developer mode) → Create. Paste the URL and choose OAuth, then sign in here."},
	{"Gemini", "Add a custom MCP server with the URL; Gemini opens this sign-in page."},
	{"Claude Code", "Run: claude mcp add --transport http <name> <URL> — then /mcp to sign in. Or use a personal token below."},
	{"Cursor and other apps without sign-in", "Create a personal token below and add the URL with the header Authorization: Bearer <token>."},
}

// mountMCPPages serves the web engine's AI apps page at <panel>/ai-apps:
// the connector URL with steps per app, AI requests waiting for approval,
// the user's connections (revoke) and personal tokens. Flutter panels show
// the same from the JSON API.
func (p *Panel) mountMCPPages(r *router.Router) {
	base := strings.TrimRight(p.path, "/") + "/ai-apps"
	user := func(c *gcontext.Context) (*Context, string, error) {
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return nil, "", err
		}
		u := ctx.User()
		if u == nil {
			return nil, "", denied(c.Redirect(http.StatusSeeOther, p.path+"/login"))
		}
		if DelegationOf(ctx) != nil || ImpersonatorID(ctx) != "" {
			return nil, "", denied(c.String(http.StatusForbidden, "403 Forbidden: use your own account to manage AI apps."))
		}
		return ctx, u.GetAuthIdentifier(), nil
	}
	post := func(fn func(c *gcontext.Context, ctx *Context, uid string) (ok, errMsg string, secret string)) gcontext.HandlerFunc {
		return func(c *gcontext.Context) error {
			ctx, uid, err := user(c)
			if err != nil {
				return err
			}
			if !p.formGuard(c) {
				return p.renderAIApps(ctx, uid, http.StatusForbidden, "", "This page expired. Try again.", "")
			}
			ok, e, secret := fn(c, ctx, uid)
			status := http.StatusOK
			if e != "" {
				status = http.StatusUnprocessableEntity
			}
			return p.renderAIApps(ctx, uid, status, ok, e, secret)
		}
	}

	// a form's answer has the form's address: loading it again shows the page
	for _, form := range []string{"/tokens", "/connections/:id/revoke", "/connections/:id/areas", "/requests/:id/:decision"} {
		r.GET(base+form, func(c *gcontext.Context) error { return c.Redirect(http.StatusSeeOther, base) })
	}
	r.GET(base, func(c *gcontext.Context) error {
		ctx, uid, err := user(c)
		if err != nil {
			return err
		}
		return p.renderAIApps(ctx, uid, http.StatusOK, "", "", "")
	})
	r.POST(base+"/tokens", post(func(c *gcontext.Context, ctx *Context, uid string) (string, string, string) {
		if p.mcp.o.Enabled != nil {
			if err := p.mcp.o.Enabled(ctx); err != nil {
				return "", err.Error(), ""
			}
		}
		scopes := []string{mcp.ScopeRead}
		if c.FormValue("access") == "write" {
			scopes = append(scopes, mcp.ScopeWrite)
		}
		days, _ := strconv.Atoi(c.FormValue("days"))
		if days < 0 || days > 366 {
			return "", "Expiry must be 1 to 366 days, or never.", ""
		}
		st := oauth.StaticToken{Identity: oauth.Identity{UserID: uid, TenantID: ctx.Tenant()}, Audience: p.mcp.as.Audience(ctx.Request),
			Scopes: scopes, Label: strings.TrimSpace(c.FormValue("label")), AreasOff: p.untickedAreas(ctx, c.Request.PostForm["area"])}
		if days > 0 {
			st.ExpiresAt = time.Now().Add(time.Duration(days) * 24 * time.Hour)
		}
		secret, _, err := p.mcp.as.CreateStaticToken(ctx.GoContext(), st)
		if err != nil {
			return "", "The token could not be created.", ""
		}
		return "Token created. Copy it now: it is not shown again.", "", secret
	}))
	r.POST(base+"/connections/:id/revoke", post(func(c *gcontext.Context, ctx *Context, uid string) (string, string, string) {
		t, err := p.mcp.as.Store().Token(ctx.GoContext(), c.Param("id"))
		if err != nil || t.UserID != uid || t.Panel != p.id || t.TenantID != ctx.Tenant() {
			return "", "Connection not found.", ""
		}
		_ = p.mcp.as.Store().RevokeToken(ctx.GoContext(), t.ID, time.Now())
		return t.ClientName + " was disconnected.", "", ""
	}))
	r.POST(base+"/connections/:id/areas", post(func(c *gcontext.Context, ctx *Context, uid string) (string, string, string) {
		t, err := p.mcp.as.Store().Token(ctx.GoContext(), c.Param("id"))
		if err != nil || t.UserID != uid || t.Panel != p.id || t.TenantID != ctx.Tenant() || !t.RevokedAt.IsZero() {
			return "", "Connection not found.", ""
		}
		if err := p.mcp.as.SetAreasOff(ctx.GoContext(), t.ID, uid, p.untickedAreas(ctx, c.Request.PostForm["area"])); err != nil {
			return "", "The areas could not be saved.", ""
		}
		return "Saved where " + t.ClientName + " may work.", "", ""
	}))
	r.POST(base+"/requests/:id/:decision", post(func(c *gcontext.Context, ctx *Context, uid string) (string, string, string) {
		a, err := p.mcp.srv.Approvals().Get(ctx.GoContext(), c.Param("id"))
		if err != nil || a.UserID != uid || a.TenantID != ctx.Tenant() || a.Audience != p.mcp.as.Audience(ctx.Request) {
			return "", "Request not found.", ""
		}
		msg := "Approved. The AI app can go ahead."
		if c.Param("decision") == "approve" {
			err = p.mcp.srv.Approve(ctx.GoContext(), a.ID, uid)
		} else {
			err = p.mcp.srv.Reject(ctx.GoContext(), a.ID, uid)
			msg = "Rejected."
		}
		if err != nil {
			return "", "This request was already decided or expired.", ""
		}
		return msg, "", ""
	}))
}

func (p *Panel) renderAIApps(ctx *Context, uid string, status int, okMsg, errMsg, secret string) error {
	esc := html.EscapeString
	url := p.mcp.as.Audience(ctx.Request)
	csrf := p.csrfHiddenInput(ctx.Context, "")
	base := strings.TrimRight(p.path, "/") + "/ai-apps"
	var b strings.Builder
	b.WriteString(alertHTML("ok", okMsg))
	b.WriteString(alertHTML("err", errMsg))
	disabled := ""
	if p.mcp.o.Enabled != nil {
		if err := p.mcp.o.Enabled(ctx); err != nil {
			disabled = err.Error()
			b.WriteString(alertHTML("err", disabled))
		}
	}
	open := ""
	section := func(title string) {
		fmt.Fprintf(&b, `%s<section class="filament-card"><h2>%s</h2>`, open, esc(title))
		open = `</section>`
	}
	small := `style="font-size: 0.875rem; color: var(--gf-muted);"`

	if secret != "" {
		fmt.Fprintf(&b, `<div class="filament-card" style="padding: 0.75rem; margin-bottom: 1rem;"><p %s>Your token (shown once):</p>
<p data-ai-token style="font-family: monospace; word-break: break-all; padding: 0.5rem; background: var(--gf-wash-2); border-radius: 0.375rem;">%s</p></div>`, small, esc(secret))
	}

	section("Connect an AI app")
	fmt.Fprintf(&b, `<p %s>Add this URL as a connector in your AI app. You sign in here and choose what it may do; it then works as you, with your access.</p>
<p data-ai-url style="font-family: monospace; word-break: break-all; padding: 0.5rem; background: var(--gf-wash-2); border-radius: 0.375rem;">%s</p><ul style="font-size: 0.875rem; padding-left: 1.25rem;">`, small, esc(url))
	for _, s := range aiAppSteps {
		fmt.Fprintf(&b, `<li style="margin-bottom: 0.4rem;"><strong>%s</strong>: %s</li>`, esc(s.App), esc(s.Steps))
	}
	b.WriteString(`</ul>`)

	pending, _ := p.mcp.srv.Approvals().Pending(ctx.GoContext(), mcp.ApprovalFilter{UserID: uid, TenantID: ctx.Tenant(), Audience: url})
	section(fmt.Sprintf("AI requests waiting (%d)", len(pending)))
	if len(pending) == 0 {
		fmt.Fprintf(&b, `<p %s>Nothing is waiting for your approval.</p>`, small)
	}
	for _, a := range pending {
		fmt.Fprintf(&b, `<div class="filament-card" style="padding: 0.75rem; margin-bottom: 0.5rem;"><p style="font-size: 0.875rem;"><strong>%s</strong><br><span %s>%s · %s · until %s</span></p>
<div style="display: flex; gap: 0.5rem; margin-top: 0.5rem;"><form method="POST" action="%s/requests/%s/reject">%s<button type="submit" class="btn">Reject</button></form>
<form method="POST" action="%s/requests/%s/approve">%s<button type="submit" class="btn btn-primary">Approve</button></form></div></div>`,
			esc(a.Summary), small, esc(firstSet(a.ClientName, "AI app")), esc(a.Tool), a.ExpiresAt.Format("15:04"),
			base, esc(a.ID), csrf, base, esc(a.ID), csrf)
	}

	areas := p.aiAreasFor(ctx)
	if !p.AIEnabled(ctx) {
		b.WriteString(alertHTML("err", "AI is switched off for your role here: connected apps only see who you are. Ask an admin to turn it on."))
	}
	areaBoxes := func(off []string) string {
		var sb strings.Builder
		for _, a := range areas {
			checked := " checked"
			if slices.Contains(off, a.Key) {
				checked = ""
			}
			change := ""
			if a.Change {
				change = ` <span style="color: var(--gf-muted);">(see and change)</span>`
			}
			fmt.Fprintf(&sb, `<label style="display: inline-flex; gap: 0.35rem; align-items: center; margin: 0 0.9rem 0.35rem 0; font-size: 0.8125rem;"><input type="checkbox" name="area" value="%s"%s /> %s%s</label>`,
				esc(a.Key), checked, esc(a.Label), change)
		}
		return sb.String()
	}

	section("Connected apps")
	conns, _ := p.mcpConnections(ctx, uid)
	if len(conns) == 0 {
		fmt.Fprintf(&b, `<p %s>No AI app is connected.</p>`, small)
	}
	for _, c := range conns {
		access := "read"
		if sc, ok := c["access"].([]string); ok && len(sc) > 1 {
			access = "read and change"
		}
		last := "never used"
		if t, ok := c["last_used_at"].(time.Time); ok {
			last = "last used " + t.Format("2 Jan 15:04")
		}
		kind := ""
		if c["static"] == true {
			kind = " · personal token"
		}
		fmt.Fprintf(&b, `<div class="filament-card" style="padding: 0.75rem; margin-bottom: 0.5rem; display: flex; justify-content: space-between; align-items: center; gap: 0.5rem;">
<p style="font-size: 0.875rem;"><strong>%s</strong><br><span %s>%s%s · %s</span></p>
<form method="POST" action="%s/connections/%s/revoke">%s<button type="submit" class="btn btn-danger">Disconnect</button></form></div>`,
			esc(fmt.Sprint(c["app"])), small, access, kind, last, base, esc(fmt.Sprint(c["id"])), csrf)
		if len(areas) > 0 {
			off, _ := c["areas_off"].([]string)
			fmt.Fprintf(&b, `<form method="POST" action="%s/connections/%s/areas" style="margin: -0.25rem 0 0.75rem; padding: 0 0.75rem;">%s<span %s>Where it may work: </span>%s<button type="submit" class="btn" style="padding: 0.2rem 0.6rem; font-size: 0.8125rem;">Save</button></form>`,
				base, esc(fmt.Sprint(c["id"])), csrf, small, areaBoxes(off))
		}
	}

	if disabled == "" {
		section("Personal token")
		fmt.Fprintf(&b, `<p %s>For apps that cannot sign in (Cursor, scripts). Treat it like a password.</p>
<form method="POST" action="%s/tokens">%s%s
<div class="form-group"><label class="form-label" for="access">Access</label><select id="access" name="access" class="form-control"><option value="read">See only</option><option value="write">See and change</option></select></div>
<div class="form-group"><label class="form-label" for="days">Expires</label><select id="days" name="days" class="form-control"><option value="30">In 30 days</option><option value="90">In 90 days</option><option value="365">In a year</option><option value="0">Never</option></select></div>
%s<button type="submit" class="btn btn-primary">Create token</button></form>`,
			small, base, csrf, p.field("label", "Name", "text", "", `required maxlength="60" placeholder="Cursor on my laptop"`), tokenAreas(areaBoxes(nil)))
	}
	b.WriteString(open)
	return p.renderAccountPage(ctx, status, "AI apps", "Use "+p.BrandFor(ctx).Name+" from Claude, ChatGPT, Gemini and more", b.String())
}

func tokenAreas(boxes string) string {
	if boxes == "" {
		return ""
	}
	return `<div class="form-group"><label class="form-label">Where it may work</label><div>` + boxes + `</div></div>`
}

// untickedAreas are the areas offered to the user that the form left out.
func (p *Panel) untickedAreas(ctx *Context, ticked []string) []string {
	var off []string
	for _, a := range p.aiAreasFor(ctx) {
		if !slices.Contains(ticked, a.Key) {
			off = append(off, a.Key)
		}
	}
	return off
}
