package tests

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/ledger"
	"github.com/hmmdlthf/golaravel/pkg/payment"
	core "github.com/hmmdlthf/golaravel/pkg/payment/merchants"
	"github.com/hmmdlthf/golaravel/pkg/payment/payhere"
	"github.com/hmmdlthf/golaravel/pkg/session"
	"github.com/hmmdlthf/golaravel/pkg/wallet"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/merchants"
	"github.com/golaravel/gofilament/pkg/wallets"
)

type moneyApp struct {
	t   *testing.T
	app http.Handler
	srv *httptest.Server
	pay *payment.Manager
	w   *wallet.Wallets
	m   *core.Merchants
}

var moneyShops = map[string]string{"s1": "Sweets", "s2": "Shoes"}

// newMoneyApp has one panel for everyone: boss@s1 owns a shop, clerk@s1
// works there, staff@ runs the platform.
func newMoneyApp(t *testing.T) *moneyApp {
	t.Helper()
	x := &moneyApp{t: t}
	app := golaravel.New()
	x.app, x.srv = app, httptest.NewServer(app)
	t.Cleanup(x.srv.Close)
	enc := session.NewEncrypter("k")
	x.pay = payment.NewManager(payment.Options{BaseURL: x.srv.URL, Tenancy: true, Encrypter: enc})
	x.pay.RegisterDriver(payment.TestDriver())
	x.pay.RegisterDriver(payhere.Driver())
	x.pay.RegisterDriver(payment.ManualPayoutDriver())
	x.pay.Routes(app.Router)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var err error
	x.w, err = wallet.New(wallet.Options{Payments: x.pay, Ledger: ledger.New(ledger.Options{})})
	must(err)
	x.m, err = core.New(core.Options{Payments: x.pay, Encrypter: enc})
	must(err)
	p := payment.ForPlatform(context.Background())
	must(x.pay.SaveGateway(p, &payment.GatewayConfig{ID: "cards", Name: "Cards", Driver: "test", Enabled: true, Settings: map[string]string{"signing_secret": "s"}}))
	must(x.pay.SaveGateway(p, &payment.GatewayConfig{ID: "bank", Name: "Bank", Driver: "manual_payout", Enabled: true}))

	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	is := func(roles ...string) func(ctx *filament.Context) bool {
		return func(ctx *filament.Context) bool {
			r, _ := who(ctx)
			return strings.Contains(strings.Join(roles, " "), r)
		}
	}
	org := func(ctx *filament.Context) string { _, o := who(ctx); return o }
	names := func(context.Context) map[string]string { return moneyShops }
	ws, err := wallets.New(wallets.Config{Wallets: x.w, Owner: org, CanSee: is("boss", "clerk"), CanEdit: is("boss"), CanManage: is("staff"), OwnerNames: names, Currency: "LKR"})
	must(err)
	ms, err := merchants.New(merchants.Config{Merchants: x.m, Tenant: org, CanSee: is("boss", "clerk"), CanApply: is("boss"), CanManage: is("staff"), TenantNames: names,
		Prefill: func(*filament.Context) map[string]string {
			return map[string]string{"business_name": "Sweets (Pvt) Ltd"}
		}})
	must(err)
	panel := filament.NewPanel("admin").Path("/admin").Login().
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "" {
				return nil, errors.New("bad token")
			}
			return &filament.PanelUser{ID: token, Login: token}, nil
		})
	ws.OwnerScreens(panel)
	ws.OperatorScreens(panel)
	ms.TenantScreens(panel)
	ms.OperatorScreens(panel)
	must(panel.Register(app))
	return x
}

func (x *moneyApp) do(want int, method, path, user string, body any) string {
	x.t.Helper()
	code, out := relDo(x.t, x.app, method, "/admin/api/resources/"+path, user, body)
	if code != want {
		x.t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
	}
	return fmt.Sprint(out)
}

func (x *moneyApp) has(body string, want ...string) {
	x.t.Helper()
	for _, w := range want {
		if !strings.Contains(body, w) {
			x.t.Fatalf("no %q in %s", w, body)
		}
	}
}

func (x *moneyApp) act(want int, slug, action, user, id string, data map[string]any) string {
	x.t.Helper()
	if id != "" {
		slug += "/" + id
	}
	return x.do(want, "POST", slug+"/actions/"+action, user, data)
}

func TestWalletScreens(t *testing.T) {
	x := newMoneyApp(t)
	bg := context.Background()

	// staff set the rules and switch a shop on
	x.has(x.do(200, "GET", "wallet-rules", "staff@", nil), "Not allowed yet", "Every Monday")
	x.do(403, "GET", "wallet-rules", "boss@s1", nil)
	x.do(403, "GET", "wallets", "boss@s1", nil)
	x.do(200, "PUT", "wallet-rules/rules", "staff@", map[string]any{"everyone": "chosen", "schedule": "weekly:5", "hold_days": "0", "fee_percent": "2", "fee_fixed": "0", "minimum": "0"})
	x.has(x.do(200, "GET", "wallet-rules/rules", "staff@", nil), "weekly:5", "fee_percent:2")
	x.do(422, "PUT", "wallet-rules/rules", "staff@", map[string]any{"everyone": "chosen", "schedule": "weekly:9", "hold_days": "0"})
	x.do(422, "PUT", "wallet-rules/rules", "staff@", map[string]any{"everyone": "chosen", "schedule": "daily", "hold_days": "-1"})
	x.do(201, "POST", "wallets", "staff@", map[string]any{"owner": "s1", "access": "on"})
	x.has(x.do(200, "GET", "wallets", "staff@", nil), "Sweets", "0.00")

	// a sale arrives
	p, err := x.w.Checkout(bg, "s1", payment.CheckoutRequest{Reference: "O-1", Description: "Order 1", Amount: 100000, Currency: "LKR"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(x.pay.URL("webhooks/cards"), "application/json", bytes.NewReader(payment.TestWebhookBody("s", p.GatewayRef, "pay")))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	const row = "s1~test~LKR"
	x.has(x.do(200, "GET", "wallet", "boss@s1", nil), "980.00", "No bank details yet", "Every Friday")
	x.has(x.do(200, "GET", "wallet-movements", "clerk@s1", nil), "980.00", "20.00")
	if out := x.do(200, "GET", "wallet", "boss@s2", nil) + x.do(200, "GET", "wallet-movements", "boss@s2", nil); strings.Contains(out, "980.00") {
		t.Fatalf("another shop's money: %s", out)
	}

	// bank details first, then the money
	x.has(x.act(422, "wallet", "withdraw", "boss@s1", row, map[string]any{}), "bank details")
	x.act(422, "wallet", "bank_details", "clerk@s1", "", map[string]any{"to__account_holder": "S", "to__bank_name": "HNB", "to__account_number": "0012345678"})
	x.act(422, "wallet", "bank_details", "boss@s1", "", map[string]any{"to__bank_name": "HNB"})
	x.act(200, "wallet", "bank_details", "boss@s1", "", map[string]any{"to__account_holder": "Sweets", "to__bank_name": "HNB", "to__account_number": "0012345678"})
	out := x.do(200, "GET", "wallet", "boss@s1", nil)
	x.has(out, "HNB", "5678")
	if strings.Contains(out, "0012345678") {
		t.Fatal("the whole account number is shown")
	}
	x.act(422, "wallet", "withdraw", "clerk@s1", row, map[string]any{})
	x.act(422, "wallet", "withdraw", "boss@s1", row, map[string]any{"amount": "99999"})
	x.act(422, "wallet", "withdraw", "boss@s1", row, map[string]any{"amount": "abc"})
	x.act(200, "wallet", "withdraw", "boss@s1", row, map[string]any{"amount": "300"})
	x.has(x.do(200, "GET", "wallet", "boss@s1", nil), "680.00", "300.00")
	x.has(x.do(200, "GET", "wallet-payouts", "boss@s1", nil), "300.00", "On the way", "boss@s1")

	// a refund, only of one's own sale and only by the owner
	moves, _, err := x.w.Movements(bg, "s1", payment.ModeTest, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	sale := ""
	for _, m := range moves {
		if m.Kind == wallet.KindSale {
			sale = "test~" + m.ID
		}
	}
	x.act(422, "wallet-movements", "refund", "clerk@s1", sale, map[string]any{"amount": "100", "reason": "late"})
	if code, _ := relDo(t, x.app, "POST", "/admin/api/resources/wallet-movements/"+sale+"/actions/refund", "boss@s2", map[string]any{"amount": "100", "reason": "x"}); code < 400 {
		t.Fatalf("refund of another shop's sale: %d", code)
	}
	x.act(200, "wallet-movements", "refund", "boss@s1", sale, map[string]any{"amount": "100", "reason": "late"})

	// the owner's own schedule, and staff's exceptions and corrections
	x.act(200, "wallet", "when_paid", "boss@s1", "", map[string]any{"schedule": "daily"})
	x.has(x.do(200, "GET", "wallets/"+row, "staff@", nil), "schedule:daily", "access:on")
	x.do(200, "PUT", "wallets/"+row, "staff@", map[string]any{"access": "on", "schedule": "", "hold_days": "2", "fee_percent": "", "fee_fixed": ""})
	x.has(x.do(200, "GET", "wallets/"+row, "staff@", nil), "hold_days:2", "Every Friday")
	x.act(200, "wallets", "adjust", "staff@", row, map[string]any{"way": "take", "amount": "50", "reason": "Chargeback"})
	x.has(x.do(200, "GET", "wallets/"+row+"/relations/movements", "staff@", nil), "Chargeback", "-")
	x.act(200, "wallets", "run", "staff@", "", nil)

	// real money needs a named decision
	x.act(422, "wallet-rules", "allow_real", "staff@", "rules", map[string]any{"note": "Agreement", "sure": false})
	x.act(200, "wallet-rules", "allow_real", "staff@", "rules", map[string]any{"note": "Agreement 12", "sure": true})
	x.has(x.do(200, "GET", "wallet-rules", "staff@", nil), "Agreement 12", "staff@")
	x.act(200, "wallet-rules", "stop_real", "staff@", "rules", nil)
	if s, _ := x.w.Settings(bg); s.LiveApproval != nil {
		t.Fatal("still allowed")
	}
}

func TestMerchantScreens(t *testing.T) {
	x := newMoneyApp(t)
	x.has(x.do(200, "GET", "payment-account/form", "boss@s1", nil), "Sweets (Pvt) Ltd")
	app := map[string]any{"driver": "payhere", "a__business_name": "Sweets", "a__business_type": "sole", "a__registration_number": "PV 1", "a__what_you_sell": "Sweets",
		"a__website": "https://a.test", "a__address": "Colombo", "a__owner_name": "N", "a__owner_id_number": "199012345678", "a__email": "a@a.test",
		"a__phone": "0770000000", "a__bank_name": "HNB", "a__bank_account_name": "N", "a__bank_account_number": "001234567890"}
	x.do(403, "POST", "payment-account", "clerk@s1", app)
	x.do(201, "POST", "payment-account", "boss@s1", app)
	x.do(422, "POST", "payment-account", "boss@s1", app) // one at a time
	list, _, err := x.m.List(context.Background(), core.Query{})
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	id := list[0].ID
	x.do(404, "GET", "payment-account/"+id, "boss@s2", nil)
	x.do(403, "GET", "payment-applications", "boss@s1", nil)
	for _, slug := range []string{"payment-applications", "payment-account"} {
		if out := x.do(200, "GET", slug+"/"+id, map[bool]string{true: "staff@", false: "boss@s1"}[slug == "payment-applications"], nil); strings.Contains(out, "199012345678") || strings.Contains(out, "001234567890") {
			t.Fatalf("numbers in the clear: %s", out)
		}
	}
	x.act(404, "payment-applications", "reveal", "boss@s1", id, nil)
	x.has(x.act(200, "payment-applications", "reveal", "staff@", id, nil), "199012345678", "001234567890")

	// more is needed: the shop answers, and what it leaves masked stays
	x.do(403, "PUT", "payment-account/"+id, "boss@s1", app)
	x.do(422, "PUT", "payment-applications/"+id, "staff@", map[string]any{"status": "needs_info", "message": ""})
	x.do(200, "PUT", "payment-applications/"+id, "staff@", map[string]any{"status": "needs_info", "message": "Which address?"})
	x.has(x.do(200, "GET", "payment-account", "boss@s1", nil), "Which address?")
	fix := map[string]any{}
	for k, v := range app {
		fix[k] = v
	}
	fix["a__address"], fix["a__owner_id_number"] = "Kandy", payment.MaskedValue+"5678"
	x.do(200, "PUT", "payment-account/"+id, "boss@s1", fix)
	a, err := x.m.Reveal(context.Background(), id)
	if err != nil || a.Details["address"] != "Kandy" || a.Details["owner_id_number"] != "199012345678" {
		t.Fatalf("%+v %v", a, err)
	}

	// the account is open: its keys go onto the shop's gateway
	x.has(x.do(200, "GET", "payment-applications/form?id="+id, "staff@", nil), "k__payhere__merchant_id")
	x.do(422, "PUT", "payment-applications/"+id, "staff@", map[string]any{"driver": "payhere", "status": "approved", "k__payhere__mode": "test"})
	x.do(200, "PUT", "payment-applications/"+id, "staff@", map[string]any{"driver": "payhere", "status": "approved", "k__payhere__mode": "test", "k__payhere__merchant_id": "1211149", "k__payhere__merchant_secret": "shh"})
	gs, err := x.pay.GatewayConfigs(payment.ForTenant(context.Background(), "s1"))
	if err != nil || len(gs) != 1 || !gs[0].Enabled || gs[0].Driver != "payhere" {
		t.Fatalf("%+v %v", gs, err)
	}
	if out := x.do(200, "GET", "payment-applications/"+id, "staff@", nil); strings.Contains(out, "shh") {
		t.Fatal("the key is shown")
	}
}
