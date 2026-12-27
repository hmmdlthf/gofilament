// Package goals is the screens for golaravel's pkg/goals: what everyone who
// sells is asked for in a month, how far they are, and the commission they
// earn with it.
//
//	s, err := goals.New(goals.Config{Goals: engine, Owner: tenantOf, CanSee: isBoss, CanEdit: isBoss, Users: team, Currency: currencyOf})
//	s.Screens(panel)
//	panel.Widgets(s.Widget()) // everyone's own goal
//
// What people earn is private: CanSee decides who sees everyone's. An
// employee sees only their own, on My goal.
package goals

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/goals"
	"github.com/hmmdlthf/golaravel/pkg/payment"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// Slugs of the screens.
const (
	SlugGoals = "team-goals"
	SlugMine  = "my-goal"
)

// User is someone who can have a goal.
type User struct{ ID, Name string }

// Config configures the screens. Goals, Owner, Users and Currency are
// required.
type Config struct {
	Goals *goals.Goals
	// Owner is whose people the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees everyone's, CanEdit who agrees on them. nil:
	// nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Users are the owner's people, by name.
	Users func(ctx *filament.Context) ([]User, error)
	// Currency is the usual one of the owner.
	Currency func(ctx *filament.Context) string
	// OnPayroll says who gets their commission on a payslip by itself, by
	// user ID. nil: the screen says nothing about it.
	OnPayroll func(ctx *filament.Context) (map[string]bool, error)
	// Sold is what counts as a sale, for the screens' help ("a lead that was
	// won").
	Sold string
	// UserName is written on what a user agrees on (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Goals" when empty).
	Group string
	Sort  int
}

// Screens are the screens of one Goals.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Goals == nil || cfg.Owner == nil || cfg.Users == nil || cfg.Currency == nil {
		return nil, errors.New("goals: Goals, Owner, Users and Currency are required")
	}
	cfg.Group, cfg.Sold = cmp.Or(cfg.Group, "Goals"), cmp.Or(cfg.Sold, "a sale")
	return &Screens{cfg}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) { p.Resources(s.team(), s.mine()) }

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

// Row is one person in one month.
type Row struct {
	ID         string  `json:"id"` // month + "." + user
	Name       string  `json:"name"`
	Month      string  `json:"month"`
	Sold       string  `json:"sold"` // "3 of 5"
	State      string  `json:"state"`
	Pays       string  `json:"pays"` // "Rs 1,000 a sale + 10%"
	Commission string  `json:"commission"`
	BonusGot   string  `json:"bonus_got"`
	Total      string  `json:"total"`
	Payslip    string  `json:"payslip"`
	Currency   string  `json:"currency"`
	Goal       int     `json:"goal"`
	Each       float64 `json:"each"`
	Rate       float64 `json:"rate"`
	Bonus      float64 `json:"bonus"`
	From       string  `json:"from"`

	over bool // the month is
	st   *goals.Standing
}

const (
	stateReached = "Reached"
	stateGoing   = "On the way"
	stateMissed  = "Not reached"
	stateNoGoal  = "Commission only"
	stateNone    = "No goal yet"
)

var stateColors = map[string]string{stateReached: "success", stateGoing: "info", stateMissed: "gray", stateNoGoal: "gray", stateNone: "gray"}

func money(n int64, currency string) string { return payment.FormatMoney(n, currency) }

func units(n int64, currency string) float64 {
	return float64(n) / math.Pow10(payment.Exponent(currency))
}

func monthName(month string) string {
	t, err := time.Parse(goals.MonthLayout, month)
	if err != nil {
		return month
	}
	return t.Format("January 2006")
}

func pays(t goals.Terms) string {
	var out []string
	if t.Each > 0 {
		out = append(out, money(t.Each, t.Currency)+" a sale")
	}
	if t.Rate > 0 {
		out = append(out, strconv.FormatFloat(float64(t.Rate)/100, 'f', -1, 64)+"% of what it is worth")
	}
	if t.Bonus > 0 {
		out = append(out, money(t.Bonus, t.Currency)+" for the goal")
	}
	return strings.Join(out, " + ")
}

func (s *Screens) row(st *goals.Standing, name string) *Row {
	t, cur := st.Terms, st.Terms.Currency
	r := &Row{ID: st.Month + "." + st.UserID, Name: name, Month: monthName(st.Month), Sold: strconv.Itoa(len(st.Sales)), Pays: pays(t),
		Commission: money(st.Commission, cur), Total: money(st.Total(), cur), Currency: cur, Goal: t.Goal, Each: units(t.Each, cur),
		Rate: float64(t.Rate) / 100, Bonus: units(t.Bonus, cur), From: s.cfg.Goals.ThisMonth(0), over: st.Month < s.cfg.Goals.ThisMonth(0), st: st}
	if t.Bonus > 0 {
		r.BonusGot = money(st.Bonus, cur)
	}
	if t.Goal > 0 {
		r.Sold = fmt.Sprintf("%d of %d", len(st.Sales), t.Goal)
	}
	switch {
	case t.Goal == 0:
		r.State = stateNoGoal
	case st.Reached():
		r.State = stateReached
	case r.over:
		r.State = stateMissed
	default:
		r.State = stateGoing
	}
	return r
}

// rows are everyone in a month. Those without a goal come last, so that they
// can be given one.
func (s *Screens) rows(ctx *filament.Context, month string) ([]*Row, error) {
	users, err := s.cfg.Users(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.cfg.Goals.Month(ctx.GoContext(), s.owner(ctx), month)
	if err != nil {
		return nil, err
	}
	var paid map[string]bool
	if s.cfg.OnPayroll != nil {
		if paid, err = s.cfg.OnPayroll(ctx); err != nil {
			return nil, err
		}
	}
	var out []*Row
	has := map[string]bool{}
	for _, st := range list {
		name := "Someone who left"
		if i := slices.IndexFunc(users, func(u User) bool { return u.ID == st.UserID }); i >= 0 {
			name = users[i].Name
		}
		r := s.row(st, name)
		if s.cfg.OnPayroll != nil {
			if r.Payslip = "By itself"; !paid[st.UserID] {
				r.Payslip = "Not on the payroll"
			}
		}
		out, has[st.UserID] = append(out, r), true
	}
	if month < s.cfg.Goals.ThisMonth(0) {
		return out, nil
	}
	cur := s.cfg.Currency(ctx)
	for _, u := range users {
		if !has[u.ID] {
			out = append(out, &Row{ID: month + "." + u.ID, Name: u.Name, Month: monthName(month), State: stateNone, Currency: cur, From: month,
				st: &goals.Standing{UserID: u.ID, Month: month}})
		}
	}
	return out, nil
}

// find is one of the rows a user sees.
func (s *Screens) find(ctx *filament.Context, id string) (*Row, error) {
	month, _, _ := strings.Cut(id, ".")
	if !s.sees(ctx) || len(month) != len(goals.MonthLayout) {
		return nil, filament.ErrRecordNotFound
	}
	return pick(s.rows(ctx, month))(id)
}

func pick(rows []*Row, err error) func(id string) (*Row, error) {
	return func(id string) (*Row, error) {
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(rows, func(r *Row) bool { return r.ID == id }); i >= 0 {
			return rows[i], nil
		}
		return nil, filament.ErrRecordNotFound
	}
}

func page(rows []*Row, search string, n, perPage int) ([]*Row, int) {
	search = strings.ToLower(strings.TrimSpace(search))
	var out []*Row
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Name+" "+r.Month), search) {
			out = append(out, r)
		}
	}
	total := len(out)
	if perPage > 0 {
		from := min((max(n, 1)-1)*perPage, total)
		out = out[from:min(from+perPage, total)]
	}
	return out, total
}

func column(name, label string, v func(*Row) string) *tables.TextColumnDef[*Row] {
	return tables.TextColumn[*Row](name).Label(label).Value(func(r *Row) any { return v(r) })
}

func state() *tables.BadgeColumnDef[*Row] {
	return tables.BadgeColumn[*Row]("state").Label("Status").Colors(stateColors).Value(func(r *Row) any { return r.State })
}

func (s *Screens) resource(slug, one, many, icon string, sort int, sees func(*filament.Context) bool) *filament.BaseResource[*Row] {
	res := filament.NewResource[*Row](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(s.cfg.Sort + sort).Pagination(50)
	return res.RecordID(func(r *Row) string { return r.ID }).CanViewAny(sees).
		CanView(func(ctx *filament.Context, _ *Row) bool { return sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).CanDeleteAny(func(*filament.Context) bool { return false }).
		CanDelete(func(*filament.Context, *Row) bool { return false })
}

func info(i *infolists.Infolist) *infolists.Infolist {
	status := infolists.BadgeEntry("state").Colors(stateColors)
	status.Label("Status")
	return i.Schema(infolists.Section("Month").Columns(3).Schema(
		infolists.TextEntry("name").Label("Name").Weight("bold"),
		infolists.TextEntry("month").Label("Month"),
		status,
		infolists.TextEntry("sold").Label("Sold"),
		infolists.TextEntry("pays").Label("What it pays"),
		infolists.TextEntry("commission").Label("Commission"),
		infolists.TextEntry("bonus_got").Label("Bonus"),
		infolists.TextEntry("total").Label("Together").Weight("bold"),
	))
}

// SaleRow is one sale.
type SaleRow struct {
	ID         string `json:"id"`
	Day        string `json:"day"`
	Name       string `json:"name"`
	Worth      string `json:"worth"`
	Proof      string `json:"proof"`
	Commission string `json:"commission"`
}

// sales are the ones behind a row.
func (s *Screens) sales(find func(ctx *filament.Context, id string) (*Row, error)) filament.RelationManager {
	rm := filament.NewRelationManager[*SaleRow]("sales", "What was sold")
	rm.Icon("check-circle").RecordID(func(r *SaleRow) string { return r.ID })
	rm.Table(func(t *tables.Table[*SaleRow]) *tables.Table[*SaleRow] {
		return t.Columns(
			tables.TextColumn[*SaleRow]("name").Label("Customer").Weight("bold"),
			tables.TextColumn[*SaleRow]("day").Label("Day"),
			tables.TextColumn[*SaleRow]("proof").Label("How we know"),
			tables.TextColumn[*SaleRow]("worth").Label("Worth"),
			tables.TextColumn[*SaleRow]("commission").Label("Commission"),
		)
	})
	rm.OnList(func(ctx *filament.Context, parentID string, _, _, _ string, _, _ int) ([]*SaleRow, int, error) {
		r, err := find(ctx, parentID)
		if err != nil {
			return nil, 0, err
		}
		out := make([]*SaleRow, len(r.st.Sales))
		for i, x := range r.st.Sales {
			out[i] = &SaleRow{ID: x.ID, Day: x.Day, Name: x.Name, Proof: x.Proof, Commission: money(x.Commission, r.Currency)}
			if x.Worth > 0 {
				out[i].Worth = money(x.Worth, x.Currency)
			}
		}
		return out, len(out), nil
	})
	return rm
}

func (s *Screens) team() *filament.BaseResource[*Row] {
	res := s.resource(SlugGoals, "Goal", "Goals and commission", "flag", 1, s.sees)
	edit := func(ctx *filament.Context, r *Row) bool { return s.edits(ctx) && !r.over }
	res.CanEdit(edit).Tabs(
		&filament.ResourceTab{Key: "this", Label: "This month"},
		&filament.ResourceTab{Key: "last", Label: "Last month", Query: map[string]string{"month": "1"}},
		&filament.ResourceTab{Key: "before", Label: "Two months ago", Query: map[string]string{"month": "2"}})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		cols := []tables.ColumnRenderer[*Row]{
			column("name", "Name", func(r *Row) string { return r.Name }).Weight("bold").Searchable(),
			state(),
			column("sold", "Sold", func(r *Row) string { return r.Sold }),
			column("commission", "Commission", func(r *Row) string { return r.Commission }).Toggleable(),
			column("bonus_got", "Bonus", func(r *Row) string { return r.BonusGot }).Toggleable(),
			column("total", "Together", func(r *Row) string { return r.Total }).Weight("bold"),
		}
		if s.cfg.OnPayroll != nil {
			cols = append(cols, column("payslip", "On the payslip", func(r *Row) string { return r.Payslip }))
		}
		cols = append(cols, column("pays", "What it pays", func(r *Row) string { return r.Pays }))
		return t.Columns(cols...).Actions(tables.ViewAction[*Row]().Visible(func(r *Row) bool { return r.State != stateNone }),
			tables.EditAction[*Row]().Label("Set the goal"))
	})
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.Section("Goal").Description("A sale is "+s.cfg.Sold+". It counts for who looked after it, in the month it was won.").Columns(2).Schema(
				forms.TextInput("goal").Label("Sales a month").Numeric().HelperText("Empty: no goal, commission only"),
				help(forms.Select("from").Label("From").Required().OptionsUsing(s.months), "Months that are over keep what you agreed then"),
			),
			forms.Section("What they earn").Description("Fill in what you agreed on. You can use both.").Columns(2).Schema(
				forms.TextInput("each").Label("Amount for each sale").Numeric(),
				forms.TextInput("rate").Label("Percent of what the sale is worth").Numeric().Suffix("%").HelperText("Only counts where the worth is filled in"),
				forms.TextInput("bonus").Label("Bonus when the goal is reached").Numeric().HelperText("On top, once a month"),
			))
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*Row, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		back, _ := strconv.Atoi(filters["month"])
		rows, err := s.rows(ctx, s.cfg.Goals.ThisMonth(-min(max(back, 0), 24)))
		if err != nil {
			return nil, 0, err
		}
		out, total := page(rows, search, n, perPage)
		return out, total, nil
	})
	res.OnFind(s.find)
	res.Infolist(info)
	res.Relations(s.sales(s.find))
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		r, err := s.find(ctx, id)
		if err != nil {
			return err
		}
		if !edit(ctx, r) {
			return filament.ErrForbidden
		}
		t := r.st.Terms
		t.From, t.Currency, t.By = r.From, r.Currency, ctx.User().GetAuthIdentifier()
		if s.cfg.UserName != nil {
			t.By = cmp.Or(s.cfg.UserName(ctx), t.By)
		}
		if v, ok := data["from"].(string); ok {
			t.From = v
		}
		scale := math.Pow10(payment.Exponent(t.Currency))
		goal := int64(t.Goal)
		for k, f := range map[string]struct {
			to    *int64
			scale float64
		}{"goal": {&goal, 1}, "each": {&t.Each, scale}, "rate": {&t.Rate, 100}, "bonus": {&t.Bonus, scale}} {
			if v, ok := data[k]; ok {
				n, err := number(k, v, f.scale)
				if err != nil {
					return err
				}
				*f.to = n
			}
		}
		t.Goal = int(goal)
		if t.None() && t.Bonus == 0 && r.State == stateNone {
			return wrong("goal", "Fill in a goal or what they earn.")
		}
		return explain(s.cfg.Goals.Save(ctx.GoContext(), s.owner(ctx), r.st.UserID, t))
	})
	return res
}

// months are the ones terms can start in.
func (s *Screens) months(context.Context) []forms.Option {
	var out []forms.Option
	for i := range 3 {
		m := s.cfg.Goals.ThisMonth(i)
		out = append(out, forms.Option{Value: m, Label: monthName(m)})
	}
	return out
}

func help[F interface {
	forms.Component
	HelperText(string) *forms.BaseField
}](f F, words string) forms.Component {
	f.HelperText(words)
	return f
}

func wrong(field, msg string) error {
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
}

func explain(err error) error {
	var f *goals.FieldError
	switch {
	case errors.As(err, &f):
		field := f.Field
		if !slices.Contains([]string{"goal", "from", "each", "rate", "bonus"}, field) {
			field = "goal"
		}
		return wrong(field, strings.ToUpper(f.Message[:1])+f.Message[1:]+".")
	case errors.Is(err, goals.ErrConflict):
		return wrong("goal", "Someone else changed this at the same time. Please try again.")
	}
	return err
}

// number reads what was typed, in hundredths and the like; empty is zero.
func number(field string, v any, scale float64) (int64, error) {
	t := ""
	switch v := v.(type) {
	case string:
		t = strings.ReplaceAll(strings.TrimSpace(v), ",", "")
	case float64:
		t = strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		t = strconv.Itoa(v)
	}
	if t == "" {
		return 0, nil
	}
	n, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(n) || n < 0 || n > 1e12 {
		return 0, wrong(field, "Enter a number.")
	}
	if scale == 1 && n != math.Trunc(n) {
		return 0, wrong(field, "Enter a whole number.")
	}
	return int64(math.Round(n * scale)), nil
}

// ---- my goal ----------------------------------------------------------------

const ctxMine = "goals.mine"

// own are the signed-in user's months, the newest first.
func (s *Screens) own(ctx *filament.Context) []*Row {
	owner := s.owner(ctx)
	if owner == "" {
		return nil
	}
	if v, ok := ctx.Get(ctxMine); ok {
		rows, _ := v.([]*Row)
		return rows
	}
	list, err := s.cfg.Goals.Of(ctx.GoContext(), owner, ctx.User().GetAuthIdentifier(), s.cfg.Goals.ThisMonth(-11))
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "goals: a user's own", "error", err)
		return nil
	}
	var rows []*Row
	for _, st := range list {
		rows = append(rows, s.row(st, "You"))
	}
	ctx.Set(ctxMine, rows)
	return rows
}

func (s *Screens) mine() *filament.BaseResource[*Row] {
	sees := func(ctx *filament.Context) bool { return len(s.own(ctx)) > 0 }
	res := s.resource(SlugMine, "Month", "My goal", "flag", 2, sees)
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		return t.Columns(
			column("month", "Month", func(r *Row) string { return r.Month }).Weight("bold"),
			state(),
			column("sold", "Sold", func(r *Row) string { return r.Sold }),
			column("pays", "What it pays", func(r *Row) string { return r.Pays }),
			column("commission", "Commission", func(r *Row) string { return r.Commission }),
			column("bonus_got", "Bonus", func(r *Row) string { return r.BonusGot }),
			column("total", "You earned", func(r *Row) string { return r.Total }).Weight("bold"),
		).Actions(tables.ViewAction[*Row]())
	})
	find := func(ctx *filament.Context, id string) (*Row, error) { return pick(s.own(ctx), nil)(id) }
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, _ map[string]string) ([]*Row, int, error) {
		out, total := page(s.own(ctx), search, n, perPage)
		return out, total, nil
	})
	res.OnFind(find)
	res.Infolist(info)
	res.Relations(s.sales(find))
	return res
}

// Widget shows everyone their own goal of this month on the dashboard. Who
// has none doesn't see it.
func (s *Screens) Widget() *widgets.StatsOverviewWidget {
	this := func(ctx *filament.Context) *Row {
		if rows := s.own(ctx); len(rows) > 0 && rows[0].st.Month == s.cfg.Goals.ThisMonth(0) {
			return rows[0]
		}
		return nil
	}
	return widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
		r := this(ctx)
		if r == nil {
			return nil
		}
		link := strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + SlugMine
		t, sold := r.st.Terms, widgets.NewStat("You sold this month", r.Sold).URL(link)
		switch left := t.Goal - len(r.st.Sales); {
		case t.Goal == 0:
		case left > 0:
			sold.Description(strconv.Itoa(left) + " to go")
		default:
			sold.Description("You reached your goal").Color("success")
		}
		earned := widgets.NewStat("You earned with it", r.Total).URL(link)
		if t.Bonus > 0 && !r.st.Reached() {
			earned.Description(money(t.Bonus, t.Currency) + " more when you reach the goal")
		}
		return []widgets.Stat{*sold, *earned}
	}).Key("my-goal").Visible(func(ctx *filament.Context) bool { return this(ctx) != nil })
}
