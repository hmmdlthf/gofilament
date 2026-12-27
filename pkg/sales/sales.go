// Package sales is the screens for golaravel's pkg/sales: the quotes and
// invoices a small business writes for its own work, invoices that come back
// every month or year, and its price list.
//
//	s, err := sales.New(sales.Config{Sales: engine, Site: site, Books: b, Owner: tenantOf, CanSee: isStaff, CanEdit: isStaff,
//		Base: addressOf, Business: businessOf, Key: []byte(secret), WhatsAppURL: "/papers-whatsapp"})
//	s.Screens(panel)
//	mux.Handle("GET /papers-whatsapp", s)
package sales

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth/signed"
	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"
	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/sales"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/leads"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugQuotes   = "sales-quotes"
	SlugInvoices = "sales-invoices"
	SlugRepeats  = "sales-repeats"
	SlugItems    = "sales-items"
)

// Slugs are the screens in the order of a menu.
func Slugs() []string { return []string{SlugQuotes, SlugInvoices, SlugRepeats, SlugItems} }

// Config configures the screens. Sales, Site, Owner, Business, Base, Key and
// WhatsAppURL are required.
type Config struct {
	Sales *sales.Sales
	// Site is where customers open their papers.
	Site *sales.Site
	// Books are the ones Sales records in, for the accounts money goes to.
	// nil: nothing is asked.
	Books      *books.Books
	BooksScope func(ctx context.Context, owner string) context.Context // default books.ForTenant
	// Owner is whose papers the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees the papers, CanEdit who writes them. nil:
	// nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Base is the owner's address, such as "https://partner.example.com".
	Base func(ctx context.Context, owner string) (string, error)
	// Business is who writes to the customer.
	Business func(ctx context.Context, owner string) (brandkit.Business, error)
	// Customers can be chosen instead of typed, such as the owner's
	// customers and leads. Optional.
	Customers func(ctx *filament.Context) ([]Customer, error)
	// Offers are what can come on top of a quote and is billed elsewhere,
	// such as "Pro plan, LKR 4,900.00 a month". Optional.
	Offers func(ctx *filament.Context) ([]string, error)
	// OnTop names it in the form (default "Comes with").
	OnTop string
	// Send sends an email to a customer. nil: there is no such action. A
	// *sales.FieldError with the field "to" or "text" is shown to the user.
	Send func(ctx context.Context, owner string, m Message) error
	// OnQuote runs after a quote was sent, answered or billed here, such as
	// to move a lead on. Answers on the Site go to its own OnAnswer.
	OnQuote func(ctx context.Context, owner string, q *sales.Quote)
	// CountryCode is put before phone numbers that have none ("94").
	CountryCode string
	// Key signs the WhatsApp links, which work for LinkTTL (12 hours when
	// 0). WhatsAppURL is where the app serves the Screens as an
	// http.Handler: it writes down that the paper was sent, and opens
	// WhatsApp.
	Key         []byte
	WhatsAppURL string
	LinkTTL     time.Duration
	// HeldHelp says when a customer keeps back tax. It is asked only of
	// owners whose books have the account for it (golaravel's
	// taxes.Accounts).
	HeldHelp string
	// UserName is written on what a user writes (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Sales" when empty).
	Group string
	Sort  int
}

// Customer is someone who can be chosen. Group is what they are, such as
// "Customer" or "Lead".
type Customer struct {
	sales.Customer
	Group string
}

// Message is an email to a customer about one paper.
type Message struct {
	To, Name string
	Subject  string
	Text     string
	// Link opens the paper, Button is what it says.
	Link, Button string
	// Kind and ID name the paper, for sales.Site.File.
	Kind, ID string
}

// Screens are the screens of one Sales.
type Screens struct {
	cfg  Config
	sign *signed.Signer
}

const purpose = "sales-whatsapp"

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Sales == nil || cfg.Site == nil || cfg.Owner == nil || cfg.Business == nil || cfg.Base == nil || len(cfg.Key) == 0 || cfg.WhatsAppURL == "" {
		return nil, errors.New("sales: Sales, Site, Owner, Business, Base, Key and WhatsAppURL are required")
	}
	cfg.Group, cfg.LinkTTL, cfg.OnTop = cmp.Or(cfg.Group, "Sales"), cmp.Or(cfg.LinkTTL, 12*time.Hour), cmp.Or(cfg.OnTop, "Comes with")
	if cfg.BooksScope == nil {
		cfg.BooksScope = books.ForTenant
	}
	return &Screens{cfg: cfg, sign: signed.New(cfg.Key)}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.quotes(), s.invoices(), s.repeats(), s.items())
	p.WordKeys(SlugInvoices + ".number") // "No number yet"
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

func (s *Screens) currency(ctx *filament.Context) string {
	c, err := s.cfg.Sales.Currency(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "sales: currency", "error", err)
	}
	return c
}

func (s *Screens) settings(ctx *filament.Context) sales.Settings {
	if !s.sees(ctx) {
		return sales.Settings{}
	}
	set, err := s.cfg.Sales.Settings(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "sales: settings", "error", err)
	}
	return set
}

// event tells the app what became of a quote.
func (s *Screens) event(ctx context.Context, owner string, q *sales.Quote) {
	if s.cfg.OnQuote != nil {
		s.cfg.OnQuote(ctx, owner, q)
	}
}

func resource[T any](s *Screens, slug, one, many, icon string, sort int) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(s.cfg.Sort + sort).Pagination(50)
	return res.CanViewAny(s.sees).
		CanView(func(ctx *filament.Context, _ T) bool { return s.sees(ctx) }).
		CanCreate(s.edits).CanDeleteAny(func(*filament.Context) bool { return false })
}

// list serves rows that are all in memory. The query "show" keeps the rows
// that say so.
func list[T any](s *Screens, all func(ctx *filament.Context) ([]T, error), words func(T) string, shows func(r T, tab string) bool) filament.ListHandlerFunc[T] {
	return func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]T, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		rows, err := all(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		rows = slices.DeleteFunc(rows, func(r T) bool {
			return filters["show"] != "" && !shows(r, filters["show"]) || !strings.Contains(strings.ToLower(words(r)), search)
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

func action[T any](s *Screens, name, label, icon string) *tables.TableAction[T] {
	return tables.Action[T](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).
		Authorize(func(ctx context.Context, _ T) bool { return s.edits(filament.FromContext(ctx)) })
}

// handle runs an action for someone who may.
func handle[T any](s *Screens, fn func(ctx context.Context, fc *filament.Context, owner string, r T, data map[string]any) error) tables.ActionHandler[T] {
	return func(ctx context.Context, r T, data map[string]any) error {
		fc := filament.FromContext(ctx)
		if !s.edits(fc) {
			return filament.ErrForbidden
		}
		return fn(fc.GoContext(), fc, s.owner(fc), r, data)
	}
}

// explain says a mistake on the field of the form it belongs to. In an
// action without that field it is a notice.
func explain(err error, fields ...string) error {
	var f *sales.FieldError
	switch {
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		field := f.Field
		if field == "price" && !slices.Contains(fields, "price") {
			field = "lines"
		}
		if slices.Contains(fields, field) {
			return wrong(field, msg)
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, sales.ErrAnswered):
		return filament.ActionConflict("The customer has answered this quote already.")
	case errors.Is(err, sales.ErrExpired):
		return filament.ActionConflict("The quote's last day is over. Change the date first.")
	case errors.Is(err, sales.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, sales.ErrNotFound):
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
		return wrong(fields[0], c.Message)
	}
	return err
}

func wrong(field, msg string) error {
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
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

func whole(field string, v any) (int, error) {
	n, err := number(field, v)
	if err == nil && n != math.Trunc(n) {
		err = wrong(field, "Enter a whole number.")
	}
	return int(n), err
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

// said is a day for a message, "4 January 2027".
func said(date string) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.Format("2 January 2006")
}

// ---- the form of a paper -----------------------------------------------------

// Line is a line as the form fills it in.
type Line struct {
	Name     string  `json:"name"`
	Quantity int64   `json:"quantity"`
	Price    float64 `json:"price"`
}

// Paper are the fields quotes, invoices and repeating invoices share.
type Paper struct {
	Name     string  `json:"name"`
	Phone    string  `json:"phone"`
	Email    string  `json:"email"`
	Address  string  `json:"address"`
	TaxID    string  `json:"tax_id"`
	Lines    []Line  `json:"lines"`
	Discount float64 `json:"discount,omitempty"`
	Taxed    bool    `json:"taxed"`
	Days     *int    `json:"days"`
	Note     string  `json:"note"`
}

func paperOf(p sales.Paper, currency string) Paper {
	out := Paper{Name: p.Customer.Name, Phone: p.Customer.Phone, Email: p.Customer.Email, Address: p.Customer.Address, TaxID: p.Customer.TaxID,
		Discount: units(p.Discount, currency), Taxed: p.Taxed, Days: p.Days, Note: p.Note, Lines: make([]Line, len(p.Lines))}
	for i, l := range p.Lines {
		out.Lines[i] = Line{l.Name, l.Quantity, units(l.Price, currency)}
	}
	return out
}

var paperErrors = []string{"name", "phone", "email", "address", "tax_id", "lines", "discount", "days", "note", "plus", "until", "months", "next", "last"}

// options hold what was chosen itself, so that a choice can fill in the
// other fields as soon as it is made.
func pack(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *Screens) customerOptions(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if !s.edits(fc) {
		return nil
	}
	list, err := s.customers(fc)
	if err != nil {
		slog.ErrorContext(ctx, "sales: customers", "error", err)
	}
	out := make([]forms.Option, len(list))
	for i, c := range list {
		label := c.Name
		if c.Group != "" {
			label += " (" + c.Group + ")"
		}
		out[i] = forms.Option{Value: pack(c.Customer), Label: label}
	}
	return out
}

// customers are the app's, and those who had a quote or invoice before.
func (s *Screens) customers(ctx *filament.Context) ([]Customer, error) {
	var out []Customer
	var errs []error
	if s.cfg.Customers != nil {
		list, err := s.cfg.Customers(ctx)
		out, errs = append(out, list...), append(errs, err)
	}
	seen := map[string]bool{}
	for _, c := range out {
		seen[strings.ToLower(c.Name)] = true
	}
	add := func(c sales.Customer) {
		if k := strings.ToLower(c.Name); c.ID == "" && !seen[k] {
			seen[k] = true
			out = append(out, Customer{Customer: c})
		}
	}
	owner := s.owner(ctx)
	quotes, err := s.cfg.Sales.Quotes(ctx.GoContext(), owner)
	errs = append(errs, err)
	for _, q := range quotes {
		add(q.Customer)
	}
	invoices, err := s.cfg.Sales.Invoices(ctx.GoContext(), owner)
	errs = append(errs, err)
	for _, inv := range invoices {
		add(sales.Who(inv))
	}
	slices.SortStableFunc(out, func(a, b Customer) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, errors.Join(errs...)
}

// listed is a price-list item as an option of a line.
type listed struct {
	Name  string `json:"n"`
	Price string `json:"p"`
}

func (s *Screens) itemOptions(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if !s.edits(fc) {
		return nil
	}
	cur := s.currency(fc)
	list, err := s.cfg.Sales.Items(ctx, s.owner(fc))
	if err != nil {
		slog.ErrorContext(ctx, "sales: price list", "error", err)
	}
	out := make([]forms.Option, len(list))
	for i, it := range list {
		out[i] = forms.Option{Value: pack(listed{it.Name, text(units(it.Price, cur))}), Label: it.Name + ", " + money(it.Price, cur)}
	}
	return out
}

// help adds words under a field. HelperText alone returns only its base.
func help[F interface {
	forms.Component
	HelperText(string) *forms.BaseField
}](f F, words string) forms.Component {
	f.HelperText(words)
	return f
}

func (s *Screens) taxes(ctx context.Context) bool {
	fc := filament.FromContext(ctx)
	return fc != nil && s.settings(fc).TaxRate > 0
}

// paperForm is the form of a paper; extra are fields of the last section.
func (s *Screens) paperForm(f *forms.Form, extra ...forms.Component) *forms.Form {
	who := forms.Select("customer").Label("Choose a customer").OptionsUsing(s.customerOptions).Searchable().ColumnSpan(2).Live()
	who.HelperText("Then you can leave the rest empty. Or type someone new below")
	who.AfterStateUpdated(func(v any, f *forms.Form) {
		var c sales.Customer
		if json.Unmarshal([]byte(text(v)), &c) != nil {
			return
		}
		for k, v := range map[string]string{"name": c.Name, "phone": c.Phone, "email": c.Email, "address": c.Address, "tax_id": c.TaxID} {
			f.SetState(k, v)
		}
	})
	item := forms.Select("item").Label("From your price list").OptionsUsing(s.itemOptions).Searchable().Live()
	item.HelperText("Then you can leave the name and price empty")
	item.AfterStateUpdated(func(v any, f *forms.Form) {
		var it listed
		if json.Unmarshal([]byte(text(v)), &it) != nil {
			return
		}
		f.SetState("name", it.Name)
		f.SetState("price", it.Price)
	})
	lines := forms.Repeater("lines").Label("").AddActionLabel("Add a line").MinItems(1).Grid(2).Schema(
		item,
		forms.TextInput("name").Label("Or type what it is").MaxLength(200).Placeholder("Setup and training"),
		forms.TextInput("quantity").Label("How many").Numeric().Default(1),
		forms.TextInput("price").Label("Price of one").Numeric(),
	)
	lines.Default([]any{map[string]any{"quantity": 1}}) // one is open already
	return f.Schema(
		forms.Section("Customer").Columns(2).Schema(who,
			forms.TextInput("name").Label("Name").MaxLength(200),
			forms.TextInput("phone").Label("Phone").Tel().MaxLength(40).Placeholder("077 123 4567"),
			forms.TextInput("email").Label("Email").Email().MaxLength(200),
			forms.TextInput("tax_id").Label("Their tax number").MaxLength(40).RequiresFeature(s.taxes),
			forms.Textarea("address").Label("Address").Rows(2).ColumnSpan(2),
		),
		forms.Section("What they pay for").Schema(lines),
		forms.Section("Details").Columns(2).Schema(append([]forms.Component{
			forms.TextInput("discount").Label("Discount").Numeric().HelperText("An amount taken off everything"),
			forms.Toggle("taxed").Label("Add tax").Default(true).RequiresFeature(s.taxes),
		}, append(extra, forms.Textarea("note").Label("Note to the customer").Rows(3).ColumnSpan(2))...)...),
	)
}

func daysField() forms.Component {
	return forms.TextInput("days").Label("Days to pay").Numeric().HelperText("Empty: as in your settings. 0: at once")
}

// fill reads the form into p. What it doesn't have stays as it was.
func (s *Screens) fill(ctx *filament.Context, p *sales.Paper, currency string, data map[string]any) error {
	old := p.Customer
	for k, to := range map[string]*string{"name": &p.Customer.Name, "phone": &p.Customer.Phone, "email": &p.Customer.Email,
		"address": &p.Customer.Address, "tax_id": &p.Customer.TaxID, "note": &p.Note} {
		if v, ok := data[k]; ok {
			*to = text(v)
		}
	}
	if v := text(data["customer"]); v != "" {
		var c sales.Customer
		if json.Unmarshal([]byte(v), &c) != nil {
			return wrong("customer", "Choose a customer.")
		}
		if c.ID != "" && !s.known(ctx, c.ID) {
			return wrong("customer", "Choose a customer of yours.")
		}
		// where the form didn't fill the fields in by itself
		p.Customer = sales.Customer{ID: c.ID, Name: cmp.Or(p.Customer.Name, c.Name), Phone: cmp.Or(p.Customer.Phone, c.Phone),
			Email: cmp.Or(p.Customer.Email, c.Email), Address: cmp.Or(p.Customer.Address, c.Address), TaxID: cmp.Or(p.Customer.TaxID, c.TaxID)}
	} else if !strings.EqualFold(p.Customer.Name, old.Name) {
		p.Customer.ID = ""
	}
	if v, ok := data["discount"]; ok {
		n, err := minor("discount", v, currency)
		if err != nil {
			return err
		}
		p.Discount = n
	}
	if v, ok := data["taxed"]; ok {
		p.Taxed = truthy(v)
	}
	if v, ok := data["days"]; ok {
		p.Days = nil
		if text(v) != "" {
			n, err := whole("days", v)
			if err != nil {
				return err
			}
			p.Days = &n
		}
	}
	if rows, ok := rowsOf(data["lines"]); ok {
		p.Lines = nil
		for i, m := range rows {
			var it listed
			_ = json.Unmarshal([]byte(text(m["item"])), &it)
			name, price := cmp.Or(text(m["name"]), it.Name), text(m["price"])
			if name == "" && price == "" {
				continue // a line nobody filled in
			}
			if price = cmp.Or(price, it.Price); price == "" {
				return wrong("lines", fmt.Sprintf("Line %d: type a price. 0 is free.", i+1))
			}
			amount, err := minor("lines", price, currency)
			if err != nil {
				return err
			}
			n := 1
			if text(m["quantity"]) != "" {
				if n, err = whole("lines", m["quantity"]); err != nil {
					return err
				}
			}
			p.Lines = append(p.Lines, sales.Line{Name: name, Quantity: int64(n), Price: amount})
		}
	}
	if p.By == "" {
		p.By = s.userName(ctx)
	}
	return nil
}

func rowsOf(v any) ([]map[string]any, bool) {
	switch v := v.(type) {
	case []map[string]any:
		return v, true
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, r := range v {
			if m, ok := r.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out, true
	}
	return nil, false
}

// known reports whether the app offers this customer to the user.
func (s *Screens) known(ctx *filament.Context, id string) bool {
	if s.cfg.Customers == nil {
		return false
	}
	list, err := s.cfg.Customers(ctx)
	return err == nil && slices.ContainsFunc(list, func(c Customer) bool { return c.ID == id })
}

// moneyAccounts are where money can go to.
func (s *Screens) moneyAccounts(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	owner := s.owner(fc)
	if s.cfg.Books == nil || owner == "" {
		return nil
	}
	list, err := s.cfg.Books.Accounts(s.cfg.BooksScope(fc.GoContext(), owner))
	if err != nil {
		slog.ErrorContext(ctx, "sales: accounts", "error", err)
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

// ---- settings ----------------------------------------------------------------

// settingsAction changes what all papers have in common.
func settingsAction[T any](s *Screens) *tables.TableAction[T] {
	of := func(fn func(sales.Settings) any) func(context.Context) any {
		return func(ctx context.Context) any { return fn(s.settings(filament.FromContext(ctx))) }
	}
	return action[T](s, "settings", "Settings", "cog-6-tooth").ModalHeading("Settings of your quotes and invoices").
		ModalDescription("For what you write from now on.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(
				forms.Textarea("pay_to").Label("Where customers pay").Rows(4).Placeholder("Bank, branch, name and account number").
					DefaultUsing(of(func(x sales.Settings) any { return x.PayTo })).HelperText("Printed on invoices, and shown on the page your customer opens"),
				forms.TextInput("pay_days").Label("Days to pay an invoice").Numeric().DefaultUsing(of(func(x sales.Settings) any { return x.PayDays })),
				forms.TextInput("quote_days").Label("Days a quote stands").Numeric().DefaultUsing(of(func(x sales.Settings) any { return x.QuoteDays })),
				forms.TextInput("tax_rate").Label("Tax in percent").Numeric().
					DefaultUsing(of(func(x sales.Settings) any { return float64(x.TaxRate) / 100 })).HelperText("0 when you are not registered for tax"),
				forms.TextInput("tax_name").Label("Name of the tax").MaxLength(20).Placeholder("VAT").DefaultUsing(of(func(x sales.Settings) any { return x.TaxName })),
				forms.Textarea("terms").Label("Your terms, on every quote").Rows(3).DefaultUsing(of(func(x sales.Settings) any { return x.Terms })),
				forms.TextInput("quote_prefix").Label("Quote numbers start with").MaxLength(10).DefaultUsing(of(func(x sales.Settings) any { return x.QuotePrefix })),
				forms.TextInput("invoice_prefix").Label("Invoice numbers start with").MaxLength(10).DefaultUsing(of(func(x sales.Settings) any { return x.InvoicePrefix })),
			)
		}).
		Handle(handle(s, func(ctx context.Context, fc *filament.Context, owner string, _ T, data map[string]any) error {
			set, err := s.cfg.Sales.Settings(ctx, owner)
			if err != nil {
				return err
			}
			for k, to := range map[string]*string{"pay_to": &set.PayTo, "terms": &set.Terms, "tax_name": &set.TaxName,
				"quote_prefix": &set.QuotePrefix, "invoice_prefix": &set.InvoicePrefix} {
				if v, ok := data[k]; ok {
					*to = text(v)
				}
			}
			for k, to := range map[string]*int{"pay_days": &set.PayDays, "quote_days": &set.QuoteDays} {
				if v, ok := data[k]; ok {
					if *to, err = whole(k, v); err != nil {
						return err
					}
				}
			}
			if v, ok := data["tax_rate"]; ok {
				n, err := number("tax_rate", v)
				if err != nil {
					return err
				}
				set.TaxRate = int(math.Round(n * 100))
			}
			return explain(s.cfg.Sales.SaveSettings(ctx, owner, set), "pay_to", "pay_days", "quote_days", "tax_rate", "tax_name", "terms", "quote_prefix", "invoice_prefix")
		})).SuccessMessage("Settings saved")
}

// ---- sending -----------------------------------------------------------------

// message is what a customer reads about a paper. own replaces our words.
func (s *Screens) message(ctx context.Context, owner, kind, id, own string) (*Message, sales.Customer, error) {
	base, err := s.cfg.Base(ctx, owner)
	if err != nil {
		return nil, sales.Customer{}, err
	}
	b, err := s.cfg.Business(ctx, owner)
	if err != nil {
		return nil, sales.Customer{}, err
	}
	m := &Message{Kind: kind, ID: id, Link: s.cfg.Site.Link(base, owner, kind, id)}
	var c sales.Customer
	if kind == sales.QuotePaper {
		q, err := s.cfg.Sales.Quote(ctx, owner, id)
		if err != nil {
			return nil, c, err
		}
		c = q.Customer
		m.Subject, m.Button = "Quote "+q.Number+" from "+b.Name, "Open the quote"
		m.Text = fmt.Sprintf("here is our quote %s for %s. You can read it and say yes or no on its page. It stands until %s.",
			q.Number, money(q.Sums.Total, q.Currency), said(q.Until))
	} else {
		inv, err := s.cfg.Sales.Invoice(ctx, owner, id)
		if err != nil {
			return nil, c, err
		}
		if inv.Number == "" {
			return nil, c, filament.ActionConflict("Give the invoice its number first.")
		}
		c = sales.Who(inv)
		m.Subject, m.Button = "Invoice "+inv.Number+" from "+b.Name, "Open the invoice"
		due := said(s.cfg.Sales.Day(inv.DueAt))
		switch {
		case inv.AmountDue <= 0:
			m.Text = fmt.Sprintf("here is our invoice %s for %s. It is paid. Thank you!", inv.Number, money(inv.Total, inv.Currency))
		case s.cfg.Sales.Overdue(inv):
			m.Subject = "Reminder: invoice " + inv.Number + " from " + b.Name
			m.Text = fmt.Sprintf("a friendly reminder: %s of our invoice %s was due on %s. If you have paid already, please tell us.",
				money(inv.AmountDue, inv.Currency), inv.Number, due)
		default:
			m.Text = fmt.Sprintf("here is our invoice %s. Please pay %s by %s. How to pay is on its page.", inv.Number, money(inv.AmountDue, inv.Currency), due)
		}
	}
	m.To, m.Name = c.Email, c.Name
	if own != "" {
		m.Text = own
	} else {
		m.Text = "Hello " + c.Name + ", " + m.Text + "\n\n" + b.Name
	}
	return m, c, nil
}

func (s *Screens) sent(ctx context.Context, owner, kind, id string) error {
	if kind != sales.QuotePaper {
		return s.cfg.Sales.InvoiceSent(ctx, owner, id)
	}
	q, err := s.cfg.Sales.QuoteSent(ctx, owner, id)
	if err == nil {
		s.event(ctx, owner, q)
	}
	return err
}

// whatsapp opens WhatsApp with a paper's message ("": no phone number that
// it understands).
func (s *Screens) whatsapp(owner, kind, id, phone string) string {
	if leads.WhatsApp(phone, s.cfg.CountryCode) == "" {
		return ""
	}
	return s.sign.URL(s.cfg.WhatsAppURL, purpose, id, s.cfg.LinkTTL, url.Values{"o": {owner}, "k": {kind}})
}

// ServeHTTP writes down that a paper was sent and goes on to WhatsApp with
// the message. The link is signed, so it needs no signed-in user.
func (s *Screens) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	claims, err := s.sign.Verify(r.URL.RawQuery, purpose)
	if err != nil {
		msg := "This link is not valid."
		if errors.Is(err, signed.ErrExpired) {
			msg = "This link has expired. Load the list again and open it once more."
		}
		http.Error(w, msg, http.StatusForbidden)
		return
	}
	owner, kind := claims.Params.Get("o"), claims.Params.Get("k")
	m, c, err := s.message(r.Context(), owner, kind, claims.Subject, "")
	phone := leads.WhatsApp(c.Phone, s.cfg.CountryCode)
	if errors.Is(err, sales.ErrNotFound) || err == nil && phone == "" {
		http.Error(w, "This paper or its phone number no longer exists.", http.StatusNotFound)
		return
	}
	if err == nil {
		err = s.sent(r.Context(), owner, kind, claims.Subject)
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "sales: whatsapp", "paper", claims.Subject, "error", err)
		http.Error(w, "This didn't work. Please try again.", http.StatusInternalServerError)
		return
	}
	words := strings.ReplaceAll(url.QueryEscape(m.Text+"\n"+m.Link), "+", "%20")
	http.Redirect(w, r, "https://wa.me/"+phone+"?text="+words, http.StatusSeeOther)
}

// sendActions send a paper by WhatsApp and email. may says for which rows.
func sendActions[T any](s *Screens, kind string, id func(T) string, link func(T) string, may func(T) bool) []*tables.TableAction[T] {
	out := []*tables.TableAction[T]{tables.Action[T]("whatsapp").Label("WhatsApp").Icon("heroicon-chat-bubble-left-right").Color("success").
		Authorize(func(ctx context.Context, _ T) bool { return s.edits(filament.FromContext(ctx)) }).
		Visible(func(r T) bool { return may(r) && link(r) != "" }).URL(link).RefreshOnReturn()}
	if s.cfg.Send == nil {
		return out
	}
	return append(out, action[T](s, "email", "Email", "envelope").Visible(may).ModalHeading("Send by email").
		ModalDescription("Your customer gets a link to the page where they can read and download it.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(
				forms.TextInput("to").Label("Email address").Email().MaxLength(200).HelperText("Empty: the customer's own"),
				forms.Textarea("text").Label("Your words").Rows(5).HelperText("Empty: we write a short message with the amount and the date"))
		}).
		Handle(handle(s, func(ctx context.Context, fc *filament.Context, owner string, r T, data map[string]any) error {
			own := text(data["text"])
			if len([]rune(own)) > 3000 {
				return wrong("text", "Use no more than 3,000 letters.")
			}
			m, _, err := s.message(ctx, owner, kind, id(r), own)
			if err != nil {
				return explain(err)
			}
			if m.To = cmp.Or(text(data["to"]), m.To); m.To == "" {
				return wrong("to", "Enter an email address.")
			}
			var f *sales.FieldError
			if err := s.cfg.Send(ctx, owner, *m); errors.As(err, &f) {
				return explain(err, "to", "text")
			} else if err != nil {
				slog.ErrorContext(ctx, "sales: email", "paper", id(r), "error", err)
				return filament.ActionConflict("The email couldn't be sent. Try again in a few minutes, or use WhatsApp.")
			}
			if err := s.sent(ctx, owner, kind, id(r)); err != nil {
				return explain(err)
			}
			return filament.ActionNotice("Sent to " + m.To)
		})))
}
