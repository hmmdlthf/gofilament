package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/auth/oauth"
	"github.com/golaravel/golaravel/pkg/auth/verify"
	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/hash"
)

// outbox keeps the codes and links the broker "sends".
type outbox struct {
	mu   sync.Mutex
	sent []*verify.Delivery
}

func (o *outbox) Send(_ context.Context, d *verify.Delivery) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	cp := *d
	o.sent = append(o.sent, &cp)
	return nil
}

func (o *outbox) last() *verify.Delivery {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.sent) == 0 {
		return nil
	}
	return o.sent[len(o.sent)-1]
}

func (o *outbox) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.sent)
}

// fakeProvider is a social provider: Redirect goes to its callback, and
// User returns profile (or err).
type fakeProvider struct {
	profile *oauth.User
	err     error
}

func (f *fakeProvider) Name() string { return "fake" }
func (f *fakeProvider) Redirect(c *gcontext.Context) error {
	return c.Redirect(http.StatusFound, "/admin/auth/fake/callback?code=x&state=y")
}
func (f *fakeProvider) GetAuthURL(string) string                    { return "" }
func (f *fakeProvider) User(*gcontext.Context) (*oauth.User, error) { return f.profile, f.err }
func (f *fakeProvider) UserFromToken(string) (*oauth.User, error)   { return f.profile, f.err }
func (f *fakeProvider) RefreshToken(string) (*oauth.Token, error)   { return nil, nil }
func (f *fakeProvider) Scopes(...string) oauth.Provider             { return f }
func (f *fakeProvider) With(map[string]string) oauth.Provider       { return f }
func (f *fakeProvider) Stateless() oauth.Provider                   { return f }
func (f *fakeProvider) WithPKCE() oauth.Provider                    { return f }
func (f *fakeProvider) SetHTTPClient(*http.Client) oauth.Provider   { return f }

type shopApp struct {
	t       *testing.T
	users   map[string]*account // by email
	phones  map[string]string   // phone -> email
	mail    *outbox
	sms     *outbox
	social  *fakeProvider
	panel   *filament.Panel
	handler http.Handler
}

func newShopApp(t *testing.T, policy filament.VerificationPolicy) *shopApp {
	return newShopAppWith(t, policy, true)
}

func newShopAppWith(t *testing.T, policy filament.VerificationPolicy, signup bool) *shopApp {
	t.Helper()
	h, _ := hash.Make("secret-pass")
	a := &shopApp{t: t,
		users:  map[string]*account{"ann@example.com": {name: "Ann", email: "ann@example.com", pwHash: h, verified: true}},
		phones: map[string]string{"+94771234567": "ann@example.com"},
		mail:   &outbox{}, sms: &outbox{},
		social: &fakeProvider{},
	}
	user := func(id string) (auth.Authenticatable, error) {
		if _, ok := a.users[id]; ok {
			return &filament.PanelUser{ID: id, Login: id}, nil
		}
		return nil, errors.New("not found")
	}
	acct := func(u auth.Authenticatable) *account { return a.users[u.GetAuthIdentifier()] }
	broker := verify.New(verify.Options{Secret: "shop-secret"}).Sender(verify.Email, a.mail).Sender(verify.SMS, a.sms)
	accounts := filament.Accounts{
		Profile: func(ctx *filament.Context, u auth.Authenticatable) (string, string, error) {
			return acct(u).name, acct(u).email, nil
		},
		EmailVerified:     func(ctx *filament.Context, u auth.Authenticatable) (bool, error) { return acct(u).verified, nil },
		MarkEmailVerified: func(ctx *filament.Context, u auth.Authenticatable) error { acct(u).verified = true; return nil },
		Register: func(ctx *filament.Context, name, email, h string) (auth.Authenticatable, error) {
			a.users[email] = &account{name: name, email: email, pwHash: h}
			return user(email)
		},
		Verification: policy,
		Codes:        broker,
		FindByContact: func(ctx *filament.Context, ch verify.Channel, address string) (auth.Authenticatable, error) {
			if ch == verify.Email {
				return user(address)
			}
			if email, ok := a.phones[address]; ok {
				return user(email)
			}
			return nil, errors.New("not found")
		},
		CreateFromContact: func(ctx *filament.Context, ch verify.Channel, address, name string) (auth.Authenticatable, error) {
			email := address
			if ch != verify.Email {
				email = address + "@phone.test"
				a.phones[address] = email
			}
			a.users[email] = &account{name: name, email: email, verified: ch == verify.Email}
			return user(email)
		},
		SignInUser: func(ctx *filament.Context, u auth.Authenticatable) (string, error) {
			return "tok-" + u.GetAuthIdentifier(), nil
		},
		Social: func(ctx *filament.Context) []filament.SocialProvider {
			return []filament.SocialProvider{{Name: "fake", Label: "Continue with Fake", Web: a.social,
				IDToken: func(_ context.Context, tok, nonce string) (*oauth.User, error) {
					if tok != "good-id-token" || nonce != "n1" {
						return nil, errors.New("bad token")
					}
					return &oauth.User{ID: "f-1", Email: "ann@example.com", EmailVerified: true}, nil
				}}}
		},
		SocialUser: func(ctx *filament.Context, p *oauth.User) (auth.Authenticatable, error) {
			if !p.EmailVerified {
				return nil, &filament.PublicError{Msg: "That account's email isn't verified."}
			}
			if _, ok := a.users[p.Email]; !ok {
				a.users[p.Email] = &account{name: p.Name, email: p.Email, verified: true}
			}
			return user(p.Email)
		},
	}
	if !signup {
		accounts.CreateFromContact = nil
	}
	app := golaravel.New()
	a.panel = filament.NewPanel("admin").Path("/admin").Login().Registration().LoginThrottle(0, 0).
		AuthValidator(func(ctx *filament.Context, login, pw string) (auth.Authenticatable, string, error) {
			if u, ok := a.users[login]; ok && hash.Check(pw, u.pwHash) {
				return &filament.PanelUser{ID: login, Login: login}, "tok-" + login, nil
			}
			return nil, "", errors.New("bad credentials")
		}).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			if id, ok := strings.CutPrefix(token, "tok-"); ok {
				return user(id)
			}
			return nil, errors.New("bad token")
		}).
		Accounts(accounts).
		ShareSession("/").
		Layout(filament.LayoutStorefront).
		StorefrontUsing(func(ctx *filament.Context) *filament.StorefrontNav {
			return &filament.StorefrontNav{HomeURL: "/shop", CartURL: "/shop/cart", CartCount: 2,
				Links: []filament.NavLink{{Label: "Tools", URL: "/shop/category/tools"}}}
		})
	if err := a.panel.Register(app); err != nil {
		t.Fatal(err)
	}
	// a sibling site that asks the panel who is signed in
	app.Router.GET("/shop/whoami", func(c *gcontext.Context) error {
		if u := a.panel.UserFromRequest(c); u != nil {
			return c.String(200, "%s", u.GetAuthIdentifier())
		}
		return c.String(200, "guest")
	})
	a.handler = app
	return a
}

// call sends a JSON API request from the browser w (its cookies and
// Sec-Fetch-Site) with an optional bearer token.
func (a *shopApp) call(w *webClient, method, path, token string, body map[string]any) (int, map[string]any) {
	a.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "http://example.com/admin/api"+path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if w != nil {
		for _, c := range w.cookies {
			req.AddCookie(c)
		}
		if w.fetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", w.fetchSite)
		}
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	if w != nil {
		for _, c := range rec.Result().Cookies() {
			if c.MaxAge < 0 {
				delete(w.cookies, c.Name)
			} else {
				w.cookies[c.Name] = c
			}
		}
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestSignInOptionsInBoot(t *testing.T) {
	a := newShopApp(t, filament.VerifySoft)
	_, boot := a.call(nil, "GET", "/boot", "", nil)
	si := boot["auth"].(map[string]any)["sign_in"].(map[string]any)
	if si["code"] != true || si["code_signup"] != true || si["verification"] != "soft" || si["verify_code"] != true || si["share_session"] != true {
		t.Fatalf("sign_in = %v", si)
	}
	if ch := si["channels"].([]any); len(ch) != 2 || ch[0] != "email" || ch[1] != "sms" {
		t.Fatalf("channels = %v", ch)
	}
	social := si["social"].([]any)[0].(map[string]any)
	if social["name"] != "fake" || social["native"] != true || social["url"] != "/admin/auth/fake" {
		t.Fatalf("social = %v", social)
	}
	if boot["layout"] != "storefront" || boot["storefront"].(map[string]any)["cart_url"] != "/shop/cart" {
		t.Fatalf("layout = %v %v", boot["layout"], boot["storefront"])
	}
}

func TestAPICodeSignIn(t *testing.T) {
	a := newShopApp(t, filament.VerifySoft)
	code, out := a.call(nil, "POST", "/login/code", "", map[string]any{"channel": "email", "address": "Ann@Example.com"})
	if code != 200 || out["status"] != "code_sent" || out["masked"] != "a•••@example.com" {
		t.Fatalf("start: %d %v", code, out)
	}
	d := a.mail.last()
	if d == nil || !strings.Contains(d.Link, "/admin/login/link?token=") {
		t.Fatalf("delivery = %+v", d)
	}
	if code, _ := a.call(nil, "POST", "/login/code/verify", "", map[string]any{"channel": "email", "address": "ann@example.com", "code": "000000"}); code != http.StatusUnauthorized && d.Code != "000000" {
		t.Fatalf("wrong code: %d", code)
	}
	code, out = a.call(nil, "POST", "/login/code/verify", "", map[string]any{"channel": "email", "address": "ann@example.com", "code": d.Code})
	if code != 200 || out["token"] != "tok-ann@example.com" {
		t.Fatalf("verify: %d %v", code, out)
	}
	// the code is used up
	if code, _ := a.call(nil, "POST", "/login/code/verify", "", map[string]any{"channel": "email", "address": "ann@example.com", "code": d.Code}); code != http.StatusUnauthorized {
		t.Fatalf("replay: %d", code)
	}

	// SMS to a new number signs up (CreateFromContact)
	if code, out := a.call(nil, "POST", "/login/code", "", map[string]any{"channel": "sms", "address": "+94 71 555 0000"}); code != 200 {
		t.Fatalf("sms start: %d %v", code, out)
	}
	sms := a.sms.last()
	code, out = a.call(nil, "POST", "/login/code/verify", "", map[string]any{"channel": "sms", "address": "+94715550000", "code": sms.Code, "name": "New Person"})
	if code != 200 || out["token"] != "tok-+94715550000@phone.test" || a.users["+94715550000@phone.test"].name != "New Person" {
		t.Fatalf("sms sign-up: %d %v", code, out)
	}
	// a local number is refused, a channel without a sender too
	if code, _ := a.call(nil, "POST", "/login/code", "", map[string]any{"channel": "sms", "address": "0771234567"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("local number: %d", code)
	}
	if code, _ := a.call(nil, "POST", "/login/code", "", map[string]any{"channel": "whatsapp", "address": "+94771234567"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("no whatsapp sender: %d", code)
	}
	// asking again at once is throttled
	if code, out := a.call(nil, "POST", "/login/code", "", map[string]any{"channel": "email", "address": "ann@example.com"}); code != 200 {
		t.Fatalf("second start: %d %v", code, out)
	}
	if code, out := a.call(nil, "POST", "/login/code", "", map[string]any{"channel": "email", "address": "ann@example.com"}); code != http.StatusTooManyRequests || out["retry_at"] == nil {
		t.Fatalf("throttle: %d %v", code, out)
	}
}

func TestCodeSignInUnknownAddressSendsNothing(t *testing.T) {
	// without CreateFromContact an unknown address gets the same reply but no message
	b := newShopAppWith(t, filament.VerifySoft, false)
	code, out := b.call(nil, "POST", "/login/code", "", map[string]any{"channel": "email", "address": "nobody@example.com"})
	if code != 200 || out["status"] != "code_sent" || b.mail.count() != 0 {
		t.Fatalf("unknown address: %d %v sent=%d", code, out, b.mail.count())
	}
}

func TestEmailVerificationByCode(t *testing.T) {
	for _, policy := range []filament.VerificationPolicy{filament.VerifySoft, filament.VerifyRequired} {
		a := newShopApp(t, policy)
		code, out := a.call(nil, "POST", "/register", "", map[string]any{"name": "Bo", "email": "bo@example.com", "password": "long-password", "password_confirmation": "long-password"})
		if code != http.StatusCreated || out["email_verified"] != false {
			t.Fatalf("%s register: %d %v", policy, code, out)
		}
		tok := out["token"].(string)
		schema, _ := a.call(nil, "GET", "/schema", tok, nil)
		if policy == filament.VerifySoft && schema != 200 {
			t.Fatalf("soft: schema before verifying = %d", schema)
		}
		if policy == filament.VerifyRequired && schema != http.StatusForbidden {
			t.Fatalf("required: schema before verifying = %d", schema)
		}
		// the code went out at sign-up; asking again at once is throttled
		if code, out := a.call(nil, "POST", "/email/verification-notification", tok, nil); code != http.StatusTooManyRequests || out["retry_at"] == nil {
			t.Fatalf("resend at once: %d %v", code, out)
		}
		d := a.mail.last()
		if d == nil || d.Purpose != verify.VerifyContact || !strings.Contains(d.Link, "/admin/email/verify/confirm?token=") {
			t.Fatalf("verification delivery = %+v", d)
		}
		if code, _ := a.call(nil, "POST", "/email/verify", tok, map[string]any{"code": "12"}); code != http.StatusUnprocessableEntity {
			t.Fatalf("wrong code: %d", code)
		}
		if code, out := a.call(nil, "POST", "/email/verify", tok, map[string]any{"code": d.Code}); code != 200 || out["email_verified"] != true || !a.users["bo@example.com"].verified {
			t.Fatalf("verify: %d %v", code, out)
		}
		if code, _ := a.call(nil, "GET", "/schema", tok, nil); code != 200 {
			t.Fatalf("schema after verifying: %d", code)
		}
	}
}

func TestVerificationLinkFromCodesEmail(t *testing.T) {
	a := newShopApp(t, filament.VerifyRequired)
	_, out := a.call(nil, "POST", "/register", "", map[string]any{"name": "Cy", "email": "cy@example.com", "password": "long-password", "password_confirmation": "long-password"})
	if out["token"] == nil {
		t.Fatalf("register: %v", out)
	}
	link, _ := url.Parse(a.mail.last().Link)
	w := newWebClient(t, a.handler)
	if rec := w.do("GET", link.RequestURI(), nil); rec.Code != 200 || !a.users["cy@example.com"].verified {
		t.Fatalf("link: %d", rec.Code)
	}
	if rec := w.do("GET", link.RequestURI(), nil); rec.Code != http.StatusForbidden {
		t.Fatalf("link reused: %d", rec.Code)
	}
}

func TestMagicLinkAsksBeforeSigningIn(t *testing.T) {
	a := newShopApp(t, filament.VerifySoft)
	a.call(nil, "POST", "/login/code", "", map[string]any{"channel": "email", "address": "ann@example.com"})
	link, _ := url.Parse(a.mail.last().Link)
	w := newWebClient(t, a.handler)
	page := w.do("GET", link.RequestURI(), nil)
	if page.Code != 200 || !strings.Contains(page.Body.String(), "a•••@example.com") {
		t.Fatalf("peek page: %d", page.Code)
	}
	if body := w.do("GET", "/shop/whoami", nil).Body.String(); body != "guest" {
		t.Fatalf("GET signed in: %s", body)
	}
	tok := w.csrfFrom(page.Body.String())
	rec := w.do("POST", link.RequestURI(), url.Values{"_token": {tok}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body.String())
	}
	if body := w.do("GET", "/shop/whoami", nil).Body.String(); body != "ann@example.com" {
		t.Fatalf("after link: %s", body)
	}
}

func TestSocialSignInWebAndNative(t *testing.T) {
	a := newShopApp(t, filament.VerifySoft)
	w := newWebClient(t, a.handler)
	if !strings.Contains(w.do("GET", "/admin/login", nil).Body.String(), "Continue with Fake") {
		t.Fatal("login page has no social button")
	}

	// unverified provider email: refused with the app's message
	a.social.profile = &oauth.User{ID: "x", Email: "eve@example.com"}
	w.do("GET", "/admin/auth/fake?return_to=/shop/checkout", nil)
	rec := w.do("GET", "/admin/auth/fake/callback?code=x&state=y", nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "isn&#39;t verified") {
		t.Fatalf("unverified: %d %s", rec.Code, rec.Body.String())
	}

	// verified: signed in, back to return_to, session visible to /shop
	a.social.profile = &oauth.User{ID: "x", Email: "dee@example.com", Name: "Dee", EmailVerified: true}
	w.do("GET", "/admin/auth/fake?return_to=/shop/checkout", nil)
	rec = w.do("GET", "/admin/auth/fake/callback?code=x&state=y", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/shop/checkout" {
		t.Fatalf("callback: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if body := w.do("GET", "/shop/whoami", nil).Body.String(); body != "dee@example.com" {
		t.Fatalf("shop sees: %s", body)
	}

	// native app: an ID token
	if code, _ := a.call(nil, "POST", "/login/social", "", map[string]any{"provider": "fake", "id_token": "forged", "nonce": "n1"}); code != http.StatusUnauthorized {
		t.Fatalf("forged token: %d", code)
	}
	code, out := a.call(nil, "POST", "/login/social", "", map[string]any{"provider": "fake", "id_token": "good-id-token", "nonce": "n1"})
	if code != 200 || out["token"] != "tok-ann@example.com" {
		t.Fatalf("native: %d %v", code, out)
	}
	if code, _ := a.call(nil, "POST", "/login/social", "", map[string]any{"provider": "nope", "id_token": "x"}); code != http.StatusNotFound {
		t.Fatalf("unknown provider: %d", code)
	}
}

func TestSharedSessionWithFlutterClient(t *testing.T) {
	a := newShopApp(t, filament.VerifySoft)
	w := newWebClient(t, a.handler)

	// Flutter signed in with a token: it signs the browser session in
	if code, _ := a.call(w, "POST", "/session", "tok-ann@example.com", nil); code != 200 {
		t.Fatalf("session: %d", code)
	}
	ck := w.cookies["filament_admin_session"]
	if ck == nil {
		for name, c := range w.cookies {
			if strings.HasSuffix(name, "_session") {
				ck = c
			}
		}
	}
	if ck == nil || ck.Path != "/" || !ck.HttpOnly {
		t.Fatalf("session cookie = %+v", ck)
	}
	if body := w.do("GET", "/shop/whoami", nil).Body.String(); body != "ann@example.com" {
		t.Fatalf("shop sees: %s", body)
	}

	// a fresh Flutter load picks the session up
	code, out := a.call(w, "POST", "/session/token", "", nil)
	if code != 200 || out["token"] != "tok-ann@example.com" {
		t.Fatalf("token from cookie: %d %v", code, out)
	}
	// never for another site
	cross := &webClient{t: t, app: a.handler, cookies: w.cookies, fetchSite: "cross-site"}
	if code, _ := a.call(cross, "POST", "/session/token", "", nil); code != http.StatusNotFound {
		t.Fatalf("cross-site token: %d", code)
	}
	if code, _ := a.call(cross, "POST", "/session", "tok-ann@example.com", nil); code != http.StatusForbidden {
		t.Fatalf("cross-site session: %d", code)
	}

	// signing out in Flutter signs the shop out too
	a.call(w, "POST", "/logout", "tok-ann@example.com", nil)
	if body := w.do("GET", "/shop/whoami", nil).Body.String(); body != "guest" {
		t.Fatalf("after logout shop sees: %s", body)
	}
}

func TestReturnToOnlyLocal(t *testing.T) {
	a := newShopApp(t, filament.VerifySoft)
	w := newWebClient(t, a.handler)
	for rt, want := range map[string]string{
		"/shop/cart?x=1":       "/shop/cart?x=1",
		"//evil.example/x":     "/admin",
		"https://evil.example": "/admin",
		"/\\evil.example":      "/admin",
	} {
		page := w.do("GET", "/admin/login?return_to="+url.QueryEscape(rt), nil).Body.String()
		rec := w.do("POST", "/admin/login?return_to="+url.QueryEscape(rt), url.Values{"_token": {w.csrfFrom(page)},
			"email": {"ann@example.com"}, "password": {"secret-pass"}})
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
			t.Errorf("return_to %q: %d %q", rt, rec.Code, rec.Header().Get("Location"))
		}
		w = newWebClient(t, a.handler)
	}
	if got := a.panel.LoginURL("//evil"); got != "/admin/login" {
		t.Fatalf("LoginURL = %s", got)
	}
	if got := a.panel.LoginURL("/shop/checkout"); got != "/admin/login?return_to=%2Fshop%2Fcheckout" {
		t.Fatalf("LoginURL = %s", got)
	}
}
