package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/ai/credits"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"

	"github.com/golaravel/gofilament/pkg/aicredits"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

// newCreditsApp has a customer's panel at /shop (users shop1, shop2 and
// cashier, who may not see the use) and the operator's at /admin (boss,
// clerk). 100 free credits a month, 40% profit.
func newCreditsApp(t *testing.T) (*golaravel.Engine, *credits.Meter) {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "credits.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	store, err := credits.NewSQLStore(db, database.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	meter, err := credits.New(credits.Config{Store: store, Prices: credits.Prices{"m": {Input: 1000, Output: 5000}},
		Profit: credits.Profit{Percent: 40},
		Free:   func(context.Context, string) (credits.Amount, error) { return credits.Credits(100), nil }})
	if err != nil {
		t.Fatal(err)
	}
	c, err := aicredits.New(aicredits.Config{
		Meter: meter,
		Account: func(ctx *filament.Context) string {
			return strings.Replace(ctx.User().GetAuthIdentifier(), "cashier", "shop1", 1)
		},
		CanSee:    func(ctx *filament.Context) bool { return ctx.User().GetAuthIdentifier() != "cashier" },
		CanManage: func(ctx *filament.Context) bool { return ctx.User() != nil && ctx.User().GetAuthIdentifier() == "boss" },
		AccountNames: func(context.Context, []string) (map[string]string, error) {
			return map[string]string{"shop1": "Ring Shop"}, nil
		},
		Accounts:     func(context.Context) []forms.Option { return []forms.Option{{Value: "shop1", Label: "Ring Shop"}} },
		FeatureNames: map[string]string{"chat": "Help chat"},
		Currencies:   []string{"LKR"},
		BuyURL:       func(*filament.Context) string { return "/shop/buy" },
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	for _, path := range []string{"shop", "admin"} {
		p := filament.NewPanel(path).Path("/" + path).Login().
			TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
				if token == "" {
					return nil, errors.New("bad token")
				}
				return &filament.PanelUser{ID: token, Login: token}, nil
			})
		if path == "shop" {
			c.CustomerScreens(p)
		} else {
			c.OperatorScreens(p)
		}
		if err := p.Register(app); err != nil {
			t.Fatal(err)
		}
	}
	return app, meter
}

func TestAICreditsScreens(t *testing.T) {
	app, meter := newCreditsApp(t)
	ctx := context.Background()
	// $0.002 real cost, 2.8 credits
	if _, err := meter.Charge(ctx, "shop1", "chat", "m", ai.Usage{InputTokens: 1000, OutputTokens: 200}); err != nil {
		t.Fatal(err)
	}

	get := func(path, user string) string {
		t.Helper()
		code, out := relDo(t, app, "GET", path, user, nil)
		if code != http.StatusOK {
			t.Fatalf("%s as %s: %d %v", path, user, code, out)
		}
		return fmt.Sprint(out)
	}
	has := func(body string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Fatalf("no %q in %s", w, body)
			}
		}
	}

	// the customer sees tokens and credits, never the cost or the model
	has(get("/shop/api/meter", "shop1"), "value:97", "Monthly ones left", "Buy credits", "/shop/ai-usage")
	usage := get("/shop/api/resources/ai-usage", "shop1")
	has(usage, "Help chat", "tokens:1200", "credits:2.80")
	for _, secret := range []string{"cost", "0.002", "model:"} {
		if strings.Contains(strings.ToLower(usage), secret) {
			t.Fatalf("the customer sees %q: %s", secret, usage)
		}
	}
	if s := get("/shop/api/resources/ai-usage", "shop2"); strings.Contains(s, "Help chat") {
		t.Fatalf("shop2 sees shop1's use: %s", s)
	}
	if s := get("/shop/api/meter", "cashier"); !strings.Contains(s, "meter:<nil>") {
		t.Fatalf("the cashier sees the balance: %s", s)
	}
	if code, _ := relDo(t, app, "GET", "/shop/api/resources/ai-usage", "cashier", nil); code != http.StatusForbidden {
		t.Fatalf("cashier usage: %d", code)
	}
	if code, _ := relDo(t, app, "GET", "/shop/api/meter", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("signed out meter: %d", code)
	}

	// the operator sees the real tokens and cost
	has(get("/admin/api/meter", "boss"), "$0.0020", "Tokens in")
	has(get("/admin/api/resources/ai-accounts", "boss"), "Ring Shop", "tokens_in:1000", "tokens_out:200", "cost:$0.0020", "left:97")
	has(get("/admin/api/resources/ai-platform-calls", "boss"), "Ring Shop", "model:m")
	for _, slug := range []string{"ai-accounts", "ai-platform-calls", "ai-credits-added", "ai-packs", "ai-profit"} {
		if code, _ := relDo(t, app, "GET", "/admin/api/resources/"+slug, "clerk", nil); code != http.StatusForbidden {
			t.Errorf("%s as clerk: %d", slug, code)
		}
	}

	// the profit and the packs open for editing from their lists
	for slug, want := range map[string][]string{"ai-profit": {"name:edit"}, "ai-packs": {"name:edit", "name:delete"}} {
		_, schema := relDo(t, app, "GET", "/admin/api/schema", "boss", nil)
		for _, r := range schema["resources"].([]any) {
			if r := r.(map[string]any); r["slug"] == slug {
				has(fmt.Sprint(r["table"].(map[string]any)["actions"]), want...)
			}
		}
	}

	// giving credits
	give := "/admin/api/resources/ai-accounts/shop1/actions/give_credits"
	if code, out := relDo(t, app, "POST", give, "boss", map[string]any{"credits": "50", "note": "Sorry"}); code != http.StatusOK {
		t.Fatalf("give: %d %v", code, out)
	}
	if code, _ := relDo(t, app, "POST", give, "clerk", map[string]any{"credits": "50"}); code == http.StatusOK {
		t.Fatal("a clerk gave credits")
	}
	has(get("/shop/api/resources/ai-credits-added", "shop1"), "Gift", "credits:50", "Sorry")
	has(get("/admin/api/resources/ai-credits-added", "boss"), "Ring Shop", "by:boss")
	if b, _ := meter.Balance(ctx, "shop1"); b.Bought != credits.Credits(50) {
		t.Fatalf("balance after the gift: %+v", b)
	}

	// profit
	if code, out := relDo(t, app, "PUT", "/admin/api/resources/ai-profit/profit", "boss", map[string]any{"percent": "50", "kind": "markup"}); code != http.StatusOK {
		t.Fatalf("profit: %d %v", code, out)
	}
	if s, _ := meter.Settings(ctx); s.Profit.Percent != 50 {
		t.Fatalf("profit: %+v", s)
	}
	if code, _ := relDo(t, app, "PUT", "/admin/api/resources/ai-profit/profit", "boss", map[string]any{"percent": "-5", "kind": "markup"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("negative profit: %d", code)
	}

	// packs
	if code, out := relDo(t, app, "POST", "/admin/api/resources/ai-packs", "boss",
		map[string]any{"name": "Small", "credits": "1000", "price_LKR": "350", "for_sale": true}); code >= 300 {
		t.Fatalf("pack: %d %v", code, out)
	}
	s, _ := meter.Settings(ctx)
	if len(s.Packs) != 1 || s.Packs[0].Prices["LKR"] != 35000 || s.Packs[0].Hidden {
		t.Fatalf("packs: %+v", s.Packs)
	}
	path := "/admin/api/resources/ai-packs/" + s.Packs[0].Key
	if code, out := relDo(t, app, "PUT", path, "boss", map[string]any{"name": "Small", "credits": "1000", "price_LKR": "400.50", "for_sale": false}); code != http.StatusOK {
		t.Fatalf("edit pack: %d %v", code, out)
	}
	if s, _ = meter.Settings(ctx); s.Packs[0].Prices["LKR"] != 40050 || !s.Packs[0].Hidden {
		t.Fatalf("packs: %+v", s.Packs)
	}
	if code, _ := relDo(t, app, "PUT", path, "boss", map[string]any{"name": "Small", "credits": "0", "for_sale": true}); code != http.StatusUnprocessableEntity {
		t.Fatalf("empty pack: %d", code)
	}
	if code, _ := relDo(t, app, "DELETE", path, "boss", nil); code >= 300 {
		t.Fatalf("delete pack: %d", code)
	}
	if s, _ = meter.Settings(ctx); len(s.Packs) != 0 || s.Profit.Percent != 50 {
		t.Fatalf("after delete: %+v", s)
	}
}

func TestTopbarMeterWeb(t *testing.T) {
	p := filament.NewPanel("m").Path("/m")
	pct := 140
	p.TopbarMeter(func(*filament.Context) (*filament.Meter, error) {
		return &filament.Meter{Label: "AI <credits>", Value: "12", Color: "warning", Percent: &pct,
			Rows: []filament.MeterRow{{Label: "Bought", Value: "3"}}, Links: []filament.MeterLink{{Label: "Usage", URL: "/m/usage"}}}, nil
	})
	html := meterPage(t, p, &filament.PanelUser{ID: "1", Login: "a"})
	for _, w := range []string{"filament-meter-warning", "AI &lt;credits&gt;", `width: 100%`, `<a href="/m/usage">Usage</a>`} {
		if !strings.Contains(html, w) {
			t.Fatalf("no %q in the page", w)
		}
	}
	// a failing meter never breaks the page
	p.TopbarMeter(func(*filament.Context) (*filament.Meter, error) { return nil, errors.New("down") })
	if html := meterPage(t, p, &filament.PanelUser{ID: "1", Login: "a"}); strings.Contains(html, "filament-meter") || !strings.Contains(html, "filament-topbar-end") {
		t.Fatal("a failing meter is shown, or the page is broken")
	}
}

func meterPage(t *testing.T, p *filament.Panel, user auth.Authenticatable) string {
	t.Helper()
	gc := newTestContext(httptest.NewRecorder(), httptest.NewRequest("GET", "/m", nil))
	gc.Set(auth.ContextUserKey, user)
	return p.RenderTopbar(filament.NewContext(gc, p))
}
