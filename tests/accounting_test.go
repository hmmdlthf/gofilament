package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/ledger"

	"github.com/golaravel/gofilament/pkg/accounting"
	"github.com/golaravel/gofilament/pkg/filament"
)

// newBooksApp has a panel where the boss of org1 and org2 record money, the
// clerk of org1 only looks, and guest may not see the books.
func newBooksApp(t *testing.T) (http.Handler, *books.Books) {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC) }
	b := books.New(books.Options{Ledger: ledger.New(ledger.Options{Tenancy: true, Now: now}), Now: now,
		Defaults: func(context.Context, string) books.Settings { return books.Settings{Base: "LKR"} }})
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	a, err := accounting.New(accounting.Config{Books: b, Currencies: []string{"USD"},
		Scope: func(ctx *filament.Context) (context.Context, bool) {
			_, org := who(ctx)
			return books.ForTenant(ctx.GoContext(), org), org != ""
		},
		CanSee:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r != "guest" },
		CanEdit: func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" },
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
	a.Screens(p)
	p.Widgets(a.StatsWidget(), a.MonthsWidget())
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app, b
}

const booksAPI = "/admin/api/resources/"

func TestAccountingScreens(t *testing.T) {
	app, b := newBooksApp(t)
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
	act := func(name string) string { return booksAPI + accounting.SlugJournal + "/actions/" + name }
	const boss, clerk = "boss@org1", "clerk@org1"

	in := map[string]any{"date": "2026-12-01", "for": books.OwnerIn, "money": books.Bank, "amount": 100000, "currency": "LKR"}
	has(do(200, "POST", act("money_in"), boss, in), "LKR 100,000.00 recorded as received")
	do(200, "POST", act("money_out"), boss, map[string]any{"date": "2026-12-02", "for": "6000", "money": books.Bank, "party": "Hetzner",
		"amount": "20", "currency": "USD", "money_amount": "6200", "money_currency": "LKR"})
	do(200, "POST", act("bill"), boss, map[string]any{"date": "2026-12-03", "for": "6600", "party": "Lawyer", "amount": 500, "currency": "LKR"})
	do(200, "POST", act("transfer"), boss, map[string]any{"date": "2026-12-04", "from": books.Bank, "to": books.Cash, "amount": 1000,
		"currency": "LKR", "fee": 25})
	do(200, "POST", act("journal_entry"), boss, map[string]any{"date": "2026-12-05", "currency": "LKR", "description": "Old savings",
		"lines": []any{map[string]any{"account": books.Cash, "debit": 50}, map[string]any{"account": books.Opening, "credit": 50}}})

	// mistakes are explained, and people who only look can't record
	has(do(422, "POST", act("money_out"), boss, map[string]any{"date": "2026-12-02", "for": "6000", "money": books.Bank, "amount": 0, "currency": "LKR"}),
		"The amount must be more than zero.")
	has(do(422, "POST", act("journal_entry"), boss, map[string]any{"date": "2026-12-05", "currency": "LKR", "description": "x",
		"lines": []any{map[string]any{"account": books.Cash, "debit": 50}, map[string]any{"account": books.Opening, "credit": 40}}}),
		"Debits and credits must be equal")
	if code, _ := relDo(t, app, "POST", act("money_in"), clerk, in); code < 400 {
		t.Fatalf("the clerk recorded money: %d", code)
	}
	do(403, "GET", booksAPI+accounting.SlugJournal, "guest@org1", nil)

	list := do(200, "GET", booksAPI+accounting.SlugJournal, clerk, nil)
	has(list, "total:5", "Hetzner", "LKR 6,200.00, USD 20.00", "Old savings")
	has(do(200, "GET", booksAPI+accounting.SlugJournal+"?filter_account=1010+Cash", clerk, nil), "total:2")
	has(do(200, "GET", booksAPI+accounting.SlugJournal+"?search=savings", clerk, nil), "total:1")
	if s := do(200, "GET", booksAPI+accounting.SlugJournal, "boss@org2", nil); strings.Contains(s, "Hetzner") {
		t.Fatalf("org2 sees org1's journal: %s", s)
	}

	// an entry, its lines, and undoing it
	entries, _, err := b.Entries(books.ForTenant(context.Background(), "org1"), books.JournalQuery{Search: "savings"})
	if err != nil {
		t.Fatal(err)
	}
	one := booksAPI + accounting.SlugJournal + "/" + entries[0].ID
	has(do(200, "GET", one, clerk, nil), "Old savings", boss)
	has(do(200, "GET", one+"/relations/lines", clerk, nil), "1010 Cash", "LKR 50.00")
	if code, _ := relDo(t, app, "GET", one, "boss@org2", nil); code != 404 {
		t.Fatalf("org2 opened org1's entry: %d", code)
	}
	do(200, "POST", one+"/actions/undo", boss, map[string]any{"reason": "wrong"})
	if code, _ := relDo(t, app, "POST", one+"/actions/undo", boss, map[string]any{"reason": "again"}); code < 400 {
		t.Fatalf("undone twice: %d", code)
	}

	// reports: dollars are left out and named until there is a rate
	has(do(200, "GET", booksAPI+accounting.SlugProfit, clerk, nil), "Without USD", "Legal and accounting")
	do(201, "POST", booksAPI+accounting.SlugRates, boss, map[string]any{"currency": "USD", "rate": 300, "from": "2026-12-01"})
	pl := do(200, "GET", booksAPI+accounting.SlugProfit, clerk, nil)
	has(pl, "total:-6725") // 6,000 hosting + 200 exchange + 500 lawyer + 25 fee
	if strings.Contains(pl, "Without") {
		t.Fatalf("a rate was entered: %s", pl)
	}
	has(do(200, "GET", booksAPI+accounting.SlugProfit+"?filter_currency=USD", clerk, nil), "currency:USD")
	has(do(200, "GET", booksAPI+accounting.SlugBalanceSheet, clerk, nil), "Profit of this year", "total:93775")
	has(do(200, "GET", booksAPI+accounting.SlugTrialBalance, clerk, nil), "closing_debit:")
	has(do(200, "GET", booksAPI+accounting.SlugMonths, clerk, nil), "December 2026", "profit:-6725")

	// accounts: what is in them, their activity, own accounts, new names
	has(do(200, "GET", booksAPI+accounting.SlugAccounts+"?filter_show=used", clerk, nil), "LKR 92,775.00", "LKR 1,000.00")
	has(do(200, "GET", booksAPI+accounting.SlugAccounts+"/1000/relations/activity", clerk, nil), "balance:LKR 92,775.00", "total:3")
	do(201, "POST", booksAPI+accounting.SlugAccounts, boss, map[string]any{"name": "Sampath", "code": "1001", "type": "asset", "money": true, "in_use": true})
	has(do(422, "POST", booksAPI+accounting.SlugAccounts, boss, map[string]any{"name": "Again", "code": "1001", "type": "asset"}), "taken")
	do(200, "PUT", booksAPI+accounting.SlugAccounts+"/1000", boss, map[string]any{"name": "Commercial Bank", "in_use": true})
	has(do(200, "GET", booksAPI+accounting.SlugAccounts, clerk, nil), "Commercial Bank", "Sampath")
	do(200, "POST", act("money_in"), boss, map[string]any{"for": books.OwnerIn, "money": "1001", "amount": 1, "currency": "LKR", "date": "2026-12-06"})

	// closing the books
	do(200, "PUT", booksAPI+accounting.SlugSettings+"/settings", boss, map[string]any{"base": "LKR", "year_start": "4", "locked_through": "2026-12-10"})
	has(do(422, "POST", act("money_in"), boss, in), "The books are closed up to 2026-12-10")
	if code, _ := relDo(t, app, "PUT", booksAPI+accounting.SlugSettings+"/settings", clerk, map[string]any{"base": "USD"}); code != 403 {
		t.Fatalf("the clerk changed the settings: %d", code)
	}
}

func TestAccountingForms(t *testing.T) {
	app, _ := newBooksApp(t)
	form := func(action string) string {
		t.Helper()
		code, out := relDo(t, app, "GET", booksAPI+accounting.SlugJournal+"/actions/"+action+"/form", "boss@org1", nil)
		if code != 200 {
			t.Fatalf("%s form: %d %v", action, code, out)
		}
		return fmt.Sprint(out)
	}
	for action, want := range map[string][]string{
		"money_out":     {"Hosting and software", "Bills to pay", "Different currency?", "2026-12-25", "LKR", "USD"},
		"money_in":      {"Owner's money in", "Other income"},
		"bill":          {"Owed to"},
		"transfer":      {"Card payments on the way", "Fee"},
		"journal_entry": {"Opening balances", "Add a line"},
	} {
		s := form(action)
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Errorf("%s: no %q in %s", action, w, s)
			}
		}
	}
	if s := form("money_out"); strings.Contains(s, "Customers owe you") {
		t.Error("money out offers an account the app fills")
	}
	code, out := relDo(t, app, "GET", "/admin/api/widgets", "boss@org1", nil)
	if s := fmt.Sprint(out); code != 200 || !strings.Contains(s, "Money you have") || !strings.Contains(s, "You owe") || !strings.Contains(s, "Income and costs") {
		t.Errorf("dashboard: %d %s", code, s)
	}
}
