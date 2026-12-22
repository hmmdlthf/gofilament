package tests

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/ratelimit"
)

// newTwoFactorApp has Ann with two-factor on; *down makes the lookup of
// her secret fail, as during a database outage.
func newTwoFactorApp(t *testing.T) (a *accountApp, secret string, down *bool) {
	down = new(bool)
	a = newAccountAppWith(t, func(a *accountApp, acc *filament.Accounts) {
		lookup := acc.TwoFactorSecret
		acc.TwoFactorSecret = func(ctx *filament.Context, u auth.Authenticatable) (string, error) {
			if *down {
				return "", errors.New("database is down")
			}
			return lookup(ctx, u)
		}
	})
	secret, _ = auth.NewTOTPManager().GenerateSecret()
	a.users["ann@example.com"].secret = secret
	return a, secret, down
}

var annLogin = map[string]any{"username": "ann@example.com", "password": "secret-pass"}

func TestAPILoginRefusedWhenTwoFactorLookupFails(t *testing.T) {
	a, secret, down := newTwoFactorApp(t)
	_, login := a.api("POST", "/login", "", annLogin)
	*down = true
	if code, out := a.api("POST", "/login", "", annLogin); code != http.StatusServiceUnavailable || out["token"] != nil {
		t.Fatalf("login: %d %v", code, out)
	}
	// The second step says it cannot check the code, and keeps the challenge.
	otp, _ := auth.NewTOTPManager().GenerateCode(secret)
	step := map[string]any{"challenge": login["challenge"], "code": otp}
	if code, out := a.api("POST", "/login/two-factor", "", step); code != http.StatusServiceUnavailable || out["token"] != nil {
		t.Fatalf("second step: %d %v", code, out)
	}
	*down = false
	if code, out := a.api("POST", "/login/two-factor", "", step); code != 200 || out["token"] == nil {
		t.Fatalf("second step after recovery: %d %v", code, out)
	}
}

func TestWebLoginRefusedWhenTwoFactorLookupFails(t *testing.T) {
	a, secret, down := newTwoFactorApp(t)
	pending := newWebClient(t, a.handler)
	a.signIn(pending, "secret-pass")
	*down = true
	w := newWebClient(t, a.handler)
	if r := a.signIn(w, "secret-pass"); r.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("login: %d", r.StatusCode)
	}
	if rec := w.do("GET", "/admin", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("signed in without the second step: %d", rec.Code)
	}
	otp, _ := auth.NewTOTPManager().GenerateCode(secret)
	if r := formPost(pending, "/admin/two-factor-challenge", "/admin/two-factor-challenge", url.Values{"code": {otp}}); r.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second step: %d", r.StatusCode)
	}
}

func TestAccountScreensWhenTwoFactorLookupFails(t *testing.T) {
	a, _, down := newTwoFactorApp(t)
	a.users["ann@example.com"].secret = ""
	w := newWebClient(t, a.handler)
	a.signIn(w, "secret-pass")
	*down = true
	tok := "tok-ann@example.com"
	// Nothing claims two-factor is off.
	if code, out := a.api("GET", "/account", tok, nil); code != 200 || out["two_factor_enabled"] != nil {
		t.Fatalf("account: %d %v", code, out)
	}
	if page := w.do("GET", "/admin/profile", nil).Body.String(); strings.Contains(page, "two-factor/enable") {
		t.Fatal("the profile offers to set two-factor up")
	}
	pw := map[string]any{"current_password": "secret-pass"}
	if code, _ := a.api("POST", "/account/two-factor/recovery-codes", tok, pw); code != http.StatusServiceUnavailable {
		t.Fatalf("recovery codes: %d", code)
	}
	if r := formPost(w, "/admin/profile", "/admin/profile/two-factor/recovery-codes", url.Values{"current_password": {"secret-pass"}}); r.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("web recovery codes: %d", r.StatusCode)
	}
	if code, _ := a.api("POST", "/account/two-factor/disable", tok, map[string]any{"code": "123456"}); code != http.StatusServiceUnavailable {
		t.Fatalf("disable with a code: %d", code)
	}
	if r := formPost(w, "/admin/profile", "/admin/profile/two-factor/disable", url.Values{"code": {"123456"}}); r.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("web disable with a code: %d", r.StatusCode)
	}
}

func TestMCPSignInRefusedWhenTwoFactorLookupFails(t *testing.T) {
	down := false
	var e *mcpEnv
	e = newMCPEnv(t, filament.MCPRateLimit{}, func(p *filament.Panel, _ *filament.BaseResource[*mcpItem]) {
		p.Accounts(filament.Accounts{
			TwoFactorSecret: func(_ *filament.Context, u auth.Authenticatable) (string, error) {
				if down {
					return "", errors.New("database is down")
				}
				return e.totpSec[u.GetAuthIdentifier()], nil
			},
			SaveTwoFactorSecret: func(*filament.Context, auth.Authenticatable, string) error { return nil },
			RecoveryCodes: func(_ *filament.Context, u auth.Authenticatable) ([]string, error) {
				return e.recovery[u.GetAuthIdentifier()], nil
			},
			SaveRecoveryCodes: func(*filament.Context, auth.Authenticatable, []string) error { return nil },
		})
	})
	body, _ := json.Marshal(map[string]any{"client_name": "TestAI", "redirect_uris": []string{"https://ai.example/cb"}})
	res, err := http.Post(e.base+"/app/oauth/register", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	var reg map[string]any
	_ = json.NewDecoder(res.Body).Decode(&reg)
	res.Body.Close()
	sum := sha256.Sum256([]byte(strings.Repeat("v", 60)))
	authURL := e.base + "/app/oauth/authorize?" + url.Values{"client_id": {reg["client_id"].(string)}, "redirect_uri": {"https://ai.example/cb"},
		"response_type": {"code"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}.Encode()

	b := e.browser()
	res, _ = b.Get(authURL)
	token := match(t, reToken, mcpBody(t, res))
	password := url.Values{"_token": {token}, "mcp_step": {"password"}, "identifier": {"carol"}, "password": {"pw-carol"}}
	res, _ = b.PostForm(authURL, password)
	pending := match(t, rePendingField, mcpBody(t, res))

	down = true
	res, _ = b.PostForm(authURL, password)
	if page := mcpBody(t, res); res.StatusCode != http.StatusServiceUnavailable || strings.Contains(page, "Connect TestAI?") {
		t.Fatalf("password step: %d %.300s", res.StatusCode, page)
	}
	res, _ = b.PostForm(authURL, url.Values{"_token": {token}, "mcp_step": {"code"}, "pending": {pending}, "code": {e.recovery["carol-plain"][0]}})
	if mcpBody(t, res); res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("code step: %d", res.StatusCode)
	}
}

// brokenStore is a rate limit store that fails to write and, unless
// readable, to read.
type brokenStore struct{ readable bool }

func (s brokenStore) Hit(string, int, time.Duration) (ratelimit.Result, error) {
	return ratelimit.Result{}, errors.New("store is down")
}
func (s brokenStore) Status(string, int, time.Duration) (ratelimit.Result, error) {
	if s.readable {
		return ratelimit.Result{Allowed: true}, nil
	}
	return ratelimit.Result{}, errors.New("store is down")
}
func (s brokenStore) Reset(string) error { return errors.New("store is down") }
func (s brokenStore) Clear() error       { return errors.New("store is down") }

func TestLoginThrottledWhenRateLimitStoreFails(t *testing.T) {
	t.Cleanup(func() { ratelimit.SetStore(ratelimit.NewMemoryStore()) })
	for name, store := range map[string]brokenStore{"down": {}, "read-only": {readable: true}} {
		t.Run(name, func(t *testing.T) {
			ratelimit.SetStore(store)
			a := newAccountAppWith(t, nil)
			id := name + "@example.com"
			a.users[id] = a.users["ann@example.com"]
			try := func(pw string) int {
				code, _ := a.api("POST", "/login", "", map[string]any{"username": id, "password": pw})
				return code
			}
			for i := range 4 {
				if code := try("wrong"); code != http.StatusUnauthorized {
					t.Fatalf("attempt %d: %d", i+1, code)
				}
			}
			if code := try("secret-pass"); code != 200 { // also forgets the failures
				t.Fatalf("right password: %d", code)
			}
			for i := range 5 {
				if code := try("wrong"); code != http.StatusUnauthorized {
					t.Fatalf("attempt %d after signing in: %d", i+1, code)
				}
			}
			if code := try("secret-pass"); code != http.StatusTooManyRequests {
				t.Fatalf("after 5 failures: %d, want 429", code)
			}
		})
	}
}
