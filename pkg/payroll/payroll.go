// Package payroll is the screens for salaries kept with golaravel's
// pkg/payroll: who is on the payroll, payslips, salary advances, what is
// owed to funds and the tax office, and everyone's own payslips.
//
//	s, err := payroll.New(payroll.Config{Payroll: pr, Books: b, Owner: tenantOf, CanSee: isOwner, CanEdit: isOwner,
//		Business: businessOf, Key: []byte(secret), FilesURL: "/payslips"})
//	s.Screens(panel)
//	mux.Handle("GET /payslips", s) // the PDFs and the lists
//
// Salaries are private: CanSee decides who sees everyone's. An employee who
// signs in sees only their own, on My payslips (Person.UserID).
package payroll

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth/signed"
	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"
	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/payroll"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugPeople   = "salaries"
	SlugPayslips = "payslips"
	SlugAdvances = "salary-advances"
	SlugDues     = "salary-contributions"
	SlugPapers   = "salary-papers"
	SlugGratuity = "gratuity"
	SlugMine     = "my-payslips"
)

// Slugs are the screens about everyone's salary, in the order of a menu.
// SlugMine is not among them.
func Slugs() []string {
	return []string{SlugPeople, SlugPayslips, SlugAdvances, SlugDues, SlugPapers, SlugGratuity}
}

// Config configures the screens. Payroll, Owner, Business, Key and FilesURL
// are required.
type Config struct {
	Payroll *payroll.Payroll
	// Books are the ones Payroll records in, for the accounts to pay from.
	// nil: nothing is asked.
	Books *books.Books
	// BooksScope is the context of an owner's books (default
	// books.ForTenant).
	BooksScope func(ctx context.Context, owner string) context.Context
	// Owner is whose people the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees everyone's salary, CanEdit who changes and
	// pays them. nil: nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Users are who can be chosen as an employee's sign-in, so that they see
	// their payslips. nil: nobody can.
	Users func(ctx *filament.Context) ([]User, error)
	// Currency is the usual one of the owner. nil: the books' own.
	Currency func(ctx *filament.Context) string
	// Business is what a payslip says about the employer.
	Business func(ctx context.Context, owner string) (brandkit.Business, error)
	// CountsLeave says golaravel's payroll.Options.Unpaid is set, so that
	// approved leave is off the salary by itself.
	CountsLeave bool
	// Key signs the links to payslips, which work for LinkTTL (an hour when
	// 0). FilesURL is where the app serves the Screens as an http.Handler.
	Key      []byte
	FilesURL string
	LinkTTL  time.Duration
	// UserName is written on what a user pays (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Salaries" when empty).
	Group string
	// Contributions and Tax name what the law asks for, as people know it
	// ("EPF and ETF", "APIT"). They are asked only of owners whose rules
	// have them.
	Contributions, Tax string
}

// User is someone who can sign in to the panel.
type User struct{ ID, Name string }

// Screens are the screens of one Payroll.
type Screens struct {
	cfg  Config
	sign *signed.Signer
}

const purpose = "payslip"

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Payroll == nil || cfg.Owner == nil || cfg.Business == nil || len(cfg.Key) == 0 || cfg.FilesURL == "" {
		return nil, errors.New("payroll: Payroll, Owner, Business, Key and FilesURL are required")
	}
	cfg.Group, cfg.LinkTTL = cmp.Or(cfg.Group, "Salaries"), cmp.Or(cfg.LinkTTL, time.Hour)
	cfg.Contributions, cfg.Tax = cmp.Or(cfg.Contributions, "Contributions to funds"), cmp.Or(cfg.Tax, "Salary tax")
	if cfg.BooksScope == nil {
		cfg.BooksScope = books.ForTenant
	}
	return &Screens{cfg: cfg, sign: signed.New(cfg.Key)}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.people(), s.payslips(), s.advances(), s.dues(), s.papers(), s.gratuity(), s.mine())
}

func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	return s.cfg.Owner(ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool {
	return s.owner(ctx) != "" && s.cfg.CanSee != nil && s.cfg.CanSee(ctx)
}

func (s *Screens) edits(ctx *filament.Context) bool {
	return s.sees(ctx) && s.cfg.CanEdit != nil && s.cfg.CanEdit(ctx)
}

func (s *Screens) userName(ctx *filament.Context) string {
	if s.cfg.UserName != nil {
		return s.cfg.UserName(ctx)
	}
	return ctx.User().GetAuthIdentifier()
}

func resource[T any](s *Screens, slug, one, many, icon string, sort int) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(sort).Pagination(50)
	return res.CanViewAny(s.sees).
		CanView(func(ctx *filament.Context, _ T) bool { return s.sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, T) bool { return false }).
		CanDelete(func(*filament.Context, T) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
}

// list serves rows that are all in memory: search looks in words, filters
// keep the rows with one of the chosen values.
func list[T any](sees func(*filament.Context) bool, all func(ctx *filament.Context) ([]T, error), words func(T) string,
	filter map[string]func(T) string) filament.ListHandlerFunc[T] {
	return func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]T, int, error) {
		if !sees(ctx) {
			return nil, 0, nil
		}
		rows, err := all(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		rows = slices.DeleteFunc(rows, func(r T) bool {
			for name, of := range filter {
				if v := filters[name]; v != "" && !slices.Contains(strings.Split(v, ","), of(r)) {
					return true
				}
			}
			return !strings.Contains(strings.ToLower(words(r)), search)
		})
		total := len(rows)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			rows = rows[from:min(from+perPage, total)]
		}
		return rows, total, nil
	}
}

func column[T any](name, label string, v func(T) string) *tables.TextColumnDef[T] {
	return tables.TextColumn[T](name).Label(label).Value(func(r T) any { return v(r) })
}

// explain says a mistake on the field of the form it belongs to. In an
// action without that field it is a notice.
func explain(err error, fields ...string) error {
	var f *payroll.FieldError
	switch {
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		if slices.Contains(fields, f.Field) {
			return &forms.ValidationError{Errors: map[string]string{f.Field: msg}}
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, payroll.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, payroll.ErrNotFound):
		return filament.ErrRecordNotFound
	}
	return err
}

// explainForm is explain for a form that saves a record: there a mistake
// needs a field to be shown.
func explainForm(err error, fields ...string) error {
	err = explain(err, fields...)
	var c *filament.ActionConflictError
	if errors.As(err, &c) {
		return &forms.ValidationError{Errors: map[string]string{fields[0]: c.Message}}
	}
	return err
}

func text(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func truthy(v any) bool {
	switch strings.ToLower(text(v)) {
	case "true", "1", "on", "yes":
		return true
	}
	return false
}

func wrong(field, msg string) error {
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
}

// number reads what was typed; empty is zero.
func number(field string, v any) (float64, error) {
	t := strings.ReplaceAll(text(v), ",", "")
	if t == "" {
		return 0, nil
	}
	n, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(n) || n < 0 || n > 1e12 {
		return 0, wrong(field, "Enter a number.")
	}
	return n, nil
}

func minor(field string, v any, currency string) (int64, error) {
	n, err := number(field, v)
	return int64(math.Round(n * math.Pow10(payment.Exponent(currency)))), err
}

func units(n int64, currency string) float64 {
	return float64(n) / math.Pow10(payment.Exponent(currency))
}

func money(n int64, currency string) string { return payment.FormatMoney(n, currency) }

// day is a date as a form sends it, without a time.
func day(v any) string {
	t := text(v)
	return t[:min(len(t), 10)]
}

func monthName(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.Format("January 2006")
}

// ---- forms ------------------------------------------------------------------

// moneyAccounts are where a payment can come from.
func (s *Screens) moneyAccounts(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	owner := s.owner(fc)
	if s.cfg.Books == nil || owner == "" {
		return nil
	}
	list, err := s.cfg.Books.Accounts(s.cfg.BooksScope(fc.GoContext(), owner))
	if err != nil {
		slog.ErrorContext(ctx, "payroll: accounts", "error", err)
		return nil
	}
	var out []forms.Option
	for _, a := range list {
		if a.Money && !a.Hidden {
			out = append(out, forms.Option{Value: a.Code, Label: a.Name})
		}
	}
	return out
}

// paymentFields ask when, from where and with what reference.
func (s *Screens) paymentFields() []forms.Component {
	out := []forms.Component{forms.DatePicker("date").Label("Paid on").Required().
		DefaultUsing(func(context.Context) any { return s.cfg.Payroll.Today() })}
	if s.cfg.Books != nil {
		out = append(out, forms.Select("money").Label("Paid from").Required().OptionsUsing(s.moneyAccounts).
			DefaultUsing(func(ctx context.Context) any {
				if list := s.moneyAccounts(ctx); len(list) > 0 {
					return list[0].Value
				}
				return ""
			}))
	}
	return append(out, forms.TextInput("reference").Label("Reference").MaxLength(100).Placeholder("Bank reference or cheque number"))
}

func (s *Screens) payment(ctx *filament.Context, data map[string]any) payroll.Payment {
	return payroll.Payment{Date: day(data["date"]), Money: text(data["money"]), Reference: text(data["reference"]), By: s.userName(ctx)}
}

var paymentErrors = []string{"date", "money", "reference"}

var itemKinds = []forms.Option{
	{Value: string(payroll.Allowance), Label: "Allowance or commission"},
	{Value: string(payroll.Extra), Label: "Bonus or other extra"},
	{Value: string(payroll.Refund), Label: "Expenses paid back"},
	{Value: string(payroll.Deduction), Label: "Taken off"},
}

func itemsField(add string) *forms.RepeaterComponent {
	return forms.Repeater("items").Label("").AddActionLabel(add).Grid(3).Schema(
		forms.TextInput("name").Label("What").Required().MaxLength(60).Placeholder("Travel allowance"),
		forms.Select("kind").Label("Kind").Required().OptionList(itemKinds...).Default(string(payroll.Allowance)),
		forms.TextInput("amount").Label("Amount").Numeric().Required(),
	)
}

func readItems(data map[string]any, currency string) ([]payroll.Item, error) {
	rows, _ := data["items"].([]any)
	var out []payroll.Item
	for _, r := range rows {
		m, _ := r.(map[string]any)
		n, err := minor("items", m["amount"], currency)
		if err != nil {
			return nil, err
		}
		out = append(out, payroll.Item{Name: text(m["name"]), Kind: payroll.ItemKind(text(m["kind"])), Amount: n})
	}
	return out, nil
}

// itemRow is an item as the form fills it in.
type itemRow struct {
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Amount float64 `json:"amount"`
}

func itemRows(items []payroll.Item, currency string) []itemRow {
	out := make([]itemRow, len(items))
	for i, it := range items {
		out[i] = itemRow{it.Name, string(it.Kind), units(it.Amount, currency)}
	}
	return out
}

func action[T any](s *Screens, name, label, icon string) *tables.TableAction[T] {
	return tables.Action[T](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).
		Authorize(func(ctx context.Context, _ T) bool { return s.edits(filament.FromContext(ctx)) })
}

// ---- files ------------------------------------------------------------------

// link opens a payslip's PDF, listLink a list of papers.go.
func (s *Screens) link(owner, id string) string {
	return s.sign.URL(s.cfg.FilesURL, purpose, id, s.cfg.LinkTTL, url.Values{"o": {owner}})
}

func (s *Screens) listLink(owner, kind, id string) string {
	return s.sign.URL(s.cfg.FilesURL, purpose, id, s.cfg.LinkTTL, url.Values{"o": {owner}, "k": {kind}})
}

var notInName = regexp.MustCompile(`[^A-Za-z0-9]+`)

// ServeHTTP serves the PDF of a payslip, and the lists for the funds and the
// tax office. Links are signed and name the
// owner, so it needs no signed-in user.
func (s *Screens) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("X-Content-Type-Options", "nosniff")
	claims, err := s.sign.Verify(r.URL.RawQuery, purpose)
	if err != nil {
		msg := "This link is not valid."
		if errors.Is(err, signed.ErrExpired) {
			msg = "This link has expired. Go back and open it again."
		}
		http.Error(w, msg, http.StatusForbidden)
		return
	}
	fail := func(err error) {
		slog.ErrorContext(r.Context(), "payroll: payslip", "payslip", claims.Subject, "error", err)
		http.Error(w, "This didn't work. Please try again.", http.StatusInternalServerError)
	}
	owner := claims.Params.Get("o")
	if kind := claims.Params.Get("k"); kind != "" {
		switch err := s.serveList(r.Context(), w, owner, kind, claims.Subject); {
		case errors.Is(err, payroll.ErrNotFound):
			http.Error(w, "There is nothing on this list any more.", http.StatusNotFound)
		case err != nil:
			fail(err)
		}
		return
	}
	slip, err := s.cfg.Payroll.Payslip(r.Context(), owner, claims.Subject)
	if errors.Is(err, payroll.ErrNotFound) {
		http.Error(w, "This payslip no longer exists.", http.StatusNotFound)
		return
	}
	if err != nil {
		fail(err)
		return
	}
	b, err := s.cfg.Business(r.Context(), owner)
	if err != nil {
		fail(err)
		return
	}
	data, err := slip.PDF(b)
	if err != nil {
		fail(err)
		return
	}
	name := strings.Trim("payslip-"+slip.Month+"-"+strings.ToLower(notInName.ReplaceAllString(slip.Person.Name, "-")), "-")
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Disposition", `inline; filename="`+name+`.pdf"`)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
