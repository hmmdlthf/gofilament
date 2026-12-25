package accounting

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/books"
	"github.com/hmmdlthf/golaravel/pkg/ledger"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

var typeNames = map[string]string{
	string(ledger.Asset): "What you have", string(ledger.Liability): "What you owe", string(ledger.Equity): "Owner",
	string(ledger.Revenue): "Income", string(ledger.Expense): "Costs",
}

// AccountRow is an account of the chart with what is in it.
type AccountRow struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Balance string `json:"balance"`
	Total   string `json:"total"`
	Help    string `json:"help"`
	Money   bool   `json:"money"`
	InUse   bool   `json:"in_use"`
	Kind    string `json:"kind"`
}

func (a *Accounting) accounts() *filament.BaseResource[*AccountRow] {
	res := resource[*AccountRow](a, SlugAccounts, "Account", "Accounts and balances", "wallet", 2)
	res.RecordID(func(r *AccountRow) string { return r.Code }).
		CanCreate(a.edits).
		CanEdit(func(ctx *filament.Context, _ *AccountRow) bool { return a.edits(ctx) }).
		Pagination(200).PerPageOptions(200)
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Grid(2).Schema(
			forms.TextInput("name").Label("Name").Required().MaxLength(80).Placeholder("Commercial Bank"),
			forms.Select("type").Label("Type").Required().Options(typeNames).HiddenOnEdit(),
			forms.TextInput("code").Label("Code").Required().MaxLength(40).HiddenOnEdit().Placeholder("1001").
				HelperText("Accounts are listed by code. Take one next to a similar account."),
			forms.Toggle("money").Label("Money is kept in it").HelperText("A bank account, cash or a card. Only for your own accounts."),
			forms.Toggle("in_use").Label("In use").Default(true).HelperText("Switch off to no longer offer it in forms."),
		))
	})
	res.Table(func(t *tables.Table[*AccountRow]) *tables.Table[*AccountRow] {
		col := func(name, label string, v func(*AccountRow) string) *tables.TextColumnDef[*AccountRow] {
			return tables.TextColumn[*AccountRow](name).Label(label).Value(func(r *AccountRow) any { return v(r) })
		}
		return t.Columns(
			col("code", "Code", func(r *AccountRow) string { return r.Code }),
			col("name", "Account", func(r *AccountRow) string { return r.Name }).Weight("bold").Searchable(),
			col("type", "Type", func(r *AccountRow) string { return typeNames[r.Type] }),
			col("balance", "Balance", func(r *AccountRow) string { return r.Balance }),
			col("total", "In your currency", func(r *AccountRow) string { return r.Total }).Toggleable(),
			tables.BadgeColumn[*AccountRow]("in_use").Label("In use").Colors(map[string]string{"Yes": "success", "No": "gray"}).
				Value(func(r *AccountRow) any {
					if r.InUse {
						return "Yes"
					}
					return "No"
				}).Toggleable(),
		).
			Filters(tables.SelectFilter("show").Label("Show").Options(map[string]string{"used": "Only accounts with a balance", "money": "Only money accounts"}),
				tables.SelectFilter("type").Label("Type").Options(typeNames)).
			Actions(tables.ViewAction[*AccountRow](), tables.EditAction[*AccountRow]()).
			BulkActions(tables.ExportBulkAction())
	})
	load := func(ctx *filament.Context) ([]*AccountRow, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, nil
		}
		list, rep, err := a.cfg.Books.Balances(gc)
		if err != nil {
			return nil, err
		}
		rows := make([]*AccountRow, len(list))
		for i, x := range list {
			rows[i] = &AccountRow{Code: x.Code, Name: x.Name, Type: string(x.Type), Balance: moneys(x.Balances), Help: x.Help,
				Money: x.Money, InUse: !x.Hidden, Kind: typeNames[string(x.Type)]}
			if x.Total != 0 {
				rows[i].Total = money(x.Total, rep.Currency)
			}
		}
		return rows, nil
	}
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*AccountRow, int, error) {
		rows, err := load(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		rows = slices.DeleteFunc(rows, func(r *AccountRow) bool {
			return (search != "" && !strings.Contains(strings.ToLower(r.Code+" "+r.Name), search)) ||
				(filters["show"] == "used" && r.Balance == "") || (filters["show"] == "money" && !r.Money) ||
				(filters["type"] != "" && filters["type"] != r.Type)
		})
		return page(rows, n, perPage), len(rows), nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*AccountRow, error) {
		rows, err := load(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Code == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		return a.change(ctx, "code", func(s *books.Settings) error {
			s.Accounts = append(s.Accounts, books.Account{Code: text(data["code"]), Name: text(data["name"]),
				Type: ledger.AccountType(text(data["type"])), Money: truthy(data["money"]) && text(data["type"]) == string(ledger.Asset)})
			return nil
		})
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		return a.change(ctx, "name", func(s *books.Settings) error {
			name, renamed := data["name"]
			own := slices.IndexFunc(s.Accounts, func(x books.Account) bool { return x.Code == id })
			switch {
			case renamed && text(name) == "":
				return invalid("name", "Enter a name.")
			case own >= 0:
				if renamed {
					s.Accounts[own].Name = text(name)
				}
				if v, ok := data["money"]; ok {
					s.Accounts[own].Money = truthy(v) && s.Accounts[own].Type == ledger.Asset
				}
			case renamed:
				if s.Names == nil {
					s.Names = map[string]string{}
				}
				s.Names[id] = text(name)
			}
			if v, ok := data["in_use"]; ok {
				s.Hidden = slices.DeleteFunc(s.Hidden, func(c string) bool { return c == id })
				if !truthy(v) {
					s.Hidden = append(s.Hidden, id)
				}
			}
			return nil
		})
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("Account").Columns(3).Schema(
			infolists.TextEntry("name").Label("Account"), infolists.TextEntry("code").Label("Code"),
			infolists.TextEntry("kind").Label("Type"), infolists.TextEntry("balance").Label("Balance"),
			infolists.TextEntry("total").Label("In your currency"), infolists.TextEntry("help").Label("About"),
		))
	})
	res.Relations(a.activity())
	return res
}

func (a *Accounting) change(ctx *filament.Context, field string, fn func(*books.Settings) error) error {
	gc, err := a.editScope(ctx)
	if err != nil {
		return err
	}
	return explain(field, a.cfg.Books.UpdateSettings(gc, fn))
}

// RateRow is an exchange rate.
type RateRow struct {
	ID       string  `json:"id"`
	Currency string  `json:"currency"`
	From     string  `json:"from"`
	Rate     float64 `json:"rate"`
	Means    string  `json:"means"`
}

func (a *Accounting) rates() *filament.BaseResource[*RateRow] {
	res := resource[*RateRow](a, SlugRates, "Exchange rate", "Exchange rates", "arrows-right-left", 7)
	res.RecordID(func(r *RateRow) string { return r.ID }).
		CanCreate(a.edits).
		CanEdit(func(ctx *filament.Context, _ *RateRow) bool { return a.edits(ctx) }).
		CanDelete(func(ctx *filament.Context, _ *RateRow) bool { return a.edits(ctx) })
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Grid(3).Schema(
			a.currencyField("currency", "Currency").Required(),
			forms.TextInput("rate").Label("One of it is worth").Numeric().Required().
				HelperText("In the currency of your reports."),
			forms.DatePicker("from").Label("From").Required().DefaultUsing(a.today),
		))
	})
	res.Table(func(t *tables.Table[*RateRow]) *tables.Table[*RateRow] {
		return t.Columns(
			tables.TextColumn[*RateRow]("currency").Label("Currency").Weight("bold"),
			tables.TextColumn[*RateRow]("means").Label("Rate"),
			tables.TextColumn[*RateRow]("from").Label("From"),
		).Actions(tables.EditAction[*RateRow](), tables.DeleteAction[*RateRow]())
	})
	id := func(r books.Rate) string { return r.Currency + "-" + r.From }
	load := func(ctx *filament.Context) ([]*RateRow, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, nil
		}
		s, err := a.cfg.Books.Settings(gc)
		if err != nil {
			return nil, err
		}
		slices.SortFunc(s.Rates, func(x, y books.Rate) int { return strings.Compare(id(y), id(x)) })
		out := make([]*RateRow, len(s.Rates))
		for i, r := range s.Rates {
			out[i] = &RateRow{ID: id(r), Currency: r.Currency, From: r.From, Rate: r.Rate,
				Means: fmt.Sprintf("1 %s = %s %s", r.Currency, strconv.FormatFloat(r.Rate, 'f', -1, 64), s.Base)}
		}
		return out, nil
	}
	res.OnList(func(ctx *filament.Context, _, _, _ string, n, perPage int, _ map[string]string) ([]*RateRow, int, error) {
		rows, err := load(ctx)
		return page(rows, n, perPage), len(rows), err
	})
	res.OnFind(func(ctx *filament.Context, want string) (*RateRow, error) {
		rows, err := load(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.ID == want {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	fill := func(r *books.Rate, data map[string]any) error {
		if v, ok := data["currency"]; ok {
			r.Currency = strings.ToUpper(text(v))
		}
		if v, ok := data["from"]; ok {
			d, err := a.date("from", v)
			if err != nil {
				return err
			}
			r.From = d.Format(day)
		}
		if v, ok := data["rate"]; ok {
			n, valid := number(v)
			if !valid || n <= 0 {
				return invalid("rate", "Enter a rate above zero.")
			}
			r.Rate = n
		}
		return nil
	}
	put := func(s *books.Settings, r books.Rate) { // one rate a day
		s.Rates = append(slices.DeleteFunc(s.Rates, func(x books.Rate) bool { return id(x) == id(r) }), r)
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		return a.change(ctx, "currency", func(s *books.Settings) error {
			var r books.Rate
			if err := fill(&r, data); err != nil {
				return err
			}
			put(s, r)
			return nil
		})
	})
	res.OnUpdate(func(ctx *filament.Context, want string, data map[string]any) error {
		return a.change(ctx, "currency", func(s *books.Settings) error {
			i := slices.IndexFunc(s.Rates, func(x books.Rate) bool { return id(x) == want })
			if i < 0 {
				return filament.ErrRecordNotFound
			}
			r := s.Rates[i]
			if err := fill(&r, data); err != nil {
				return err
			}
			s.Rates = slices.Delete(s.Rates, i, i+1)
			put(s, r)
			return nil
		})
	})
	res.OnDelete(func(ctx *filament.Context, want string) error {
		return a.change(ctx, "currency", func(s *books.Settings) error {
			s.Rates = slices.DeleteFunc(s.Rates, func(x books.Rate) bool { return id(x) == want })
			return nil
		})
	})
	return res
}

// SettingsRow is the one record of the settings screen.
type SettingsRow struct {
	ID            string `json:"id"`
	Base          string `json:"base"`
	YearStart     string `json:"year_start"`
	LockedThrough string `json:"locked_through"`
}

func monthNames() map[string]string {
	out := map[string]string{}
	for m := time.January; m <= time.December; m++ {
		out[strconv.Itoa(int(m))] = m.String()
	}
	return out
}

func (a *Accounting) settings() *filament.BaseResource[*SettingsRow] {
	res := resource[*SettingsRow](a, SlugSettings, "Accounting settings", "Accounting settings", "cog-6-tooth", 8)
	res.RecordID(func(r *SettingsRow) string { return r.ID }).
		CanEdit(func(ctx *filament.Context, _ *SettingsRow) bool { return a.edits(ctx) })
	months := monthNames()
	var order []forms.Option
	for m := 1; m <= 12; m++ {
		order = append(order, forms.Option{Value: strconv.Itoa(m), Label: months[strconv.Itoa(m)]})
	}
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Grid(2).Schema(
			a.currencyField("base", "Currency of your reports").Required(),
			forms.Select("year_start").Label("Financial year starts in").Required().OptionList(order...),
			forms.DatePicker("locked_through").Label("Books closed up to"),
		))
	})
	res.Table(func(t *tables.Table[*SettingsRow]) *tables.Table[*SettingsRow] {
		return t.Columns(
			tables.TextColumn[*SettingsRow]("base").Label("Currency of your reports").Weight("bold"),
			tables.TextColumn[*SettingsRow]("year_start").Label("Financial year starts in").
				Value(func(r *SettingsRow) any { return months[r.YearStart] }),
			tables.TextColumn[*SettingsRow]("locked_through").Label("Books closed up to").
				Value(func(r *SettingsRow) any {
					if r.LockedThrough == "" {
						return "Not closed"
					}
					return r.LockedThrough
				}),
		).Actions(tables.EditAction[*SettingsRow]())
	})
	find := func(ctx *filament.Context) (*SettingsRow, error) {
		gc, ok := a.scope(ctx)
		if !ok {
			return nil, filament.ErrRecordNotFound
		}
		s, err := a.cfg.Books.Settings(gc)
		if err != nil {
			return nil, err
		}
		return &SettingsRow{ID: "settings", Base: s.Base, YearStart: strconv.Itoa(s.YearStart), LockedThrough: s.LockedThrough}, nil
	}
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*SettingsRow, int, error) {
		if !a.sees(ctx) {
			return nil, 0, nil
		}
		r, err := find(ctx)
		if err != nil {
			return nil, 0, err
		}
		return []*SettingsRow{r}, 1, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*SettingsRow, error) {
		if id != "settings" {
			return nil, filament.ErrRecordNotFound
		}
		return find(ctx)
	})
	res.OnUpdate(func(ctx *filament.Context, _ string, data map[string]any) error {
		return a.change(ctx, "base", func(s *books.Settings) error {
			if v, ok := data["base"]; ok {
				base := strings.ToUpper(text(v))
				if base != s.Base && len(s.Rates) > 0 {
					return invalid("base", "Your exchange rates are in "+s.Base+". Remove them first, then add them in "+base+".")
				}
				s.Base = base
			}
			if v, ok := data["year_start"]; ok {
				n, _ := number(v)
				s.YearStart = int(math.Round(n))
			}
			if v, ok := data["locked_through"]; ok {
				s.LockedThrough = ""
				if text(v) != "" {
					d, err := a.date("locked_through", v)
					if err != nil {
						return err
					}
					if d.After(a.cfg.Books.Today()) {
						return invalid("locked_through", "Choose a day that has passed.")
					}
					s.LockedThrough = d.Format(day)
				}
			}
			return nil
		})
	})
	return res
}
