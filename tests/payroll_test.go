package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/ledger"
	salaries "github.com/hmmdlthf/golaravel/pkg/payroll"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/payroll"
)

// newPayrollApp has a panel where the boss of org1 and org2 pay salaries,
// the clerk of org1 only looks, and others see their own payslips.
func newPayrollApp(t *testing.T) (http.Handler, *payroll.Screens, *books.Books) {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) }
	b := books.New(books.Options{Ledger: ledger.New(ledger.Options{Tenancy: true, Now: now}), Now: now,
		Defaults: func(context.Context, string) books.Settings { return books.Settings{Base: "LKR"} },
		Chart: func(string) []books.Account {
			return books.WithAccounts(books.DefaultChart(), salaries.Accounts()...)
		}})
	pr, err := salaries.New(salaries.Options{Store: &salaries.MemoryStore{}, Books: b, Now: now,
		Rules: func(_ context.Context, owner string) salaries.Rules {
			if owner == "org2" {
				return salaries.Rules{Currency: "USD"}
			}
			return salaries.SriLanka()
		}})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	s, err := payroll.New(payroll.Config{Payroll: pr, Books: b, Key: []byte("0123456789abcdef0123456789abcdef"), FilesURL: "/files",
		Owner:   func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanSee:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" || r == "clerk" },
		CanEdit: func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" },
		Users: func(ctx *filament.Context) ([]payroll.User, error) {
			_, org := who(ctx)
			return []payroll.User{{ID: "nimal@" + org, Name: "Nimal's sign-in"}, {ID: "rizna@" + org, Name: "Rizna's sign-in"}}, nil
		},
		Business: func(_ context.Context, owner string) (brandkit.Business, error) {
			return brandkit.Business{Name: "Company " + owner}, nil
		},
		Contributions: "EPF and ETF", Tax: "APIT",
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
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app, s, b
}

func TestPayrollScreens(t *testing.T) {
	app, files, b := newPayrollApp(t)
	do := func(want int, method, path, user string, body any) string {
		t.Helper()
		code, out := relDo(t, app, method, path, user, body)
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
		if code, out := relDo(t, app, method, path, user, body); code < 400 {
			t.Fatalf("%s %s as %s: %d %v", method, path, user, code, out)
		}
	}
	const boss, clerk, nimal, rizna = "boss@org1", "clerk@org1", "nimal@org1", "rizna@org1"
	people, slips := booksAPI+payroll.SlugPeople, booksAPI+payroll.SlugPayslips
	advances, dues, mine := booksAPI+payroll.SlugAdvances, booksAPI+payroll.SlugDues, booksAPI+payroll.SlugMine
	id := regexp.MustCompile(`\bid:([^\s\]]+)`)
	first := func(path, user string) string {
		t.Helper()
		m := id.FindStringSubmatch(do(200, "GET", path, user, nil))
		if m == nil {
			t.Fatalf("no record at %s", path)
		}
		return m[1]
	}

	// people
	has(do(200, "GET", people+"/form", boss, nil), "EPF and ETF", "APIT", "Nimal's sign-in")
	if s := do(200, "GET", people+"/form", "boss@org2", nil); strings.Contains(s, "EPF and ETF") {
		t.Fatalf("org2 has no such law: %s", s)
	}
	in := map[string]any{"name": "Nimal", "title": "Sales", "user_id": nimal, "per": "month", "pay": 200000, "currency": "LKR", "hour_rate": 1000,
		"contributions": true, "taxed": true, "bank": "BOC\n123",
		"items": []any{map[string]any{"name": "Travel", "kind": "allowance", "amount": 10000}}}
	do(201, "POST", people, boss, in)
	do(201, "POST", people, boss, map[string]any{"name": "Rizna", "user_id": rizna, "per": "day", "pay": 3000, "currency": "LKR", "contributions": false, "taxed": false})
	has(do(422, "POST", people, boss, map[string]any{"name": "Kasun", "user_id": nimal, "per": "month", "pay": 1, "currency": "LKR"}), "already signs in")
	has(do(422, "POST", people, boss, map[string]any{"name": "Kasun", "user_id": "x@org2", "per": "month", "pay": 1, "currency": "LKR"}), "not a valid choice")
	has(do(200, "GET", people, clerk, nil), "total:2", "LKR 200,000.00 a month", "Travel +10,000.00", "EPF and ETF, APIT")
	has(do(200, "GET", people+"?search=riz", clerk, nil), "total:1")
	refused("POST", people, clerk, in)
	refused("GET", people, nimal, nil)
	one := people + "/" + first(people+"?search=nimal", boss)
	has(do(200, "GET", one, boss, nil), "pay:200000", "hour_rate:1000", "amount:10000")
	do(200, "PUT", one, boss, map[string]any{"phone": "077"})
	has(do(200, "GET", one, boss, nil), "phone:077", "pay:200000", "amount:10000")
	if s := do(200, "GET", people, "boss@org2", nil); strings.Contains(s, "Nimal") {
		t.Fatalf("org2 sees org1's people: %s", s)
	}

	// an advance
	do(201, "POST", advances, boss, map[string]any{"person_id": strings.TrimPrefix(one, people+"/"), "amount": 5000, "date": "2026-12-10", "money": books.Bank})
	has(do(422, "POST", advances, boss, map[string]any{"person_id": strings.TrimPrefix(one, people+"/"), "amount": 0, "date": "2026-12-10", "money": books.Bank}),
		"more than zero")
	has(do(200, "GET", advances, clerk, nil), "Nimal", "To take back", "LKR 5,000.00")
	refused("GET", advances, nimal, nil)

	// payslips: made, filled in, paid
	act := func(name string) string { return slips + "/actions/" + name }
	refused("POST", act("make"), clerk, map[string]any{"month": "2026-12"})
	has(do(200, "POST", act("make"), boss, map[string]any{"month": "2026-12"}), "2 payslips made")
	has(do(200, "POST", act("make"), boss, map[string]any{"month": "2026-12"}), "Everyone has a payslip")
	has(do(200, "GET", slips, clerk, nil), "December 2026", "Not ready", "Fill in the days")
	n := slips + "/" + first(slips+"?search=nimal", boss)
	r := slips + "/" + first(slips+"?search=rizna", boss)
	refused("PUT", n, clerk, map[string]any{"hours": 5})
	do(200, "PUT", n, boss, map[string]any{"hours": 5, "items": []any{map[string]any{"name": "Bonus", "kind": "extra", "amount": 5000}}})
	// 200,000 + 10,000 + 5,000 + 5,000 = 220,000; EPF 8% of 210,000 = 16,800;
	// APIT 220,000 × 6% − 9,000 = 4,200; advance 5,000
	has(do(200, "GET", n, boss, nil), "earned:LKR 220,000.00", "net:LKR 194,000.00", "state:To pay", "hours:5")
	has(do(200, "GET", n+"/relations/lines", boss, nil), "LKR 16,800.00 (8%)", "LKR 25,200.00 (12%)", "LKR 4,200.00", "Bonus")
	refused("GET", n+"/relations/lines", nimal, nil)
	has(do(200, "GET", mine, nimal, nil), "total:0")

	pay := map[string]any{"month": "2026-12", "date": "2026-12-28", "money": books.Bank, "reference": "T1"}
	has(do(422, "POST", act("pay_month"), boss, map[string]any{"month": "2026-12", "date": "2027-01-28", "money": books.Bank}), "still to come")
	refused("POST", act("pay_month"), clerk, pay)
	has(do(200, "POST", act("pay_month"), boss, pay), "1 paid, LKR 194,000.00. Not ready: Rizna")
	refused("POST", r+"/actions/pay", boss, pay)
	do(200, "PUT", r, boss, map[string]any{"per": "day", "days": 20})
	has(do(200, "POST", r+"/actions/pay", boss, pay), "LKR 60,000.00 paid to Rizna")
	refused("PUT", n, boss, map[string]any{"hours": 6})
	refused("DELETE", n, boss, nil)
	has(do(200, "GET", advances, boss, nil), "Paid back")

	// everyone's own payslips, and the PDF
	list := do(200, "GET", mine, nimal, nil)
	has(list, "total:1", "LKR 194,000.00")
	own := mine + strings.TrimPrefix(n, slips)
	has(do(200, "GET", own+"/relations/lines", nimal, nil), "Bonus")
	refused("GET", own, rizna, nil)
	refused("GET", own+"/relations/lines", rizna, nil)
	refused("GET", mine, clerk, nil) // is on nobody's payroll
	link := regexp.MustCompile(`/files\?[^\s\]"]+`).FindString(list)
	open := func(link string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		files.ServeHTTP(w, httptest.NewRequest("GET", link, nil))
		return w
	}
	if w := open(link); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "%PDF") || !strings.Contains(w.Header().Get("Content-Disposition"), "payslip-2026-12-nimal.pdf") {
		t.Fatalf("the PDF at %q: %d %v", link, w.Code, w.Header())
	}
	if w := open(strings.Replace(link, "org1", "org2", 1)); w.Code != 403 {
		t.Fatalf("a changed link: %d", w.Code)
	}

	// what is owed to the funds and the tax office
	has(do(200, "GET", dues, clerk, nil), "total:3", "EPF", "LKR 42,000.00", "ETF", "LKR 6,300.00", "LKR 4,200.00", "by:2027-01-15")
	d := dues + "/" + first(dues+"?search=EPF", boss)
	refused("POST", dues+"/actions/employer", clerk, map[string]any{"zone": "A", "number": "12345"})
	has(do(422, "POST", dues+"/actions/employer", boss, map[string]any{"zone": "A", "number": "12 x"}), "only the digits")
	do(200, "POST", dues+"/actions/employer", boss, map[string]any{"zone": "a", "number": "12345"})
	link = fileLink.FindString(do(200, "GET", d, clerk, nil))
	has(sheetText(t, open(link)), "NIMAL", "<v>12345</v>", "<v>42000.00</v>", "Identity card no.")
	if w := open(strings.Replace(link, "k=due", "k=return", 1)); w.Code != 403 {
		t.Fatalf("a changed link: %d", w.Code)
	}

	// the yearly lists, and what they get when they leave
	yearly, gratuity := booksAPI+payroll.SlugPapers, booksAPI+payroll.SlugGratuity
	list = do(200, "GET", yearly, clerk, nil)
	has(list, "total:2", "Apr 2026 to Mar 2027", "Jul 2026 to Dec 2026", "Not over yet", "by:2027-04-30")
	has(sheetText(t, open(fileLink.FindString(list))), "Nimal", "Tax taken off")
	refused("GET", yearly, nimal, nil)
	refused("GET", yearly, "boss@org2", nil) // no such law
	has(do(200, "GET", gratuity, clerk, nil), "total:2", "First day missing", "Fill it in on Salaries")
	do(200, "PUT", one, boss, map[string]any{"start": "2019-06-01"})
	has(do(200, "GET", gratuity+strings.TrimPrefix(one, people), clerk, nil), "years:7", "LKR 700,000.00", "Gets it when they leave", "50% of a month's salary", "15 people or more", "You had 2 at most")
	refused("GET", gratuity, nimal, nil)
	refused("GET", gratuity, "boss@org2", nil)
	refused("POST", d+"/actions/pay", clerk, pay)
	has(do(200, "POST", d+"/actions/pay", boss, pay), "recorded")
	refused("POST", d+"/actions/pay", boss, pay)
	has(do(200, "GET", dues+"?filter_state=Paid", clerk, nil), "total:1")
	has(do(200, "POST", d+"/actions/undo", boss, nil), "Payment undone")

	has(do(200, "POST", n+"/actions/undo", boss, nil), "Payment undone")
	has(do(200, "GET", mine, nimal, nil), "total:0")
	entries, _, err := b.Entries(books.ForTenant(context.Background(), "org1"), books.JournalQuery{})
	if err != nil || len(entries) != 6 {
		t.Fatalf("%d entries, %v", len(entries), err)
	}
}
