package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/books"
	spent "github.com/hmmdlthf/golaravel/pkg/costs"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/ledger"
	"github.com/hmmdlthf/golaravel/pkg/storage"
	"github.com/hmmdlthf/golaravel/pkg/taxes"

	"github.com/golaravel/gofilament/pkg/costs"
	"github.com/golaravel/gofilament/pkg/filament"
)

type costsApp struct {
	http.Handler
	engine *spent.Costs
	claims []string
}

// newCostsApp has a panel where the boss of org1 and org2 write costs, the
// clerk of org1 only looks, and helpers hand in what they paid.
func newCostsApp(t *testing.T) *costsApp {
	t.Helper()
	a := &costsApp{}
	// a second later each time: the newest cost comes first
	var asked atomic.Int64
	now := func() time.Time {
		return time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC).Add(time.Duration(asked.Add(1)) * time.Second)
	}
	b := books.New(books.Options{Ledger: ledger.New(ledger.Options{Tenancy: true, Now: now}), Now: now,
		Chart: func(owner string) []books.Account {
			if strings.HasSuffix(owner, "org1") {
				return books.WithAccounts(books.DefaultChart(), taxes.Accounts()...)
			}
			return books.DefaultChart()
		},
		Defaults: func(context.Context, string) books.Settings { return books.Settings{Base: "LKR"} }})
	var err error
	a.engine, err = spent.New(spent.Options{Store: &spent.MemoryStore{}, Books: b, Now: now,
		Currency: func(context.Context, string) (string, error) { return "LKR", nil }})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	s, err := costs.New(costs.Config{Costs: a.engine, Disk: "costs-test",
		Owner:    func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanSee:   func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" || r == "clerk" },
		CanEdit:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" },
		CanClaim: func(ctx *filament.Context) bool { r, _ := who(ctx); return r != "boss" && r != "nobody" },
		UserName: func(ctx *filament.Context) string { r, _ := who(ctx); return strings.ToUpper(r) },
		OnClaim: func(_ context.Context, owner string, c *spent.Cost) {
			a.claims = append(a.claims, owner+" "+c.ClaimBy.Name+" "+c.Decision)
		}})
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
	a.Handler = app
	return a
}

func TestCostsScreens(t *testing.T) {
	storage.RegisterDisk("costs-test", storage.NewMemoryDriver())
	a := newCostsApp(t)
	do := func(want int, method, path, user string, body any) string {
		t.Helper()
		code, out := relDo(t, a, method, path, user, body)
		if code != want {
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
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
	refused := func(method, path, user string, body any) {
		t.Helper()
		if code, out := relDo(t, a, method, path, user, body); code < 400 {
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
		}
	}
	id := regexp.MustCompile(`\bid:([^\s\]]+)`)
	first := func(path, user string) string {
		t.Helper()
		m := id.FindStringSubmatch(do(200, "GET", path, user, nil))
		if m == nil {
			t.Fatalf("no record at %s", path)
		}
		return path[:strings.IndexAny(path+"?", "?")] + "/" + m[1]
	}
	const boss, clerk, helper = "boss@org1", "clerk@org1", "helper@org1"
	list, repeats, suppliers, mine := booksAPI+costs.SlugCosts, booksAPI+costs.SlugRepeats, booksAPI+costs.SlugSuppliers, booksAPI+costs.SlugClaims

	// a supplier, and a bill of theirs to pay later
	refused("POST", suppliers, clerk, map[string]any{"name": "Printer House"})
	do(201, "POST", suppliers, boss, map[string]any{"name": "Printer House", "pay_to": "BOC 123"})
	has(do(422, "POST", suppliers, boss, map[string]any{"name": "printer house"}), "on your list")
	form := do(200, "GET", list+"/form", boss, nil)
	has(form, "Printer House", "Office and phone", "Not paid yet", "Your own money", "2026-12-28", "default:1000")
	sid := strings.TrimPrefix(first(suppliers, boss), suppliers+"/")
	bill := map[string]any{"amount": 85000, "for": "6800", "money": "later", "supplier_id": sid, "date": "2026-12-20", "due": "2026-12-27", "number": "A-7"}
	bill2 := map[string]any{"amount": 100, "for": "6800", "money": "later", "supplier": "Printer House", "date": "2026-12-20", "due": "2026-12-27"}
	refused("POST", list, clerk, bill)
	do(201, "POST", list, boss, bill)
	has(do(422, "POST", list, boss, bill), "number")
	has(do(422, "POST", list, boss, map[string]any{"amount": 0, "for": "6800", "money": "1000", "date": "2026-12-20"}), "amount")
	c := first(list, boss)
	has(do(200, "GET", c, clerk, nil), "title:Printer House", "state:Late", "LKR 85,000.00", "BOC 123")
	has(do(200, "GET", list+"?filter_show=late", clerk, nil), "Printer House")
	has(do(200, "GET", list+"?filter_show=paid", clerk, nil), "total:0")
	refused("GET", c, "boss@org2", nil)
	has(do(200, "GET", suppliers, clerk, nil), "owed:LKR 85,000.00")

	// pay a part, then the rest
	pay := map[string]any{"amount": 40000, "date": "2026-12-28", "money": "1000"}
	refused("POST", c+"/actions/pay", clerk, pay)
	has(do(200, "POST", c+"/actions/pay", boss, pay), "LKR 45,000.00 is still to pay")
	has(do(422, "POST", c+"/actions/pay", boss, map[string]any{"amount": 90000, "date": "2026-12-28", "money": "1000"}), "amount")
	do(200, "PUT", c, boss, map[string]any{"note": "Call first"})
	has(do(200, "GET", c, boss, nil), "Call first", "title:Printer House", "owed:LKR 45,000.00")
	delete(pay, "amount")
	do(200, "POST", c+"/actions/pay", boss, pay)
	has(do(200, "GET", c, boss, nil), "state:Paid", "from:Bank")
	do(200, "POST", c+"/actions/undo", boss, nil)
	has(do(200, "GET", c, boss, nil), "owed:LKR 45,000.00")
	// tax kept back is asked only where the books have an account for it
	has(do(200, "GET", c+"/actions/pay/form", boss, nil), "tax you kept back")
	do(201, "POST", list, "boss@org2", bill2)
	if s := do(200, "GET", first(list, "boss@org2")+"/actions/pay/form", "boss@org2", nil); !strings.Contains(s, "Paid from") || strings.Contains(s, "tax you kept back") {
		t.Fatalf("org2 keeps no tax: %s", s)
	}
	pay["held"] = 45000
	has(do(422, "POST", c+"/actions/pay", boss, pay), "held", "part of the payment")
	pay["held"] = 2250
	do(200, "POST", c+"/actions/pay", boss, pay)
	has(do(200, "GET", c, boss, nil), "state:Paid", "LKR 2,250.00 kept back as tax")
	do(200, "POST", c+"/actions/undo", boss, nil)
	do(200, "PUT", c, boss, map[string]any{"supplier_id": sid, "supplier": "Another shop"})
	has(do(200, "GET", c, boss, nil), "title:Another shop")
	do(200, "DELETE", c, boss, nil)

	// what a helper paid
	refused("GET", list, helper, nil)
	refused("GET", suppliers, helper, nil)
	claim := map[string]any{"amount": 900, "for": "6500", "supplier": "Filling station", "date": "2026-12-28"}
	has(do(422, "POST", mine, helper, map[string]any{"amount": 900, "for": "6500", "date": "2026-12-28", "file": "org2/secret.pdf"}), "file")
	do(201, "POST", mine, helper, claim)
	m := first(mine, helper)
	has(do(200, "GET", m, helper, nil), "state:Waiting", "supplier:Filling station")
	refused("GET", m, clerk, nil)
	do(200, "PUT", m, helper, map[string]any{"amount": 950})
	refused("PUT", m, clerk, map[string]any{"amount": 1})
	refused("DELETE", m, clerk, nil)
	c = list + strings.TrimPrefix(m, mine)
	refused("POST", c+"/actions/approve", helper, nil)
	refused("POST", c+"/actions/approve", clerk, nil)
	has(do(200, "GET", list+"?filter_show=claims", boss, nil), "HELPER", "LKR 950.00")
	do(200, "POST", c+"/actions/approve", boss, nil)
	has(do(200, "GET", m, helper, nil), "state:You get it back", "BOSS, 2026-12-28")
	refused("PUT", m, helper, map[string]any{"amount": 9000})
	do(200, "POST", c+"/actions/pay", boss, map[string]any{"date": "2026-12-28", "money": "1010"})
	has(do(200, "GET", m, helper, nil), "state:Paid back")
	do(201, "POST", mine, helper, claim)
	m = first(mine, helper)
	if m == mine+strings.TrimPrefix(c, list) {
		t.Fatal("the new claim isn't the first")
	}
	c = list + strings.TrimPrefix(m, mine)
	has(do(422, "POST", c+"/actions/decline", boss, map[string]any{"reason": ""}), "reason")
	do(200, "POST", c+"/actions/decline", boss, map[string]any{"reason": "Not for work"})
	has(do(200, "GET", m, helper, nil), "Not paid back", "Not for work")
	if got := fmt.Sprint(a.claims); got != "[org1 HELPER  org1 HELPER yes org1 HELPER  org1 HELPER no]" {
		t.Fatal(got)
	}

	// the rent
	rent := map[string]any{"amount": 50000, "for": "6400", "supplier": "Landlord", "months": "1", "days": 5, "next": "2026-12-28"}
	refused("POST", repeats, clerk, rent)
	do(201, "POST", repeats, boss, rent)
	if made, err := a.engine.Run(context.Background(), "org1"); err != nil || len(made) != 1 {
		t.Fatal(made, err)
	}
	has(do(200, "GET", repeats, clerk, nil), "next:2027-01-28", "Every month", "LKR 50,000.00")
	r := first(repeats, boss)
	do(200, "POST", r+"/actions/stop", boss, nil)
	has(do(200, "GET", repeats, clerk, nil), "state:Stopped")
	do(200, "DELETE", r, boss, nil)
	has(do(200, "GET", list+"?filter_show=owed", clerk, nil), "Landlord", "due:2027-01-02")
	has(do(200, "GET", "/admin/api/widgets", clerk, nil), "What you have to pay", "Landlord", "LKR 50,000.00")
	if strings.Contains(do(200, "GET", "/admin/api/widgets", helper, nil), "Landlord") {
		t.Fatal("the helper sees what there is to pay")
	}
}
