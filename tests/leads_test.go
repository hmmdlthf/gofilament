package tests

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	talks "github.com/hmmdlthf/golaravel/pkg/leads"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/leads"
)

func TestLeadsScreens(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	l, err := talks.New(talks.Options{Store: &talks.MemoryStore{}, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	told, registered := "", ""
	s, err := leads.New(leads.Config{Leads: l, CountryCode: "94",
		Offers: func(*filament.Context) ([]leads.Offer, error) {
			return []leads.Offer{{ID: "pro", Label: "Pro, LKR 4,900.00 a month", Amount: 490000, Currency: "LKR"}}, nil
		},
		Message:  func(_ context.Context, l *talks.Lead) string { return "Our offer: " + l.Offer },
		OnPass:   func(_ *filament.Context, to string, l *talks.Lead) { told = to + " " + l.Name },
		Owner:    func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanEdit:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r != "clerk" },
		SeesAll:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" || r == "clerk" },
		UserName: func(ctx *filament.Context) string { r, _ := who(ctx); return "The " + r },
		Users: func(ctx *filament.Context) ([]leads.User, error) {
			_, org := who(ctx)
			return []leads.User{{ID: "nimal@" + org, Name: "Nimal"}, {ID: "rizna@" + org, Name: "Rizna"}}, nil
		},
		Receivers: func(ctx *filament.Context) ([]leads.User, error) {
			if _, org := who(ctx); org == "org1" {
				return []leads.User{{ID: "org2", Name: "Kandy Tech"}}, nil
			}
			return nil, nil
		},
		Currency: func(*filament.Context) string { return "LKR" },
		Actions: []leads.Action{{Name: "register", Label: "Register", Icon: "shield-check", Help: "Nobody else gets it.", Done: "Registered",
			For: func(_ *filament.Context, id string) bool { return id != registered },
			Do: func(_ *filament.Context, l *talks.Lead) error {
				if l.Name != "Lanka Hardware" {
					return errors.New("Somebody was first.")
				}
				registered = l.ID
				return nil
			}}},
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
	p.Widgets(s.Widget(), s.Pipeline())
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	do := func(want int, method, path, user string, body any, words ...string) string {
		t.Helper()
		code, out := relDo(t, app, method, path, user, body)
		if code != want {
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
		}
		for _, w := range words {
			if !strings.Contains(fmt.Sprint(out), w) {
				t.Fatalf("%s %s as %s: no %q in %v", method, path, user, w, out)
			}
		}
		return fmt.Sprint(out)
	}
	refused := func(method, path, user string, body any) {
		t.Helper()
		if code, out := relDo(t, app, method, path, user, body); code < 400 {
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
		}
	}
	const boss, clerk, nimal, rizna, other = "boss@org1", "clerk@org1", "nimal@org1", "rizna@org1", "boss@org2"
	path := booksAPI + leads.Slug
	id := regexp.MustCompile(`\bid:([^\s\]]+)`)
	find := func(q, user string) string {
		t.Helper()
		m := id.FindStringSubmatch(do(200, "GET", path+"?search="+q, user, nil, "total:1"))
		return path + "/" + m[1]
	}

	hardware := map[string]any{"name": "Lanka Hardware", "contact": "Mr Silva", "phone": "077 123 4567", "stage": "new", "value": 5000, "next_at": "2026-12-28", "next": "Show the demo", "user_id": nimal}
	do(201, "POST", path, boss, hardware)
	do(201, "POST", path, rizna, map[string]any{"name": "Green Pharmacy", "stage": "new"})
	// each sees the stages of the leads on their own list
	for who, n := range map[string]string{boss: "value:2", nimal: "value:1"} {
		do(200, "GET", "/admin/api/widgets", who, nil, "Leads by stage", "label:New", n)
	}
	if out := do(200, "GET", "/admin/api/widgets", other, nil); strings.Contains(out, "by stage") {
		t.Fatal("stages without leads", out)
	}
	do(422, "POST", path, boss, map[string]any{"name": "Same", "phone": "+94 77 123 4567", "stage": "new"}, "Lanka Hardware is on your list")
	do(422, "POST", path, rizna, map[string]any{"name": "Same", "phone": "0771234567", "stage": "new"}, "Someone in your team")
	do(422, "POST", path, boss, map[string]any{"name": "", "stage": "new"})
	do(422, "POST", path, boss, map[string]any{"name": "A", "stage": "new", "email": "x"}, "not an email")
	refused("POST", path, clerk, map[string]any{"name": "A", "stage": "new"})

	do(200, "GET", path, boss, nil, "total:2", "LKR 5,000.00", "Follow up today", "https://wa.me/94771234567", "user:Nimal")
	do(200, "GET", path+"?filter_show=due", boss, nil, "total:1", "Lanka Hardware")
	do(200, "GET", path, nimal, nil, "total:1", "Lanka Hardware")
	do(200, "GET", path, rizna, nil, "total:1", "Green Pharmacy")
	do(200, "GET", path, other, nil, "total:0")
	one := find("hardware", boss)
	for _, u := range []string{rizna, other} {
		refused("GET", one, u, nil)
		refused("PUT", one, u, map[string]any{"name": "Mine"})
		refused("DELETE", one, u, nil)
		refused("POST", one+"/actions/note", u, map[string]any{"what": "Call", "text": "x"})
		refused("POST", one+"/actions/won", u, map[string]any{})
		refused("POST", one+"/actions/pass", u, map[string]any{"to": "org2"})
	}
	refused("POST", one+"/actions/won", clerk, map[string]any{})

	refused("POST", one+"/actions/register", clerk, map[string]any{})
	refused("POST", one+"/actions/register", other, map[string]any{})
	do(200, "POST", one+"/actions/register", nimal, map[string]any{}, "Registered")
	refused("POST", one+"/actions/register", nimal, map[string]any{})
	do(409, "POST", find("green", boss)+"/actions/register", boss, map[string]any{}, "Somebody was first.")

	do(422, "POST", one+"/actions/note", nimal, map[string]any{"what": "Call", "next_at": "soon"})
	do(200, "POST", one+"/actions/note", nimal, map[string]any{"what": "Call", "text": "Wants a printer", "next_at": "2026-12-30"})
	do(200, "GET", one, boss, nil, "Wants a printer", "The nimal", "next_at:2026-12-30")
	do(200, "PUT", one, nimal, map[string]any{"stage": "demo"}) // moved on the board
	do(200, "GET", one, boss, nil, "state:Shown", "contact:Mr Silva", "value:5000")
	do(200, "PUT", one, nimal, map[string]any{"user_id": rizna})
	do(200, "GET", one, nimal, nil, "user:Nimal") // only the boss gives leads to others

	refused("POST", one+"/actions/offer", rizna, map[string]any{"offer": "pro"})
	refused("POST", one+"/actions/offer", nimal, map[string]any{"offer": "max"})
	do(200, "POST", one+"/actions/offer", nimal, map[string]any{"offer": "pro", "next_at": "2027-01-02"})
	do(200, "GET", one, boss, nil, "state:Offer sent", "value:4900", "next_at:2027-01-02")
	do(200, "GET", path, boss, nil, "https://wa.me/94771234567?text=Our+offer%3A+Pro%2C+LKR+4%2C900.00+a+month")
	refused("POST", one+"/actions/pass", boss, map[string]any{"to": "org3"})
	do(200, "POST", one+"/actions/pass", boss, map[string]any{"to": "org2"})
	refused("POST", one+"/actions/pass", boss, map[string]any{"to": "org2"})
	if told != "org2 Lanka Hardware" {
		t.Error(told)
	}
	if out := do(200, "GET", path, other, nil, "total:1", "Mr Silva"); strings.Contains(out, "Wants a printer") || strings.Contains(out, "5000") {
		t.Fatal("the notes went along", out)
	}
	there := find("hardware", other)
	do(200, "POST", there+"/actions/won", other, map[string]any{})
	do(200, "GET", one, boss, nil, "Kandy Tech: Won")

	two := find("green", boss)
	do(200, "POST", two+"/actions/lost", rizna, map[string]any{"reason": "Too dear"})
	do(200, "GET", two, rizna, nil, "state:Lost", "reason:Too dear")
	do(200, "POST", two+"/actions/reopen", rizna, map[string]any{})
	do(200, "DELETE", two, rizna, nil)
	do(200, "GET", path+"?filter_show=open", boss, nil, "total:1")
}

func TestLeadsWhatsApp(t *testing.T) {
	for in, want := range map[string]string{"077 123 4567": "94771234567", "+94 77 123 4567": "94771234567", "0094771234567": "94771234567",
		"94771234567": "94771234567", "771234567": "94771234567", "12": "", "+1 (212) 555-0100": "12125550100"} {
		if got := leads.WhatsApp(in, "94"); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
	if got := leads.WhatsApp("077 123 4567", ""); got != "" {
		t.Error(got)
	}
}
