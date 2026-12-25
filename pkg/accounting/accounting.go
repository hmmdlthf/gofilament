// Package accounting is the screens for a set of books kept with golaravel's
// pkg/books: the journal, money in and out, the accounts and what is in
// them, profit and loss, balance sheet, trial balance and settings.
//
//	a, _ := accounting.New(accounting.Config{Books: b, Scope: platformBooks, CanSee: isStaff, CanEdit: isStaff})
//	a.Screens(platformPanel)
//	platformPanel.Widgets(a.StatsWidget(), a.MonthsWidget()) // on the dashboard
//
// One Books can serve many owners: Scope says whose books the signed-in
// user sees.
package accounting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/ledger"
	"github.com/hmmdlthf/golaravel/pkg/payment"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// Slugs of the screens.
const (
	SlugJournal      = "books-journal"
	SlugAccounts     = "books-accounts"
	SlugMonths       = "books-months"
	SlugProfit       = "books-profit-and-loss"
	SlugBalanceSheet = "books-balance-sheet"
	SlugTrialBalance = "books-trial-balance"
	SlugRates        = "books-rates"
	SlugSettings     = "books-settings"
)

// Slugs are the slugs of every screen, in the order of a menu.
func Slugs() []string {
	return []string{SlugJournal, SlugAccounts, SlugMonths, SlugProfit, SlugBalanceSheet, SlugTrialBalance, SlugRates, SlugSettings}
}

// Config configures the screens. Books and Scope are required.
type Config struct {
	Books *books.Books
	// Scope returns the context of the books the signed-in user works in
	// (books.ForPlatform, or books.ForTenant with the panel's tenant).
	// false: this user has none.
	Scope func(ctx *filament.Context) (context.Context, bool)
	// CanSee decides who sees the books, CanEdit who records money and
	// changes settings. nil: nobody.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Currencies are offered in forms, next to the books' own.
	Currencies []string
	// UserName is written on what a user records (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Group is the navigation group ("Accounting" when empty).
	Group string
}

// Accounting is the screens of one Books.
type Accounting struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Accounting, error) {
	if cfg.Books == nil || cfg.Scope == nil {
		return nil, errors.New("accounting: Books and Scope are required")
	}
	if cfg.Group == "" {
		cfg.Group = "Accounting"
	}
	return &Accounting{cfg}, nil
}

// Screens adds the screens to a panel. Call it before p.Register.
func (a *Accounting) Screens(p *filament.Panel) {
	p.Resources(a.journal(), a.accounts(), a.months(), a.profit(), a.balanceSheet(), a.trialBalance(), a.rates(), a.settings())
}

// scope returns the books' context for a user who may see them.
func (a *Accounting) scope(ctx *filament.Context) (context.Context, bool) {
	if ctx == nil || a.cfg.CanSee == nil || !a.cfg.CanSee(ctx) {
		return nil, false
	}
	return a.cfg.Scope(ctx)
}

func (a *Accounting) sees(ctx *filament.Context) bool {
	_, ok := a.scope(ctx)
	return ok
}

func (a *Accounting) edits(ctx *filament.Context) bool {
	return a.sees(ctx) && a.cfg.CanEdit != nil && a.cfg.CanEdit(ctx)
}

// editScope is scope for someone who may change the books.
func (a *Accounting) editScope(ctx *filament.Context) (context.Context, error) {
	if !a.edits(ctx) {
		return nil, filament.ErrForbidden
	}
	gc, _ := a.cfg.Scope(ctx)
	return gc, nil
}

func (a *Accounting) userName(ctx *filament.Context) string {
	if a.cfg.UserName != nil {
		return a.cfg.UserName(ctx)
	}
	if ctx != nil && ctx.User() != nil {
		return ctx.User().GetAuthIdentifier()
	}
	return ""
}

func resource[T any](a *Accounting, slug, one, many, icon string, sort int) *filament.BaseResource[T] {
	res := filament.NewResource[T](slug)
	res.ModelName(one).PluralModelName(many).NavigationGroup(a.cfg.Group).NavigationIcon("heroicon-" + icon).NavigationSort(sort)
	return res.CanViewAny(a.sees).
		CanView(func(ctx *filament.Context, _ T) bool { return a.sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, T) bool { return false }).
		CanDelete(func(*filament.Context, T) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
}

// explain turns a mistake in what was typed into a message on field.
func explain(field string, err error) error {
	if msg, ok := books.Message(err); ok {
		return invalid(field, msg)
	}
	return err
}

func invalid(field, msg string) error {
	return &forms.ValidationError{Errors: map[string]string{field: msg}}
}

func text(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func number(v any) (float64, bool) {
	if f, ok := v.(float64); ok {
		return f, !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(text(v), ",", ""), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

func truthy(v any) bool {
	switch strings.ToLower(text(v)) {
	case "true", "1", "on", "yes":
		return true
	}
	return false
}

// minor reads an amount typed in whole units; empty is zero.
func minor(field string, v any, currency string) (int64, error) {
	if text(v) == "" {
		return 0, nil
	}
	n, ok := number(v)
	if !ok || n < 0 || n > 1e13 {
		return 0, invalid(field, "Enter an amount.")
	}
	return int64(math.Round(n * math.Pow10(payment.Exponent(currency)))), nil
}

// units is an amount in whole units, for money columns.
func units(n int64, currency string) float64 {
	return float64(n) / math.Pow10(payment.Exponent(currency))
}

func money(n int64, currency string) string { return payment.FormatMoney(n, currency) }

// moneys writes amounts per currency: "LKR 1,000.00, USD 5.00".
func moneys(by map[string]int64) string {
	curs := make([]string, 0, len(by))
	for cur, n := range by {
		if n != 0 {
			curs = append(curs, cur)
		}
	}
	sort.Strings(curs)
	for i, cur := range curs {
		curs[i] = money(by[cur], cur)
	}
	return strings.Join(curs, ", ")
}

const day = "2006-01-02"

func (a *Accounting) date(field string, v any) (time.Time, error) {
	s := text(v)
	if s == "" {
		return a.cfg.Books.Today(), nil
	}
	if len(s) > 10 {
		s = s[:10]
	}
	t, err := time.ParseInLocation(day, s, a.cfg.Books.Location())
	if err != nil {
		return t, invalid(field, "Enter a date.")
	}
	return t, nil
}

// period reads a "from,to" date range filter as [from, to) with the day
// after the last one. Without a filter it is this month.
func (a *Accounting) period(v string) (from, to time.Time) {
	loc := a.cfg.Books.Location()
	f, t, _ := strings.Cut(v, ",")
	from, err := time.ParseInLocation(day, strings.TrimSpace(f), loc)
	hasFrom := err == nil
	to, err = time.ParseInLocation(day, strings.TrimSpace(t), loc)
	hasTo := err == nil
	today := a.cfg.Books.Today()
	if !hasTo {
		to = today
	}
	if !hasFrom {
		from = time.Time{}
		if !hasTo {
			from = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, loc)
		}
	}
	return from, to.AddDate(0, 0, 1)
}

func page[T any](all []T, n, perPage int) []T {
	if perPage <= 0 {
		perPage = 50
	}
	from := min((max(n, 1)-1)*perPage, len(all))
	return all[from:min(from+perPage, len(all))]
}

func (a *Accounting) accountOptions(keep func(books.Account) bool) forms.OptionsFunc {
	return func(ctx context.Context) []forms.Option {
		gc, ok := a.scope(filament.FromContext(ctx))
		if !ok {
			return nil
		}
		list, err := a.cfg.Books.Accounts(gc)
		if err != nil {
			slog.Error("accounting: accounts", "error", err)
			return nil
		}
		// costs first: they are chosen most
		slices.SortStableFunc(list, func(x, y books.Account) int { return typeOrder(x.Type) - typeOrder(y.Type) })
		var out []forms.Option
		for _, x := range list {
			if !x.Hidden && keep(x) {
				out = append(out, forms.Option{Value: x.Code, Label: x.Name})
			}
		}
		return out
	}
}

func typeOrder(t ledger.AccountType) int {
	return slices.Index([]ledger.AccountType{ledger.Expense, ledger.Liability, ledger.Asset, ledger.Equity, ledger.Revenue}, t)
}

func isMoney(x books.Account) bool { return x.Money }

// currencies are the ones the books use and the app offers, the base first.
func (a *Accounting) currencies(gc context.Context) []string {
	set, err := a.cfg.Books.Settings(gc)
	if err != nil {
		slog.Error("accounting: settings", "error", err)
		return a.cfg.Currencies
	}
	out := []string{set.Base}
	used, err := a.cfg.Books.Currencies(gc)
	if err != nil {
		slog.Error("accounting: currencies", "error", err)
	}
	for _, cur := range append(append([]string(nil), a.cfg.Currencies...), used...) {
		if !slices.Contains(out, cur) {
			out = append(out, cur)
		}
	}
	return out
}

func (a *Accounting) currencyOptions(ctx context.Context) []forms.Option {
	gc, ok := a.scope(filament.FromContext(ctx))
	if !ok {
		return nil
	}
	var out []forms.Option
	for _, cur := range a.currencies(gc) {
		out = append(out, forms.Option{Value: cur, Label: cur})
	}
	return out
}

func (a *Accounting) base(ctx context.Context) any {
	gc, ok := a.scope(filament.FromContext(ctx))
	if !ok {
		return ""
	}
	set, err := a.cfg.Books.Settings(gc)
	if err != nil {
		return ""
	}
	return set.Base
}

func (a *Accounting) today(context.Context) any { return a.cfg.Books.Today().Format(day) }

// StatsWidget shows, on a dashboard, the money there is, what is owed both
// ways and this month's profit.
func (a *Accounting) StatsWidget() *widgets.StatsOverviewWidget {
	return widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil
		}
		list, rep, err := a.cfg.Books.Balances(gc)
		if err != nil {
			slog.Error("accounting: balances", "error", err)
			return nil
		}
		from, to := a.period("")
		pl, err := a.cfg.Books.ProfitAndLoss(gc, from, to, "")
		if err != nil {
			slog.Error("accounting: profit", "error", err)
			return nil
		}
		var have, owed, owe int64
		for _, x := range list {
			switch {
			case x.Money:
				have += x.Total
			case x.Code == books.Receivable:
				owed += x.Total
			case x.Type == ledger.Liability && x.Total > 0:
				owe += x.Total // paying one ahead doesn't lower what the others are owed
			}
		}
		color := "success"
		if pl.Profit < 0 {
			color = "danger"
		}
		note := ""
		if len(rep.Missing) > 0 {
			note = notIncluded(rep.Missing)
		}
		return []widgets.Stat{
			*widgets.NewStat("Money you have", money(have, rep.Currency)).Description(note),
			*widgets.NewStat("Customers owe you", money(owed, rep.Currency)),
			*widgets.NewStat("You owe", money(owe, rep.Currency)),
			*widgets.NewStat("Profit this month", money(pl.Profit, pl.Currency)).Color(color).
				Description(money(pl.TotalIncome, pl.Currency) + " earned, " + money(pl.TotalDirect+pl.TotalExpenses, pl.Currency) + " spent"),
		}
	}).Visible(a.sees)
}

// MonthsWidget charts the income, costs and profit of the last 12 months.
func (a *Accounting) MonthsWidget() *widgets.ChartWidget {
	return widgets.NewChartWidget("Income and costs", widgets.ChartTypeBar).
		Visible(a.sees).
		Data(func(ctx *filament.Context) widgets.ChartData {
			gc, ok := a.scope(ctx)
			if !ok {
				return widgets.ChartData{}
			}
			list, rep, err := a.cfg.Books.Months(gc, 12)
			if err != nil {
				slog.Error("accounting: months", "error", err)
				return widgets.ChartData{}
			}
			var out widgets.ChartData
			income := widgets.ChartDataset{Label: "Income (" + rep.Currency + ")", BackgroundColor: "#16a34a", BorderColor: "#16a34a"}
			costs := widgets.ChartDataset{Label: "Costs", BackgroundColor: "#f59e0b", BorderColor: "#f59e0b"}
			profit := widgets.ChartDataset{Label: "Profit", Type: "line", BackgroundColor: "#2563eb", BorderColor: "#2563eb"}
			for _, m := range list {
				out.Labels = append(out.Labels, m.Start.Format("Jan 2006"))
				income.Data = append(income.Data, units(m.Income, rep.Currency))
				costs.Data = append(costs.Data, units(m.Costs, rep.Currency))
				profit.Data = append(profit.Data, units(m.Profit, rep.Currency))
			}
			out.Datasets = []widgets.ChartDataset{income, costs, profit}
			return out
		})
}

func notIncluded(missing []string) string {
	return "Without " + strings.Join(missing, ", ") + ": add an exchange rate"
}
