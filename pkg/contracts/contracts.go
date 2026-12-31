// Package contracts is the screens for golaravel's pkg/contracts: work that is
// invoiced every month or year, projects paid in stages, included hours, and
// the licences, domain names and hosting customers have until a day.
//
//	s, err := contracts.New(contracts.Config{Contracts: engine, Owner: tenantOf, CanSee: isStaff, CanEdit: isStaff,
//		Customers: search, Customer: customerOf})
//	s.Screens(panel)
//	panel.Widgets(s.Income(), s.Ending())
package contracts

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/contracts"
	"github.com/hmmdlthf/golaravel/pkg/payment"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugContracts = "contracts"
	SlugStages    = "contract-stages"
	SlugLicences  = "licences"
)

// Slugs are the screens in the order of a menu.
func Slugs() []string { return []string{SlugContracts, SlugStages, SlugLicences} }

// Kinds are what a licence can be when Config.Kinds is empty.
var Kinds = []string{"Software licence", "Domain name", "Hosting", "SSL certificate", "Email accounts", "Support plan", "Other"}

// Item is something the app sells, to choose on a line.
type Item struct {
	ID, Name string
	Price    int64 // of one, in the minor unit
}

// Config configures the screens. Contracts, Owner, Customers and Customer are
// required.
type Config struct {
	Contracts *contracts.Contracts
	// Owner is whose contracts the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees the contracts, CanEdit who changes them and
	// makes their invoices. nil: nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Customers finds customers as someone types; an empty query asks for the
	// first ones. Customer is one of them.
	Customers func(ctx *filament.Context, query string, limit int) ([]contracts.Customer, error)
	Customer  func(ctx *filament.Context, id string) (contracts.Customer, error)
	// Items finds what the app sells. nil: lines are typed.
	Items func(ctx *filament.Context, query string, limit int) ([]Item, error)
	// Currency of an owner (nil: LKR).
	Currency func(ctx *filament.Context) string
	// InvoiceURL opens an invoice of the app (nil: there is no link).
	InvoiceURL func(id string) string
	// Unpaid says how much of these invoices is still to be paid. nil: it
	// isn't shown.
	Unpaid func(ctx *filament.Context, ids []string) (map[string]int64, error)
	// Auto says that the app makes the invoices of contracts.Waiting, and
	// Mail that it can email them. Otherwise the form doesn't ask.
	Auto, Mail bool
	// Explain turns an error of the app's Biller into words for the user.
	// nil: it is returned as it is.
	Explain func(err error) error
	// HoursHelp says how work gets under a contract.
	HoursHelp string
	// Kinds are what a licence can be (nil: Kinds).
	Kinds []string
	// UserName is written on what a user does (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Contracts" when empty).
	Group string
	Sort  int
}

// Screens are the screens of one Contracts.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Contracts == nil || cfg.Owner == nil || cfg.Customers == nil || cfg.Customer == nil {
		return nil, errors.New("contracts: Contracts, Owner, Customers and Customer are required")
	}
	cfg.Group = cmp.Or(cfg.Group, "Contracts")
	if cfg.Kinds == nil {
		cfg.Kinds = Kinds
	}
	return &Screens{cfg}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.contracts(), s.stages(), s.licences())
	p.WordKeys(SlugContracts+".every", SlugContracts+".next", SlugContracts+".ends", SlugStages+".state", SlugLicences+".kind", SlugLicences+".end")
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

func (s *Screens) name(ctx *filament.Context) string {
	id := ctx.User().GetAuthIdentifier()
	if s.cfg.UserName != nil {
		return cmp.Or(s.cfg.UserName(ctx), id)
	}
	return id
}

func (s *Screens) currency(ctx *filament.Context) string {
	if s.cfg.Currency != nil {
		return cmp.Or(s.cfg.Currency(ctx), "LKR")
	}
	return "LKR"
}

func (s *Screens) today(ctx *filament.Context) string {
	return s.cfg.Contracts.Today(ctx.GoContext(), s.owner(ctx))
}

// ---- small things ------------------------------------------------------------------

// explain says a mistake on the field of the form it belongs to. In an
// action without that field it is a notice.
func (s *Screens) explain(err error, fields ...string) error {
	var f *contracts.FieldError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		if slices.Contains(fields, f.Field) {
			return wrong(f.Field, msg)
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, contracts.ErrNothing):
		return filament.ActionConflict("There is nothing to invoice now.")
	case errors.Is(err, contracts.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, contracts.ErrNotFound):
		return filament.ErrRecordNotFound
	case s.cfg.Explain != nil:
		return s.cfg.Explain(err)
	}
	return err
}

// explainForm is explain for a form that saves a record: there a mistake
// needs a field to be shown.
func (s *Screens) explainForm(err error, fields ...string) error {
	err = s.explain(err, fields...)
	var c *filament.ActionConflictError
	if errors.As(err, &c) {
		return wrong("name", c.Message)
	}
	return err
}

func wrong(field, msg string) error {
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
}

func text(v any) string {
	switch v := v.(type) {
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

func truthy(v any) bool { return slices.Contains([]string{"true", "1", "on", "yes"}, text(v)) }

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

// day is a date as a form sends it, without a time.
func day(v any) string {
	t := text(v)
	return t[:min(len(t), 10)]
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

// help adds words under a field and keeps it a component.
func help[F interface {
	forms.Component
	HelperText(string) R
}, R any](f F, words string) F {
	if words != "" {
		f.HelperText(words)
	}
	return f
}

func pick(label string, value any) forms.Option {
	return forms.Option{Value: text(value), Label: label}
}

func resource[T any](s *Screens, slug, one, many, icon string, sort int) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(s.cfg.Sort + sort).Pagination(50)
	return res.CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ T) bool { return s.sees(ctx) }).
		CanCreate(s.edits).CanDeleteAny(func(*filament.Context) bool { return false })
}

func page[T any](rows []T, page, perPage int) ([]T, int, error) {
	total := len(rows)
	if perPage > 0 {
		from := min((max(page, 1)-1)*perPage, total)
		rows = rows[from:min(from+perPage, total)]
	}
	return rows, total, nil
}

func column[T any](name, label string, v func(T) any) *tables.TextColumnDef[T] {
	return tables.TextColumn[T](name).Label(label).Value(v)
}

func badge[T any](name, label string, colors map[string]string, v func(T) any) *tables.BadgeColumnDef[T] {
	return tables.BadgeColumn[T](name).Label(label).Colors(colors).Value(v)
}

func tab(key, label string) *filament.ResourceTab {
	return &filament.ResourceTab{Key: key, Label: label, Query: map[string]string{"show": key}}
}

func action[T any](s *Screens, name, label, icon string, shown func(r T) bool, does func(ctx context.Context, fc *filament.Context, owner string, r T, data map[string]any) error) *tables.TableAction[T] {
	return tables.Action[T](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).Visible(shown).
		Authorize(func(ctx context.Context, _ T) bool { return s.edits(filament.FromContext(ctx)) }).
		Handle(func(ctx context.Context, r T, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return filament.ErrForbidden
			}
			return does(fc.GoContext(), fc, s.owner(fc), r, data)
		})
}

func fields(list ...forms.Component) func(f *forms.Form) *forms.Form {
	return func(f *forms.Form) *forms.Form { return f.Schema(list...) }
}

func log(ctx context.Context, what string, err error) {
	if err != nil {
		slog.ErrorContext(ctx, "contracts: "+what, "error", err)
	}
}

// event is a line of what happened.
type event struct {
	Day  string `json:"day"`
	Text string `json:"text"`
	By   string `json:"by"`
}

func events(list []contracts.Event) []event {
	var out []event
	for _, e := range slices.Backward(list) {
		out = append(out, event{e.Day, e.Text, e.By})
	}
	return out
}

func happened() infolists.Entry {
	return infolists.Section("What happened").Schema(infolists.RepeatableEntry("log").Schema(
		infolists.TextEntry("day").Label("Day"), infolists.TextEntry("text").Label("What"), infolists.TextEntry("by").Label("Written by")))
}

func (s *Screens) link(ctx *filament.Context, slug, id string) string {
	return strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + slug + "/" + url.PathEscape(id)
}

// ---- customers and items to choose ---------------------------------------------------

func (s *Screens) customerField() *forms.SelectField {
	return forms.Select("customer").Label("Customer").Required().SearchUsing(
		func(ctx context.Context, query string, limit int) []forms.Option {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return nil
			}
			list, err := s.cfg.Customers(fc, query, limit)
			log(ctx, "customers", err)
			var out []forms.Option
			for _, c := range list {
				out = append(out, pick(c.Name, c.ID))
			}
			return out
		},
		func(ctx context.Context, id string) string {
			fc := filament.FromContext(ctx)
			if id == "" || !s.sees(fc) {
				return ""
			}
			c, err := s.cfg.Customer(fc, id)
			log(ctx, "customer", err)
			return c.Name
		})
}

func (s *Screens) customer(ctx *filament.Context, v any) (contracts.Customer, error) {
	c, err := s.cfg.Customer(ctx, text(v))
	if err != nil || c.ID == "" {
		return c, wrong("customer", "Choose a customer.")
	}
	return c, nil
}

// chosen is an item inside an option, so that choosing it fills in the line.
type chosen struct {
	ID    string `json:"i"`
	Name  string `json:"n"`
	Price string `json:"p"`
}

func (c chosen) pack() string { b, _ := json.Marshal(c); return string(b) }

func unpack(v any) (c chosen) {
	_ = json.Unmarshal([]byte(text(v)), &c)
	return c
}

func (s *Screens) itemField(name, label string) *forms.SelectField {
	return forms.Select(name).Label(label).SearchUsing(
		func(ctx context.Context, query string, limit int) []forms.Option {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) || s.cfg.Items == nil {
				return nil
			}
			cur := s.currency(fc)
			list, err := s.cfg.Items(fc, query, limit)
			log(ctx, "items", err)
			var out []forms.Option
			for _, it := range list {
				out = append(out, forms.Option{Value: chosen{it.ID, it.Name, text(units(it.Price, cur))}.pack(), Label: it.Name + ", " + payment.FormatMoney(it.Price, cur)})
			}
			return out
		},
		func(_ context.Context, v string) string { return unpack(v).Name })
}

// ---- contracts ---------------------------------------------------------------------------

// Row is a contract on the screen, and in its form.
type Row struct {
	ID       string  `json:"id"`
	Number   string  `json:"number"`
	Name     string  `json:"name"`
	Customer string  `json:"customer"`
	Who      string  `json:"who"`
	Kind     string  `json:"kind"`
	State    string  `json:"state"`
	Total    float64 `json:"total"`
	Every    string  `json:"every"`
	Due      string  `json:"due"`
	Next     string  `json:"next"`
	Ends     string  `json:"ends"`
	Note     string  `json:"note"`
	Problem  string  `json:"problem"`

	Start  string  `json:"start"`
	End    string  `json:"end"`
	Term   string  `json:"term"`
	Notice int     `json:"notice"`
	Months string  `json:"months"`
	Hours  float64 `json:"hours"`
	Rate   float64 `json:"rate"`
	Keep   bool    `json:"keep"`
	Used   string  `json:"used"`
	Days   *int    `json:"days"`
	Auto   bool    `json:"auto"`
	Mail   bool    `json:"mail"`
	Unpaid float64 `json:"unpaid"`

	Lines  []LineRow  `json:"lines"`
	Stages []StageRow `json:"stages"`
	Item   string     `json:"item"`
	Papers []PaperRow `json:"papers"`
	Log    []event    `json:"log"`

	paidIn
	x     *contracts.Contract
	today string
}

// LineRow is a line of the invoices.
type LineRow struct {
	Item     string  `json:"item"`
	Name     string  `json:"name"`
	Quantity int64   `json:"quantity"`
	Price    float64 `json:"price"`

	paidIn
}

// PaperRow is an invoice of a contract.
type PaperRow struct {
	Number string  `json:"number"`
	Day    string  `json:"day"`
	For    string  `json:"for"`
	Total  float64 `json:"total"`
	Unpaid float64 `json:"unpaid"`

	paidIn
}

const (
	active, coming, due, failed, paused, ended = "Active", "Not started", "To invoice", "Invoice failed", "Paused", "Ended"
)

var colors = map[string]string{active: "success", coming: "gray", due: "warning", failed: "danger", paused: "warning", ended: "gray"}

var often = []forms.Option{pick("Every month", 1), pick("Every 2 months", 2), pick("Every 3 months", 3), pick("Every 6 months", 6),
	pick("Every year", 12), pick("Every 2 years", 24), pick("Every 3 years", 36)}

func every(months int) string {
	for _, o := range often {
		if o.Value == strconv.Itoa(months) {
			return o.Label
		}
	}
	return ""
}

func (s *Screens) row(x *contracts.Contract, today, cur string) *Row {
	r := &Row{paidIn: paidIn(cur), ID: x.ID, Number: x.Number, Name: x.Name, Customer: x.Customer.ID, Who: x.Customer.Name, Kind: string(x.Kind), Total: units(x.Total(), cur),
		Due: x.Due(today), Note: x.Note, Problem: x.Problem, Start: x.Start, End: x.End, Term: strconv.Itoa(x.Term), Notice: x.Notice,
		Months: strconv.Itoa(max(x.Months, 1)), Hours: float64(x.Minutes) / 60, Rate: units(x.Rate, cur), Keep: x.Keep, Days: x.Days, Auto: x.Auto, Mail: x.Mail,
		x: x, today: today}
	state := x.State(today)
	switch {
	case x.Problem != "" && r.Due != "":
		r.State = failed
	case r.Due != "" || x.HoursLeftOver(today):
		r.State = due
	default:
		r.State = map[contracts.State]string{contracts.Active: active, contracts.Coming: coming, contracts.Paused: paused, contracts.Ended: ended}[state]
	}
	if x.Kind == contracts.Repeats {
		if r.Every = every(x.Months); state != contracts.Ended {
			r.Next = x.Next
		}
	} else {
		done := 0
		for _, g := range x.Stages {
			if g.Paper != "" {
				done++
			}
		}
		r.Every = "In stages"
		r.Next = fmt.Sprintf("%d of %d stages invoiced", done, len(x.Stages))
	}
	switch {
	case x.Stopped != "":
		r.Ends = "Ended " + x.Stopped
		if x.Stopped > today {
			r.Ends = "Ends " + x.Stopped
		}
	case x.End == "":
	case x.Term > 0:
		r.Ends = "Renews after " + x.End
	default:
		r.Ends = "Until " + x.End
	}
	for _, l := range x.Lines {
		row := LineRow{paidIn: paidIn(cur), Name: l.Name, Quantity: l.Quantity, Price: units(l.Price, cur)}
		if l.Item != "" {
			row.Item = chosen{l.Item, l.Name, text(row.Price)}.pack()
		}
		r.Lines = append(r.Lines, row)
	}
	for i := range x.Stages {
		r.Stages = append(r.Stages, stageRow(x, i, today, cur))
	}
	if x.Item != "" {
		r.Item = chosen{ID: x.Item, Name: x.Name}.pack()
	}
	return r
}

// unpaid fills in what is still to be paid of the invoices.
func (s *Screens) unpaid(ctx *filament.Context, rows []*Row, cur string) {
	if s.cfg.Unpaid == nil {
		return
	}
	var ids []string
	for _, r := range rows {
		for _, p := range r.x.Papers {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	open, err := s.cfg.Unpaid(ctx, ids)
	log(ctx.GoContext(), "unpaid invoices", err)
	for _, r := range rows {
		var n int64
		for _, p := range r.x.Papers {
			n += open[p.ID]
		}
		r.Unpaid = units(n, cur)
		for i := range r.Papers {
			r.Papers[i].Unpaid = units(open[r.x.Papers[len(r.x.Papers)-1-i].ID], cur)
		}
	}
}

func (s *Screens) one(ctx *filament.Context, id string) (*contracts.Contract, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	x, err := s.cfg.Contracts.Contract(ctx.GoContext(), s.owner(ctx), id)
	return x, s.explain(err)
}

func shown(r *Row, tab string) bool {
	switch tab {
	case "due":
		return r.State == due || r.State == failed
	case "soon":
		return r.x.EndsSoon(r.today)
	case "paused":
		return r.x.State(r.today) == contracts.Paused
	case "ended":
		return r.x.State(r.today) == contracts.Ended
	case "stages":
		return r.x.Kind == contracts.Staged
	}
	return r.State != ended
}

func (s *Screens) contracts() *filament.BaseResource[*Row] {
	res := resource[*Row](s, SlugContracts, "Contract", "Contracts", "document-duplicate", 1)
	edit := func(ctx *filament.Context, _ *Row) bool { return s.edits(ctx) }
	res.RecordID(func(r *Row) string { return r.ID }).CanEdit(edit).CanDelete(edit).
		Tabs(&filament.ResourceTab{Key: "all", Label: "Running"}, tab("due", "To invoice"), tab("soon", "Ends soon"), tab("stages", "Projects in stages"),
			tab("paused", "Paused"), tab("ended", "Ended"))
	res.NavigationBadge(func(ctx *filament.Context) string {
		if !s.edits(ctx) {
			return ""
		}
		list, err := s.cfg.Contracts.List(ctx.GoContext(), s.owner(ctx))
		log(ctx.GoContext(), "count", err)
		today, n := s.today(ctx), 0
		for _, x := range list {
			if x.Due(today) != "" || x.HoursLeftOver(today) {
				n++
			}
		}
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		cols := []tables.ColumnRenderer[*Row]{
			column("number", "Number", func(r *Row) any { return r.Number }).Weight("bold").Searchable(),
			column("who", "Customer", func(r *Row) any { return r.Who }).Weight("bold").Searchable(),
			column("name", "What for", func(r *Row) any { return r.Name }).Searchable(),
			badge("state", "Status", colors, func(r *Row) any { return r.State }),
			column("total", "Price", func(r *Row) any { return r.Total }).Money(""),
			column("every", "How often", func(r *Row) any { return r.Every }),
			column("next", "Next invoice", func(r *Row) any { return r.Next }),
			column("ends", "End", func(r *Row) any { return r.Ends }),
		}
		if s.cfg.Unpaid != nil {
			cols = append(cols, column("unpaid", "Not paid yet", func(r *Row) any { return r.Unpaid }).Money(""))
		}
		return t.Columns(cols...).Actions(s.actions()...).BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(s.details)
	res.Form(s.form)
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*Row, int, error) {
		if !s.sees(ctx) {
			return nil, 0, filament.ErrForbidden
		}
		list, err := s.cfg.Contracts.List(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		today, cur := s.today(ctx), s.currency(ctx)
		var rows []*Row
		for _, x := range list {
			r := s.row(x, today, cur)
			if shown(r, filters["show"]) && strings.Contains(strings.ToLower(strings.Join([]string{r.Number, r.Who, r.Name, r.Note}, " ")), search) {
				rows = append(rows, r)
			}
		}
		rows, total, err := page(rows, n, perPage)
		s.unpaid(ctx, rows, cur)
		return rows, total, err
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		x, err := s.one(ctx, id)
		if err != nil {
			return nil, err
		}
		cur := s.currency(ctx)
		r := s.row(x, s.today(ctx), cur)
		for _, p := range slices.Backward(x.Papers) {
			r.Papers = append(r.Papers, PaperRow{paidIn: paidIn(cur), Number: p.Number, Day: p.Day, For: p.For, Total: units(p.Total, cur)})
		}
		s.unpaid(ctx, []*Row{r}, cur)
		r.Log = events(x.Log)
		if x.Minutes > 0 && x.State(r.today) != contracts.Ended {
			h, err := s.cfg.Contracts.Hours(ctx.GoContext(), s.owner(ctx), x)
			log(ctx.GoContext(), "hours", err)
			r.Used = contracts.Clock(h.Worked) + " of " + contracts.Clock(h.Included)
		}
		return r, nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		x := &contracts.Contract{UserID: ctx.User().GetAuthIdentifier()}
		if id != "" {
			var err error
			if x, err = s.one(ctx, id); err != nil {
				return err
			}
		}
		if err := s.fill(ctx, x, data); err != nil {
			return err
		}
		out, err := s.cfg.Contracts.Save(ctx.GoContext(), s.owner(ctx), *x, s.name(ctx))
		if err != nil {
			return s.explainForm(err, "name", "customer", "kind", "note", "lines", "months", "next", "hours", "rate", "stages", "start", "end", "term", "notice", "days")
		}
		if id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return nil
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return s.explain(s.cfg.Contracts.Delete(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

// inCurrency is the currency a contract, a line, a stage or an invoice is in.
func inCurrency(record any) string {
	if r, ok := record.(interface{ currency() string }); ok {
		return r.currency()
	}
	return ""
}

type paidIn string

func (c paidIn) currency() string { return string(c) }

// without leaves a section out of the contracts that don't have it.
func without(has func(r *Row) bool) func(record any) bool {
	return func(record any) bool {
		r, ok := record.(*Row)
		return ok && !has(r)
	}
}

func (s *Screens) details(il *infolists.Infolist) *infolists.Infolist {
	state := infolists.BadgeEntry("state").Colors(colors)
	state.Label("Status")
	papers := []infolists.Entry{infolists.TextEntry("number").Label("Invoice").Weight("bold"), infolists.TextEntry("day").Label("Day"),
		infolists.TextEntry("for").Label("For"), infolists.TextEntry("total").Label("Total").MoneyIn(inCurrency)}
	if s.cfg.Unpaid != nil {
		papers = append(papers, infolists.TextEntry("unpaid").Label("Not paid yet").MoneyIn(inCurrency))
	}
	stage := infolists.BadgeEntry("state").Colors(stageColors)
	stage.Label("Status")
	list := []infolists.Entry{
		infolists.Section("Contract").Columns(3).Schema(
			infolists.TextEntry("number").Label("Number").Weight("bold"), infolists.TextEntry("who").Label("Customer").Weight("bold"), state,
			infolists.TextEntry("name").Label("What for"), infolists.TextEntry("total").Label("Price").MoneyIn(inCurrency).Weight("bold"), infolists.TextEntry("every").Label("How often"),
			infolists.TextEntry("due").Label("To invoice now"), infolists.TextEntry("next").Label("Next invoice"), infolists.TextEntry("ends").Label("End"),
			infolists.TextEntry("start").Label("Start"), infolists.TextEntry("note").Label("Note"),
		),
		infolists.Section("Why the last invoice failed").HiddenWhen(without(func(r *Row) bool { return r.Problem != "" })).Schema(infolists.TextEntry("problem").Label("Reason")),
		infolists.Section("What is invoiced").HiddenWhen(without(func(r *Row) bool { return len(r.Lines) > 0 })).Schema(infolists.RepeatableEntry("lines").Columns(3).Schema(
			infolists.TextEntry("name").Label("What"), infolists.TextEntry("quantity").Label("How many"), infolists.TextEntry("price").Label("Price of one").MoneyIn(inCurrency))),
		infolists.Section("Stages").HiddenWhen(without(func(r *Row) bool { return len(r.Stages) > 0 })).Schema(infolists.RepeatableEntry("stages").Columns(4).Schema(
			infolists.TextEntry("name").Label("Stage"), infolists.TextEntry("amount").Label("Price").MoneyIn(inCurrency), infolists.TextEntry("day").Label("Planned for"), stage,
			infolists.TextEntry("paper").Label("Invoice"))),
	}
	if s.cfg.Contracts.CountsHours() {
		list = append(list, infolists.Section("Included hours").HiddenWhen(without(func(r *Row) bool { return r.Hours > 0 })).Description(s.cfg.HoursHelp).Columns(3).Schema(
			infolists.TextEntry("used").Label("Worked since the last invoice"), infolists.TextEntry("rate").Label("Price of an extra hour").MoneyIn(inCurrency)))
	}
	return il.Schema(append(list, infolists.Section("Invoices").HiddenWhen(without(func(r *Row) bool { return len(r.Papers) > 0 })).Schema(infolists.RepeatableEntry("papers").Columns(4).Schema(papers...)), happened())...)
}

const (
	repeats = string(contracts.Repeats)
	staged  = string(contracts.Staged)
)

func (s *Screens) form(f *forms.Form) *forms.Form {
	kind := forms.Select("kind").Label("How it is invoiced").Required().Default(repeats).Live().
		OptionList(pick("The same invoice again and again", repeats), pick("A project, paid in stages", staged))
	line := []forms.Component{}
	typed := forms.TextInput("name").Label("What it is").MaxLength(200).Placeholder("Website support")
	if s.cfg.Items != nil {
		item := s.itemField("item", "From your products and services").Live()
		item.AfterStateUpdated(func(v any, f *forms.Form) {
			if it := unpack(v); it.ID != "" {
				f.SetState("name", it.Name)
				f.SetState("price", it.Price)
			}
		})
		line = append(line, help(item, "Then you can leave the name and price empty"))
		typed.Label("Or type what it is")
	}
	lines := forms.Repeater("lines").Label("").AddActionLabel("Add a line").Grid(2).Schema(append(line, typed,
		forms.TextInput("quantity").Label("How many").Numeric().Default(1),
		forms.TextInput("price").Label("Price of one").Numeric())...)
	lines.Default([]any{map[string]any{"quantity": 1}}) // one is open already

	what := []forms.Component{
		forms.TextInput("name").Label("What for").Required().MaxLength(200).Placeholder("Support and hosting"),
		s.customerField(), kind,
		forms.Textarea("note").Label("Note for you").Rows(2).ColumnSpan(2),
	}
	list := []forms.Component{
		forms.Section("Contract").Columns(2).Schema(what...),
		forms.Section("On each invoice").VisibleWhen("kind", repeats).Schema(lines,
			forms.Select("months").Label("How often").OptionList(often...).Default("1"),
			help(forms.DatePicker("next").Label("Next invoice on"), "Empty: on the first day. Each invoice is for the time that begins on its day")),
	}
	if s.cfg.Contracts.CountsHours() {
		list = append(list, forms.Section("Hours of work that are included").Description(s.cfg.HoursHelp).VisibleWhen("kind", repeats).Columns(2).Schema(
			help(forms.TextInput("hours").Label("Hours between two invoices").Numeric(), "0: no hours are counted"),
			help(forms.TextInput("rate").Label("Price of an extra hour").Numeric(), "Goes on the next invoice. 0: extra hours are free"),
			forms.Toggle("keep").Label("Hours that weren't used move to the next months, once")))
	}
	stages := forms.Repeater("stages").Label("").AddActionLabel("Add a stage").Grid(2).Schema(forms.Hidden("id"),
		forms.TextInput("name").Label("Stage").MaxLength(200).Placeholder("On signing"),
		forms.TextInput("amount").Label("Price").Numeric(),
		forms.DatePicker("day").Label("Planned for"))
	stages.Default([]any{map[string]any{}})
	project := []forms.Component{stages}
	if s.cfg.Items != nil {
		project = append(project, help(s.itemField("item", "Sold as"), "The product or service on the invoices. Empty: one is made for you"))
	}
	list = append(list, forms.Section("Stages").Description("Each stage gets its own invoice when you say it is done.").VisibleWhen("kind", staged).Schema(project...))
	money := []forms.Component{help(forms.TextInput("days").Label("Days to pay").Numeric(), "Empty: as in your settings. 0: at once")}
	if s.cfg.Auto {
		money = append(money, help(forms.Toggle("auto").Label("Make the invoices by itself").Default(true), "On their day, or when a stage is done"))
	}
	if s.cfg.Mail {
		money = append(money, help(forms.Toggle("mail").Label("Email them to the customer"), "Only those that are made by itself"))
	}
	return f.Schema(append(list,
		forms.Section("How long").Columns(2).Schema(
			forms.DatePicker("start").Label("First day").DefaultUsing(func(ctx context.Context) any { return s.today(filament.FromContext(ctx)) }),
			help(forms.DatePicker("end").Label("Last day"), "Empty: until you end it"),
			forms.Select("term").Label("After the last day").Default("0").VisibleWhen("kind", repeats).OptionList(pick("It ends", 0), pick("It goes on for a month", 1),
				pick("It goes on for 3 months", 3), pick("It goes on for 6 months", 6), pick("It goes on for a year", 12), pick("It goes on for 2 years", 24)),
			help(forms.TextInput("notice").Label("Tell me so many days before").Numeric(), "Empty: 30 days"),
		),
		forms.Section("Invoices").Columns(2).Schema(money...))...)
}

// fill reads the form into x. What it doesn't have stays as it was.
func (s *Screens) fill(ctx *filament.Context, x *contracts.Contract, data map[string]any) error {
	cur := s.currency(ctx)
	for k, to := range map[string]*string{"name": &x.Name, "note": &x.Note} {
		if v, ok := data[k]; ok {
			*to = text(v)
		}
	}
	for k, to := range map[string]*string{"start": &x.Start, "end": &x.End, "next": &x.Next} {
		if v, ok := data[k]; ok {
			*to = day(v)
		}
	}
	for k, to := range map[string]*bool{"keep": &x.Keep, "auto": &x.Auto, "mail": &x.Mail} {
		if v, ok := data[k]; ok {
			*to = truthy(v)
		}
	}
	var err error
	for k, to := range map[string]*int{"months": &x.Months, "term": &x.Term, "notice": &x.Notice} {
		if v, ok := data[k]; ok {
			if *to, err = whole(k, v); err != nil {
				return err
			}
		}
	}
	if v, ok := data["customer"]; ok && (x.Customer.ID == "" || text(v) != x.Customer.ID) {
		if x.Customer, err = s.customer(ctx, v); err != nil {
			return err
		}
	}
	if v, ok := data["kind"]; ok {
		x.Kind = contracts.Kind(text(v))
	}
	if v, ok := data["days"]; ok {
		if x.Days = nil; text(v) != "" {
			n, err := whole("days", v)
			if err != nil {
				return err
			}
			x.Days = &n
		}
	}
	if v, ok := data["hours"]; ok {
		n, err := number("hours", v)
		if err != nil {
			return err
		}
		x.Minutes = int(math.Round(n * 60))
	}
	if v, ok := data["rate"]; ok {
		if x.Rate, err = minor("rate", v, cur); err != nil {
			return err
		}
	}
	if v, ok := data["item"]; ok {
		x.Item = unpack(v).ID
	}
	if rows, ok := rowsOf(data["lines"]); ok && x.Kind == contracts.Repeats {
		if x.Lines, err = lines(rows, cur); err != nil {
			return err
		}
	}
	if rows, ok := rowsOf(data["stages"]); ok && x.Kind == contracts.Staged {
		x.Stages = nil
		for _, m := range rows {
			g := contracts.Stage{ID: text(m["id"]), Name: text(m["name"]), Day: day(m["day"])}
			if g.Name == "" && text(m["amount"]) == "" {
				continue // a stage nobody filled in
			}
			if g.Amount, err = minor("stages", m["amount"], cur); err != nil {
				return err
			}
			x.Stages = append(x.Stages, g)
		}
	}
	return nil
}

func lines(rows []map[string]any, cur string) ([]contracts.Line, error) {
	var out []contracts.Line
	for i, m := range rows {
		it := unpack(m["item"])
		l := contracts.Line{Item: it.ID, Name: cmp.Or(text(m["name"]), it.Name), Quantity: 1}
		price := cmp.Or(text(m["price"]), it.Price)
		if l.Name == "" && price == "" {
			continue // a line nobody filled in
		}
		if price == "" {
			return nil, wrong("lines", fmt.Sprintf("Line %d: type a price. 0 is free.", i+1))
		}
		var err error
		if l.Price, err = minor("lines", price, cur); err != nil {
			return nil, err
		}
		if text(m["quantity"]) != "" {
			n, err := whole("lines", m["quantity"])
			if err != nil {
				return nil, err
			}
			l.Quantity = int64(n)
		}
		out = append(out, l)
	}
	return out, nil
}

// made tells which invoice was made, and whether another one is due.
func (s *Screens) made(ctx *filament.Context, x *contracts.Contract) error {
	if len(x.Papers) == 0 {
		return nil
	}
	p := x.Papers[len(x.Papers)-1]
	msg := "Invoice " + p.Number + " is made: " + payment.FormatMoney(p.Total, s.currency(ctx)) + "."
	if x.Due(s.today(ctx)) != "" {
		msg += " Another one is due."
	}
	return filament.ActionNotice(msg)
}

func (s *Screens) actions() []*tables.TableAction[*Row] {
	c := s.cfg.Contracts
	state := func(want ...contracts.State) func(*Row) bool {
		return func(r *Row) bool { return slices.Contains(want, r.x.State(r.today)) }
	}
	why := func() forms.Component { return forms.TextInput("why").Label("Why").MaxLength(500) }
	list := []*tables.TableAction[*Row]{
		action(s, "bill", "Make the invoice", "document-plus", func(r *Row) bool { return r.Due != "" },
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, _ map[string]any) error {
				x, err := c.Bill(ctx, owner, r.ID, s.name(fc))
				if err != nil {
					return s.explain(err)
				}
				return s.made(fc, x)
			}).Color("success").RequiresConfirmation().ModalDescription("It gets its number at once, and the customer owes it.").SuccessMessage("Invoice made"),
		action(s, "settle", "Invoice the last hours", "clock", func(r *Row) bool { return r.x.HoursLeftOver(r.today) },
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, _ map[string]any) error {
				x, err := c.Settle(ctx, owner, r.ID, s.name(fc))
				if err != nil {
					return s.explain(err)
				}
				if len(x.Papers) == len(r.x.Papers) {
					return filament.ActionNotice("The last hours were included, so there is no invoice.")
				}
				return s.made(fc, x)
			}).Color("success").RequiresConfirmation().ModalDescription("Work after the last invoice, above the included hours, gets an invoice.").SuccessMessage("Done"),
		action(s, "next_stage", "The next stage is done", "check-circle", func(r *Row) bool {
			return !r.x.Paused && r.x.Stopped == "" && slices.ContainsFunc(r.x.Stages, func(g contracts.Stage) bool { return g.Done == "" })
		}, func(ctx context.Context, fc *filament.Context, owner string, r *Row, _ map[string]any) error {
			i := slices.IndexFunc(r.x.Stages, func(g contracts.Stage) bool { return g.Done == "" })
			g := r.x.Stages[i]
			if _, err := c.StageDone(ctx, owner, r.ID, g.ID, s.name(fc), true); err != nil {
				return s.explain(err)
			}
			return filament.ActionNotice(g.Name + " is done and can be invoiced.")
		}).RequiresConfirmation().ModalDescription("The first stage that isn't done can be invoiced after this. For another one, use the Stages page.").SuccessMessage("Written down"),
		tables.ViewAction[*Row](),
		tables.EditAction[*Row]().Label("Change"),
		action(s, "raise", "Change the price", "arrow-trending-up", func(r *Row) bool { return r.x.Kind == contracts.Repeats && r.x.State(r.today) != contracts.Ended },
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, data map[string]any) error {
				n, err := strconv.ParseFloat(strings.TrimSuffix(text(data["percent"]), "%"), 64)
				if err != nil {
					return wrong("percent", "Enter a number.")
				}
				x, err := c.Raise(ctx, owner, r.ID, s.name(fc), n)
				if err != nil {
					return s.explain(err, "percent")
				}
				return filament.ActionNotice("The next invoice is " + payment.FormatMoney(x.Total(), s.currency(fc)) + ".")
			}).ModalDescription("From the next invoice on.").Form(fields(help(forms.TextInput("percent").Label("By how many percent").Numeric().Required(), "10 is a tenth more, -10 a tenth less"))).
			SuccessMessage("Price changed"),
		action(s, "pause", "Pause", "pause-circle", state(contracts.Active, contracts.Coming),
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, data map[string]any) error {
				_, err := c.Pause(ctx, owner, r.ID, s.name(fc), text(data["why"]))
				return s.explain(err)
			}).ModalDescription("No invoices are made until it goes on, and its licences don't count.").Form(fields(why())).SuccessMessage("Paused"),
		action(s, "resume", "Go on", "play-circle", state(contracts.Paused),
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, _ map[string]any) error {
				_, err := c.Resume(ctx, owner, r.ID, s.name(fc))
				return s.explain(err)
			}).Color("success").RequiresConfirmation().ModalDescription("The time it was paused isn't invoiced.").SuccessMessage("It goes on"),
		action(s, "stop", "End", "x-circle", func(r *Row) bool { return r.x.Stopped == "" && r.x.State(r.today) != contracts.Ended },
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, data map[string]any) error {
				_, err := c.Stop(ctx, owner, r.ID, s.name(fc), day(data["day"]), text(data["why"]))
				return s.explain(err, "day")
			}).Color("danger").ModalDescription("No invoice is made for the time after its last day.").
			Form(fields(forms.DatePicker("day").Label("Last day").Required().DefaultUsing(func(ctx context.Context) any { return s.today(filament.FromContext(ctx)) }), why())).
			SuccessMessage("Written down"),
		action(s, "reopen", "Open again", "arrow-path", func(r *Row) bool { return r.x.Stopped != "" },
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, _ map[string]any) error {
				_, err := c.Reopen(ctx, owner, r.ID, s.name(fc))
				return s.explain(err)
			}).RequiresConfirmation().ModalDescription("The time since its end isn't invoiced.").SuccessMessage("It goes on"),
	}
	if s.cfg.InvoiceURL != nil {
		list = append(list, tables.Action[*Row]("invoice").Label("Open the last invoice").Icon("heroicon-document-text").ReadOnly().
			Visible(func(r *Row) bool { return len(r.x.Papers) > 0 }).
			URL(func(r *Row) string { return s.cfg.InvoiceURL(r.x.Papers[len(r.x.Papers)-1].ID) }))
	}
	return list
}
