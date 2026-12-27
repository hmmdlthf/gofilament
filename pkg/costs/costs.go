// Package costs is the screens for golaravel's pkg/costs: what a small
// business spends, its suppliers, what must be paid by when, costs that come
// back every month, and what employees paid themselves and want back.
//
//	s, err := costs.New(costs.Config{Costs: engine, Owner: tenantOf, CanSee: isStaff, CanEdit: isStaff, Disk: "private"})
//	s.Screens(panel)
package costs

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/costs"
	"github.com/hmmdlthf/golaravel/pkg/payment"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugCosts     = "costs"
	SlugRepeats   = "cost-repeats"
	SlugSuppliers = "suppliers"
	SlugClaims    = "my-costs"
)

// Slugs are the screens in the order of a menu.
func Slugs() []string { return []string{SlugCosts, SlugRepeats, SlugSuppliers, SlugClaims} }

// ReceiptMaxKB is the largest photo or PDF of a receipt.
const ReceiptMaxKB = 10 << 10

// Config configures the screens. Costs and Owner are required.
type Config struct {
	Costs *costs.Costs
	// Owner is whose costs the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees the costs, CanEdit who writes them and says yes
	// to claims. nil: nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// CanClaim decides who hands in what they paid themselves, and sees only
	// that. nil: nobody, and there is no such screen.
	CanClaim func(ctx *filament.Context) bool
	// Disk keeps the photos of receipts, in Directory and a folder for each
	// owner. Use a private one. "": there are no photos.
	Disk, Directory string
	// OnClaim runs after an employee handed a claim in, and after it was
	// decided on, such as to tell them.
	OnClaim func(ctx context.Context, owner string, c *costs.Cost)
	// KeptHelp says when to keep tax back from someone the owner pays. It is
	// asked only of owners whose books have the account for it
	// (golaravel's taxes.Accounts).
	KeptHelp string
	// UserName is written on what a user writes (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Costs" when empty).
	Group string
	Sort  int
}

// Screens are the screens of one Costs.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Costs == nil || cfg.Owner == nil {
		return nil, errors.New("costs: Costs and Owner are required")
	}
	cfg.KeptHelp = cmp.Or(cfg.KeptHelp, "Leave empty when you paid it all to them")
	cfg.Group, cfg.Directory = cmp.Or(cfg.Group, "Costs"), cmp.Or(cfg.Directory, "receipts")
	return &Screens{cfg}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.costs(), s.repeats(), s.suppliers())
	if s.cfg.CanClaim != nil {
		p.Resources(s.claims())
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

func (s *Screens) sees(ctx *filament.Context) bool    { return s.may(ctx, s.cfg.CanSee) }
func (s *Screens) edits(ctx *filament.Context) bool   { return s.sees(ctx) && s.may(ctx, s.cfg.CanEdit) }
func (s *Screens) claimed(ctx *filament.Context) bool { return s.may(ctx, s.cfg.CanClaim) }

func (s *Screens) person(ctx *filament.Context) costs.Person {
	id := ctx.User().GetAuthIdentifier()
	p := costs.Person{ID: id, Name: id}
	if s.cfg.UserName != nil {
		p.Name = cmp.Or(s.cfg.UserName(ctx), id)
	}
	return p
}

func (s *Screens) event(ctx context.Context, owner string, c *costs.Cost) {
	if s.cfg.OnClaim != nil && c.ClaimBy != nil {
		s.cfg.OnClaim(ctx, owner, c)
	}
}

func (s *Screens) currency(ctx *filament.Context) string {
	c, err := s.cfg.Costs.Currency(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "costs: currency", "error", err)
	}
	return c
}

type gate = func(*filament.Context) bool

func resource[T any](s *Screens, sees, edits gate, slug, one, many, icon string, sort int) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(s.cfg.Sort + sort).Pagination(50)
	return res.CanViewAny(sees).CanView(func(ctx *filament.Context, _ T) bool { return sees(ctx) }).
		CanCreate(edits).CanDeleteAny(func(*filament.Context) bool { return false })
}

// list serves rows that are all in memory. The query "show" keeps the rows
// that say so.
func list[T any](sees gate, all func(ctx *filament.Context) ([]T, error), words func(T) string, shows func(r T, tab string) bool) filament.ListHandlerFunc[T] {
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
	var f *costs.FieldError
	switch {
	case errors.As(err, &f):
		msg := strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."
		if slices.Contains(fields, f.Field) {
			return wrong(f.Field, msg)
		}
		return filament.ActionConflict(msg)
	case errors.Is(err, costs.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, costs.ErrNotFound):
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
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	}
	return ""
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

// take sets the texts that are in data. What isn't there stays.
func take(data map[string]any, to map[string]*string) {
	for k, p := range to {
		if v, ok := data[k]; ok {
			*p = text(v)
		}
	}
}

// ---- choices --------------------------------------------------------------------

func options(what string, get func(ctx context.Context, owner string) ([]books.Account, error), s *Screens) func(ctx context.Context) []forms.Option {
	return func(ctx context.Context) []forms.Option {
		owner := s.owner(filament.FromContext(ctx))
		if owner == "" {
			return nil
		}
		list, err := get(ctx, owner)
		if err != nil {
			slog.ErrorContext(ctx, "costs: "+what, "error", err)
		}
		out := make([]forms.Option, len(list))
		for i, a := range list {
			out[i] = forms.Option{Value: a.Code, Label: a.Name}
		}
		return out
	}
}

func (s *Screens) categories() func(ctx context.Context) []forms.Option {
	return options("categories", s.cfg.Costs.Categories, s)
}

func (s *Screens) moneyAccounts() func(ctx context.Context) []forms.Option {
	return options("accounts", s.cfg.Costs.MoneyAccounts, s)
}

// firstAccount is chosen already, so that most need no choice.
func (s *Screens) firstAccount(ctx context.Context) any {
	if list := s.moneyAccounts()(ctx); len(list) > 0 {
		return list[0].Value
	}
	return ""
}

func (s *Screens) supplierOptions(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if !s.sees(fc) {
		return nil
	}
	all, err := s.cfg.Costs.Suppliers(ctx, s.owner(fc))
	if err != nil {
		slog.ErrorContext(ctx, "costs: suppliers", "error", err)
	}
	out := make([]forms.Option, len(all))
	for i, x := range all {
		out[i] = forms.Option{Value: x.ID, Label: x.Name}
	}
	return out
}

// labels are the names of the accounts.
func (s *Screens) labels(ctx *filament.Context) map[string]string {
	out, err := s.cfg.Costs.Names(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "costs: accounts", "error", err)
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

func today(s *Screens) func(context.Context) any {
	return func(context.Context) any { return s.cfg.Costs.Today() }
}

func (s *Screens) receipt() forms.Component {
	f := forms.FileUpload("file").Label("Photo of the receipt").Disk(s.cfg.Disk).AcceptedFileTypes("image/jpeg", "image/png", "image/webp", "application/pdf").
		MaxSize(ReceiptMaxKB).ImageResizeTargetWidth(2000).ImageResizeTargetHeight(2000).Openable().ColumnSpan(2)
	f.DirectoryUsing(func(ctx context.Context) string {
		return path.Join(s.cfg.Directory, cmp.Or(s.owner(filament.FromContext(ctx)), "nobody"))
	})
	return f
}

// fill reads the fields costs, claims and repeating costs share.
func (s *Screens) fill(ctx *filament.Context, data map[string]any, currency string, amount, tax *int64) (err error) {
	for k, to := range map[string]*int64{"amount": amount, "tax": tax} {
		if v, ok := data[k]; ok {
			if *to, err = minor(k, v, currency); err != nil {
				return err
			}
		}
	}
	return nil
}
