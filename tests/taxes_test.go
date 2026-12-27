package tests

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/ledger"
	owed "github.com/hmmdlthf/golaravel/pkg/taxes"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/taxes"
)

// sheetText is all text of a spreadsheet.
func sheetText(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	b := w.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if w.Code != 200 || err != nil {
		t.Fatalf("no spreadsheet: %d %v", w.Code, err)
	}
	var out strings.Builder
	for _, f := range zr.File {
		rc, _ := f.Open()
		_, _ = io.Copy(&out, rc)
		_ = rc.Close()
	}
	return out.String()
}

var fileLink = regexp.MustCompile(`/files\?[^\s\]"]+`)

func open(h http.Handler, link string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", link, nil))
	return w
}

func TestTaxScreens(t *testing.T) {
	now := func() time.Time { return time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC) }
	b := books.New(books.Options{Ledger: ledger.New(ledger.Options{Tenancy: true, Now: now}), Now: now,
		Chart:    func(string) []books.Account { return books.WithAccounts(books.DefaultChart(), owed.Accounts()...) },
		Defaults: func(context.Context, string) books.Settings { return books.Settings{Base: "LKR"} }})
	engine, err := owed.New(owed.Options{Books: b, Rules: func(context.Context, string) owed.Rules { return owed.SriLanka() }})
	if err != nil {
		t.Fatal(err)
	}
	who := func(ctx *filament.Context) (role, org string) {
		role, org, _ = strings.Cut(ctx.User().GetAuthIdentifier(), "@")
		return
	}
	s, err := taxes.New(taxes.Config{Taxes: engine, Books: b, Key: []byte("0123456789abcdef0123456789abcdef"), FilesURL: "/files",
		Owner:   func(ctx *filament.Context) string { _, org := who(ctx); return org },
		CanSee:  func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" || r == "clerk" },
		CanEdit: func(ctx *filament.Context) bool { r, _ := who(ctx); return r == "boss" }})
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
	const boss, clerk = "boss@org1", "clerk@org1"
	post := func(date string, lines ...books.Line) {
		t.Helper()
		at, _ := time.Parse(time.DateOnly, date)
		if _, err := b.Post(books.ForTenant(context.Background(), "org1"), books.Entry{Date: at, Description: "Entry", Party: "Galle Bakery", Lines: lines}); err != nil {
			t.Fatal(err)
		}
	}
	dr := func(code string, n int64) books.Line { return books.Line{Account: code, Debit: n, Currency: "LKR"} }
	cr := func(code string, n int64) books.Line { return books.Line{Account: code, Credit: n, Currency: "LKR"} }
	papers, files := booksAPI+taxes.SlugPapers, booksAPI+taxes.SlugAccountant
	has(do(200, "GET", papers, boss, nil), "total:0")
	has(do(200, "GET", files, boss, nil), "total:0")
	post("2026-11-02", dr(books.Receivable, 118_000), cr(books.Sales, 100_000), cr(books.TaxDue, 18_000))
	post("2026-12-02", dr(books.Payable, 100_000), cr(books.Bank, 95_000), cr(owed.KeptAccount, 5_000))
	post("2026-12-03", dr(owed.HeldAccount, 2_000), dr(books.Bank, 38_000), cr(books.Receivable, 40_000))
	post("2027-01-03", dr(books.Receivable, 11_800), cr(books.Sales, 10_000), cr(books.TaxDue, 1_800))

	list := do(200, "GET", papers, clerk, nil)
	has(list, "total:4", "Oct to Dec 2026", "To pay", "Still running", "Yours to claim", "by:2027-01-31", "by:2027-01-15", "LKR 180.00")
	if code, _ := relDo(t, app, "GET", papers, "helper@org1", nil); code < 400 {
		t.Fatal("a helper sees the taxes")
	}
	has(do(200, "GET", papers, "boss@org2", nil), "total:0")

	one := papers + "/vat:2026-10"
	pay := map[string]any{"date": "2027-01-09", "money": books.Bank}
	if code, _ := relDo(t, app, "POST", one+"/actions/pay", clerk, pay); code < 400 {
		t.Fatal("the clerk recorded a payment")
	}
	has(do(422, "POST", one+"/actions/pay", boss, map[string]any{"date": "2027-01-09", "money": books.Bank, "amount": 200}), "more than there is to pay")
	has(do(422, "POST", one+"/actions/pay", boss, map[string]any{"date": "2027-02-09", "money": books.Bank}), "today or an earlier day")
	has(do(200, "POST", one+"/actions/pay", boss, pay), "VAT for Oct to Dec 2026 recorded")
	has(do(200, "GET", one, boss, nil), "state:Paid", "paid:LKR 180.00")
	do(200, "POST", one+"/actions/undo", boss, nil)
	has(do(200, "GET", one, boss, nil), "state:To pay")
	do(422, "POST", papers+"/held:2026-04/actions/pay", boss, pay)

	link := fileLink.FindString(do(200, "GET", papers+"?search=oct", boss, nil))
	has(sheetText(t, open(s, link)), "Galle Bakery", "<v>180.00</v>", `name="Tax on sales"`)
	if w := open(s, strings.Replace(link, "org1", "org2", 1)); w.Code != 403 {
		t.Fatal("a changed link:", w.Code)
	}
	list = do(200, "GET", files, clerk, nil)
	has(list, "Year 2026/27", "November 2026", "total:4")
	w := open(s, fileLink.FindString(list))
	has(sheetText(t, w), `name="Journal"`, `name="Balance sheet"`, "Galle Bakery")
	if d := w.Header().Get("Content-Disposition"); !strings.Contains(d, "accounts-year-2026-27.xlsx") {
		t.Error(d)
	}
}
