package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	bills "github.com/hmmdlthf/golaravel/pkg/invoice"
	"github.com/hmmdlthf/golaravel/pkg/ledger"
	papers "github.com/hmmdlthf/golaravel/pkg/sales"
	"github.com/hmmdlthf/golaravel/pkg/taxes"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/sales"
)

type salesApp struct {
	http.Handler
	screens *sales.Screens
	engine  *papers.Sales
	now     time.Time
	mails   []sales.Message
	quotes  []string // what became of them
}

// newSalesApp has a panel where the boss of org1 and org2 write papers, the
// clerk of org1 only looks, and others see nothing.
func newSalesApp(t *testing.T) *salesApp {
	t.Helper()
	a := &salesApp{now: time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)}
	now := func() time.Time { return a.now }
	b := books.New(books.Options{Ledger: ledger.New(ledger.Options{Tenancy: true, Now: now}), Now: now,
		Chart: func(owner string) []books.Account {
			if strings.HasSuffix(owner, "org1") {
				return books.WithAccounts(books.DefaultChart(), taxes.Accounts()...)
			}
			return books.DefaultChart()
		},
		Defaults: func(context.Context, string) books.Settings { return books.Settings{Base: "LKR"} }})
	business := func(_ context.Context, owner string) (brandkit.Business, error) {
		return brandkit.Business{Name: "Company " + owner}, nil
	}
	var err error
	a.engine, err = papers.New(papers.Options{Store: &papers.MemoryStore{}, Invoices: bills.New(bills.Options{Store: bills.NewMemoryStore(), Tenancy: true, Now: now}),
		Books: b, Now: now, Business: business, Currency: func(context.Context, string) (string, error) { return "LKR", nil }})
	if err != nil {
		t.Fatal(err)
	}
	key := []byte("0123456789abcdef0123456789abcdef")
	site, err := papers.NewSite(papers.SiteOptions{Sales: a.engine, Key: key, Path: "/papers"})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	a.screens, err = sales.New(sales.Config{Sales: a.engine, Site: site, Books: b, Business: business, Key: key, WhatsAppURL: "/wa", CountryCode: "94",
		Owner:   func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanSee:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" || r == "clerk" },
		CanEdit: func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" },
		Base:    func(_ context.Context, owner string) (string, error) { return "https://" + owner + ".example.com", nil },
		Customers: func(ctx *filament.Context) ([]sales.Customer, error) {
			_, org := who(ctx)
			return []sales.Customer{{Customer: papers.Customer{ID: "lead-" + org, Name: "Lanka Hardware", Phone: "077 123 4567", Email: "nimal@example.com"}, Group: "Lead"}}, nil
		},
		Offers: func(*filament.Context) ([]string, error) { return []string{"Pro plan, LKR 4,900.00 a month"}, nil },
		Send: func(_ context.Context, _ string, m sales.Message) error {
			a.mails = append(a.mails, m)
			return nil
		},
		OnQuote: func(_ context.Context, owner string, q *papers.Quote) {
			a.quotes = append(a.quotes, owner+" "+q.Customer.ID+" "+string(q.Status))
		},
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
	a.screens.Screens(p)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	a.Handler = app
	return a
}

func TestSalesScreens(t *testing.T) {
	a := newSalesApp(t)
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
	first := func(path string) string {
		t.Helper()
		m := id.FindStringSubmatch(do(200, "GET", path, "boss@org1", nil))
		if m == nil {
			t.Fatalf("no record at %s", path)
		}
		return path[:strings.IndexAny(path+"?", "?")] + "/" + m[1]
	}
	const boss, clerk = "boss@org1", "clerk@org1"
	quotes, invoices, repeats, items := booksAPI+sales.SlugQuotes, booksAPI+sales.SlugInvoices, booksAPI+sales.SlugRepeats, booksAPI+sales.SlugItems

	// settings and price list
	set := map[string]any{"pay_to": "BOC\n123", "pay_days": 7, "quote_days": 10, "tax_rate": 0, "quote_prefix": "Q-", "invoice_prefix": "INV-"}
	refused("POST", quotes+"/actions/settings", clerk, set)
	do(200, "POST", quotes+"/actions/settings", boss, set)
	set["quote_days"] = 900
	has(do(422, "POST", quotes+"/actions/settings", boss, set), "quote_days")
	refused("POST", items, clerk, map[string]any{"name": "Setup", "price": 100})
	do(201, "POST", items, boss, map[string]any{"name": "Setup and training", "price": 15000})
	has(do(200, "GET", items, clerk, nil), "Setup and training", "LKR 15,000.00")
	has(do(200, "GET", items, "boss@org2", nil), "total:0")

	// a quote with a customer and an item that are chosen, not typed
	form := do(200, "GET", quotes+"/form", boss, nil)
	has(form, "Lanka Hardware (Lead)", "Setup and training, LKR 15,000.00", "Pro plan", "2027-01-07")
	if !strings.Contains(form, "default:[map[quantity:1]]") {
		t.Fatalf("no open line: %s", form)
	}
	if strings.Contains(form, "Add tax") {
		t.Fatal("asks about tax without any")
	}
	pack := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	lead := func(org string) string {
		return pack(papers.Customer{ID: "lead-" + org, Name: "Lanka Hardware", Phone: "077 123 4567", Email: "nimal@example.com"})
	}
	item := pack(map[string]string{"n": "Setup and training", "p": "15000"})
	in := map[string]any{"customer": lead("org1"), "plus": "Pro plan, LKR 4,900.00 a month", "discount": 1000,
		"lines": []any{map[string]any{"item": item, "quantity": 1}, map[string]any{"name": "Cable", "quantity": 3, "price": 500.5}, map[string]any{}}}
	refused("POST", quotes, clerk, in)
	do(201, "POST", quotes, boss, in)
	in["customer"] = lead("org2")
	has(do(422, "POST", quotes, boss, in), "customer")
	has(do(422, "POST", quotes, boss, map[string]any{"lines": in["lines"]}), "name")
	has(do(422, "POST", quotes, boss, map[string]any{"name": "X", "lines": []any{map[string]any{"name": "Cable"}}}), "lines")
	q := first(quotes)
	got := do(200, "GET", q, clerk, nil)
	has(got, "Lanka Hardware", "Q-00001", "LKR 15,501.50", "state:Not sent", "until:2027-01-07", "price:500.5", "077 123 4567")
	do(200, "PUT", q, boss, map[string]any{"note": "See you soon"})
	has(do(200, "GET", q, boss, nil), "See you soon", "LKR 15,501.50")
	refused("PUT", q, clerk, map[string]any{"note": "x"})
	refused("GET", q, "boss@org2", nil)
	refused("GET", quotes, "nobody@org1", nil)

	// sent with WhatsApp and by email
	open := func(link string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.screens.ServeHTTP(w, httptest.NewRequest("GET", link, nil))
		return w
	}
	wa := regexp.MustCompile(`/wa\?[^\s\]"]+`)
	link := wa.FindString(do(200, "GET", quotes, boss, nil))
	w := open(link)
	to, _ := url.Parse(w.Header().Get("Location"))
	if w.Code != 303 || to.Host != "wa.me" || to.Path != "/94771234567" {
		t.Fatalf("whatsapp %q: %d %v", link, w.Code, to)
	}
	has(to.Query().Get("text"), "Hello Lanka Hardware, here is our quote Q-00001 for LKR 15,501.50", "7 January 2027", "Company org1", "https://org1.example.com/papers?")
	if w := open(strings.Replace(link, "org1", "org2", 1)); w.Code != 403 {
		t.Fatalf("a changed link: %d", w.Code)
	}
	if strings.Contains(do(200, "GET", quotes, clerk, nil), "/wa?") {
		t.Fatal("the clerk can send")
	}
	has(do(200, "GET", q, boss, nil), "Waiting for an answer", "sent_on:2026-12-28")
	refused("POST", q+"/actions/email", clerk, nil)
	has(do(200, "POST", q+"/actions/email", boss, map[string]any{}), "Sent to nimal@example.com")
	if m := a.mails[0]; m.Subject != "Quote Q-00001 from Company org1" || m.Kind != papers.QuotePaper || !strings.Contains(m.Link, "/papers?") {
		t.Fatalf("mail %+v", m)
	}

	// answered and billed
	refused("POST", q+"/actions/yes", clerk, nil)
	do(200, "POST", q+"/actions/yes", boss, nil)
	refused("PUT", q, boss, map[string]any{"note": "x"})
	do(200, "POST", q+"/actions/reopen", boss, nil)
	do(200, "POST", q+"/actions/no", boss, map[string]any{"reason": "Too expensive"})
	has(do(200, "GET", q, boss, nil), "Said no", "Too expensive")
	do(200, "POST", q+"/actions/reopen", boss, nil)
	do(200, "POST", q+"/actions/yes", boss, nil)
	do(200, "POST", q+"/actions/bill", boss, nil)
	refused("DELETE", q, boss, nil)
	if got := strings.Join(a.quotes, ","); got != "org1 lead-org1 sent,org1 lead-org1 sent,org1 lead-org1 accepted,org1 lead-org1 declined,org1 lead-org1 accepted,org1 lead-org1 billed" {
		t.Fatalf("events %s", got)
	}

	// the invoice: numbered, late, paid in two parts, one taken back
	i := first(invoices)
	has(do(200, "GET", i, clerk, nil), "Draft", "Q-00001", "LKR 15,501.50")
	do(200, "PUT", i, boss, map[string]any{"days": 3})
	refused("POST", i+"/actions/email", boss, nil)
	refused("POST", i+"/actions/issue", clerk, nil)
	has(do(200, "POST", i+"/actions/issue", boss, nil), "It is invoice INV-")
	refused("PUT", i, boss, map[string]any{"days": 4})
	refused("DELETE", i, boss, nil)
	has(do(200, "GET", i, boss, nil), "To be paid", "due:2026-12-31", "owed:LKR 15,501.50")
	a.now = a.now.AddDate(0, 0, 8)
	has(do(200, "GET", invoices+"?filter_show=late", boss, nil), "total:1", "Late")
	w = open(wa.FindString(do(200, "GET", invoices, boss, nil)))
	to, _ = url.Parse(w.Header().Get("Location"))
	has(to.Query().Get("text"), "a friendly reminder: LKR 15,501.50", "was due on 31 December 2026")
	pay := map[string]any{"amount": 5000, "date": "2027-01-04", "money": books.Bank, "reference": "T1"}
	refused("POST", i+"/actions/pay", clerk, pay)
	has(do(200, "POST", i+"/actions/pay", boss, pay), "LKR 10,501.50 is still to pay")
	pay["amount"] = 20000
	has(do(422, "POST", i+"/actions/pay", boss, pay), "amount")
	delete(pay, "amount")
	has(do(200, "POST", i+"/actions/pay", boss, pay), "is paid")
	do(200, "POST", i+"/actions/undo", boss, nil)
	pay["held"] = 501.5
	has(do(200, "GET", i+"/actions/pay/form", boss, nil), "tax they kept back")
	has(do(200, "POST", i+"/actions/pay", boss, pay), "is paid")
	has(do(200, "GET", i, clerk, nil), "LKR 10,000.00", "reference:T1, tax they kept back")
	do(200, "POST", i+"/actions/undo", boss, nil)
	delete(pay, "held")
	has(do(200, "GET", i, clerk, nil), "owed:LKR 10,501.50", "reference:T1")
	has(do(200, "POST", i+"/actions/credit", boss, map[string]any{"amount": 501.5, "reason": "Less cable"}), "Credit note")
	refused("POST", i+"/actions/cancel", boss, nil)
	do(200, "POST", i+"/actions/give_up", boss, map[string]any{"reason": "Closed"})
	has(do(200, "GET", i, boss, nil), "Given up", "Closed")
	has(do(200, "POST", i+"/actions/pay", boss, pay), "is paid")

	// one written by itself, with a name typed over a chosen customer
	do(201, "POST", invoices, boss, map[string]any{"name": "Kandy Bakery", "lines": []any{map[string]any{"name": "Visit", "price": "2500"}}, "days": 0})
	b := first(invoices + "?search=kandy")
	do(200, "POST", b+"/actions/issue", boss, nil)
	do(200, "POST", b+"/actions/cancel", boss, map[string]any{"reason": "Mistake"})
	has(do(200, "GET", b, boss, nil), "Canceled", "Mistake")
	has(do(200, "GET", quotes+"/form", boss, nil), "Kandy Bakery")

	// a repeating one
	refused("POST", repeats, clerk, nil)
	do(201, "POST", repeats, boss, map[string]any{"name": "Kandy Bakery", "lines": []any{map[string]any{"name": "Support", "price": 3000}}, "months": "1", "next": "2027-01-05"})
	r := first(repeats)
	has(do(200, "GET", r, clerk, nil), "Every month", "Running", "LKR 3,000.00")
	made, err := a.engine.Run(context.Background(), "org1")
	if err != nil || len(made) != 1 {
		t.Fatalf("%d made, %v", len(made), err)
	}
	do(200, "POST", r+"/actions/stop", boss, nil)
	has(do(200, "GET", r, boss, nil), "Stopped", "made:1")
	do(200, "POST", r+"/actions/start", boss, nil)
	do(200, "DELETE", r, boss, nil)

	// with a tax
	set["quote_days"], set["tax_rate"], set["tax_name"] = 10, 18, "VAT"
	do(200, "POST", invoices+"/actions/settings", boss, set)
	has(do(200, "GET", invoices+"/form", boss, nil), "Add tax")
	do(201, "POST", quotes, boss, map[string]any{"name": "Taxed", "taxed": true, "lines": []any{map[string]any{"name": "Visit", "price": 1000}}})
	has(do(200, "GET", quotes+"?search=taxed", boss, nil), "LKR 1,180.00", "LKR 180.00")
}
