package tests

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	leadsengine "github.com/hmmdlthf/golaravel/pkg/leads"
	engine "github.com/hmmdlthf/golaravel/pkg/planner"
	"github.com/hmmdlthf/golaravel/pkg/records"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/planner"
)

// The boss plans for everyone and says yes to leave; Nimal sees his own.
func TestPlannerScreens(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) // a Monday
	clock := func() time.Time { return now }
	l, err := leadsengine.New(leadsengine.Options{Store: &records.MemoryStore{}, Now: clock})
	if err != nil {
		t.Fatal(err)
	}
	pl, err := engine.New(engine.Options{Store: &records.MemoryStore{}, Now: clock, Also: []engine.Source{engine.LeadFollowUps(l)}})
	if err != nil {
		t.Fatal(err)
	}
	const boss, nimal, rizna = "boss@org1", "nimal@org1", "rizna@org1"
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	isBoss := func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" }
	var given, leave []string
	s, err := planner.New(planner.Config{Planner: pl, CountryCode: "94",
		Owner:   func(ctx *filament.Context) string { _, org := who(ctx); return org },
		SeesAll: isBoss, SeesLeave: isBoss, CanDecide: isBoss, CanAsk: func(ctx *filament.Context) bool { return !isBoss(ctx) },
		Users: func(ctx *filament.Context) ([]planner.User, error) {
			_, org := who(ctx)
			return []planner.User{{ID: "boss@" + org, Name: "Olive"}, {ID: "nimal@" + org, Name: "Nimal"}, {ID: "rizna@" + org, Name: "Rizna"}}, nil
		},
		Customers: func(ctx *filament.Context) ([]planner.Customer, error) {
			if !isBoss(ctx) {
				return nil, nil
			}
			return []planner.Customer{{Key: "c1", Name: "Galle Bakery", Phone: "0771234567", Place: "Main Street, Galle"}}, nil
		},
		Others: map[string]planner.Other{"lead": {Label: "Lead",
			Done: func(ctx *filament.Context, id, text, next string) error {
				_, err := l.Note(ctx.GoContext(), "org1", id, "Nimal", "Call", text, next)
				if err == nil && next == "" {
					_, err = l.Update(ctx.GoContext(), "org1", id, "Nimal", func(x *leadsengine.Lead) error { x.NextAt = ""; return nil })
				}
				return err
			},
			Move: func(ctx *filament.Context, id, day string) error {
				_, err := l.Update(ctx.GoContext(), "org1", id, "Nimal", func(x *leadsengine.Lead) error { x.NextAt = day; return nil })
				return err
			}}},
		OnGiven: func(_ context.Context, _ string, t *engine.Task) { given = append(given, t.UserID+" "+t.Title) },
		OnLeave: func(_ context.Context, _ string, x *engine.Leave) { leave = append(leave, x.State) },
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
	not := func(body string, words ...string) {
		t.Helper()
		for _, w := range words {
			if strings.Contains(body, w) {
				t.Fatalf("%q in %s", w, body)
			}
		}
	}
	const plan, mine, all = booksAPI + planner.SlugPlan, booksAPI + planner.SlugMine, booksAPI + planner.SlugLeave

	// the boss gives Nimal a visit
	do(200, "GET", plan+"/form", boss, nil, "Who does it", "Galle Bakery", "default:2026-12-28")
	not(do(200, "GET", plan+"/form", nimal, nil), "Who does it", "Galle Bakery")
	visit := map[string]any{"title": "Install the printer", "kind": "visit", "day": "2026-12-28", "time": "10:00", "user_id": nimal, "about_key": "c1"}
	do(422, "POST", plan, boss, map[string]any{"title": "x", "kind": "task", "day": "2026-12-28", "user_id": "nimal@org2"}, "user_id")
	do(201, "POST", plan, boss, visit)
	do(201, "POST", plan, nimal, map[string]any{"title": "Buy paper", "kind": "task", "day": "2026-12-27", "user_id": rizna, "repeat": "week"})
	if fmt.Sprint(given) != "[nimal@org1 Install the printer]" {
		t.Fatal(given)
	}
	list := do(200, "GET", plan+"?filter_show=today", nimal, nil, "Today, 10:00", "Galle Bakery", "Main Street, Galle", "state:Late", "wa.me/94771234567", "total:2")
	not(do(200, "GET", plan, rizna, nil), "Buy paper", "Install")
	not(do(200, "GET", plan, "boss@org2", nil), "Buy paper", "Install")
	do(200, "GET", "/admin/api/widgets", nimal, nil, "Your day", "Yesterday (late)")
	not(do(200, "GET", "/admin/api/widgets", rizna, nil), "Your day")
	id := func(title string) string {
		t.Helper()
		items, err := pl.Plan(t.Context(), "org1")
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range items {
			if x.Title == title && !x.Done {
				return plan + "/" + x.Key
			}
		}
		t.Fatalf("no %q in %s", title, list)
		return ""
	}

	// Nimal can change it although the customer isn't on his own list
	printer, paper := id("Install the printer"), id("Buy paper")
	do(200, "PUT", printer, nimal, map[string]any{"title": "Install the printer", "kind": "visit", "day": "2026-12-28", "about_key": "c1", "note": "Bring cables"})
	do(200, "GET", printer, nimal, nil, "Bring cables", "Galle Bakery")
	do(404, "GET", printer, rizna, nil)
	do(404, "POST", printer+"/actions/done", rizna, map[string]any{})
	do(200, "POST", printer+"/actions/done", nimal, map[string]any{"result": "It prints"})
	do(200, "GET", plan+"?filter_show=done", boss, nil, "It prints", "total:1")
	do(422, "POST", printer+"/actions/done", nimal, map[string]any{})
	do(200, "POST", paper+"/actions/move", nimal, map[string]any{"day": "2026-12-30"})
	do(200, "POST", paper+"/actions/done", nimal, nil)
	do(200, "GET", plan+"?filter_show=open", nimal, nil, "2027-01-06", "total:1") // a week after

	// a lead to get back to
	lead, err := l.Add(t.Context(), "org1", leadsengine.Lead{Name: "Salon", UserID: nimal, NextAt: "2026-12-28"}, "Olive")
	if err != nil {
		t.Fatal(err)
	}
	follow := plan + "/lead:" + lead.ID
	do(200, "GET", follow, nimal, nil, "Get back to Salon", "what:Lead")
	do(403, "PUT", follow, nimal, map[string]any{"title": "x"})
	do(200, "GET", plan+"/board", nimal, nil, "Late", "Tomorrow", "Wed 30 Dec", "Get back to Salon")
	do(200, "POST", plan+"/board/move", nimal, map[string]any{"id": "lead:" + lead.ID, "value": "2026-12-29"})
	do(404, "POST", plan+"/board/move", rizna, map[string]any{"id": "lead:" + lead.ID, "value": "2026-12-29"})
	do(409, "POST", plan+"/board/move", nimal, map[string]any{"id": "lead:" + lead.ID, "value": "late"})
	do(200, "GET", follow, nimal, nil, "when:Tomorrow")
	do(200, "POST", follow+"/actions/follow", nimal, map[string]any{"result": "Wants a price", "next": "2027-01-04"})
	do(200, "GET", follow, nimal, nil, "when:Mon 4 Jan 2027", "Wants a price")
	do(200, "POST", follow+"/actions/follow", nimal, map[string]any{"result": "Bought it"})
	do(404, "GET", follow, nimal, nil)

	// leave
	do(200, "GET", all+"/actions/rules/form", boss, nil)
	do(200, "POST", all+"/actions/rules", boss, map[string]any{"days_annual": 14, "days_casual": "", "rest": []string{"0"}})
	do(422, "POST", all+"/actions/rules", boss, map[string]any{"days_annual": 400}, "days_annual")
	do(200, "GET", mine+"/form", nimal, nil, "Annual leave (14 of 14 left)")
	do(422, "POST", mine, nimal, map[string]any{"type": "annual", "from": "2026-12-30", "to": "2026-12-29"}, "to")
	do(201, "POST", mine, nimal, map[string]any{"type": "annual", "from": "2026-12-30", "to": "2027-01-04", "note": "Wedding"})
	if code, _ := relDo(t, app, "GET", all, nimal, nil); code < 400 {
		t.Fatal("an employee sees everyone's leave:", code)
	}
	do(200, "GET", all+"?filter_show=waiting", boss, nil, "Nimal", "Wedding", "5 days", "14 of 14 left")
	leaves, _ := pl.Leaves(t.Context(), "org1")
	x := "/" + leaves[0].ID
	if code, _ := relDo(t, app, "POST", all+x+"/actions/approve", nimal, nil); code < 400 {
		t.Fatal("approved by themselves:", code)
	}
	do(200, "POST", all+x+"/actions/approve", boss, map[string]any{"answer": "Have fun"})
	do(200, "GET", mine+x, nimal, nil, "Approved", "Have fun", "12 of 14 left", "Olive")
	do(201, "POST", plan, boss, map[string]any{"title": "Call the bank", "kind": "call", "day": "2026-12-31", "user_id": nimal})
	do(200, "GET", id("Call the bank"), boss, nil, "Nimal (on leave)")
	do(200, "GET", plan+"?filter_show=week", boss, nil, "state:On leave")
	do(404, "GET", mine+x, rizna, nil)
	do(200, "DELETE", mine+x, nimal, nil)
	do(422, "POST", all, boss, map[string]any{"user_id": "x", "type": "sick", "from": "2026-12-28"}, "user_id")
	do(201, "POST", all, boss, map[string]any{"user_id": rizna, "type": "sick", "from": "2026-12-28", "half": true})
	do(200, "GET", mine, rizna, nil, "Half a day", "0.5 taken")
	if fmt.Sprint(leave) != "[asked approved approved]" {
		t.Fatal(leave)
	}
}
