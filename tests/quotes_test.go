package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/approval"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	rfq "github.com/hmmdlthf/golaravel/pkg/quotes"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/quotes"
)

// A clerk writes a quotation, the manager and finance approve it, the boss
// chooses the stages, and another org sees none of it.
func TestQuotesScreens(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	broken := errors.New("no stock")
	engine, err := rfq.New(rfq.Options{Store: &rfq.MemoryStore{}, Now: func() time.Time { return now },
		Maker: func(context.Context, string, *rfq.Quote) (*rfq.Made, error) {
			if broken != nil {
				return nil, broken
			}
			return &rfq.Made{ID: "5", Number: "SO-5"}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	is := func(roles ...string) func(ctx *filament.Context) bool {
		return func(ctx *filament.Context) bool {
			r, _ := who(ctx)
			return strings.Contains(" "+strings.Join(roles, " ")+" ", " "+r+" ")
		}
	}
	s, err := quotes.New(quotes.Config{Quotes: engine,
		Owner:  func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanSee: is("manager", "finance"), CanEdit: is("clerk", "boss"), CanManage: is("boss"),
		Person: func(ctx *filament.Context) approval.Person {
			r, _ := who(ctx)
			return approval.Person{ID: r, Name: r, Roles: []string{strings.ToUpper(r)}, Owner: r == "boss"}
		},
		Roles: func(context.Context) []forms.Option {
			return []forms.Option{{Value: "MANAGER", Label: "Shop manager"}, {Value: "FINANCE", Label: "Accounts"}}
		},
		Customers: func(*filament.Context, string, int) ([]rfq.Customer, error) {
			return []rfq.Customer{{ID: "7", Name: "Kade Mart"}}, nil
		},
		Items: func(*filament.Context, string, int) ([]quotes.Item, error) {
			return []quotes.Item{{ID: "p1", Name: "Hosting", Price: 2_500_00}}, nil
		},
		CustomerURL: func(_ *filament.Context, q *rfq.Quote) string { return "/q/" + q.ID },
		MadeURL:     func(m rfq.Made) string { return "/orders/" + m.ID },
		Explain:     func(err error) error { return filament.ActionConflict("The till says: " + err.Error()) },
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
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	var h http.Handler = app
	do := func(want int, method, path, user string, body any) string {
		t.Helper()
		code, out := relDo(t, h, method, path, user+"@org1", body)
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
	list, stages := booksAPI+quotes.SlugQuotes, booksAPI+quotes.SlugStages
	id := regexp.MustCompile(`\bid:([^\s\]]+)`)
	find := func(list, search, user string) string {
		t.Helper()
		m := id.FindStringSubmatch(do(200, "GET", list+"?search="+search, user, nil))
		if m == nil {
			t.Fatal("nothing called ", search)
		}
		return list + "/" + m[1]
	}

	// the stages
	do(403, "POST", stages, "clerk", map[string]any{"name": "X", "roles": []any{"MANAGER"}})
	has(do(422, "POST", stages, "boss", map[string]any{"name": "X", "roles": []any{"NOBODY"}}), "invalid choice")
	has(do(422, "POST", stages, "boss", map[string]any{"name": "X"}), "Choose who approves it")
	do(201, "POST", stages, "boss", map[string]any{"name": "Accounts", "roles": []any{"FINANCE"}, "amount": 1000, "discount": 10})
	do(201, "POST", stages, "boss", map[string]any{"name": "Shop", "roles": []any{"MANAGER"}})
	do(200, "POST", find(stages, "Shop", "boss")+"/actions/up", "boss", nil)
	has(do(200, "GET", find(stages, "Accounts", "boss"), "boss", nil), "last:Yes", "place:2", "1,000", "-10%", "who:Accounts")
	do(200, "POST", list+"/actions/settings", "boss", map[string]any{"days": 14, "terms": "Half now"})
	if code, _ := relDo(t, h, "POST", list+"/actions/settings", "clerk@org1", map[string]any{"days": 1}); code == 200 {
		t.Error("the clerk changed the settings")
	}

	// a customer asks
	q, err := engine.Ask(context.Background(), "org1", rfq.Request{Customer: rfq.Customer{Name: "Kamal", Email: "kamal@example.com"}, Message: "By March?",
		Lines: []rfq.Line{{Item: "p1", Name: "Hosting", Quantity: 2, List: 2_500_00, Data: []byte(`{"size":"L"}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	x := list + "/" + q.ID
	has(do(200, "GET", x, "clerk", nil), "New request", "By March?", "total:5000", "Half now")
	do(403, "PUT", x, "manager", map[string]any{"name": "Kamal"})
	lines := func(price any) []any {
		return []any{map[string]any{"key": "1", "item": `{"i":"p1","n":"Hosting","p":"2500"}`, "name": "Hosting", "quantity": 2, "price": price},
			map[string]any{"item": `{"i":"p1","n":"Hosting","p":"2500"}`}, map[string]any{"quantity": 1}}
	}
	do(200, "PUT", x, "clerk", map[string]any{"name": "Kamal", "email": "kamal@example.com", "lines": lines(2000)})
	if q, _ = engine.Quote(context.Background(), "org1", q.ID); len(q.Lines) != 2 || string(q.Lines[0].Data) != `{"size":"L"}` || q.Lines[1].List != 2_500_00 || q.Total() != 6_500_00 {
		t.Fatalf("%+v", q.Lines)
	}

	// it goes through the stages
	has(do(200, "POST", x+"/actions/send", "clerk", nil), "Shop")
	has(do(200, "GET", x, "clerk", nil), "Waits for approval", "wait:Shop", "off:13.33%", "by:Shop manager", "state:Later")
	has(do(200, "GET", list+"?filter_show=mine", "manager", nil), "total:1")
	has(do(200, "GET", list+"?filter_show=mine", "finance", nil), "total:0")
	do(422, "POST", x+"/actions/approve", "finance", nil)
	do(200, "POST", x+"/actions/approve", "manager", nil)
	do(200, "POST", x+"/actions/return", "finance", map[string]any{"why": "Too cheap"})
	has(do(200, "GET", x, "clerk", nil), "Sent back", "back:Too cheap", "back_by:finance")
	do(200, "PUT", x, "clerk", map[string]any{"lines": lines(2500)})
	do(200, "POST", x+"/actions/send", "clerk", nil)
	do(200, "POST", x+"/actions/approve", "manager", nil)
	has(do(200, "POST", x+"/actions/approve", "boss", nil), "sent to the customer")
	has(do(200, "GET", x, "clerk", nil), "With the customer", "until:2027-01-15", "link:/q/"+q.ID)
	do(200, "POST", x+"/actions/extend", "clerk", map[string]any{"until": "2027-02-01"})

	// accepted, but the order had to wait
	if _, err := engine.AcceptWith(context.Background(), "org1", q.ID, "Kamal P.", "no stock"); err != nil {
		t.Fatal(err)
	}
	has(do(200, "GET", list+"?filter_show=todo", "clerk", nil), "no stock", "total:1")
	has(do(409, "POST", x+"/actions/make", "clerk", nil), "The till says: no stock")
	broken = nil
	has(do(200, "POST", x+"/actions/make", "clerk", nil), "SO-5")
	has(do(200, "GET", x, "clerk", nil), "signed:Kamal P., 2027-01-01 09:00", "made:SO-5")
	do(403, "PUT", x, "clerk", map[string]any{"name": "Kamal"})

	// one that nobody asked for
	has(do(422, "POST", list, "clerk", map[string]any{"name": "City Books", "lines": lines(1)}), "phone number is needed")
	do(201, "POST", list, "clerk", map[string]any{"known": `{"i":"7","n":"Kade Mart"}`, "name": "Kade Mart", "phone": "0771234567", "lines": lines("")})
	k := find(list, "Kade", "clerk")
	do(200, "POST", k+"/actions/close", "clerk", map[string]any{"why": "Mistake"})
	has(do(200, "GET", list+"?filter_show=ended", "clerk", nil), "total:1", "Closed")

	// nobody else's
	do(403, "GET", list, "nobody", nil)
	if code, _ := relDo(t, h, "GET", x, "boss@org2", nil); code != 404 {
		t.Error("org2 reads it", code)
	}
}
