package tests

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/ai/credits"
	"github.com/hmmdlthf/golaravel/pkg/ai/credits/packs"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/payment"

	"github.com/golaravel/gofilament/pkg/aicredits"
	"github.com/golaravel/gofilament/pkg/filament"
)

func TestBuyAICredits(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "buy.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	store, err := credits.NewSQLStore(db, database.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	meter, err := credits.New(credits.Config{Store: store, Prices: credits.Prices{"m": {Input: 1000, Output: 5000}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := meter.UpdateSettings(ctx, func(s *credits.Settings) error {
		s.Packs = []credits.Pack{{Key: "small", Name: "Small", Credits: 1000, Prices: map[string]int64{"LKR": 35000}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reg := payment.NewRegistry()
	reg.Register(payment.TestDriver())
	pay := payment.NewManager(payment.Options{BaseURL: "https://app.test", Registry: reg, Environment: "local"})
	if err := pay.SaveGateway(ctx, &payment.GatewayConfig{ID: "card", Name: "Card", Driver: "test", Enabled: true,
		Settings: map[string]string{"signing_secret": "s"}}); err != nil {
		t.Fatal(err)
	}
	sales, err := packs.New(meter, pay, packs.Config{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := aicredits.New(aicredits.Config{Meter: meter, Currencies: []string{"LKR"},
		Account: func(ctx *filament.Context) string {
			return strings.TrimSuffix(ctx.User().GetAuthIdentifier(), "-cashier")
		},
		Buy: &aicredits.Buy{Sales: sales, CanBuy: func(ctx *filament.Context) bool {
			return !strings.HasSuffix(ctx.User().GetAuthIdentifier(), "-cashier")
		}}})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	p := filament.NewPanel("shop").Path("/shop").Login().
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "" {
				return nil, errors.New("bad token")
			}
			return &filament.PanelUser{ID: token, Login: token}, nil
		})
	c.CustomerScreens(p)
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}

	const list, buy = "/shop/api/resources/ai-buy", "/shop/api/resources/ai-buy/small/actions/buy"
	show := func(user string) string {
		t.Helper()
		code, out := relDo(t, app, "GET", list, user, nil)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", user, code, out)
		}
		return fmt.Sprint(out)
	}
	if s := show("shop1"); !strings.Contains(s, "LKR 350.00") || !strings.Contains(s, "status:available") {
		t.Fatal(s)
	}
	if _, out := relDo(t, app, "GET", "/shop/api/meter", "shop1", nil); !strings.Contains(fmt.Sprint(out), "/shop/ai-buy") {
		t.Fatalf("no link to buy: %v", out)
	}
	if _, out := relDo(t, app, "GET", "/shop/api/meter", "shop1-cashier", nil); strings.Contains(fmt.Sprint(out), "/shop/ai-buy") {
		t.Fatalf("the cashier gets a link to buy: %v", out)
	}
	if code, _ := relDo(t, app, "GET", list, "shop1-cashier", nil); code != http.StatusForbidden {
		t.Fatalf("the cashier sees the packs: %d", code)
	}
	if code, _ := relDo(t, app, "POST", buy, "shop1-cashier", map[string]any{"gateway": "card"}); code < 400 {
		t.Fatalf("the cashier buys: %d", code)
	}
	if code, _ := relDo(t, app, "POST", buy, "shop1", map[string]any{"gateway": "nope"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown gateway: %d", code)
	}
	if code, out := relDo(t, app, "POST", buy, "shop1", map[string]any{"gateway": "card"}); code != http.StatusOK {
		t.Fatalf("buy: %d %v", code, out)
	}
	if s := show("shop1"); !strings.Contains(s, "status:to_pay") {
		t.Fatal(s)
	}
	if s := show("shop2"); !strings.Contains(s, "status:available") {
		t.Fatalf("shop2 sees shop1's order: %s", s)
	}
	orders, err := sales.Open(ctx, "shop1")
	if err != nil || len(orders) != 1 {
		t.Fatal(orders, err)
	}
	body := payment.TestWebhookBody("s", orders[0].GatewayRef, "pay")
	if _, err := pay.HandleWebhook(ctx, "card", httptest.NewRequest("POST", "/", bytes.NewReader(body)), body); err != nil {
		t.Fatal(err)
	}
	if b, err := meter.Balance(ctx, "shop1"); err != nil || b.Bought != credits.Credits(1000) {
		t.Fatalf("%+v, %v", b, err)
	}
	if s := show("shop1"); !strings.Contains(s, "status:available") {
		t.Fatalf("a paid order can still be paid: %s", s)
	}
}
