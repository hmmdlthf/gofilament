// Package quotes is the screens for golaravel's pkg/quotes: what customers
// asked a price for, the quotations written for them, who approves those, and
// the stages of the approval.
//
//	s, err := quotes.New(quotes.Config{Quotes: engine, Owner: tenantOf, CanSee: isStaff, CanEdit: isStaff, CanManage: isBoss,
//		Person: personOf, Roles: rolesOf})
//	s.Screens(panel) // slugs quotation-requests, approval-stages
package quotes

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/approval"
	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/quotes"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugQuotes = "quotation-requests"
	SlugStages = "approval-stages"
)

// Slugs are the screens in the order of a menu.
func Slugs() []string { return []string{SlugQuotes, SlugStages} }

// Item is something the app sells, to choose on a line.
type Item struct {
	ID, Name string
	Price    int64 // the usual one, in the minor unit
}

// Config configures the screens. Quotes, Owner and Person are required.
type Config struct {
	Quotes *quotes.Quotes
	// Owner is whose quotations the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// Person is the signed-in user with their roles, for the approvals.
	Person func(ctx *filament.Context) approval.Person
	// CanSee decides who sees the quotations and may approve the stages of
	// their roles, CanEdit who writes and sends them, CanManage who chooses the
	// stages and the settings. nil: nobody.
	CanSee, CanEdit, CanManage func(ctx *filament.Context) bool
	// Roles are what a stage can be approved by. A Value is as in
	// approval.Person.Roles.
	Roles func(ctx context.Context) []forms.Option
	// Customers finds customers as someone types. nil: they are typed.
	Customers func(ctx *filament.Context, query string, limit int) ([]quotes.Customer, error)
	// Items finds what the app sells. nil: lines are typed.
	Items func(ctx *filament.Context, query string, limit int) ([]Item, error)
	// Currency of an owner (nil: LKR).
	Currency func(ctx *filament.Context) string
	// CustomerURL is the page where the customer reads and answers a quotation
	// (nil: there is no link).
	CustomerURL func(ctx *filament.Context, q *quotes.Quote) string
	// MadeURL opens what a quotation became (nil: there is no link).
	MadeURL func(m quotes.Made) string
	// Explain turns an error of the app's Maker into words for the user. nil:
	// it is returned as it is.
	Explain func(err error) error
	// Group is the navigation group ("Sales" when empty).
	Group string
	Sort  int
}

// Screens are the screens of one Quotes.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Quotes == nil || cfg.Owner == nil || cfg.Person == nil {
		return nil, errors.New("quotes: Quotes, Owner and Person are required")
	}
	cfg.Group = cmp.Or(cfg.Group, "Sales")
	return &Screens{cfg}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.quotes(), s.stages())
	p.WordKeys(SlugQuotes+".wait", SlugQuotes+".state", SlugQuotes+".log.text", SlugStages+".needed", SlugStages+".last")
}

func allowed(fn func(ctx *filament.Context) bool, ctx *filament.Context) bool {
	return fn != nil && fn(ctx)
}

func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	return s.cfg.Owner(ctx)
}

func (s *Screens) manages(ctx *filament.Context) bool {
	return s.owner(ctx) != "" && allowed(s.cfg.CanManage, ctx)
}

func (s *Screens) edits(ctx *filament.Context) bool {
	return s.owner(ctx) != "" && allowed(s.cfg.CanEdit, ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool {
	return s.owner(ctx) != "" && (allowed(s.cfg.CanSee, ctx) || allowed(s.cfg.CanEdit, ctx))
}

func (s *Screens) currency(ctx *filament.Context) string {
	if s.cfg.Currency != nil {
		return cmp.Or(s.cfg.Currency(ctx), "LKR")
	}
	return "LKR"
}

// ---- small things ------------------------------------------------------------------

// explain says a mistake on the field of the form it belongs to. In an
// action without that field it is a notice.
func (s *Screens) explain(err error, fields ...string) error {
	var f *quotes.FieldError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		if slices.Contains(fields, f.Field) {
			return wrong(f.Field, msg)
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, approval.ErrOwn):
		return filament.ActionConflict("You asked for this approval, so someone else must give it.")
	case errors.Is(err, approval.ErrNotAllowed):
		return filament.ActionConflict("This stage is for someone else.")
	case errors.Is(err, approval.ErrNotWaiting):
		return filament.ActionConflict("It isn't waiting for an approval.")
	case errors.Is(err, quotes.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, quotes.ErrNotFound):
		return filament.ErrRecordNotFound
	case s.cfg.Explain != nil:
		return s.cfg.Explain(err)
	}
	return err
}

// explainForm is explain for a form that saves a record: there a mistake
// needs a field to be shown.
func (s *Screens) explainForm(err error, main string, fields ...string) error {
	err = s.explain(err, append(fields, main)...)
	var c *filament.ActionConflictError
	if errors.As(err, &c) {
		return wrong(main, c.Message)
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
	}
	return ""
}

func texts(v any) (out []string) {
	switch v := v.(type) {
	case []string:
		return v
	case []any:
		for _, x := range v {
			out = append(out, text(x))
		}
	case string:
		for x := range strings.SplitSeq(v, ",") {
			out = append(out, strings.TrimSpace(x))
		}
	}
	return out
}

// number reads what was typed; empty is zero.
func number(field string, v any) (float64, error) {
	t := strings.TrimSuffix(strings.ReplaceAll(text(v), ",", ""), "%")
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
	f.HelperText(words)
	return f
}

func resource[T any](s *Screens, slug, one, many, icon string, sort int) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(s.cfg.Sort + sort).Pagination(50)
	return res.CanDeleteAny(func(*filament.Context) bool { return false })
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

func tab(key, label string) *filament.ResourceTab {
	return &filament.ResourceTab{Key: key, Label: label, Query: map[string]string{"show": key}}
}

func fields(list ...forms.Component) func(f *forms.Form) *forms.Form {
	return func(f *forms.Form) *forms.Form { return f.Schema(list...) }
}

func log(ctx context.Context, what string, err error) {
	if err != nil {
		slog.ErrorContext(ctx, "quotes: "+what, "error", err)
	}
}

// ---- customers and items to choose ---------------------------------------------------

// chosen is an item or a customer inside an option, so that choosing it fills
// in the fields next to it.
type chosen struct {
	ID    string `json:"i"`
	Name  string `json:"n"`
	Price string `json:"p,omitempty"`
	Email string `json:"e,omitempty"`
	Phone string `json:"t,omitempty"`
	Firm  string `json:"c,omitempty"`
}

func (c chosen) pack() string { b, _ := json.Marshal(c); return string(b) }

func unpack(v any) (c chosen) {
	_ = json.Unmarshal([]byte(text(v)), &c)
	return c
}

func (s *Screens) search(name, label string, find func(fc *filament.Context, query string, limit int) []forms.Option) *forms.SelectField {
	return forms.Select(name).Label(label).SearchUsing(
		func(ctx context.Context, query string, limit int) []forms.Option {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return nil
			}
			return find(fc, query, limit)
		},
		func(_ context.Context, v string) string { return unpack(v).Name })
}

func (s *Screens) customerField() forms.Component {
	f := s.search("known", "From your customers", func(fc *filament.Context, query string, limit int) (out []forms.Option) {
		list, err := s.cfg.Customers(fc, query, limit)
		log(fc.GoContext(), "customers", err)
		for _, c := range list {
			out = append(out, forms.Option{Value: chosen{ID: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, Firm: c.Company}.pack(), Label: c.Name})
		}
		return out
	}).Live()
	f.AfterStateUpdated(func(v any, f *forms.Form) {
		if c := unpack(v); c.ID != "" {
			f.SetState("name", c.Name)
			f.SetState("company", c.Firm)
			f.SetState("email", c.Email)
			f.SetState("phone", c.Phone)
		}
	})
	return help(f, "Fills in the fields below")
}

func (s *Screens) itemField() forms.Component {
	f := s.search("item", "From your products and services", func(fc *filament.Context, query string, limit int) (out []forms.Option) {
		cur := s.currency(fc)
		list, err := s.cfg.Items(fc, query, limit)
		log(fc.GoContext(), "items", err)
		for _, it := range list {
			out = append(out, forms.Option{Value: chosen{ID: it.ID, Name: it.Name, Price: text(units(it.Price, cur))}.pack(), Label: it.Name + ", " + payment.FormatMoney(it.Price, cur)})
		}
		return out
	}).Live()
	f.AfterStateUpdated(func(v any, f *forms.Form) {
		if it := unpack(v); it.ID != "" {
			f.SetState("name", it.Name)
			f.SetState("price", it.Price)
		}
	})
	return help(f, "Then you can leave the name and price empty")
}

// ---- quotations ------------------------------------------------------------------------

// Row is a quotation on the screen, and in its form.
type Row struct {
	ID      string  `json:"id"`
	Number  string  `json:"number"`
	Known   string  `json:"known"`
	Name    string  `json:"name"`
	Company string  `json:"company"`
	Email   string  `json:"email"`
	Phone   string  `json:"phone"`
	What    string  `json:"what"`
	State   string  `json:"state"`
	Wait    string  `json:"wait"`
	Total   float64 `json:"total"`
	Off     string  `json:"off"`
	Until   string  `json:"until"`
	Asked   string  `json:"asked"`
	Sent    string  `json:"sent"`
	Seen    string  `json:"seen"`
	Message string  `json:"message"`
	Answer  string  `json:"answer"`
	Signed  string  `json:"signed"`
	Back    string  `json:"back"`
	BackBy  string  `json:"back_by"`
	Problem string  `json:"problem"`
	Made    string  `json:"made"`
	Note    string  `json:"note"`
	Private string  `json:"private"`
	Link    string  `json:"link"`

	Lines  []LineRow  `json:"lines"`
	Wanted []LineRow  `json:"wanted"`
	Sums   []SumRow   `json:"sums"`
	Steps  []StepRow  `json:"steps"`
	Log    []EventRow `json:"log"`

	pricedIn
	q     *quotes.Quote
	today string
	mine  bool // the user can approve it now
}

// LineRow is a line of a quotation.
type LineRow struct {
	Key      string  `json:"key"`
	Item     string  `json:"item"`
	Name     string  `json:"name"`
	Quantity float64 `json:"quantity"`
	Usual    float64 `json:"usual"`
	Price    float64 `json:"price"`
	Total    float64 `json:"total"`
	Note     string  `json:"note"`

	pricedIn
}

// SumRow is an amount under the lines.
type SumRow struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`

	pricedIn
}

// StepRow is an approval of a quotation.
type StepRow struct {
	Name  string `json:"name"`
	State string `json:"state"`
	By    string `json:"by"`
	At    string `json:"at"`
	Note  string `json:"note"`
}

// EventRow is a line of what happened.
type EventRow struct {
	At   string `json:"at"`
	Text string `json:"text"`
	By   string `json:"by"`
}

type pricedIn string

func (c pricedIn) currency() string { return string(c) }

func inCurrency(record any) string {
	if r, ok := record.(interface{ currency() string }); ok {
		return r.currency()
	}
	return ""
}

var names = map[quotes.State]string{quotes.Asked: "New request", quotes.Writing: "Being written", quotes.Approval: "Waits for approval", quotes.Returned: "Sent back",
	quotes.Sent: "With the customer", quotes.Change: "Change asked", quotes.Expired: "Expired", quotes.Accepted: "Accepted", quotes.Declined: "Said no", quotes.Closed: "Closed"}

var colors = map[string]string{"New request": "warning", "Being written": "gray", "Waits for approval": "info", "Sent back": "danger", "With the customer": "info",
	"Change asked": "warning", "Expired": "gray", "Accepted": "success", "Said no": "danger", "Closed": "gray"}

const layout = "2006-01-02 15:04"

func (s *Screens) row(ctx *filament.Context, q *quotes.Quote) *Row {
	owner, cur, me := s.owner(ctx), s.currency(ctx), s.cfg.Person(ctx)
	at := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return s.cfg.Quotes.Local(ctx.GoContext(), owner, *t).Format(layout)
	}
	in := pricedIn(cur)
	r := &Row{pricedIn: in, ID: q.ID, Number: q.Number, Name: q.Customer.Name, Company: q.Customer.Company, Email: q.Customer.Email, Phone: q.Customer.Phone,
		Total: units(q.Total(), cur), Until: q.Until, Asked: at(&q.CreatedAt), Sent: at(q.SentAt), Seen: at(q.SeenAt), Answer: q.Answer,
		Back: q.Approval.Returned, BackBy: q.Approval.ReturnedBy, Problem: q.Problem, Note: q.Note, Private: q.Private, q: q, today: s.cfg.Quotes.Today(ctx.GoContext(), owner)}
	if q.Customer.ID != "" {
		r.Known = chosen{ID: q.Customer.ID, Name: q.Customer.Name}.pack()
	}
	state := q.State(r.today)
	r.State = names[state]
	if state == quotes.Approval {
		r.mine = q.Approval.May(me) == nil
		r.Wait = q.Approval.Next().Stage.Name
	}
	if state == quotes.Accepted {
		r.Signed = q.AnsweredBy + ", " + at(q.AnsweredAt)
	}
	if q.Made != nil {
		r.Made = q.Made.Number
	}
	if d := q.Discount(); d > 0 {
		r.Off = text(d) + "%"
	}
	for i, l := range q.Lines {
		row := LineRow{pricedIn: in, Key: strconv.Itoa(i + 1), Name: l.Name, Quantity: l.Quantity, Usual: units(l.List, cur), Price: units(l.Price, cur), Total: units(l.Amount(), cur), Note: l.Note}
		if l.Item != "" {
			row.Item = chosen{ID: l.Item, Name: l.Name, Price: text(row.Price)}.pack()
		}
		r.Lines = append(r.Lines, row)
	}
	r.What = what(q.Lines)
	if q.Request != nil {
		r.Message = q.Request.Message
		for _, l := range q.Request.Lines {
			r.Wanted = append(r.Wanted, LineRow{Name: l.Name, Quantity: l.Quantity, Note: l.Note})
		}
	}
	if len(q.Extras) > 0 {
		r.Sums = append(r.Sums, SumRow{Name: "Together", Amount: units(q.Net(), cur), pricedIn: in})
		for _, e := range q.Extras {
			name := e.Name
			if e.Included {
				name += " (included)"
			}
			r.Sums = append(r.Sums, SumRow{Name: name, Amount: units(e.Amount, cur), pricedIn: in})
		}
	}
	for i := range q.Approval.Steps {
		st := &q.Approval.Steps[i]
		row := StepRow{Name: st.Stage.Name, State: "Later", By: strings.Join(s.roles(ctx.GoContext(), st.Stage.Roles), ", "), At: at(st.At), Note: st.Note}
		switch {
		case st.At != nil:
			row.State, row.By = "Approved", st.By
		case q.Approval.Next() == st:
			row.State = "Waiting"
		}
		r.Steps = append(r.Steps, row)
	}
	for _, e := range slices.Backward(q.Log) {
		r.Log = append(r.Log, EventRow{at(&e.At), e.Text, e.By})
	}
	if s.cfg.CustomerURL != nil && q.Offers > 0 {
		r.Link = s.cfg.CustomerURL(ctx, q)
	}
	return r
}

func what(lines []quotes.Line) string {
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > 1 {
		return fmt.Sprintf("%s +%d", lines[0].Name, len(lines)-1)
	}
	return lines[0].Name
}

// todo says that a person has to do something with it, other than approve.
func (r *Row) todo() bool {
	return slices.Contains([]quotes.State{quotes.Asked, quotes.Writing, quotes.Change, quotes.Returned}, r.q.State(r.today)) || r.q.Problem != ""
}

func shown(r *Row, tab string) bool {
	st := r.q.State(r.today)
	switch tab {
	case "todo":
		return r.todo()
	case "mine":
		return r.mine
	case "approval":
		return st == quotes.Approval
	case "sent":
		return st == quotes.Sent
	case "accepted":
		return st == quotes.Accepted
	case "ended":
		return !r.q.Open(r.today) && st != quotes.Accepted
	}
	return true
}

func (s *Screens) list(ctx *filament.Context) ([]*Row, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	list, err := s.cfg.Quotes.List(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	rows := make([]*Row, len(list))
	for i, q := range list {
		rows[i] = s.row(ctx, q)
	}
	return rows, nil
}

func (s *Screens) quotes() *filament.BaseResource[*Row] {
	res := resource[*Row](s, SlugQuotes, "Quotation request", "Quotation requests", "chat-bubble-left-right", 1)
	res.CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *Row) bool { return s.sees(ctx) }).CanCreate(s.edits)
	res.RecordID(func(r *Row) string { return r.ID }).
		CanEdit(func(ctx *filament.Context, r *Row) bool {
			return s.edits(ctx) && (r == nil || r.q == nil || r.q.Step != quotes.Accepted)
		}).
		CanDelete(func(*filament.Context, *Row) bool { return false }).
		Tabs(&filament.ResourceTab{Key: "all", Label: "All"}, tab("todo", "To write"), tab("mine", "Waiting for me"), tab("approval", "Waiting for approval"),
			tab("sent", "With the customer"), tab("accepted", "Accepted"), tab("ended", "Ended"))
	res.NavigationBadge(func(ctx *filament.Context) string {
		if !s.sees(ctx) {
			return ""
		}
		list, err := s.list(ctx)
		log(ctx.GoContext(), "count", err)
		n, writes := 0, s.edits(ctx)
		for _, r := range list {
			if r.mine || writes && r.todo() {
				n++
			}
		}
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		return t.Columns(
			column("number", "Number", func(r *Row) any { return r.Number }).Weight("bold").Searchable(),
			column("name", "Customer", func(r *Row) any { return cmp.Or(r.Company, r.Name) }).Weight("bold").Searchable(),
			column("what", "What for", func(r *Row) any { return r.What }).Searchable(),
			tables.BadgeColumn[*Row]("state").Label("Status").Colors(colors).Value(func(r *Row) any { return r.State }),
			column("wait", "Waits for", func(r *Row) any { return r.Wait }),
			column("total", "Total", func(r *Row) any { return r.Total }).Money(""),
			column("until", "Until", func(r *Row) any { return r.Until }),
			column("asked", "Asked on", func(r *Row) any { return r.Asked }),
			column("made", "Order", func(r *Row) any { return r.Made }),
		).HeaderActions(s.settings()).Actions(s.actions()...).BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(details)
	res.Form(s.form)
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*Row, int, error) {
		list, err := s.list(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		return page(slices.DeleteFunc(list, func(r *Row) bool {
			all := []string{r.Number, r.Name, r.Company, r.Email, r.Phone, r.Made}
			for _, l := range r.Lines {
				all = append(all, l.Name)
			}
			return !shown(r, filters["show"]) || !strings.Contains(strings.ToLower(strings.Join(all, " ")), search)
		}), n, perPage)
	})
	one := func(ctx *filament.Context, id string) (*quotes.Quote, error) {
		q, err := s.cfg.Quotes.Quote(ctx.GoContext(), s.owner(ctx), id)
		return q, s.explain(err)
	}
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		q, err := one(ctx, id)
		if err != nil {
			return nil, err
		}
		return s.row(ctx, q), nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		q := &quotes.Quote{}
		if id != "" {
			var err error
			if q, err = one(ctx, id); err != nil {
				return err
			}
		}
		if err := s.fill(ctx, q, data); err != nil {
			return err
		}
		out, err := s.cfg.Quotes.Save(ctx.GoContext(), s.owner(ctx), *q, s.cfg.Person(ctx))
		if err != nil {
			return s.explainForm(err, "name", "company", "email", "phone", "lines", "until", "note", "private")
		}
		if id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return nil
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	return res
}

// without leaves a section out of the quotations that don't have it.
func without(has func(r *Row) bool) func(record any) bool {
	return func(record any) bool {
		r, ok := record.(*Row)
		return ok && !has(r)
	}
}

func details(il *infolists.Infolist) *infolists.Infolist {
	entry := infolists.TextEntry
	state := infolists.BadgeEntry("state").Colors(colors)
	state.Label("Status")
	step := infolists.BadgeEntry("state").Colors(map[string]string{"Approved": "success", "Waiting": "warning", "Later": "gray"})
	step.Label("Status")
	return il.Schema(
		infolists.Section("Quotation").Columns(3).Schema(
			entry("number").Label("Number").Weight("bold"), entry("total").Label("Total").MoneyIn(inCurrency).Weight("bold"), state,
			entry("wait").Label("Waits for"), entry("off").Label("Below your usual prices"), entry("made").Label("Order"),
		),
		infolists.Section("With the customer").Columns(3).HiddenWhen(without(func(r *Row) bool { return r.Sent != "" })).Schema(
			entry("sent").Label("Sent"), entry("seen").Label("Opened by the customer"), entry("until").Label("Can be accepted until"),
			entry("link").Label("The customer's page").Copyable(),
		),
		infolists.Section("Why the order was not made").HiddenWhen(without(func(r *Row) bool { return r.Problem != "" })).Schema(entry("problem").Label("Reason")),
		infolists.Section("Sent back").HiddenWhen(without(func(r *Row) bool { return r.Back != "" })).Columns(2).Schema(entry("back").Label("What should change"), entry("back_by").Label("Sent back by")),
		infolists.Section("The customer's answer").HiddenWhen(without(func(r *Row) bool { return r.Answer != "" || r.Signed != "" })).Columns(2).Schema(
			entry("answer").Label("What they wrote"), entry("signed").Label("Accepted by")),
		infolists.Section("Customer").Columns(4).Schema(entry("name").Label("Name").Weight("bold"), entry("company").Label("Company"), entry("email").Label("Email").Copyable(), entry("phone").Label("Phone").Copyable()),
		infolists.Section("What they asked for").HiddenWhen(without(func(r *Row) bool { return len(r.Wanted) > 0 })).Schema(
			entry("message").Label("Message"),
			infolists.RepeatableEntry("wanted").Columns(3).Schema(entry("name").Label("What"), entry("quantity").Label("How many"), entry("note").Label("Note"))),
		infolists.Section("Prices").Schema(infolists.RepeatableEntry("lines").Columns(5).Schema(
			entry("name").Label("What"), entry("quantity").Label("How many"), entry("usual").Label("Usual price").MoneyIn(inCurrency),
			entry("price").Label("Price of one").MoneyIn(inCurrency), entry("total").Label("Total").MoneyIn(inCurrency).Weight("bold"), entry("note").Label("Note"))),
		infolists.Section("Taxes").HiddenWhen(without(func(r *Row) bool { return len(r.Sums) > 0 })).Schema(infolists.RepeatableEntry("sums").Columns(2).Schema(
			entry("name").Label("What"), entry("amount").Label("Amount").MoneyIn(inCurrency))),
		infolists.Section("Approval").HiddenWhen(without(func(r *Row) bool { return len(r.Steps) > 0 })).Schema(infolists.RepeatableEntry("steps").Columns(5).Schema(
			entry("name").Label("Stage").Weight("bold"), step, entry("by").Label("Who"), entry("at").Label("When"), entry("note").Label("Note"))),
		infolists.Section("Notes").HiddenWhen(without(func(r *Row) bool { return r.Note != "" || r.Private != "" })).Columns(2).Schema(
			entry("note").Label("For the customer"), entry("private").Label("Only for you")),
		infolists.Section("What happened").Schema(infolists.RepeatableEntry("log").Columns(3).Schema(entry("at").Label("When"), entry("text").Label("What"), entry("by").Label("Who"))),
	)
}

func (s *Screens) form(f *forms.Form) *forms.Form {
	var who, line []forms.Component
	if s.cfg.Customers != nil {
		who = append(who, s.customerField())
	}
	who = append(who,
		forms.TextInput("name").Label("Name").Required().MaxLength(150),
		forms.TextInput("company").Label("Company").MaxLength(150),
		help(forms.TextInput("email").Label("Email").MaxLength(200), "The quotation is sent here"),
		forms.TextInput("phone").Label("Phone").MaxLength(40))
	name := forms.TextInput("name").Label("What it is").MaxLength(300)
	if s.cfg.Items != nil {
		line = append(line, s.itemField())
		name.Label("Or type what it is")
	}
	lines := forms.Repeater("lines").Label("").AddActionLabel("Add a line").Grid(2).Schema(append(line, forms.Hidden("key"), name,
		forms.TextInput("quantity").Label("How many").Numeric().Default(1),
		help(forms.TextInput("price").Label("Price of one").Numeric(), "For this customer. A request starts with your usual price"),
		forms.TextInput("note").Label("What is included").MaxLength(1000))...)
	lines.Default([]any{map[string]any{"quantity": 1}}) // one is open already
	setting := func(ctx context.Context) quotes.Settings {
		fc := filament.FromContext(ctx)
		x, err := s.cfg.Quotes.Settings(ctx, s.owner(fc))
		log(ctx, "settings", err)
		return x
	}
	return f.Schema(
		forms.Section("Customer").Columns(2).Schema(who...),
		forms.Section("Prices").Description("After you save it, press Send. The customer sees nothing before that, and not before the approvals.").Schema(lines),
		forms.Section("Terms").Columns(2).Schema(
			help(forms.DatePicker("until").Label("Can be accepted until"), "Empty: counted from the day it is sent, as in your settings"),
			forms.Textarea("note").Label("Note for the customer").Rows(4).ColumnSpan(2).DefaultUsing(func(ctx context.Context) any { return setting(ctx).Note }),
			forms.Textarea("private").Label("Note only for you").Rows(2).ColumnSpan(2)))
}

// fill reads the form into q. What it doesn't have stays as it was.
func (s *Screens) fill(ctx *filament.Context, q *quotes.Quote, data map[string]any) error {
	if v, ok := data["known"]; ok {
		q.Customer.ID = unpack(v).ID
	}
	for k, to := range map[string]*string{"name": &q.Customer.Name, "company": &q.Customer.Company, "email": &q.Customer.Email, "phone": &q.Customer.Phone, "note": &q.Note, "private": &q.Private} {
		if v, ok := data[k]; ok {
			*to = text(v)
		}
	}
	if v, ok := data["until"]; ok {
		q.Until = day(v)
	}
	rows, ok := rowsOf(data["lines"])
	if !ok {
		return nil
	}
	cur, was := s.currency(ctx), q.Lines
	q.Lines = nil
	for i, m := range rows {
		it := unpack(m["item"])
		var l quotes.Line
		if n, err := strconv.Atoi(text(m["key"])); err == nil && n > 0 && n <= len(was) && was[n-1].Item == it.ID {
			l = was[n-1] // with its choices and usual price
		} else if it.ID != "" {
			l = quotes.Line{Item: it.ID}
			if s.cfg.Items != nil { // the usual price is the app's, not what a browser sent
				list, err := s.cfg.Items(ctx, it.Name, 50)
				if err != nil {
					return err
				}
				if j := slices.IndexFunc(list, func(x Item) bool { return x.ID == it.ID }); j >= 0 {
					l.List = list[j].Price
				}
			}
		}
		l.Name, l.Note, l.Quantity = cmp.Or(text(m["name"]), it.Name), text(m["note"]), 1
		price := cmp.Or(text(m["price"]), it.Price)
		if l.Name == "" && price == "" {
			continue // a line nobody filled in
		}
		if price == "" {
			return wrong("lines", fmt.Sprintf("Line %d: type a price. 0 is free.", i+1))
		}
		var err error
		if l.Price, err = minor("lines", price, cur); err != nil {
			return err
		}
		if text(m["quantity"]) != "" {
			if l.Quantity, err = number("lines", m["quantity"]); err != nil {
				return err
			}
		}
		q.Lines = append(q.Lines, l)
	}
	return nil
}
