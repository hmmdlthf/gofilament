// Package wallets is the screens for golaravel's pkg/wallet: money a
// platform collects for its customers (shops, sellers) and sends on.
//
//	s, _ := wallets.New(wallets.Config{Wallets: w, Owner: currentShop, CanSee: shopStaff, CanEdit: shopOwner,
//		CanManage: isStaff, OwnerNames: shopNames, Currency: "LKR"})
//	s.OwnerScreens(shopPanel)       // their money, what changed it, their payouts
//	s.OperatorScreens(platformPanel) // every wallet, and the rules
//
// Staff mark bank transfers paid on the payouts screen of pkg/payments.
package wallets

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/wallet"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugWallet    = "wallet"
	SlugMovements = "wallet-movements"
	SlugPayouts   = "wallet-payouts"

	SlugWallets = "wallets"
	SlugRules   = "wallet-rules"
)

// OwnerSlugs and OperatorSlugs list the screens in the order of a menu.
func OwnerSlugs() []string    { return []string{SlugWallet, SlugMovements, SlugPayouts} }
func OperatorSlugs() []string { return []string{SlugWallets, SlugRules} }

// Config configures the screens. Wallets is required.
type Config struct {
	Wallets *wallet.Wallets
	// Owner is whose wallet the signed-in user sees ("" for none).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees their wallet; CanEdit who asks for payouts,
	// gives refunds and changes the bank details. nil: nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// CanManage decides who runs the wallets. nil: nobody.
	CanManage func(ctx *filament.Context) bool
	// OwnerNames returns the names of everyone who can have a wallet, by id.
	OwnerNames func(ctx context.Context) map[string]string
	// Currency is shown while a wallet is still empty.
	Currency string
	// UserName is written on what a user does (nil: their email or id).
	UserName func(ctx *filament.Context) string
	// Location is the time zone dates are shown in (nil: the server's).
	Location *time.Location
	// Group is the navigation group ("Payments" when empty).
	Group string
	// ShowOwner says whether an owner sees the wallet screens at all, e.g.
	// only when they have one. nil: always.
	ShowOwner func(ctx *filament.Context, owner string) bool
}

// Screens is the screens of one set of wallets.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Wallets == nil {
		return nil, errors.New("wallets: Wallets is required")
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Group == "" {
		cfg.Group = "Payments"
	}
	if cfg.Currency == "" {
		cfg.Currency = "USD"
	}
	return &Screens{cfg}, nil
}

// OwnerScreens adds an owner's own screens. Call it before p.Register.
func (s *Screens) OwnerScreens(p *filament.Panel) {
	p.Resources(s.wallet(), s.movements(), s.payouts())
}

// OperatorScreens adds the screens of whoever runs the wallets.
func (s *Screens) OperatorScreens(p *filament.Panel) { p.Resources(s.wallets(), s.rules()) }

// owner is the signed-in user's wallet, "" when they may not see one.
func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil || s.cfg.Owner == nil || s.cfg.CanSee == nil || !s.cfg.CanSee(ctx) {
		return ""
	}
	o := s.cfg.Owner(ctx)
	if o != "" && s.cfg.ShowOwner != nil && !s.cfg.ShowOwner(ctx, o) {
		return ""
	}
	return o
}

func (s *Screens) sees(ctx *filament.Context) bool { return s.owner(ctx) != "" }

func (s *Screens) edits(ctx *filament.Context) bool {
	return s.sees(ctx) && s.cfg.CanEdit != nil && s.cfg.CanEdit(ctx)
}

func (s *Screens) manages(ctx *filament.Context) bool {
	return ctx != nil && s.cfg.CanManage != nil && s.cfg.CanManage(ctx)
}

func (s *Screens) userName(ctx *filament.Context) string {
	if s.cfg.UserName != nil {
		return s.cfg.UserName(ctx)
	}
	if ctx != nil && ctx.User() != nil {
		if u, ok := ctx.User().(interface{ GetEmail() string }); ok && u.GetEmail() != "" {
			return u.GetEmail()
		}
		return ctx.User().GetAuthIdentifier()
	}
	return "unknown"
}

func (s *Screens) names(ctx context.Context) map[string]string {
	if s.cfg.OwnerNames == nil {
		return map[string]string{}
	}
	return s.cfg.OwnerNames(ctx)
}

func resource[T any](s *Screens, slug, one, many, icon string, sort int, sees func(*filament.Context) bool) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(sort)
	return res.CanViewAny(sees).
		CanView(func(ctx *filament.Context, _ T) bool { return sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, T) bool { return false }).
		CanDelete(func(*filament.Context, T) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
}

func allow(fn func(*filament.Context) bool) func(ctx context.Context) bool {
	return func(ctx context.Context) bool { return fn(filament.FromContext(ctx)) }
}

func invalid(field, msg string) error {
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
}

// explain turns a refusal into a message on field.
func explain(field string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, wallet.ErrNoAccount):
		return invalid(field, "Add the bank details first.")
	case errors.Is(err, wallet.ErrInvalid), errors.Is(err, wallet.ErrInsufficient), errors.Is(err, wallet.ErrNoGateway),
		errors.Is(err, wallet.ErrWithdrawalClosed), errors.Is(err, payment.ErrPayoutLimit), errors.Is(err, payment.ErrModeMismatch),
		errors.Is(err, payment.ErrPayoutAccountNotReady), errors.Is(err, payment.ErrNotSupported):
		return invalid(field, sentence(err.Error()))
	}
	// the gateways' own refusals are plain errors with this prefix
	if msg, ok := strings.CutPrefix(err.Error(), "payment: "); ok {
		return invalid(field, sentence(msg))
	}
	return err
}

func sentence(msg string) string {
	for _, p := range []string{"wallet: invalid: ", "wallet: ", "payment: "} {
		msg = strings.TrimPrefix(msg, p)
	}
	if msg == "" {
		return "That isn't possible."
	}
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

func text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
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

// number reads a number of zero or more; ok is false when nothing was typed.
func number(field string, v any) (n float64, ok bool, err error) {
	t := strings.ReplaceAll(text(v), ",", "")
	if t == "" {
		return 0, false, nil
	}
	n, err = strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0, false, invalid(field, "Enter a number, zero or more.")
	}
	return n, true, nil
}

func whole(field string, v any) (n int, ok bool, err error) {
	f, ok, err := number(field, v)
	if err == nil && ok && (f != math.Trunc(f) || f > 1e6) {
		return 0, false, invalid(field, "Enter a whole number.")
	}
	return int(f), ok, err
}

// amount reads an amount in whole units; blank is zero.
func amount(field string, v any, currency string) (int64, error) {
	n, ok, err := number(field, v)
	if err != nil || !ok {
		return 0, err
	}
	if n > 1e12 {
		return 0, invalid(field, "Enter an amount.")
	}
	a := int64(math.Round(n * math.Pow10(payment.Exponent(currency))))
	if a == 0 {
		return 0, invalid(field, "Enter an amount above zero.")
	}
	return a, nil
}

func money(n int64, currency string) string { return payment.FormatMoney(n, currency) }

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

const day = "2 Jan 2006"

var modeColors = map[string]string{"live": "success", "test": "warning"}
var modeLabels = map[string]string{"live": "Real money", "test": "Test"}

func modeColumn[T any]() tables.ColumnRenderer[T] {
	return tables.BadgeColumn[T]("mode").Label("Money").Colors(modeColors).Labels(modeLabels)
}

func col[T any](name, label string, v func(T) string) *tables.TextColumnDef[T] {
	return tables.TextColumn[T](name).Label(label).Value(func(r T) any { return v(r) })
}

// ---- schedules -------------------------------------------------------------------

// A schedule is one choice in a form: "manual", "daily", "weekly:1", "monthly".
func scheduleValue(s wallet.Schedule, d time.Weekday) string {
	if s == wallet.Weekly {
		return "weekly:" + strconv.Itoa(int(d))
	}
	return string(s)
}

func parseSchedule(field, v string) (wallet.Schedule, time.Weekday, error) {
	kind, d, _ := strings.Cut(v, ":")
	n := 0
	if kind == string(wallet.Weekly) {
		var err error
		if n, err = strconv.Atoi(d); err != nil || n < 0 || n > 6 {
			return "", 0, invalid(field, "Choose a day.")
		}
	}
	return wallet.Schedule(kind), time.Weekday(n), nil
}

func scheduleOptions() []forms.Option {
	out := []forms.Option{{Value: "manual", Label: "Only when asked for"}, {Value: "daily", Label: "Every day"}}
	for i := 1; i <= 7; i++ {
		d := time.Weekday(i % 7)
		out = append(out, forms.Option{Value: scheduleValue(wallet.Weekly, d), Label: "Every " + d.String()})
	}
	return append(out, forms.Option{Value: "monthly", Label: "On the first of every month"})
}

func scheduleLabel(s wallet.Schedule, d time.Weekday) string {
	v := scheduleValue(s, d)
	i := slices.IndexFunc(scheduleOptions(), func(o forms.Option) bool { return o.Value == v })
	if i < 0 {
		return ""
	}
	return scheduleOptions()[i].Label
}

// ---- payouts and accounts in words -------------------------------------------------

var statusColors = map[string]string{"On the way": "warning", "Paid": "success", "Failed": "danger", "Canceled": "gray", "Came back": "danger"}

func statusLabel(p *payment.Payout) string {
	switch p.Status {
	case payment.PayoutPaid:
		return "Paid"
	case payment.PayoutFailed:
		return "Failed"
	case payment.PayoutCanceled:
		return "Canceled"
	case payment.PayoutReturned:
		return "Came back"
	}
	return "On the way"
}

// paidTo names the account an owner is paid to, "" when there is none.
func (s *Screens) paidTo(ctx context.Context, owner string, mode payment.Mode) string {
	a, err := s.cfg.Wallets.PayoutAccount(ctx, owner, mode)
	if err != nil {
		return ""
	}
	return payment.Pick(strings.TrimSpace(a.Details["bank_name"]+" "+payment.Pick(a.Details["account_number"], a.Details["iban"])),
		a.GatewayRef, a.Recipient.Email, a.Recipient.Name, "Added")
}

func page[T any](all []T, n, perPage int) []T {
	if perPage <= 0 {
		perPage = 25
	}
	from := min((max(n, 1)-1)*perPage, len(all))
	return all[from:min(from+perPage, len(all))]
}
