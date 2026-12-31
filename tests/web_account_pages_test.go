package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/auth"
)

// The account pages are pages of the panel: its menu and top bar are there,
// also when a form comes back with an error.
func TestAccountPagesInTheLayout(t *testing.T) {
	a := newAccountApp(t)
	w := newWebClient(t, a.handler)
	if rec := w.do("GET", "/admin/profile/settings", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("guest settings: %d", rec.Code)
	}
	a.signIn(w, "secret-pass")
	inLayout := func(name, page string, want ...string) {
		t.Helper()
		for _, s := range append(want, `id="filament-sidebar"`, `class="filament-topbar"`, `id="gf-account"`) {
			if !strings.Contains(page, s) {
				t.Errorf("%s: no %s", name, s)
			}
		}
	}
	inLayout("profile", w.do("GET", "/admin/profile", nil).Body.String(), `action="/admin/profile/password"`, "Two-factor sign-in")
	inLayout("settings", w.do("GET", "/admin/profile/settings", nil).Body.String(), `data-choose="theme"`, `data-choose="sidebar"`)
	wrong := formPost(w, "/admin/profile", "/admin/profile/password", url.Values{"current_password": {"no"}, "password": {"new-pass-123"}, "password_confirmation": {"new-pass-123"}})
	inLayout("wrong password", readBody(wrong), "The current password is not correct.")
	// what the address of a form's answer shows when it is loaded again
	for _, form := range []string{"/password", "/two-factor/enable", "/two-factor/confirm", "/two-factor/disable", "/two-factor/recovery-codes"} {
		if rec := w.do("GET", "/admin/profile"+form, nil); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/profile" {
			t.Errorf("GET %s: %d %s", form, rec.Code, rec.Header().Get("Location"))
		}
	}
}

func TestAccountMenu(t *testing.T) {
	menu := func(hook func(p *filament.Panel)) string {
		a := newAccountAppWith(t, func(a *accountApp, _ *filament.Accounts) { a.panelHook = hook })
		w := newWebClient(t, a.handler)
		a.signIn(w, "secret-pass")
		page := w.do("GET", "/admin", nil).Body.String()
		_, page, _ = strings.Cut(page, `<div class="filament-user-menu">`)
		page, _, _ = strings.Cut(page, `<main`)
		return page
	}
	plain := menu(nil)
	for _, want := range []string{"ann@example.com", `href="/admin/profile/settings"`, "gf-hub-theme", "Sign out of", `data-dialog="gf-sign-out"`} {
		if !strings.Contains(plain, want) {
			t.Errorf("no %s", want)
		}
	}
	if strings.Contains(plain, "/admin/roles") || strings.Contains(plain, "locale/switch") {
		t.Error("offers roles or languages that the panel does not have")
	}

	store := filament.NewMemoryRoleStore()
	ctx := t.Context()
	_ = store.SaveRole(ctx, filament.RoleDef{Name: "store_boss", Permissions: []string{"*"}})
	_ = store.AddBinding(ctx, filament.RoleBinding{UserID: "ann@example.com", Role: "store_boss", Panel: "*", Tenant: "*"})
	full := menu(func(p *filament.Panel) {
		p.Roles(store)
		p.UserMenu(func(m *filament.UserMenu) {
			m.Item("My own account link", "/profile")
			m.Item("My <signature>", "/signature").Icon("pencil").Color("warning")
		}).Tenancy(&filament.TenantConfig{Enabled: true, TenantLoader: func(*filament.Context) ([]filament.Tenant, error) {
			return []filament.Tenant{&filament.TenantItem{Key: "a", Name: "Shop A"}, &filament.TenantItem{Key: "b", Name: "Shop B"}}, nil
		}})
	})
	for _, want := range []string{`href="/admin/roles"`, "Store boss", "My &lt;signature&gt;", `href="/admin/signature"`, "gf-tint-warning", "tenant=b", "Shop B"} {
		if !strings.Contains(full, want) {
			t.Errorf("no %s", want)
		}
	}
	if n := strings.Count(full, `href="/admin/profile"`); n != 1 {
		t.Errorf("Your account is there %d times", n)
	}
}

// Without passwords, a code turns two-factor off.
func TestTwoFactorOffWithoutPasswords(t *testing.T) {
	a := newAccountAppWith(t, func(a *accountApp, acc *filament.Accounts) { acc.PasswordHash, acc.UpdatePassword = nil, nil })
	w := newWebClient(t, a.handler)
	a.signIn(w, "secret-pass")
	secret, _ := auth.NewTOTPManager().GenerateSecret()
	a.users["ann@example.com"].secret = secret
	page := w.do("GET", "/admin/profile", nil).Body.String()
	if !strings.Contains(page, `id="account-two-factor-off-code"`) || strings.Contains(page, "Change password") {
		t.Fatal("no field for the code, or a password form without passwords")
	}
	code, _ := auth.NewTOTPManager().GenerateCode(secret)
	if r := formPost(w, "/admin/profile", "/admin/profile/two-factor/disable", url.Values{"code": {code}}); r.StatusCode != http.StatusSeeOther || a.users["ann@example.com"].secret != "" {
		t.Fatalf("turn off: %d", r.StatusCode)
	}
}
