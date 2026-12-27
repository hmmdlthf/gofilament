// Package planner is the screens for golaravel's pkg/planner: what everyone
// in a small team does today and in the days after, and their leave.
//
//	s, err := planner.New(planner.Config{Planner: engine, Owner: tenantOf, SeesAll: isBoss, Users: team, CanDecide: isBoss})
//	s.Screens(panel)
//	panel.Widgets(s.Widget()) // the signed-in user's own day
//
// Everyone sees what they have to do themselves. SeesAll decides who sees
// everyone's and plans for others, CanDecide who says yes to leave.
package planner

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/planner"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugPlan  = "day-plan"
	SlugMine  = "my-leave"
	SlugLeave = "leave"
)

// Slugs are the screens in the order of a menu.
func Slugs() []string { return []string{SlugPlan, SlugMine, SlugLeave} }

// User is someone who can have something to do.
type User struct{ ID, Name string }

// Customer is someone a task can be about.
type Customer struct{ Key, Name, Phone, Place string }

// Other is how the lines of a planner.Source are finished and moved, which
// belong to another part of the app.
type Other struct {
	// Label says what they are ("Lead").
	Label string
	// Done writes down what came of it. next is the day to get back to them
	// ("": no more for now).
	Done func(ctx *filament.Context, id, text, next string) error
	// Move gives it another day.
	Move func(ctx *filament.Context, id, day string) error
}

// Config configures the screens. Planner and Owner are required.
type Config struct {
	Planner *planner.Planner
	// Owner is whose plan the signed-in user works with ("": nobody's, and
	// they see no screens).
	Owner func(ctx *filament.Context) string
	// SeesAll decides who sees everyone's plan and plans for others. nil:
	// nobody, everyone sees their own.
	SeesAll func(ctx *filament.Context) bool
	// Shows can leave lines out for the signed-in user. nil: none.
	Shows func(ctx *filament.Context) func(planner.Item) bool
	// Users are the owner's people. nil: nobody can be chosen.
	Users func(ctx *filament.Context) ([]User, error)
	// Customers are who a task can be about. nil: a name is typed.
	Customers func(ctx *filament.Context) ([]Customer, error)
	// Others are for the lines of Sources, by what their Key starts with up
	// to ":" ("lead").
	Others map[string]Other
	// CanAsk decides who asks for leave. nil: nobody, and there is no such
	// screen.
	CanAsk func(ctx *filament.Context) bool
	// SeesLeave decides who sees everyone's leave, CanDecide who says yes and
	// how many days there are. nil: nobody.
	SeesLeave, CanDecide func(ctx *filament.Context) bool
	// OnLeave runs after someone asked for leave, and after it was decided
	// on, such as to tell them.
	OnLeave func(ctx context.Context, owner string, l *planner.Leave)
	// OnGiven runs after a task was given to somebody by someone else.
	OnGiven func(ctx context.Context, owner string, t *planner.Task)
	// CountryCode is for phone numbers written without one ("94").
	CountryCode string
	// UserName is written on what a user writes (nil: their name
	// in Users, or their ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Day plan" when empty).
	Group string
	Sort  int
}

// Screens are the screens of one Planner.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Planner == nil || cfg.Owner == nil {
		return nil, errors.New("planner: Planner and Owner are required")
	}
	cfg.Group = cmp.Or(cfg.Group, "Day plan")
	return &Screens{cfg}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.plan())
	if s.cfg.CanAsk != nil {
		p.Resources(s.mine())
	}
	if s.cfg.SeesLeave != nil {
		p.Resources(s.leave())
	}
}

func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	return s.cfg.Owner(ctx)
}

func (s *Screens) may(ctx *filament.Context, fn func(*filament.Context) bool) bool {
	return fn != nil && s.owner(ctx) != "" && fn(ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool      { return s.owner(ctx) != "" }
func (s *Screens) seesAll(ctx *filament.Context) bool   { return s.may(ctx, s.cfg.SeesAll) }
func (s *Screens) asks(ctx *filament.Context) bool      { return s.may(ctx, s.cfg.CanAsk) }
func (s *Screens) seesLeave(ctx *filament.Context) bool { return s.may(ctx, s.cfg.SeesLeave) }
func (s *Screens) decides(ctx *filament.Context) bool {
	return s.seesLeave(ctx) && s.may(ctx, s.cfg.CanDecide)
}

func me(ctx *filament.Context) string { return ctx.User().GetAuthIdentifier() }

func (s *Screens) userName(ctx *filament.Context) string {
	if s.cfg.UserName != nil {
		if n := s.cfg.UserName(ctx); n != "" {
			return n
		}
	}
	for _, u := range s.users(ctx) {
		if u.ID == me(ctx) {
			return u.Name
		}
	}
	return me(ctx)
}

const ctxUsers = "planner.users"

func (s *Screens) users(ctx *filament.Context) []User {
	if s.cfg.Users == nil || ctx == nil || ctx.User() == nil {
		return nil
	}
	if v, ok := ctx.Get(ctxUsers); ok {
		list, _ := v.([]User)
		return list
	}
	list, err := s.cfg.Users(ctx)
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "planner: users", "error", err)
	}
	ctx.Set(ctxUsers, list)
	return list
}

func (s *Screens) person(ctx *filament.Context, id string) string {
	if id == "" {
		return ""
	}
	if i := slices.IndexFunc(s.users(ctx), func(u User) bool { return u.ID == id }); i >= 0 {
		return s.users(ctx)[i].Name
	}
	if id == me(ctx) {
		return s.userName(ctx)
	}
	return "Someone who left"
}

func (s *Screens) userOptions(ctx context.Context) []forms.Option {
	var out []forms.Option
	for _, u := range s.users(filament.FromContext(ctx)) {
		out = append(out, forms.Option{Value: u.ID, Label: u.Name})
	}
	return out
}

func resource[T any](s *Screens, sees func(*filament.Context) bool, slug, one, many, icon string, sort int) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(s.cfg.Sort + sort).Pagination(50)
	return res.CanViewAny(sees).CanView(func(ctx *filament.Context, _ T) bool { return sees(ctx) }).
		CanDeleteAny(func(*filament.Context) bool { return false })
}

func page[T any](rows []T, n, perPage int) ([]T, int) {
	total := len(rows)
	if perPage > 0 {
		from := min((max(n, 1)-1)*perPage, total)
		rows = rows[from:min(from+perPage, total)]
	}
	return rows, total
}

func column[T any](name, label string, v func(T) string) *tables.TextColumnDef[T] {
	return tables.TextColumn[T](name).Label(label).Value(func(r T) any { return v(r) })
}

// dayName is a day as people say it.
func (s *Screens) dayName(day string) string {
	for add, name := range map[int]string{0: "Today", 1: "Tomorrow", -1: "Yesterday"} {
		if day == s.cfg.Planner.Today(add) {
			return name
		}
	}
	return s.date(day)
}

// date is a day in words, with the year when it isn't this one.
func (s *Screens) date(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	if day[:4] == s.cfg.Planner.Today(0)[:4] {
		return t.Format("Mon 2 Jan")
	}
	return t.Format("Mon 2 Jan 2006")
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

// explain says a mistake on the field it belongs to; without that field it is
// a notice.
func explain(err error, fields ...string) error {
	var f *planner.FieldError
	switch {
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		if slices.Contains(fields, f.Field) {
			return wrong(f.Field, msg)
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, planner.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, planner.ErrNotFound):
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

func yes(v any) bool { return v == true || slices.Contains([]string{"1", "true", "on"}, text(v)) }

// day is a date as a form sends it, without a time.
func day(v any) string {
	t := text(v)
	return t[:min(len(t), 10)]
}

func quantity(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func days(n float64) string {
	if n == 1 {
		return "1 day"
	}
	return quantity(n) + " days"
}

func link(ctx *filament.Context, slug, id string) string {
	return strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + slug + "/" + url.PathEscape(id)
}
