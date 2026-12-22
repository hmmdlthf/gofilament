package filament

// Sign-in without a password (a code or link sent by email, SMS or
// WhatsApp), social sign-in (Google, Apple, any golaravel OAuth provider),
// verification codes, a session shared with a sibling site, and return_to.
//
// All of it is opt-in through Accounts:
//
//	p.Accounts(filament.Accounts{
//		...
//		Codes:         broker,          // golaravel pkg/auth/verify
//		FindByContact: findByEmailOrPhone,
//		SignInUser:    issueToken,       // a token for a user who proved themselves
//		Social:        func(ctx) []filament.SocialProvider { ... },
//		SocialUser:    findOrCreateFromProfile,
//		Verification:  filament.VerifySoft,
//	}).ShareSession("/")

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/auth/oauth"
	"github.com/golaravel/golaravel/pkg/auth/verify"
	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/router"
)

// VerificationPolicy says what an unverified email address may do.
type VerificationPolicy string

const (
	// VerifyRequired shows only the "verify your email" screen until the
	// address is verified (the default).
	VerifyRequired VerificationPolicy = "required"
	// VerifySoft lets the user in; clients show a banner and the app can
	// check EmailVerified before anything sensitive.
	VerifySoft VerificationPolicy = "soft"
	// VerifyOff turns verification off.
	VerifyOff VerificationPolicy = "off"
)

// SocialProvider is one "Continue with …" button.
type SocialProvider struct {
	// Name is the URL segment and API value ("google", "apple").
	Name string
	// Label is the button text (default "Continue with <Name>").
	Label string
	// Web runs the browser redirect flow (<panel>/auth/<name>). Its
	// redirect URL must be <panel>/auth/<name>/callback on this host.
	Web oauth.Provider
	// IDToken verifies an ID token from a native app's SDK
	// (POST <panel>/api/login/social); wrap GoogleProvider.UserFromIDToken
	// or AppleProvider.UserFromIDToken.
	IDToken func(ctx context.Context, idToken, nonce string) (*oauth.User, error)
}

func (s SocialProvider) label() string {
	if s.Label != "" {
		return s.Label
	}
	return "Continue with " + strings.ToUpper(s.Name[:1]) + s.Name[1:]
}

// ------------------------------------------------------------ capabilities

func (p *Panel) verificationPolicy() VerificationPolicy {
	if p.accounts == nil || p.accounts.Verification == "" {
		return VerifyRequired
	}
	return p.accounts.Verification
}

// mustVerify reports whether user is held at the "verify your email" screen.
// With an error it is not known, and the user must not be let in.
func (p *Panel) mustVerify(ctx *Context, user auth.Authenticatable) (bool, error) {
	if p.verificationPolicy() != VerifyRequired {
		return false, nil
	}
	return p.emailUnverified(ctx, user)
}

// codesFor reports whether the broker can send codes on ch.
func (p *Panel) codesFor(ch verify.Channel) bool {
	return p.accounts != nil && p.accounts.Codes != nil && p.accounts.Codes.Has(ch)
}

// verificationByCode reports whether verification emails carry a code.
func (p *Panel) verificationByCode() bool { return p.codesFor(verify.Email) }

func (p *Panel) codeSignInAvailable() bool {
	a := p.accounts
	return a != nil && a.Codes != nil && a.FindByContact != nil && a.SignInUser != nil && len(p.signInChannels()) > 0
}

// signInChannels lists the channels a person can get a sign-in code on.
func (p *Panel) signInChannels() []string {
	if p.accounts == nil || p.accounts.Codes == nil {
		return nil
	}
	var out []string
	for _, ch := range p.accounts.Codes.Channels() {
		if ch == verify.Email || ch == verify.SMS || ch == verify.WhatsApp {
			out = append(out, string(ch))
		}
	}
	return out
}

func (p *Panel) socialProviders(ctx *Context) []SocialProvider {
	a := p.accounts
	if a == nil || a.Social == nil || a.SocialUser == nil || a.SignInUser == nil {
		return nil
	}
	var out []SocialProvider
	for _, s := range a.Social(ctx) {
		if s.Name != "" && (s.Web != nil || s.IDToken != nil) {
			out = append(out, s)
		}
	}
	return out
}

func (p *Panel) socialProvider(ctx *Context, name string) (SocialProvider, bool) {
	for _, s := range p.socialProviders(ctx) {
		if s.Name == name {
			return s, true
		}
	}
	return SocialProvider{}, false
}

// signInOptions is the "auth.sign_in" part of the boot payload.
func (p *Panel) signInOptions(ctx *Context) map[string]any {
	social := []map[string]any{}
	for _, s := range p.socialProviders(ctx) {
		social = append(social, map[string]any{
			"name": s.Name, "label": s.label(),
			"web":    s.Web != nil,
			"native": s.IDToken != nil,
			"url":    p.path + "/auth/" + s.Name,
		})
	}
	opts := map[string]any{
		"password":      p.authValidator != nil,
		"code":          p.codeSignInAvailable(),
		"channels":      p.signInChannels(),
		"code_signup":   p.codeSignInAvailable() && p.accounts.CreateFromContact != nil,
		"social":        social,
		"verification":  string(p.verificationPolicy()),
		"verify_code":   p.verificationByCode(),
		"share_session": p.sharedSessionPath != "",
	}
	if !p.verificationAvailable() {
		opts["verification"] = string(VerifyOff)
	}
	return opts
}

// ------------------------------------------------------------ return_to

// ReturnTo reads a return_to query or form value and returns it when it is
// a path on this site ("/shop/checkout?step=2"), else "". Absolute,
// protocol-relative and backslash URLs are refused.
func ReturnTo(c *gcontext.Context) string {
	v := c.Query("return_to")
	if v == "" && c.Request != nil && c.Request.Method == http.MethodPost {
		v = c.FormValue("return_to")
	}
	return safeLocalPath(v)
}

func safeLocalPath(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || strings.ContainsAny(v, "\\\r\n\t") {
		return ""
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return ""
	}
	return v
}

// returnToInput carries return_to through the web login form.
func returnToInput(c *gcontext.Context) string {
	rt := ReturnTo(c)
	if rt == "" {
		return ""
	}
	return `<input type="hidden" name="return_to" value="` + html.EscapeString(rt) + `">`
}

func (p *Panel) returnCookieName() string { return p.cookiePrefix() + "_return" }

func (p *Panel) rememberReturnTo(c *gcontext.Context) {
	if rt := ReturnTo(c); rt != "" {
		p.setPanelCookie(c, p.returnCookieName(), url.QueryEscape(rt), 15*time.Minute)
	}
}

// afterSignIn is where a browser goes once signed in.
func (p *Panel) afterSignIn(c *gcontext.Context) string {
	if rt := ReturnTo(c); rt != "" {
		return rt
	}
	if v := cookieValue(c, p.returnCookieName()); v != "" {
		p.setPanelCookie(c, p.returnCookieName(), "", -1)
		if raw, err := url.QueryUnescape(v); err == nil {
			if rt := safeLocalPath(raw); rt != "" {
				return rt
			}
		}
	}
	return p.path
}

// ------------------------------------------------------------ shared session

// ShareSession scopes the browser session cookie to path (usually "/") so
// a sibling site on the same host (a storefront next to a customer panel)
// can see who is signed in with UserFromRequest. The cookie stays HttpOnly
// and SameSite=Lax. The Flutter client also signs this cookie in and out,
// so signing in on either side signs in on both.
func (p *Panel) ShareSession(path string) *Panel {
	if path == "" {
		path = "/"
	}
	p.sharedSessionPath = path
	return p
}

func (p *Panel) sessionCookiePath() string {
	if p.sharedSessionPath != "" {
		return p.sharedSessionPath
	}
	return p.cookiePath()
}

// UserFromRequest returns the user signed in to this panel on the browser
// making the request, from the session cookie (see ShareSession), or nil.
// Use it on routes outside the panel, such as a storefront.
func (p *Panel) UserFromRequest(c *gcontext.Context) auth.Authenticatable {
	if p.sharedSessionPath == "" && !strings.HasPrefix(c.Request.URL.Path, p.cookiePath()) {
		return nil
	}
	return p.userFromSessionCookie(NewContext(c, p))
}

// LoginURL returns the panel's sign-in address, coming back to returnTo
// (a local path) afterwards.
func (p *Panel) LoginURL(returnTo string) string {
	if rt := safeLocalPath(returnTo); rt != "" {
		return p.path + "/login?return_to=" + url.QueryEscape(rt)
	}
	return p.path + "/login"
}

func (p *Panel) setSessionCookie(c *gcontext.Context, value string, d time.Duration) {
	ck := &http.Cookie{Name: p.SessionCookieName(), Value: value, Path: p.sessionCookiePath(),
		HttpOnly: true, Secure: isSecureRequest(c), SameSite: http.SameSiteLaxMode}
	if d < 0 {
		ck.MaxAge, ck.Expires = -1, time.Unix(0, 0)
	} else if d > 0 {
		ck.MaxAge, ck.Expires = int(d.Seconds()), time.Now().Add(d)
	}
	http.SetCookie(&c.Response, ck)
	if d < 0 && p.sessionCookiePath() != p.cookiePath() {
		// also clear a cookie from before the session was shared
		old := *ck
		old.Path = p.cookiePath()
		http.SetCookie(&c.Response, &old)
	}
}

// fromSamePage reports whether an API request comes from a page on this
// host (the Flutter web client), not another site or a native app.
func fromSamePage(c *gcontext.Context) bool {
	if c.Request == nil {
		return false
	}
	if site := c.Header("Sec-Fetch-Site"); site != "" {
		return site == "same-origin"
	}
	return sameOrigin(c, c.Header("Origin"))
}

// ------------------------------------------------------------ helpers

func (p *Panel) userInfo(user auth.Authenticatable) map[string]any {
	if pu, ok := user.(interface{ ToMap() map[string]any }); ok {
		return pu.ToMap()
	}
	return map[string]any{"id": user.GetAuthIdentifier(), "login": user.GetAuthIdentifier(), "name": user.GetAuthIdentifier()}
}

// apiSignedIn answers an API sign-in that proved the user without a
// password: a token, or the two-factor step when the user has it on.
func (p *Panel) apiSignedIn(c *gcontext.Context, ctx *Context, user auth.Authenticatable, remember bool) error {
	d := p.ResolveTokenDuration(remember)
	ctx.Set("remember", remember)
	ctx.Set("token_duration", d)
	token, err := p.accounts.SignInUser(ctx, user)
	if err != nil || token == "" {
		return apiFail(c, http.StatusServiceUnavailable, "Sign-in is unavailable right now.")
	}
	login := apiLoginChallenge{UserID: user.GetAuthIdentifier(), Token: token, User: p.userInfo(user),
		ExpiresAt: time.Now().Add(d).Format(time.RFC3339), ExpiresIn: int(d.Seconds())}
	challenge, err := p.apiBeginTwoFactor(ctx, user, login)
	if err != nil {
		return apiFail(c, http.StatusServiceUnavailable, "Sign-in is unavailable right now.")
	}
	if challenge != "" {
		return c.JSON(http.StatusOK, map[string]any{"status": "two_factor", "two_factor": true,
			"challenge": challenge, "recovery_codes": p.recoveryCodesAvailable()})
	}
	out := map[string]any{"status": "success", "token": token, "user": login.User,
		"expires_at": login.ExpiresAt, "expires_in": login.ExpiresIn}
	p.addEmailVerified(ctx, user, out)
	return c.JSON(http.StatusOK, out)
}

// webSignedIn finishes a browser sign-in that proved the user without a
// password (link, social).
func (p *Panel) webSignedIn(c *gcontext.Context, ctx *Context, user auth.Authenticatable) error {
	d := p.ResolveTokenDuration(true)
	ctx.Set("remember", true)
	ctx.Set("token_duration", d)
	if needed, err := p.beginTwoFactor(c, ctx, user, true); needed {
		if err != nil {
			return p.renderLoginScreen(ctx, http.StatusServiceUnavailable, "Sign-in is unavailable right now. Please try again.", "")
		}
		return c.Redirect(http.StatusSeeOther, p.path+"/two-factor-challenge")
	}
	token, err := p.accounts.SignInUser(ctx, user)
	if err != nil {
		return p.renderLoginScreen(ctx, http.StatusServiceUnavailable, "Sign-in is unavailable right now. Please try again.", "")
	}
	if err := p.startWebSession(c, user, token, d); err != nil {
		return p.renderLoginScreen(ctx, http.StatusServiceUnavailable, "Sign-in is unavailable right now. Please try again.", "")
	}
	return c.Redirect(http.StatusSeeOther, p.afterSignIn(c))
}

// markContactVerified records that a code or link proved the user's email.
func (p *Panel) markContactVerified(ctx *Context, user auth.Authenticatable, res *verify.Result) {
	if res == nil || res.Channel != verify.Email || !p.verificationAvailable() {
		return
	}
	if unverified, _ := p.emailUnverified(ctx, user); !unverified { // when unknown, record it: this proves it
		return
	}
	if _, email, err := p.accounts.Profile(ctx, user); err == nil && res.Matches(email) {
		_ = p.accounts.MarkEmailVerified(ctx, user)
	}
}

// userForContact finds the account for a proved address, creating it when
// the app allows sign-up by code.
func (p *Panel) userForContact(ctx *Context, res *verify.Result, name string) (auth.Authenticatable, error) {
	user, err := p.accounts.FindByContact(ctx, res.Channel, res.Address)
	if err == nil && user != nil {
		return user, nil
	}
	if p.accounts.CreateFromContact == nil {
		return nil, errNoAccount
	}
	return p.accounts.CreateFromContact(ctx, res.Channel, res.Address, strings.TrimSpace(name))
}

var errNoAccount = errors.New("no account for this address")

func codeErrorMessage(err error) (int, string, *time.Time) {
	var te *verify.ThrottleError
	switch {
	case errors.As(err, &te):
		return statusTooManyRequests, throttleMessage(time.Until(te.RetryAt)), &te.RetryAt
	case errors.Is(err, verify.ErrInvalidAddress):
		return http.StatusUnprocessableEntity, "Enter a valid email address or a phone number with its country code (+94…).", nil
	case errors.Is(err, verify.ErrTooManyAttempts):
		return http.StatusUnauthorized, "Too many wrong codes. Ask for a new one.", nil
	case errors.Is(err, verify.ErrInvalidCode), errors.Is(err, verify.ErrInvalidLink):
		return http.StatusUnauthorized, "The code is not valid or has expired.", nil
	case errors.Is(err, verify.ErrNoSender):
		return http.StatusUnprocessableEntity, "Codes can't be sent that way here.", nil
	default:
		return http.StatusServiceUnavailable, "The code could not be sent. Please try again.", nil
	}
}

func (p *Panel) codeData(ctx *Context) map[string]string {
	return map[string]string{"app": p.ResolveBrand(ctx).Name}
}

// startSignInCode sends a sign-in code (and link) to address. An unknown
// address gets nothing, unless sign-up by code is on, but the reply is the
// same either way.
func (p *Panel) startSignInCode(c *gcontext.Context, ctx *Context, ch verify.Channel, address string) (*verify.Challenge, error) {
	addr, err := verify.Normalize(ch, address)
	if err != nil {
		return nil, err
	}
	if user, err := p.accounts.FindByContact(ctx, ch, addr); (err != nil || user == nil) && p.accounts.CreateFromContact == nil {
		return &verify.Challenge{Channel: ch, Masked: verify.Mask(ch, addr), ExpiresAt: time.Now().Add(10 * time.Minute),
			RetryAt: time.Now().Add(time.Minute)}, nil
	}
	req := verify.Request{Purpose: verify.SignIn, Channel: ch, Address: addr, Data: p.codeData(ctx)}
	if ch == verify.Email {
		req.LinkURL = p.absoluteURL(c, p.path+"/login/link")
	}
	return p.accounts.Codes.Start(c.Request.Context(), req)
}

func challengeJSON(ch *verify.Challenge) map[string]any {
	return map[string]any{"status": "code_sent", "channel": ch.Channel, "masked": ch.Masked,
		"expires_at": ch.ExpiresAt.Format(time.RFC3339), "retry_at": ch.RetryAt.Format(time.RFC3339)}
}

// ------------------------------------------------------------ routes

func (p *Panel) mountSignInAPIRoutes(r *router.Router, prefix string, preflight func(c *gcontext.Context) error) {
	for _, path := range []string{"/login/code", "/login/code/verify", "/login/social", "/session", "/session/token", "/email/verify"} {
		r.OPTIONS(prefix+path, preflight)
	}

	// POST /api/login/code {channel, address}
	r.POST(prefix+"/login/code", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		if !p.codeSignInAvailable() {
			return apiFail(c, http.StatusNotFound, "Sign-in with a code is not available.")
		}
		data := parseRequestData(c)
		ch := verify.Channel(formString(data, "channel"))
		if ch == "" {
			ch = verify.Email
		}
		if !p.codesFor(ch) || ch == verify.App {
			return apiFail(c, http.StatusUnprocessableEntity, "Codes can't be sent that way here.")
		}
		ctx := NewContext(c, p)
		chal, err := p.startSignInCode(c, ctx, ch, formString(data, "address"))
		if err != nil {
			status, msg, retry := codeErrorMessage(err)
			out := map[string]any{"error": msg}
			if retry != nil {
				out["retry_at"] = retry.Format(time.RFC3339)
				setRetryAfter(c, time.Until(*retry))
			}
			return c.JSON(status, out)
		}
		return c.JSON(http.StatusOK, challengeJSON(chal))
	})

	// POST /api/login/code/verify {channel, address, code, name, remember}
	r.POST(prefix+"/login/code/verify", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		if !p.codeSignInAvailable() {
			return apiFail(c, http.StatusNotFound, "Sign-in with a code is not available.")
		}
		data := parseRequestData(c)
		ch := verify.Channel(formString(data, "channel"))
		if ch == "" {
			ch = verify.Email
		}
		address := formString(data, "address")
		limit := "code:" + strings.ToLower(strings.TrimSpace(address))
		if blocked, wait := p.loginBlocked(c, limit); blocked {
			setRetryAfter(c, wait)
			return apiFail(c, statusTooManyRequests, throttleMessage(wait))
		}
		ctx := NewContext(c, p)
		res, err := p.accounts.Codes.CheckCode(c.Request.Context(), verify.SignIn, ch, address, formString(data, "code"))
		if err != nil {
			p.loginFailed(c, limit)
			status, msg, _ := codeErrorMessage(err)
			return apiFail(c, status, msg)
		}
		user, err := p.userForContact(ctx, res, formString(data, "name"))
		if err != nil || user == nil {
			return apiFail(c, http.StatusUnauthorized, "The code is not valid or has expired.")
		}
		p.loginSucceeded(c, limit)
		p.markContactVerified(ctx, user, res)
		remember, _ := data["remember"].(bool)
		return p.apiSignedIn(c, ctx, user, remember)
	})

	// POST /api/login/social {provider, id_token, nonce, remember}: native apps
	r.POST(prefix+"/login/social", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		ctx := NewContext(c, p)
		data := parseRequestData(c)
		prov, ok := p.socialProvider(ctx, formString(data, "provider"))
		if !ok || prov.IDToken == nil {
			return apiFail(c, http.StatusNotFound, "That sign-in option is not available.")
		}
		profile, err := prov.IDToken(c.Request.Context(), formString(data, "id_token"), formString(data, "nonce"))
		if err != nil || profile == nil {
			return apiFail(c, http.StatusUnauthorized, "Sign-in failed. Please try again.")
		}
		user, err := p.accounts.SocialUser(ctx, profile)
		if err != nil || user == nil {
			return apiFail(c, http.StatusUnauthorized, socialRefusal(err))
		}
		remember, _ := data["remember"].(bool)
		return p.apiSignedIn(c, ctx, user, remember)
	})

	// POST /api/session: the Flutter web client signs the shared browser
	// session in with its token (after signing in), so a sibling site sees
	// the user. DELETE signs it out.
	r.POST(prefix+"/session", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		if !fromSamePage(c) {
			return apiFail(c, http.StatusForbidden, "Not allowed from another site.")
		}
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		user := ctx.User()
		token := strings.TrimPrefix(c.Header("Authorization"), "Bearer ")
		if user == nil || token == "" || p.tokenValidator == nil {
			return apiFail(c, http.StatusUnauthorized, "Unauthenticated")
		}
		data := parseRequestData(c)
		remember, _ := data["remember"].(bool)
		if err := p.startWebSession(c, user, token, p.ResolveTokenDuration(remember)); err != nil {
			return apiFail(c, http.StatusServiceUnavailable, "The session could not be started.")
		}
		return c.JSON(http.StatusOK, map[string]any{"status": "ok"})
	})
	r.DELETE(prefix+"/session", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		if !fromSamePage(c) {
			return apiFail(c, http.StatusForbidden, "Not allowed from another site.")
		}
		p.endWebSession(c)
		return c.JSON(http.StatusOK, map[string]any{"status": "ok"})
	})

	// POST /api/session/token: the Flutter web client picks up a browser
	// session started elsewhere (a social or link sign-in, the storefront)
	// and gets its token. Same-origin pages only.
	r.POST(prefix+"/session/token", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		if !fromSamePage(c) || p.tokenValidator == nil || p.sessionManager != nil {
			return apiFail(c, http.StatusNotFound, "No session.")
		}
		token := cookieValue(c, p.SessionCookieName())
		if token == "" {
			return apiFail(c, http.StatusNotFound, "No session.")
		}
		ctx := NewContext(c, p)
		user, err := p.tokenValidator(ctx, token)
		if err != nil || user == nil {
			p.setSessionCookie(c, "", -1)
			return apiFail(c, http.StatusNotFound, "No session.")
		}
		d := p.ResolveTokenDuration(true)
		out := map[string]any{"status": "success", "token": token, "user": p.userInfo(user),
			"expires_at": time.Now().Add(d).Format(time.RFC3339), "expires_in": int(d.Seconds())}
		return c.JSON(http.StatusOK, out)
	})

	// POST /api/email/verify {code}: verify the signed-in user's email
	// with the code from the verification email.
	r.POST(prefix+"/email/verify", func(c *gcontext.Context) error {
		ctx, user, ok := p.apiAccountUser(c)
		if !ok {
			return nil
		}
		if !p.verificationAvailable() || !p.verificationByCode() {
			return apiFail(c, http.StatusNotFound, "Not available.")
		}
		unverified, err := p.emailUnverified(ctx, user)
		if err != nil {
			return apiFail(c, http.StatusServiceUnavailable, verificationUnknown)
		}
		if !unverified {
			return c.JSON(http.StatusOK, map[string]any{"email_verified": true})
		}
		key := "verify-code:" + user.GetAuthIdentifier()
		if blocked, wait := p.loginBlocked(c, key); blocked {
			setRetryAfter(c, wait)
			return apiFail(c, statusTooManyRequests, throttleMessage(wait))
		}
		_, email, err := p.accounts.Profile(ctx, user)
		if err != nil || email == "" {
			return apiFail(c, http.StatusUnprocessableEntity, "Your account has no email address.")
		}
		data := parseRequestData(c)
		res, err := p.accounts.Codes.CheckCode(c.Request.Context(), verify.VerifyContact, verify.Email, email, formString(data, "code"))
		if err != nil || (res.Subject != "" && res.Subject != user.GetAuthIdentifier()) {
			p.loginFailed(c, key)
			status, msg, _ := codeErrorMessage(err)
			if err == nil || status == http.StatusUnauthorized {
				// 401 would read as "signed out" to clients
				status, msg = http.StatusUnprocessableEntity, "The code is not valid or has expired."
			}
			return apiFail(c, status, msg)
		}
		p.loginSucceeded(c, key)
		if err := p.accounts.MarkEmailVerified(ctx, user); err != nil {
			return apiFail(c, http.StatusServiceUnavailable, "Your email could not be verified right now.")
		}
		return c.JSON(http.StatusOK, map[string]any{"email_verified": true})
	})
}

func socialRefusal(err error) string {
	if err != nil && err.Error() != "" && !errors.Is(err, errNoAccount) {
		var pub interface{ Public() bool }
		if errors.As(err, &pub) && pub.Public() {
			return err.Error()
		}
	}
	return "We couldn't sign you in with that account."
}

// PublicError is an error whose message is safe to show the person (for
// example from SocialUser: "This Google account isn't verified").
type PublicError struct{ Msg string }

func (e *PublicError) Error() string { return e.Msg }

// Public marks the message as safe to show.
func (e *PublicError) Public() bool { return true }

func (p *Panel) mountSignInWebRoutes(r *router.Router) {
	// social: <panel>/auth/<name> -> provider -> <panel>/auth/<name>/callback
	r.GET(p.path+"/auth/:provider", func(c *gcontext.Context) error {
		ctx := NewContext(c, p)
		prov, ok := p.socialProvider(ctx, c.Param("provider"))
		if !ok || prov.Web == nil {
			return c.String(http.StatusNotFound, "404 Not Found")
		}
		p.rememberReturnTo(c)
		return prov.Web.Redirect(c)
	})
	callback := func(c *gcontext.Context) error {
		ctx := NewContext(c, p)
		prov, ok := p.socialProvider(ctx, c.Param("provider"))
		if !ok || prov.Web == nil {
			return c.String(http.StatusNotFound, "404 Not Found")
		}
		profile, err := prov.Web.User(c)
		if err != nil || profile == nil {
			return p.renderLoginScreen(ctx, http.StatusUnauthorized, "Sign-in was cancelled or failed. Please try again.", "")
		}
		user, err := p.accounts.SocialUser(ctx, profile)
		if err != nil || user == nil {
			return p.renderLoginScreen(ctx, http.StatusUnauthorized, socialRefusal(err), "")
		}
		return p.webSignedIn(c, ctx, user)
	}
	r.GET(p.path+"/auth/:provider/callback", callback)
	// Apple posts its callback from appleid.apple.com (a cross-site POST
	// carrying only the state it was given, checked by the provider).
	r.POST(p.path+"/auth/:provider/callback", callback)

	// sign-in link from the email: GET asks, POST signs in (mail scanners
	// open links; a GET must not sign anyone in)
	r.GET(p.path+"/login/link", func(c *gcontext.Context) error {
		ctx := NewContext(c, p)
		if !p.codeSignInAvailable() {
			return c.String(http.StatusNotFound, "404 Not Found")
		}
		res, err := p.accounts.Codes.PeekLink(c.Request.Context(), c.Query("token"))
		if err != nil || res.Purpose != verify.SignIn {
			return p.renderLoginScreen(ctx, http.StatusUnauthorized, "This sign-in link is invalid or has expired. Ask for a new one.", "")
		}
		action := p.path + "/login/link?token=" + url.QueryEscape(c.Query("token"))
		return p.renderCardPage(ctx, http.StatusOK, "Sign in", "", fmt.Sprintf(
			`<p style="font-size: 0.875rem; margin-bottom: 1rem;">Continue as <strong>%s</strong>?</p>
<form method="POST" action="%s">%s<button type="submit" class="btn btn-primary" style="width: 100%%;">Continue</button></form>`,
			html.EscapeString(verify.Mask(res.Channel, res.Address)), html.EscapeString(action), p.csrfHiddenInput(c, "")), false)
	})
	r.POST(p.path+"/login/link", func(c *gcontext.Context) error {
		ctx := NewContext(c, p)
		if !p.codeSignInAvailable() {
			return c.String(http.StatusNotFound, "404 Not Found")
		}
		if !p.formGuard(c) {
			return p.renderLoginScreen(ctx, http.StatusForbidden, "Your session expired. Please try again.", "")
		}
		token := c.Query("token")
		if token == "" {
			token = c.FormValue("token")
		}
		res, err := p.accounts.Codes.CheckLink(c.Request.Context(), token)
		if err != nil || res.Purpose != verify.SignIn {
			return p.renderLoginScreen(ctx, http.StatusUnauthorized, "This sign-in link is invalid or has expired. Ask for a new one.", "")
		}
		user, err := p.userForContact(ctx, res, "")
		if err != nil || user == nil {
			return p.renderLoginScreen(ctx, http.StatusUnauthorized, "This sign-in link is invalid or has expired. Ask for a new one.", "")
		}
		p.markContactVerified(ctx, user, res)
		return p.webSignedIn(c, ctx, user)
	})

	// code sign-in on the web engine: ask for the address, then the code
	r.GET(p.path+"/login/code", func(c *gcontext.Context) error {
		ctx := NewContext(c, p)
		if !p.codeSignInAvailable() {
			return c.String(http.StatusNotFound, "404 Not Found")
		}
		p.rememberReturnTo(c)
		return p.renderCodeStart(ctx, http.StatusOK, "", "")
	})
	r.POST(p.path+"/login/code", func(c *gcontext.Context) error {
		ctx := NewContext(c, p)
		if !p.codeSignInAvailable() {
			return c.String(http.StatusNotFound, "404 Not Found")
		}
		if !p.formGuard(c) {
			return p.renderCodeStart(ctx, http.StatusForbidden, "Your session expired. Please try again.", "")
		}
		address := strings.TrimSpace(c.FormValue("address"))
		ch := verify.Email
		if !strings.Contains(address, "@") {
			ch = verify.SMS
			if !p.codesFor(ch) {
				ch = verify.WhatsApp
			}
		}
		if !p.codesFor(ch) {
			return p.renderCodeStart(ctx, http.StatusUnprocessableEntity, "Codes can't be sent that way here.", address)
		}
		chal, err := p.startSignInCode(c, ctx, ch, address)
		if err != nil {
			status, msg, _ := codeErrorMessage(err)
			return p.renderCodeStart(ctx, status, msg, address)
		}
		return p.renderCodeEntry(ctx, http.StatusOK, "", ch, address, chal.Masked)
	})
	r.POST(p.path+"/login/code/verify", func(c *gcontext.Context) error {
		ctx := NewContext(c, p)
		if !p.codeSignInAvailable() {
			return c.String(http.StatusNotFound, "404 Not Found")
		}
		ch := verify.Channel(c.FormValue("channel"))
		address := c.FormValue("address")
		if !p.formGuard(c) {
			return p.renderCodeStart(ctx, http.StatusForbidden, "Your session expired. Please try again.", address)
		}
		limit := "code:" + strings.ToLower(strings.TrimSpace(address))
		if blocked, wait := p.loginBlocked(c, limit); blocked {
			setRetryAfter(c, wait)
			return p.renderCodeEntry(ctx, statusTooManyRequests, throttleMessage(wait), ch, address, verify.Mask(ch, address))
		}
		res, err := p.accounts.Codes.CheckCode(c.Request.Context(), verify.SignIn, ch, address, c.FormValue("code"))
		if err != nil {
			p.loginFailed(c, limit)
			status, msg, _ := codeErrorMessage(err)
			return p.renderCodeEntry(ctx, status, msg, ch, address, verify.Mask(ch, address))
		}
		user, err := p.userForContact(ctx, res, c.FormValue("name"))
		if err != nil || user == nil {
			return p.renderCodeStart(ctx, http.StatusUnauthorized, "The code is not valid or has expired.", address)
		}
		p.loginSucceeded(c, limit)
		p.markContactVerified(ctx, user, res)
		return p.webSignedIn(c, ctx, user)
	})

	// verification by code on the web engine
	r.POST(p.path+"/email/verify", func(c *gcontext.Context) error {
		ctx, user, err := p.profileUser(c)
		if err != nil {
			return err
		}
		if !p.formGuard(c) || !p.verificationByCode() {
			return p.renderVerifyNotice(ctx, http.StatusForbidden, false)
		}
		key := "verify-code:" + user.GetAuthIdentifier()
		if blocked, wait := p.loginBlocked(c, key); blocked {
			setRetryAfter(c, wait)
			return p.renderVerifyNoticeMsg(ctx, statusTooManyRequests, throttleMessage(wait))
		}
		_, email, _ := p.accounts.Profile(ctx, user)
		res, err := p.accounts.Codes.CheckCode(c.Request.Context(), verify.VerifyContact, verify.Email, email, c.FormValue("code"))
		if err != nil || (res.Subject != "" && res.Subject != user.GetAuthIdentifier()) {
			p.loginFailed(c, key)
			return p.renderVerifyNoticeMsg(ctx, http.StatusUnprocessableEntity, "The code is not valid or has expired.")
		}
		p.loginSucceeded(c, key)
		_ = p.accounts.MarkEmailVerified(ctx, user)
		return c.Redirect(http.StatusSeeOther, p.afterSignIn(c))
	})
}

func (p *Panel) renderCodeStart(ctx *Context, status int, errMsg, address string) error {
	label, typ := "Email address", "email"
	for _, ch := range p.signInChannels() {
		if ch != string(verify.Email) {
			label, typ = "Email or phone number (+94…)", "text"
		}
	}
	body := alertHTML("err", errMsg) + fmt.Sprintf(`<form method="POST" action="%s/login/code">%s%s
<button type="submit" class="btn btn-primary" style="width: 100%%;">Send me a code</button></form>
<p style="text-align: center; margin-top: 1rem; font-size: 0.8125rem;"><a href="%s/login">Sign in with a password</a></p>`,
		p.path, p.csrfHiddenInput(ctx.Context, ""),
		p.field("address", label, typ, address, `required autocomplete="username" autofocus`), p.path)
	return p.renderCardPage(ctx, status, "Sign in with a code", "", body, false)
}

func (p *Panel) renderCodeEntry(ctx *Context, status int, errMsg string, ch verify.Channel, address, masked string) error {
	sent := fmt.Sprintf("We sent a code to %s.", masked)
	if ch == verify.Email {
		sent += " You can also open the link in the email."
	}
	name := ""
	if p.accounts.CreateFromContact != nil {
		name = p.field("name", "Your name (new accounts)", "text", "", `autocomplete="name"`)
	}
	body := alertHTML("err", errMsg) + fmt.Sprintf(`<p style="font-size: 0.875rem; margin-bottom: 1rem;">%s</p>
<form method="POST" action="%s/login/code/verify">%s
<input type="hidden" name="channel" value="%s"><input type="hidden" name="address" value="%s">%s%s
<button type="submit" class="btn btn-primary" style="width: 100%%;">Sign in</button></form>
<p style="text-align: center; margin-top: 1rem; font-size: 0.8125rem;"><a href="%s/login/code">Use a different address</a></p>`,
		html.EscapeString(sent), p.path, p.csrfHiddenInput(ctx.Context, ""),
		html.EscapeString(string(ch)), html.EscapeString(address),
		p.field("code", "Code", "text", "", `required inputmode="numeric" autocomplete="one-time-code" autofocus`), name, p.path)
	return p.renderCardPage(ctx, status, "Enter your code", "", body, false)
}

// socialButtonsHTML lists the social sign-in buttons for the web login page.
func (p *Panel) socialButtonsHTML(ctx *Context) string {
	var sb strings.Builder
	rt := ReturnTo(ctx.Context)
	for _, s := range p.socialProviders(ctx) {
		if s.Web == nil {
			continue
		}
		href := p.path + "/auth/" + s.Name
		if rt != "" {
			href += "?return_to=" + url.QueryEscape(rt)
		}
		fmt.Fprintf(&sb, `<a href="%s" class="btn btn-secondary" style="width: 100%%; margin-bottom: 0.5rem; justify-content: center;">%s</a>`,
			html.EscapeString(href), html.EscapeString(s.label()))
	}
	if p.codeSignInAvailable() {
		href := p.path + "/login/code"
		if rt != "" {
			href += "?return_to=" + url.QueryEscape(rt)
		}
		fmt.Fprintf(&sb, `<a href="%s" class="btn btn-secondary" style="width: 100%%; margin-bottom: 0.5rem; justify-content: center;">Email me a sign-in code</a>`, html.EscapeString(href))
	}
	if sb.Len() == 0 {
		return ""
	}
	return sb.String() + `<p style="text-align: center; font-size: 0.75rem; color: var(--gray-500); margin: 0.75rem 0;">or</p>`
}
