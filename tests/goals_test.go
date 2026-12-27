package tests

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	engine "github.com/hmmdlthf/golaravel/pkg/goals"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/records"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/goals"
)

// The boss agrees on goals, the clerk only looks, and who sells sees their own.
func TestGoalsScreens(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	sales := []engine.Sale{
		{ID: "s1", UserID: "nimal@org1", Name: "Bakery", Day: "2026-12-05", Worth: 50_000_00, Currency: "LKR", Proof: "Signed up"},
		{ID: "s2", UserID: "nimal@org1", Name: "Salon", Day: "2026-12-06", Currency: "LKR", Proof: "Marked as won by hand"},
	}
	g, err := engine.New(engine.Options{Store: &records.MemoryStore{}, Now: func() time.Time { return now },
		Sales: func(_ context.Context, owner, _ string) ([]engine.Sale, error) {
			if owner != "org1" {
				return nil, nil
			}
			return sales, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	s, err := goals.New(goals.Config{Goals: g, Sold: "a lead that was won",
		Owner:   func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanSee:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" || r == "clerk" },
		CanEdit: func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" },
		Users: func(ctx *filament.Context) ([]goals.User, error) {
			_, org := who(ctx)
			return []goals.User{{ID: "nimal@" + org, Name: "Nimal"}, {ID: "rizna@" + org, Name: "Rizna"}}, nil
		},
		Currency:  func(*filament.Context) string { return "LKR" },
		OnPayroll: func(*filament.Context) (map[string]bool, error) { return map[string]bool{"rizna@org1": true}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	p := filament.NewPanel("admin").Path("/admin").Login().
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "" {
				return nil, errors.New("bad token")
			}
			return &filament.PanelUser{ID: token, Login: token}, nil
		})
	s.Screens(p)
	p.Widgets(s.Widget())
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	do := func(want int, method, path, user string, body any, has ...string) string {
		t.Helper()
		code, out := relDo(t, app, method, path, user, body)
		if code != want {
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
		}
		for _, w := range has {
			if !strings.Contains(fmt.Sprint(out), w) {
				t.Fatalf("%s %s as %s: no %q in %v", method, path, user, w, out)
			}
		}
		return fmt.Sprint(out)
	}
	const boss, clerk, nimal, rizna = "boss@org1", "clerk@org1", "nimal@org1", "rizna@org1"
	team, mine := booksAPI+goals.SlugGoals, booksAPI+goals.SlugMine
	one := team + "/2026-12." + nimal

	do(200, "GET", team, boss, nil, "total:2", "No goal yet")
	do(403, "GET", team, nimal, nil)
	do(403, "GET", mine, nimal, nil)
	do(200, "GET", team+"/form?id=2026-12."+nimal, boss, nil, "a lead that was won", "December 2026", "February 2027")
	in := map[string]any{"goal": 3, "from": "2026-12", "each": 1000, "rate": 10, "bonus": 5000}
	do(422, "PUT", one, boss, map[string]any{"goal": "", "from": "2026-12"}, "Fill in a goal")
	do(422, "PUT", one, boss, map[string]any{"goal": 1.5, "from": "2026-12"}, "whole number")
	do(422, "PUT", one, boss, map[string]any{"each": 5, "rate": 101, "from": "2026-12"}, "from 0 to 100")
	do(422, "PUT", one, boss, map[string]any{"goal": 3, "from": "2026-11"})
	do(403, "PUT", one, clerk, in)
	do(200, "PUT", one, boss, in)

	do(200, "GET", team, clerk, nil, "2 of 3", "On the way", "LKR 1,000.00 a sale + 10% of what it is worth + LKR 5,000.00 for the goal", "LKR 7,000.00", "Not on the payroll")
	do(200, "GET", one+"/relations/sales", clerk, nil, "Bakery", "Signed up", "Marked as won by hand", "LKR 6,000.00")
	do(200, "GET", mine, nimal, nil, "total:1", "December 2026", "LKR 7,000.00")
	do(200, "GET", mine+"/2026-12."+nimal+"/relations/sales", nimal, nil, "Salon")
	do(200, "GET", "/admin/api/widgets", nimal, nil, "1 to go", "5,000.00 more when you reach the goal")
	if s := do(200, "GET", "/admin/api/widgets", rizna, nil); strings.Contains(s, "You sold") {
		t.Fatal("someone without a goal has a card for it", s)
	}
	do(403, "GET", mine, rizna, nil)
	if code, out := relDo(t, app, "GET", one, "boss@org2", nil); code < 400 {
		t.Fatalf("org2 opened org1's goal: %v", out)
	}

	// changing one thing keeps the rest
	do(200, "PUT", one, boss, map[string]any{"goal": 2})
	do(200, "GET", team, boss, nil, "Reached", "LKR 12,000.00", "each:1000", "rate:10")

	// the month is over
	now = now.AddDate(0, 1, 0)
	do(200, "GET", team+"?filter_month=1", boss, nil, "total:1", "Reached")
	do(200, "GET", team, boss, nil, "total:2", "0 of 2")
	do(403, "PUT", one, boss, in)
}
