package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	deals "github.com/hmmdlthf/golaravel/pkg/contracts"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"

	"github.com/golaravel/gofilament/pkg/contracts"
	"github.com/golaravel/gofilament/pkg/filament"
)

type dealBills struct{ made []deals.Bill }

func (b *dealBills) Bill(_ context.Context, _ string, x deals.Bill) (deals.Paper, error) {
	var n int64
	for _, l := range x.Lines {
		if l.Name == "Broken" {
			return deals.Paper{}, errors.New("over the limit")
		}
		n += l.Quantity * l.Price
	}
	b.made = append(b.made, x)
	id := strconv.Itoa(len(b.made))
	return deals.Paper{ID: id, Number: "INV-" + id, Total: n}, nil
}
func (b *dealBills) Covered(context.Context, string, deals.Bill) error { return nil }

// The boss writes contracts and makes their invoices, the clerk only looks,
// and another org sees none of it.
func TestContractsScreens(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	bills := &dealBills{}
	engine, err := deals.New(deals.Options{Store: &deals.MemoryStore{}, Biller: bills, Now: func() time.Time { return now },
		Time: func(context.Context, string, string, string) (int, error) { return 90, nil }})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	people := []deals.Customer{{ID: "7", Name: "Kade Mart", Email: "kade@example.com"}, {ID: "8", Name: "City Books"}}
	s, err := contracts.New(contracts.Config{Contracts: engine, Auto: true, Mail: true,
		Owner:   func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanSee:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r != "nobody" },
		CanEdit: func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" },
		Customers: func(_ *filament.Context, q string, _ int) (out []deals.Customer, _ error) {
			for _, c := range people {
				if strings.Contains(strings.ToLower(c.Name), strings.ToLower(q)) {
					out = append(out, c)
				}
			}
			return
		},
		Customer: func(_ *filament.Context, id string) (deals.Customer, error) {
			for _, c := range people {
				if c.ID == id {
					return c, nil
				}
			}
			return deals.Customer{}, errors.New("no such customer")
		},
		Items: func(*filament.Context, string, int) ([]contracts.Item, error) {
			return []contracts.Item{{ID: "p1", Name: "Hosting", Price: 2_500_00}}, nil
		},
		InvoiceURL: func(id string) string { return "/invoices/" + id },
		Unpaid:     func(_ *filament.Context, ids []string) (map[string]int64, error) { return map[string]int64{"1": 500_00}, nil },
		Explain:    func(err error) error { return filament.ActionConflict("The till says: " + err.Error()) },
	})
	if err != nil {
		t.Fatal(err)
	}
	p := filament.NewPanel("admin").Path("/admin").Login().TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
		if token == "" {
			return nil, errors.New("bad token")
		}
		return &filament.PanelUser{ID: token, Login: token}, nil
	})
	s.Screens(p)
	p.Widgets(s.Income(), s.Ending())
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	var h http.Handler = app
	do := func(want int, method, path, user string, body any) string {
		t.Helper()
		code, out := relDo(t, h, method, path, user, body)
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
	const boss, clerk = "boss@org1", "clerk@org1"
	list, stages, keys := booksAPI+contracts.SlugContracts, booksAPI+contracts.SlugStages, booksAPI+contracts.SlugLicences
	id := regexp.MustCompile(`\bid:([^\s\]]+)`)
	find := func(list, search string) string {
		t.Helper()
		m := id.FindStringSubmatch(do(200, "GET", list+"?search="+search, boss, nil))
		if m == nil {
			t.Fatal("nothing called ", search)
		}
		return list + "/" + m[1]
	}

	if out := do(200, "GET", "/admin/api/widgets", boss, nil); strings.Contains(out, "Contracts bring") {
		t.Error("an empty dashboard shows contracts")
	}
	support := map[string]any{"name": "Support", "customer": "7", "kind": "repeats", "months": "1", "start": "2027-01-01", "end": "2027-01-20", "term": "12",
		"hours": "2.5", "rate": "4000", "keep": true, "auto": true,
		"lines":  []any{map[string]any{"item": `{"i":"p1","n":"Hosting","p":"2500"}`, "quantity": 2}, map[string]any{"name": "Help desk", "price": "10000.50"}, map[string]any{"quantity": 1}},
		"stages": []any{map[string]any{}}}
	do(403, "POST", list, clerk, support)
	has(do(422, "POST", list, boss, map[string]any{"name": "X", "customer": "9", "kind": "repeats", "lines": support["lines"], "months": "1"}), "customer", "Choose a customer")
	has(do(422, "POST", list, boss, map[string]any{"name": "X", "customer": "7", "kind": "repeats", "months": "1", "lines": []any{map[string]any{"name": "A"}}}), "type a price")
	do(201, "POST", list, boss, support)
	x := find(list, "Support")
	has(do(200, "GET", x, clerk, nil), "C-0001", "Kade Mart", "To invoice", "Every month", "Renews after 2027-01-20", "1 h 30 min of 2 h 30 min", "15000.5", "2027-01-01 to 2027-01-31")
	has(do(200, "GET", list+"?filter_show=due", boss, nil), "total:1")
	do(422, "POST", x+"/actions/bill", clerk, nil)
	has(do(200, "POST", x+"/actions/bill", boss, nil), "Invoice INV-1 is made")
	if l := bills.made[0].Lines; len(l) != 2 || l[0] != (deals.Line{Item: "p1", Name: "Hosting", Quantity: 2, Price: 2_500_00}) || l[1].Price != 10_000_50 {
		t.Fatalf("%+v", l)
	}
	has(do(200, "GET", x, boss, nil), "INV-1", "unpaid:500", "state:Active", "next:2027-02-01")
	do(422, "POST", x+"/actions/bill", boss, nil) // nothing is due
	do(200, "POST", x+"/actions/raise", boss, map[string]any{"percent": -10})
	has(do(200, "GET", x, boss, nil), "total:13500.45")

	// what the form shows can be saved again as it is
	form := map[string]any{"name": "Support and hosting", "customer": "7", "kind": "repeats", "months": "1", "next": "2027-02-01", "start": "2027-01-01", "end": "2027-01-20", "term": "12",
		"lines": []any{map[string]any{"item": `{"i":"p1","n":"Hosting","p":"2250"}`, "name": "Hosting", "quantity": 2, "price": 2250}}}
	do(200, "PUT", x, boss, form)
	do(200, "POST", x+"/actions/pause", boss, map[string]any{"why": "Didn't pay"})
	has(do(200, "GET", x, boss, nil), "state:Paused", "Paused: Didn't pay", "total:4500")
	has(do(409, "DELETE", x, boss, nil), "End it instead")
	do(404, "GET", x, "boss@org2", nil)
	do(403, "GET", list, "nobody@org1", nil)

	// a licence that is paid with it
	domain := map[string]any{"kind": "Domain name", "name": "kademart.example", "customer": "7", "end": "2027-01-10", "contract": strings.TrimPrefix(x, list+"/"), "new_key": true}
	has(do(422, "POST", keys, boss, map[string]any{"kind": "Hosting", "name": "a", "customer": "8", "contract": domain["contract"]}), "contract")
	do(201, "POST", keys, boss, domain)
	d := find(keys, "kademart")
	has(do(200, "GET", d, clerk, nil), "state:On hold", "C-0001 Support")
	do(200, "POST", x+"/actions/resume", boss, nil)
	has(do(200, "GET", d, clerk, nil), "state:Ends soon")
	has(do(200, "GET", "/admin/api/widgets", boss, nil), "Contracts bring in a month", "that end soon", "kademart.example")
	if out := do(200, "GET", "/admin/api/widgets", "boss@org2", nil); strings.Contains(out, "kademart") || strings.Contains(out, "Contracts bring") {
		t.Error("org2 sees", out)
	}
	has(do(200, "POST", d+"/actions/renew", boss, map[string]any{"months": "12"}), "2028-01-10")
	do(200, "POST", d+"/actions/block", boss, map[string]any{"why": "Shared"})
	has(do(200, "GET", keys+"?filter_show=off", boss, nil), "Blocked", "total:1")
	do(200, "POST", d+"/actions/allow", boss, nil)

	// a project in stages
	do(201, "POST", list, boss, map[string]any{"name": "Website", "customer": "8", "kind": "stages", "stages": []any{
		map[string]any{"name": "On signing", "amount": 50000}, map[string]any{"name": "Live", "amount": 30000, "day": "2026-12-01"}}})
	w := find(list, "Website")
	has(do(200, "GET", stages, clerk, nil), "Live", "state:Late", "City Books", "total:2")
	has(do(200, "POST", w+"/actions/next_stage", boss, nil), "On signing is done")
	live := find(stages, "Live")
	do(200, "POST", live+"/actions/done", boss, nil)
	do(200, "POST", live+"/actions/undone", boss, nil)
	has(do(200, "POST", w+"/actions/bill", boss, nil), "INV-2")
	has(do(200, "GET", w, boss, nil), "1 of 2 stages invoiced", "paper:INV-2")
	has(do(200, "GET", stages+"?filter_show=invoiced", boss, nil), "total:1", "On signing")
	do(200, "POST", w+"/actions/stop", boss, map[string]any{"day": "2027-01-01", "why": "Changed their mind"})
	has(do(200, "GET", list+"?filter_show=ended", boss, nil), "Website", "total:1")
	do(200, "POST", w+"/actions/reopen", boss, nil)

	// the app's own refusal reaches the person
	do(201, "POST", list, boss, map[string]any{"name": "Bad", "customer": "8", "kind": "repeats", "months": "1", "lines": []any{map[string]any{"name": "Broken", "price": 5}}})
	has(do(409, "POST", find(list, "Bad")+"/actions/bill", boss, nil), "The till says: over the limit")
}
