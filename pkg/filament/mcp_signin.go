package filament

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/mcp"
	"github.com/golaravel/golaravel/pkg/mcp/oauth"
)

const (
	mcpSigninCookie = "gf_mcp_signin"
	mcpCSRFCookie   = "gf_mcp_csrf"
	mcpSigninTTL    = 15 * time.Minute
)

type mcpSigned struct {
	UserID  string `json:"u"`
	Tenant  string `json:"t"`
	Purpose string `json:"p"`
	Exp     int64  `json:"e"`
}

func (p *Panel) mcpSign(v mcpSigned, ttl time.Duration) string {
	v.Exp = time.Now().Add(ttl).Unix()
	raw, _ := json.Marshal(v)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + base64.RawURLEncoding.EncodeToString(p.mcpMAC(payload))
}

func (p *Panel) mcpMAC(payload string) []byte {
	h := hmac.New(sha256.New, p.mcp.o.SignInSecret)
	h.Write([]byte("gofilament-mcp:" + p.id + "\x00" + payload))
	return h.Sum(nil)
}

func (p *Panel) mcpVerify(v, purpose string) (*mcpSigned, bool) {
	payload, sig, ok := strings.Cut(v, ".")
	if !ok {
		return nil, false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, p.mcpMAC(payload)) {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil, false
	}
	var s mcpSigned
	if json.Unmarshal(raw, &s) != nil || s.Purpose != purpose || time.Now().Unix() >= s.Exp || s.UserID == "" {
		return nil, false
	}
	return &s, true
}

func isSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")
}

func (p *Panel) mcpCookiePath() string { return strings.TrimRight(p.path, "/") + "/" }

// mcpCSRF returns the double-submit token (cookie + form field).
func (p *Panel) mcpCSRF(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(mcpCSRFCookie); err == nil && len(c.Value) >= 32 {
		return c.Value
	}
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	tok := base64.RawURLEncoding.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: mcpCSRFCookie, Value: tok, Path: p.mcpCookiePath(), HttpOnly: true, Secure: isSecure(r),
		SameSite: http.SameSiteLaxMode, MaxAge: 3600})
	return tok
}

func mcpCSRFOK(r *http.Request) bool {
	c, err := r.Cookie(mcpCSRFCookie)
	return err == nil && len(c.Value) >= 32 && subtle.ConstantTimeCompare([]byte(c.Value), []byte(r.PostFormValue("_token"))) == 1
}

func secureHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "frame-ancestors 'none'")
	h.Set("Referrer-Policy", "no-referrer")
}

type mcpSigninView struct {
	Brand      string
	Action     string
	Token      string
	Identifier string
	Pending    string
	Error      string
	Recovery   bool
}

var mcpSigninBody = template.Must(template.New("signin").Parse(`<h1>Sign in to connect an AI app</h1>
{{if .Error}}<div class="err" role="alert">{{.Error}}</div>{{end}}
<form method="post" action="{{.Action}}">
<input type="hidden" name="_token" value="{{.Token}}">
{{if .Pending}}
<input type="hidden" name="mcp_step" value="code"><input type="hidden" name="pending" value="{{.Pending}}">
<p>Enter the code from your authenticator app{{if .Recovery}}, or one of your recovery codes{{end}}.</p>
<label for="code">Code</label><input id="code" name="code" type="text" autocomplete="one-time-code" required autofocus>
{{else}}
<input type="hidden" name="mcp_step" value="password">
<label for="identifier">Email or username</label><input id="identifier" name="identifier" type="text" value="{{.Identifier}}" autocomplete="username" required autofocus>
<label for="password">Password</label><input id="password" name="password" type="password" autocomplete="current-password" required>
{{end}}
<div class="actions"><button type="submit" class="primary">Continue</button></div>
</form>`))

var mcpErrorBody = template.Must(template.New("error").Parse(`<h1>{{.Title}}</h1><div class="err" role="alert">{{.Msg}}</div>`))

func (p *Panel) mcpError(w http.ResponseWriter, ctx *Context, status int, title, msg string) {
	secureHeaders(w)
	oauth.RenderPage(w, status, p.oauthBrand(ctx), title, mcpErrorBody, map[string]string{"Title": title, "Msg": msg})
}

// mcpSignIn is the connect page's sign-in: a web session of this panel,
// else the panel's own sign-in (AuthValidator, two-factor with recovery
// codes, login throttling), kept in a signed cookie for 15 minutes only
// for connecting apps and approving requests.
func (p *Panel) mcpSignIn(w http.ResponseWriter, r *http.Request) (*oauth.Identity, bool) {
	ctx := p.mcpContext(r, "")
	identity := func(u auth.Authenticatable) (*oauth.Identity, bool) {
		if err := p.signInAs(ctx, u, ""); err != nil {
			p.mcpError(w, ctx, http.StatusForbidden, "Cannot connect", "You cannot connect an AI app here: "+err.Error()+".")
			return nil, false
		}
		id := &oauth.Identity{UserID: u.GetAuthIdentifier(), TenantID: ctx.Tenant()}
		id.Name, id.Email = UserLabel(u)
		return id, true
	}

	// Signed in to the web panel already (not while impersonating).
	if !p.IsFlutter() {
		if u := p.userFromSessionCookie(ctx); u != nil {
			if ImpersonatorID(ctx) != "" {
				p.mcpError(w, ctx, http.StatusForbidden, "Cannot connect", "Return to your own account to connect an AI app.")
				return nil, false
			}
			return identity(u)
		}
	}
	if c, err := r.Cookie(mcpSigninCookie); err == nil {
		if s, ok := p.mcpVerify(c.Value, "signin"); ok && s.Tenant == ctx.Tenant() {
			if u, err := p.mcpUser(ctx, s.UserID); err == nil && u != nil {
				return identity(u)
			}
		}
	}

	v := mcpSigninView{Brand: p.BrandFor(ctx).Name, Action: r.URL.RequestURI(), Token: p.mcpCSRF(w, r)}
	show := func(status int) (*oauth.Identity, bool) {
		secureHeaders(w)
		oauth.RenderPage(w, status, p.oauthBrand(ctx), "Sign in", mcpSigninBody, v)
		return nil, false
	}
	if r.Method != http.MethodPost || r.PostFormValue("mcp_step") == "" {
		return show(http.StatusOK)
	}
	if !mcpCSRFOK(r) {
		v.Error = "This page expired. Please sign in again."
		return show(http.StatusOK)
	}
	done := func(u auth.Authenticatable) (*oauth.Identity, bool) {
		http.SetCookie(w, &http.Cookie{Name: mcpSigninCookie, Value: p.mcpSign(mcpSigned{UserID: u.GetAuthIdentifier(), Tenant: ctx.Tenant(), Purpose: "signin"}, mcpSigninTTL),
			Path: p.mcpCookiePath(), HttpOnly: true, Secure: isSecure(r), SameSite: http.SameSiteLaxMode, MaxAge: int(mcpSigninTTL.Seconds())})
		http.Redirect(w, r, r.URL.RequestURI(), http.StatusSeeOther)
		return nil, false
	}

	switch r.PostFormValue("mcp_step") {
	case "password":
		ident := strings.TrimSpace(r.PostFormValue("identifier"))
		v.Identifier = ident
		if blocked, wait := p.loginBlocked(ctx.Context, ident); blocked {
			v.Error = throttleMessage(wait)
			return show(http.StatusTooManyRequests)
		}
		if p.authValidator == nil {
			v.Error = "Signing in is not available here."
			return show(http.StatusOK)
		}
		u, _, err := p.authValidator(ctx, ident, r.PostFormValue("password"))
		if err != nil || u == nil {
			p.loginFailed(ctx.Context, ident)
			v.Error = "Wrong email, username or password."
			return show(http.StatusOK)
		}
		secret, err := p.userTwoFactorSecret(ctx, u)
		if err != nil {
			v.Error = twoFactorUnknown
			return show(http.StatusServiceUnavailable)
		}
		if secret != "" {
			v.Pending = p.mcpSign(mcpSigned{UserID: u.GetAuthIdentifier(), Tenant: ctx.Tenant(), Purpose: "2fa"}, 5*time.Minute)
			v.Recovery = p.recoveryCodesAvailable()
			return show(http.StatusOK)
		}
		p.loginSucceeded(ctx.Context, ident)
		return done(u)
	case "code":
		s, ok := p.mcpVerify(r.PostFormValue("pending"), "2fa")
		if !ok || s.Tenant != ctx.Tenant() {
			v.Error = "The sign-in expired. Please sign in again."
			return show(http.StatusOK)
		}
		v.Pending, v.Recovery = r.PostFormValue("pending"), p.recoveryCodesAvailable()
		key := "2fa:" + s.UserID
		if blocked, wait := p.loginBlocked(ctx.Context, key); blocked {
			v.Error = throttleMessage(wait)
			return show(http.StatusTooManyRequests)
		}
		u, err := p.mcpUser(ctx, s.UserID)
		if err != nil || u == nil {
			v.Error = "The sign-in expired. Please sign in again."
			v.Pending = ""
			return show(http.StatusOK)
		}
		code := strings.TrimSpace(r.PostFormValue("code"))
		secret, err := p.userTwoFactorSecret(ctx, u)
		if err != nil {
			v.Error = twoFactorUnknown
			return show(http.StatusServiceUnavailable)
		}
		if secret != "" && p.totp != nil {
			if ok, step := p.totp.VerifyCodeStep(secret, strings.ReplaceAll(code, " ", "")); ok && p.acceptTOTPStep(s.UserID, secret, step) {
				p.loginSucceeded(ctx.Context, key)
				return done(u)
			}
		}
		if p.useRecoveryCode(ctx, u, code) {
			p.loginSucceeded(ctx.Context, key)
			return done(u)
		}
		p.loginFailed(ctx.Context, key)
		v.Error = "Wrong code."
		return show(http.StatusOK)
	}
	return show(http.StatusBadRequest)
}

// UserLabel returns u's display name and email when its type has them:
// GetName / GetEmail methods, else the "name" and "email" of its ToMap (as
// PanelUser has). Either may be "".
func UserLabel(u auth.Authenticatable) (name, email string) {
	if n, ok := u.(interface{ GetName() string }); ok {
		name = n.GetName()
	}
	if e, ok := u.(interface{ GetEmail() string }); ok {
		email = e.GetEmail()
	}
	if m, ok := u.(interface{ ToMap() map[string]any }); ok {
		mm := m.ToMap()
		if name == "" {
			name, _ = mm["name"].(string)
		}
		if email == "" {
			email, _ = mm["email"].(string)
		}
	}
	return name, email
}

// ---- approving AI requests (ConfirmInPanel) ----

type approvalView struct {
	Action, Token string
	A             *mcp.Approval
	Args          string
	Done          string
	Error         string
}

var approvalBody = template.Must(template.New("approval").Parse(`<h1>{{if .Done}}{{.Done}}{{else}}Approve this request?{{end}}</h1>
{{if .Error}}<div class="err" role="alert">{{.Error}}</div>{{end}}
<p><strong>{{if .A.ClientName}}{{.A.ClientName}}{{else}}An AI app{{end}}</strong> asks to:</p>
<p style="font-size:1.05rem;color:inherit"><strong>{{.A.Summary}}</strong></p>
<p>Tool <code>{{.A.Tool}}</code>{{if .Args}} with {{.Args}}{{end}}. Requested {{.A.CreatedAt.Format "15:04"}}.</p>
{{if not .Done}}<form method="post" action="{{.Action}}"><input type="hidden" name="_token" value="{{.Token}}">
<div class="actions"><button type="submit" name="decision" value="reject" class="secondary">Reject</button>
<button type="submit" name="decision" value="approve" class="primary">Approve</button></div></form>
{{else}}<p>You can go back to the AI app.</p>{{end}}`))

// serveApproval is the page an AI request links to: the user signs in
// (same sign-in as connecting) and approves or rejects it.
func (p *Panel) serveApproval(w http.ResponseWriter, r *http.Request) {
	id, ok := p.mcpSignIn(w, r)
	if !ok {
		return
	}
	ctx := p.mcpContext(r, id.TenantID)
	approvalID := strings.TrimPrefix(r.URL.Path, p.MCPPath()+"/approvals/")
	a, err := p.mcp.srv.Approvals().Get(ctx.GoContext(), approvalID)
	if err != nil || a.UserID != id.UserID || a.TenantID != id.TenantID || a.Audience != p.mcp.as.Audience(r) {
		p.mcpError(w, ctx, http.StatusNotFound, "Request not found", "This AI request does not exist or is not yours.")
		return
	}
	v := approvalView{Action: r.URL.RequestURI(), Token: p.mcpCSRF(w, r), A: a, Args: mcp.SummarizeArgs(a.Arguments, 60)}
	render := func() {
		secureHeaders(w)
		oauth.RenderPage(w, http.StatusOK, p.oauthBrand(ctx), "AI request", approvalBody, v)
	}
	switch {
	case a.Status == mcp.ApprovalApproved || a.Status == mcp.ApprovalUsed:
		v.Done = "Approved"
	case a.Status == mcp.ApprovalRejected:
		v.Done = "Rejected"
	case a.Expired(time.Now()):
		v.Done = "This request expired"
	}
	if v.Done != "" || r.Method != http.MethodPost {
		render()
		return
	}
	if !mcpCSRFOK(r) {
		v.Error = "This page expired. Choose again."
		render()
		return
	}
	if r.PostFormValue("decision") == "approve" {
		err = p.mcp.srv.Approve(ctx.GoContext(), a.ID, id.UserID)
		v.Done = "Approved"
	} else {
		err = p.mcp.srv.Reject(ctx.GoContext(), a.ID, id.UserID)
		v.Done = "Rejected"
	}
	if errors.Is(err, mcp.ErrApprovalNotPending) {
		v.Done = "This request was already decided or expired"
	} else if err != nil {
		v.Done, v.Error = "", "Could not save your decision. Try again."
	}
	render()
}
