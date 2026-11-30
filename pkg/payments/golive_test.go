package payments_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/payments"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/payment"
	"github.com/golaravel/golaravel/pkg/payment/gateways"
	"github.com/golaravel/golaravel/pkg/privacy"
	"github.com/golaravel/golaravel/pkg/session"
)

func TestGatewayKeySetsAndGoLive(t *testing.T) {
	stripeAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"balance"}`))
	}))
	defer stripeAPI.Close()
	app, m := newApp(t)
	ctx := context.Background()
	code, out := call(t, app, "POST", "payment-gateways", map[string]any{
		"driver": "stripe", "id": "stripe", "name": "Card", "mode": "test", "enabled": true,
		"stripe__test__secret_key": "sk_test_1", "stripe__test__webhook_secret": "whsec_t",
	})
	if code >= 300 {
		t.Fatalf("create with sandbox keys only: %d %v", code, out)
	}
	// a test key in the live set is refused
	if code, out = call(t, app, "PUT", "payment-gateways/stripe", map[string]any{"driver": "stripe", "stripe__live__secret_key": "sk_test_oops"}); code != 422 {
		t.Fatalf("test key in the live set: %d %v", code, out)
	}
	code, out = call(t, app, "PUT", "payment-gateways/stripe", map[string]any{"driver": "stripe",
		"stripe__live__secret_key": "sk_live_1", "stripe__live__webhook_secret": "whsec_l", "stripe__live__api_base": stripeAPI.URL})
	if code >= 300 {
		t.Fatalf("add live keys: %d %v", code, out)
	}
	g, _ := m.GatewayConfig(ctx, "stripe")
	if g.Mode != payment.ModeTest || g.ModeSettings[payment.ModeLive]["secret_key"] != payment.MaskedValue ||
		g.ModeSettings[payment.ModeTest]["secret_key"] != payment.MaskedValue {
		t.Fatalf("both sets should be saved: %+v", g)
	}
	_, out = call(t, app, "GET", "payment-gateways/stripe", nil)
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "sk_live_1") || strings.Contains(string(raw), "sk_test_1") {
		t.Fatalf("a secret came back: %s", raw)
	}

	// not ready: the switch and the form both refuse, saying what is missing
	code, out = call(t, app, "POST", "payment-gateways/stripe/actions/switch_live", nil)
	if code == 200 || !strings.Contains(strings.ToLower(jsonOf(out)), "sandbox payment") {
		t.Fatalf("switch before the checklist: %d %v", code, out)
	}
	if code, out = call(t, app, "PUT", "payment-gateways/stripe", map[string]any{"mode": "live"}); code != 422 || jsonOf(out) == "" ||
		!strings.Contains(jsonOf(out), "mode") {
		t.Fatalf("form switch before the checklist: %d %v", code, out)
	}
	code, out = call(t, app, "POST", "payment-gateways/stripe/actions/go_live_checklist", nil)
	if code == 200 || !strings.Contains(jsonOf(out), "Webhook received") {
		t.Fatalf("checklist: %d %v", code, out)
	}

	// skip what a unit test can't do, with who and why
	for _, check := range []string{payment.CheckWebhook, payment.CheckSandboxPayment, payment.CheckSandboxRefund, payment.CheckHTTPS} {
		if code, out = call(t, app, "POST", "payment-gateways/stripe/actions/skip_check",
			map[string]any{"check": check, "reason": "unit test"}); code != 200 {
			t.Fatalf("skip %s: %d %v", check, code, out)
		}
	}
	if code, out = call(t, app, "POST", "payment-gateways/stripe/actions/go_live_checklist", nil); code != 200 {
		t.Fatalf("checklist after skipping: %d %v", code, out)
	}
	if code, out = call(t, app, "POST", "payment-gateways/stripe/actions/switch_live", nil); code != 200 {
		t.Fatalf("switch to live: %d %v", code, out)
	}
	if g, _ = m.GatewayConfig(ctx, "stripe"); g.Mode != payment.ModeLive {
		t.Fatalf("mode %s", g.Mode)
	}
	if code, out = call(t, app, "POST", "payment-gateways/stripe/actions/switch_test", nil); code != 200 {
		t.Fatalf("back to sandbox: %d %v", code, out)
	}
	if g, _ = m.GatewayConfig(ctx, "stripe"); g.Mode != payment.ModeTest || g.ModeSettings[payment.ModeTest]["secret_key"] == "" {
		t.Fatalf("back in the sandbox with its keys: %+v", g)
	}
}

func TestClearTestDataAction(t *testing.T) {
	app, m := newApp(t)
	ctx := context.Background()
	_ = m.SaveGateway(ctx, &payment.GatewayConfig{ID: "test", Driver: "test", Name: "Test card", Enabled: true,
		Settings: map[string]string{"signing_secret": "s"}})
	p, _ := m.Checkout(ctx, "test", payment.CheckoutRequest{Reference: "T", Amount: 100, Currency: "USD"})
	if code, out := call(t, app, "GET", "payment-gateways", nil); code != 200 {
		t.Fatalf("list %d %v", code, out)
	}
	if code, out := call(t, app, "POST", "payment-gateways/test/actions/clear_test_data", nil); code != 200 {
		t.Fatalf("clear: %d %v", code, out)
	}
	if _, err := m.Payment(ctx, p.ID); err == nil {
		t.Fatal("the test payment is still there")
	}
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// tenantApp is a tenant panel (tenant from X-Tenant-ID) and a central panel
// with the platform's gateways and a support view of every tenant.
func tenantApp(t *testing.T) (http.Handler, *payment.Manager) {
	t.Helper()
	reg := payment.NewRegistry()
	gateways.Register(reg)
	m := payment.NewManager(payment.Options{BaseURL: "https://platform.test", Registry: reg, Tenancy: true,
		Encrypter: session.NewEncrypter("k")})
	user := func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
		return &filament.PanelUser{ID: "1", Login: "a"}, nil
	}
	shop := filament.NewPanel("shop").Path("/shop").TokenValidator(user).
		Tenancy(&filament.TenantConfig{CanAccessTenant: func(*filament.Context, string) bool { return true }})
	payments.Register(shop, m)
	central := filament.NewPanel("central").Path("/central").TokenValidator(user)
	payments.Register(central, m, payments.Platform())
	support := filament.NewPanel("support").Path("/support").TokenValidator(user)
	payments.Register(support, m, payments.AllTenants())
	app := golaravel.New()
	for _, p := range []*filament.Panel{shop, central, support} {
		if err := p.Register(app); err != nil {
			t.Fatal(err)
		}
	}
	return app, m
}

func panelCall(t *testing.T, app http.Handler, panel, tenant, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf strings.Builder
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, "http://example.com/"+panel+"/api/resources/"+path, strings.NewReader(buf.String()))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer t")
	if tenant != "" {
		req.Header.Set("X-Tenant-ID", tenant)
	}
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestPanelsPerTenant(t *testing.T) {
	app, m := tenantApp(t)
	bg := context.Background()
	newGateway := func(panel, tenant, secret string) {
		t.Helper()
		code, out := panelCall(t, app, panel, tenant, "POST", "payment-gateways", map[string]any{
			"driver": "test", "name": "Cards " + tenant, "mode": "test", "enabled": true, "test__test__signing_secret": secret})
		if code >= 300 {
			t.Fatalf("%s/%s create: %d %v", panel, tenant, code, out)
		}
	}
	newGateway("shop", "acme", "sa")
	newGateway("shop", "globex", "sg")
	newGateway("central", "", "sp")

	list := func(panel, tenant string) string {
		t.Helper()
		code, out := panelCall(t, app, panel, tenant, "GET", "payment-gateways", nil)
		if code != 200 {
			t.Fatalf("%s/%s list: %d %v", panel, tenant, code, out)
		}
		return jsonOf(out)
	}
	if s := list("shop", "acme"); !strings.Contains(s, "Cards acme") || strings.Contains(s, "Cards globex") || strings.Contains(s, `"name":"Cards"`) {
		t.Fatalf("acme sees %s", s)
	}
	if s := list("central", ""); !strings.Contains(s, `"name":"Cards"`) || strings.Contains(s, "Cards acme") {
		t.Fatalf("the platform sees %s", s)
	}
	if s := list("support", ""); !strings.Contains(s, "Cards acme") || !strings.Contains(s, "Cards globex") || !strings.Contains(s, `"tenant_id":"acme"`) {
		t.Fatalf("support sees %s", s)
	}
	// the support view can't add gateways
	if code, _ := panelCall(t, app, "support", "", "POST", "payment-gateways", map[string]any{
		"driver": "test", "test__test__signing_secret": "x"}); code < 400 {
		t.Fatalf("support created a gateway: %d", code)
	}

	// acme's payment: globex can't refund it, support has no money actions
	gs, _ := m.GatewayConfigs(privacy.WithTenantID(bg, "acme"))
	acme := privacy.WithTenantID(bg, "acme")
	p, _ := m.Checkout(acme, gs[0].ID, payment.CheckoutRequest{Reference: "A", Amount: 1000, Currency: "USD"})
	if _, err := m.HandleWebhook(bg, gs[0].ID, httptest.NewRequest("POST", "/", nil), payment.TestWebhookBody("sa", p.GatewayRef, "pay")); err != nil {
		t.Fatal(err)
	}
	if code, _ := panelCall(t, app, "shop", "globex", "POST", "payments/"+p.ID+"/actions/refund", map[string]any{}); code == 200 {
		t.Fatal("globex refunded acme's payment")
	}
	if code, _ := panelCall(t, app, "support", "", "POST", "payments/"+p.ID+"/actions/refund", map[string]any{}); code == 200 {
		t.Fatal("the support view refunded a payment")
	}
	if code, out := panelCall(t, app, "support", "", "GET", "payments/"+p.ID, nil); code != 200 {
		t.Fatalf("support view of a payment: %d %v", code, out)
	}
	if code, out := panelCall(t, app, "shop", "acme", "POST", "payments/"+p.ID+"/actions/refund", map[string]any{}); code != 200 {
		t.Fatalf("acme refunds its own payment: %d %v", code, out)
	}
}
