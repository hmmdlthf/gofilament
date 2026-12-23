package aicredits

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/ai/credits"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// readOnly closes a screen for changes and shows it to whom may allows.
func readOnly[T any](res *filament.BaseResource[T], may func(*filament.Context) bool) {
	res.CanViewAny(may).
		CanView(func(*filament.Context, T) bool { return false }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, T) bool { return false }).
		CanDelete(func(*filament.Context, T) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
}

func periodTabs() []*filament.ResourceTab {
	tab := func(label, period string) *filament.ResourceTab {
		t := filament.Tab(label)
		t.Query = map[string]string{"period": period}
		return t
	}
	return []*filament.ResourceTab{tab("This month", "this"), tab("Last month", "last"), tab("All time", "all")}
}

func (c *Credits) period(q credits.Query, filters map[string]string) credits.Query {
	from, to := c.cfg.Meter.Month()
	switch filters["period"] {
	case "all":
	case "last":
		q.From, q.To = from.AddDate(0, -1, 0), from
	default:
		q.From, q.To = from, to
	}
	return q
}

func paged(q credits.Query, page, perPage int) credits.Query {
	if perPage <= 0 {
		perPage = 50
	}
	q.Limit, q.Offset = perPage, (max(page, 1)-1)*perPage
	return q
}

// UsageRow is one AI call as the customer sees it. It has no cost: records
// go to the browser whole.
type UsageRow struct {
	ID      string `json:"id"`
	When    string `json:"when"`
	Feature string `json:"feature"`
	Tokens  int    `json:"tokens"`
	Credits string `json:"credits"`
}

func (c *Credits) usage() *filament.BaseResource[*UsageRow] {
	res := filament.NewResource[*UsageRow](SlugUsage)
	res.ModelName("AI use").PluralModelName("AI usage").
		NavigationGroup(c.cfg.CustomerGroup).NavigationIcon("heroicon-sparkles").
		RecordID(func(r *UsageRow) string { return r.ID }).
		Tabs(periodTabs()...)
	readOnly(res, c.sees)
	res.Table(func(t *tables.Table[*UsageRow]) *tables.Table[*UsageRow] {
		return t.Columns(
			tables.TextColumn[*UsageRow]("when").Label("When").Value(func(r *UsageRow) any { return r.When }),
			tables.TextColumn[*UsageRow]("feature").Label("Used for").Weight("bold").Value(func(r *UsageRow) any { return r.Feature }),
			tables.TextColumn[*UsageRow]("tokens").Label("Tokens").Value(func(r *UsageRow) any { return Number(int64(r.Tokens)) }),
			tables.TextColumn[*UsageRow]("credits").Label("Credits used").Value(func(r *UsageRow) any { return r.Credits }),
		)
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, filters map[string]string) ([]*UsageRow, int, error) {
		if !c.sees(ctx) {
			return nil, 0, nil
		}
		uses, total, err := c.cfg.Meter.Uses(ctx.GoContext(), paged(c.period(credits.Query{Account: c.account(ctx)}, filters), page, perPage))
		if err != nil {
			return nil, 0, err
		}
		rows := make([]*UsageRow, len(uses))
		for i, u := range uses {
			rows[i] = &UsageRow{ID: u.ID, When: c.when(u.At), Feature: c.featureName(u.Feature), Tokens: u.Tokens.Total(), Credits: Amount(u.Charged)}
		}
		return rows, total, nil
	})
	return res
}

// AddedRow is credits added to an account.
type AddedRow struct {
	ID      string `json:"id"`
	When    string `json:"when"`
	Account string `json:"account,omitempty"`
	Kind    string `json:"kind"`
	Credits string `json:"credits"`
	Note    string `json:"note"`
	By      string `json:"by,omitempty"`
}

var kindLabels = map[string]string{credits.Bought: "Bought", credits.Given: "Gift", credits.Adjusted: "Correction"}

func (c *Credits) added(operator bool) *filament.BaseResource[*AddedRow] {
	res := filament.NewResource[*AddedRow](SlugAdded)
	group, may := c.cfg.CustomerGroup, c.sees
	if operator {
		group, may = c.cfg.OperatorGroup, c.manages
	}
	res.ModelName("AI credits added").PluralModelName("AI credits added").
		NavigationGroup(group).NavigationIcon("heroicon-wallet").
		RecordID(func(r *AddedRow) string { return r.ID })
	readOnly(res, may)
	res.Table(func(t *tables.Table[*AddedRow]) *tables.Table[*AddedRow] {
		cols := []tables.ColumnRenderer[*AddedRow]{
			tables.TextColumn[*AddedRow]("when").Label("When").Value(func(r *AddedRow) any { return r.When }),
		}
		if operator {
			cols = append(cols, tables.TextColumn[*AddedRow]("account").Label("Customer").Weight("bold").Value(func(r *AddedRow) any { return r.Account }))
		}
		cols = append(cols,
			tables.BadgeColumn[*AddedRow]("kind").Label("Kind").
				Colors(map[string]string{"Bought": "success", "Gift": "primary", "Correction": "gray"}).
				Value(func(r *AddedRow) any { return r.Kind }),
			tables.TextColumn[*AddedRow]("credits").Label("Credits").Value(func(r *AddedRow) any { return r.Credits }),
			tables.TextColumn[*AddedRow]("note").Label("Note").Value(func(r *AddedRow) any { return r.Note }),
		)
		if operator {
			cols = append(cols, tables.TextColumn[*AddedRow]("by").Label("By").Value(func(r *AddedRow) any { return r.By }))
			if c.cfg.Accounts != nil {
				t.HeaderActions(giveAction[*AddedRow](c, nil))
			}
		}
		return t.Columns(cols...)
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, _ map[string]string) ([]*AddedRow, int, error) {
		if !may(ctx) {
			return nil, 0, nil
		}
		account := ""
		if !operator {
			account = c.account(ctx)
		}
		q := paged(credits.Query{}, page, perPage)
		list, total, err := c.cfg.Meter.Entries(ctx.GoContext(), account, q.Limit, q.Offset)
		if err != nil {
			return nil, 0, err
		}
		var names map[string]string
		if operator {
			ids := make([]string, len(list))
			for i, e := range list {
				ids[i] = e.Account
			}
			if names, err = c.names(ctx.GoContext(), ids); err != nil {
				return nil, 0, err
			}
		}
		rows := make([]*AddedRow, len(list))
		for i, e := range list {
			rows[i] = &AddedRow{ID: e.ID, When: c.when(e.At), Kind: kindLabels[e.Kind], Credits: Amount(e.Amount), Note: e.Note}
			if operator {
				rows[i].Account, rows[i].By = names[e.Account], e.By
			}
		}
		return rows, total, nil
	})
	return res
}

// AccountRow is the AI use of one account.
type AccountRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Calls     int    `json:"calls"`
	TokensIn  int    `json:"tokens_in"`
	TokensOut int    `json:"tokens_out"`
	Cost      string `json:"cost"`
	Left      string `json:"left"`
}

func (c *Credits) accounts() *filament.BaseResource[*AccountRow] {
	res := filament.NewResource[*AccountRow](SlugAccount)
	res.ModelName("AI usage").PluralModelName("AI usage").
		NavigationGroup(c.cfg.OperatorGroup).NavigationIcon("heroicon-sparkles").
		RecordID(func(r *AccountRow) string { return r.ID }).
		Tabs(periodTabs()...)
	readOnly(res, c.manages)
	// row actions look the record up
	res.CanView(func(ctx *filament.Context, _ *AccountRow) bool { return c.manages(ctx) })
	res.Table(func(t *tables.Table[*AccountRow]) *tables.Table[*AccountRow] {
		num := func(name, label string, v func(r *AccountRow) int) *tables.TextColumnDef[*AccountRow] {
			return tables.TextColumn[*AccountRow](name).Label(label).Value(func(r *AccountRow) any { return Number(int64(v(r))) })
		}
		return t.Columns(
			tables.TextColumn[*AccountRow]("name").Label("Customer").Weight("bold").Value(func(r *AccountRow) any { return r.Name }),
			num("calls", "AI calls", func(r *AccountRow) int { return r.Calls }),
			num("tokens_in", "Tokens in", func(r *AccountRow) int { return r.TokensIn }),
			num("tokens_out", "Tokens out", func(r *AccountRow) int { return r.TokensOut }),
			tables.TextColumn[*AccountRow]("cost").Label("Real cost").Value(func(r *AccountRow) any { return r.Cost }),
			tables.TextColumn[*AccountRow]("left").Label("Credits left").Value(func(r *AccountRow) any { return r.Left }),
		).Actions(giveAction(c, func(r *AccountRow) string { return r.ID }))
	})
	row := func(ctx context.Context, t credits.Total, name string) (*AccountRow, error) {
		b, err := c.cfg.Meter.Balance(ctx, t.Key)
		if err != nil {
			return nil, err
		}
		r := &AccountRow{ID: t.Key, Name: name, Calls: t.Calls, TokensIn: t.Tokens.Prompt(), TokensOut: t.Tokens.OutputTokens, Cost: Dollars(t.Cost)}
		switch {
		case !b.Pays:
			r.Left = "Doesn't pay"
		case b.Unlimited:
			r.Left = "Unlimited"
		default:
			r.Left = Amount(b.Left())
		}
		return r, nil
	}
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*AccountRow, int, error) {
		if !c.manages(ctx) {
			return nil, 0, nil
		}
		gc := ctx.GoContext()
		list, err := c.cfg.Meter.Totals(gc, credits.ByAccount, c.period(credits.Query{}, filters))
		if err != nil {
			return nil, 0, err
		}
		ids := make([]string, len(list))
		for i, t := range list {
			ids[i] = t.Key
		}
		names, err := c.names(gc, ids)
		if err != nil {
			return nil, 0, err
		}
		if search = strings.ToLower(strings.TrimSpace(search)); search != "" {
			list = slices.DeleteFunc(list, func(t credits.Total) bool { return !strings.Contains(strings.ToLower(names[t.Key]), search) })
		}
		total, q := len(list), paged(credits.Query{}, page, perPage)
		list = list[min(q.Offset, total):min(q.Offset+q.Limit, total)]
		rows := make([]*AccountRow, len(list))
		for i, t := range list {
			if rows[i], err = row(gc, t, names[t.Key]); err != nil {
				return nil, 0, err
			}
		}
		return rows, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*AccountRow, error) {
		if !c.manages(ctx) || id == "" {
			return nil, filament.ErrRecordNotFound
		}
		gc := ctx.GoContext()
		list, err := c.cfg.Meter.Totals(gc, credits.ByAccount, credits.Query{Account: id})
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, filament.ErrRecordNotFound
		}
		names, err := c.names(gc, []string{id})
		if err != nil {
			return nil, err
		}
		return row(gc, list[0], names[id])
	})
	return res
}

// CallRow is one AI call with what it cost.
type CallRow struct {
	ID        string `json:"id"`
	When      string `json:"when"`
	Account   string `json:"account"`
	Feature   string `json:"feature"`
	Model     string `json:"model"`
	TokensIn  int    `json:"tokens_in"`
	TokensOut int    `json:"tokens_out"`
	Cost      string `json:"cost"`
}

func (c *Credits) calls() *filament.BaseResource[*CallRow] {
	res := filament.NewResource[*CallRow](SlugCalls)
	res.ModelName("AI call").PluralModelName("AI calls").
		NavigationGroup(c.cfg.OperatorGroup).NavigationIcon("heroicon-clock").
		RecordID(func(r *CallRow) string { return r.ID }).
		Tabs(periodTabs()...)
	readOnly(res, c.manages)
	res.Table(func(t *tables.Table[*CallRow]) *tables.Table[*CallRow] {
		text := func(name, label string, v func(r *CallRow) string) *tables.TextColumnDef[*CallRow] {
			return tables.TextColumn[*CallRow](name).Label(label).Value(func(r *CallRow) any { return v(r) })
		}
		return t.Columns(
			text("when", "When", func(r *CallRow) string { return r.When }),
			text("account", "Customer", func(r *CallRow) string { return r.Account }).Weight("bold"),
			text("feature", "Used for", func(r *CallRow) string { return r.Feature }),
			text("model", "Model", func(r *CallRow) string { return r.Model }),
			text("tokens_in", "Tokens in", func(r *CallRow) string { return Number(int64(r.TokensIn)) }),
			text("tokens_out", "Tokens out", func(r *CallRow) string { return Number(int64(r.TokensOut)) }),
			text("cost", "Real cost", func(r *CallRow) string { return r.Cost }),
		)
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, filters map[string]string) ([]*CallRow, int, error) {
		if !c.manages(ctx) {
			return nil, 0, nil
		}
		uses, total, err := c.cfg.Meter.Uses(ctx.GoContext(), paged(c.period(credits.Query{}, filters), page, perPage))
		if err != nil {
			return nil, 0, err
		}
		ids := make([]string, len(uses))
		for i, u := range uses {
			ids[i] = u.Account
		}
		names, err := c.names(ctx.GoContext(), ids)
		if err != nil {
			return nil, 0, err
		}
		rows := make([]*CallRow, len(uses))
		for i, u := range uses {
			rows[i] = &CallRow{ID: u.ID, When: c.when(u.At), Account: names[u.Account], Feature: c.featureName(u.Feature), Model: u.Model,
				TokensIn: u.Tokens.Prompt(), TokensOut: u.Tokens.OutputTokens, Cost: Dollars(u.Cost)}
		}
		return rows, total, nil
	})
	return res
}

// giveAction adds credits to an account, or takes them back: the row's
// account, or one chosen in the form when account is nil.
func giveAction[T any](c *Credits, account func(T) string) *tables.TableAction[T] {
	return tables.Action[T]("give_credits").Label("Give credits").Icon("heroicon-gift").
		ModalHeading("Give credits").
		ModalDescription("A number below zero takes credits back.").
		Authorize(func(ctx context.Context, _ T) bool { return c.manages(filament.FromContext(ctx)) }).
		Form(func(f *forms.Form) *forms.Form {
			fields := []forms.Component{
				forms.TextInput("credits").Label("Credits").Numeric().Required(),
				forms.TextInput("note").Label("Note").MaxLength(200).HelperText("The customer sees it."),
			}
			if account == nil {
				fields = append([]forms.Component{forms.Select("account").Label("Customer").Required().Searchable().OptionsUsing(c.cfg.Accounts)}, fields...)
			}
			return f.Schema(fields...)
		}).
		Handle(func(ctx context.Context, rec T, data map[string]any) error {
			n, ok := number(data["credits"])
			if !ok || n == 0 || math.Abs(n) > 1e9 {
				return invalid("credits", "Enter a number of credits.")
			}
			e := credits.Entry{Kind: credits.Given, Amount: credits.Amount(math.Round(n * float64(credits.Credit))),
				Note: text(data["note"]), By: c.userName(filament.FromContext(ctx))}
			if n < 0 {
				e.Kind = credits.Adjusted
			}
			if account != nil {
				e.Account = account(rec)
			} else {
				e.Account = text(data["account"])
			}
			if e.Account == "" {
				return invalid("account", "Choose a customer.")
			}
			if _, err := c.cfg.Meter.Add(ctx, e); err != nil {
				return err
			}
			if n < 0 {
				return filament.ActionNotice("Took back " + Amount(-e.Amount) + " credits")
			}
			return filament.ActionNotice("Gave " + Amount(e.Amount) + " credits")
		})
}

// PackRow is a pack for sale. Its prices are in whole units of their
// currency, under price_<code>.
type PackRow struct {
	credits.Pack
	costs credits.Nano
}

// MarshalJSON writes the form's fields.
func (r *PackRow) MarshalJSON() ([]byte, error) {
	out := map[string]any{"key": r.Key, "name": r.Name, "credits": r.Credits, "for_sale": !r.Hidden}
	for cur, v := range r.Prices {
		out["price_"+cur] = strconv.FormatFloat(float64(v)/100, 'f', -1, 64)
	}
	return json.Marshal(out)
}

func (c *Credits) packs() *filament.BaseResource[*PackRow] {
	res := filament.NewResource[*PackRow](SlugPacks)
	res.ModelName("AI credit pack").PluralModelName("AI credit packs").
		NavigationGroup(c.cfg.OperatorGroup).NavigationIcon("heroicon-shopping-bag").
		RecordID(func(r *PackRow) string { return r.Key }).
		CanViewAny(c.manages).
		CanCreate(c.manages).
		CanEdit(func(ctx *filament.Context, _ *PackRow) bool { return c.manages(ctx) }).
		CanDelete(func(ctx *filament.Context, _ *PackRow) bool { return c.manages(ctx) }).
		CanDeleteAny(c.manages)
	res.Form(func(f *forms.Form) *forms.Form {
		fields := []forms.Component{
			forms.TextInput("name").Label("Name").Required().MaxLength(80).Placeholder("1,000 AI credits"),
			forms.TextInput("credits").Label("Credits").Numeric().Required(),
		}
		for _, cur := range c.cfg.Currencies {
			fields = append(fields, forms.TextInput("price_"+cur).Label("Price").Prefix(cur).Numeric().
				HelperText("Leave empty to not sell it in this currency."))
		}
		return f.Schema(append(fields, forms.Toggle("for_sale").Label("For sale").Default(true))...)
	})
	res.Table(func(t *tables.Table[*PackRow]) *tables.Table[*PackRow] {
		return t.Columns(
			tables.TextColumn[*PackRow]("name").Label("Name").Weight("bold").Value(func(r *PackRow) any { return r.Name }),
			tables.TextColumn[*PackRow]("credits").Label("Credits").Value(func(r *PackRow) any { return Number(r.Credits) }),
			tables.TextColumn[*PackRow]("prices").Label("Price").Value(func(r *PackRow) any { return c.priceList(r.Prices) }),
			tables.TextColumn[*PackRow]("costs").Label("AI cost when all used").Value(func(r *PackRow) any { return Dollars(r.costs) }),
			tables.BadgeColumn[*PackRow]("for_sale").Label("For sale").Colors(map[string]string{"Yes": "success", "No": "gray"}).
				Value(func(r *PackRow) any {
					if r.Hidden {
						return "No"
					}
					return "Yes"
				}),
		).Actions(tables.EditAction[*PackRow](), tables.DeleteAction[*PackRow]())
	})
	row := func(s credits.Settings, p credits.Pack) *PackRow {
		_, costs := c.cfg.Meter.PackValue(p.Credits, s.Profit)
		return &PackRow{Pack: p, costs: costs}
	}
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*PackRow, int, error) {
		if !c.manages(ctx) {
			return nil, 0, nil
		}
		s, err := c.cfg.Meter.Settings(ctx.GoContext())
		if err != nil {
			return nil, 0, err
		}
		rows := make([]*PackRow, len(s.Packs))
		for i, p := range s.Packs {
			rows[i] = row(s, p)
		}
		return rows, len(rows), nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*PackRow, error) {
		if !c.manages(ctx) {
			return nil, filament.ErrRecordNotFound
		}
		s, err := c.cfg.Meter.Settings(ctx.GoContext())
		if err != nil {
			return nil, err
		}
		if p := s.Pack(id); p != nil {
			return row(s, *p), nil
		}
		return nil, filament.ErrRecordNotFound
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		p := credits.Pack{Key: hex.EncodeToString(b)}
		if err := c.fillPack(&p, data); err != nil {
			return err
		}
		return c.change(ctx, func(s *credits.Settings) error {
			s.Packs = append(s.Packs, p)
			sortPacks(s.Packs)
			return nil
		})
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		return c.change(ctx, func(s *credits.Settings) error {
			p := s.Pack(id)
			if p == nil {
				return filament.ErrRecordNotFound
			}
			if err := c.fillPack(p, data); err != nil {
				return err
			}
			sortPacks(s.Packs)
			return nil
		})
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		return c.change(ctx, func(s *credits.Settings) error {
			s.Packs = slices.DeleteFunc(s.Packs, func(p credits.Pack) bool { return p.Key == id })
			return nil
		})
	})
	return res
}

func sortPacks(list []credits.Pack) {
	slices.SortStableFunc(list, func(a, b credits.Pack) int { return int(a.Credits - b.Credits) })
}

func (c *Credits) change(ctx *filament.Context, fn func(*credits.Settings) error) error {
	if !c.manages(ctx) {
		return filament.ErrForbidden
	}
	return c.cfg.Meter.UpdateSettings(ctx.GoContext(), fn)
}

func (c *Credits) priceList(prices map[string]int64) string {
	var out []string
	for _, cur := range c.cfg.Currencies {
		if v := prices[cur]; v > 0 {
			out = append(out, Money(cur, v))
		}
	}
	if len(out) == 0 {
		return "No price"
	}
	return strings.Join(out, ", ")
}

// Money writes a price in minor units: "LKR 1,750.00".
func Money(currency string, minor int64) string {
	return fmt.Sprintf("%s %s.%02d", currency, Number(minor/100), minor%100)
}

// fillPack puts the submitted fields in p; fields left out keep their value.
func (c *Credits) fillPack(p *credits.Pack, data map[string]any) error {
	if v, ok := data["name"]; ok {
		p.Name = text(v)
	}
	if v, ok := data["credits"]; ok {
		n, valid := number(v)
		if !valid || n < 1 || n > 1e9 || n != math.Trunc(n) {
			return invalid("credits", "Enter a whole number of credits.")
		}
		p.Credits = int64(n)
	}
	if v, ok := data["for_sale"]; ok {
		p.Hidden = !truthy(v)
	}
	prices := map[string]int64{}
	for cur, v := range p.Prices {
		prices[cur] = v
	}
	for _, cur := range c.cfg.Currencies {
		v, ok := data["price_"+cur]
		if !ok {
			continue
		}
		if text(v) == "" {
			delete(prices, cur)
			continue
		}
		n, valid := number(v)
		if !valid || n < 0.01 || n > 1e10 {
			return invalid("price_"+cur, "Enter a price above zero.")
		}
		prices[cur] = int64(math.Round(n * 100))
	}
	p.Prices = prices
	return nil
}

// ProfitRow is the one record of the profit screen.
type ProfitRow struct {
	ID      string  `json:"id"`
	Percent float64 `json:"percent"`
	Kind    string  `json:"kind"`
	Example string  `json:"example"`
}

func (c *Credits) profit() *filament.BaseResource[*ProfitRow] {
	res := filament.NewResource[*ProfitRow](SlugProfit)
	res.ModelName("AI profit").PluralModelName("AI profit").
		NavigationGroup(c.cfg.OperatorGroup).NavigationIcon("heroicon-chart-bar").
		RecordID(func(r *ProfitRow) string { return r.ID }).
		CanViewAny(c.manages).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(ctx *filament.Context, _ *ProfitRow) bool { return c.manages(ctx) }).
		CanDelete(func(*filament.Context, *ProfitRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
	kinds := map[string]string{credits.Markup: "Added to the AI cost", credits.Margin: "Share of what the customer pays"}
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.TextInput("percent").Label("Profit").Suffix("%").Numeric().Required().
				HelperText("Changes how fast credits are used from now on. Credits customers already have stay the same."),
			forms.Select("kind").Label("How it is counted").Required().Options(kinds),
		)
	})
	res.Table(func(t *tables.Table[*ProfitRow]) *tables.Table[*ProfitRow] {
		return t.Columns(
			tables.TextColumn[*ProfitRow]("percent").Label("Profit").Weight("bold").
				Value(func(r *ProfitRow) any { return strconv.FormatFloat(r.Percent, 'f', -1, 64) + "%" }),
			tables.TextColumn[*ProfitRow]("kind").Label("How it is counted").Value(func(r *ProfitRow) any { return kinds[r.Kind] }),
			tables.TextColumn[*ProfitRow]("example").Label("AI that costs you $1").Value(func(r *ProfitRow) any { return r.Example }),
		).Actions(tables.EditAction[*ProfitRow]())
	})
	find := func(ctx *filament.Context) (*ProfitRow, error) {
		if !c.manages(ctx) {
			return nil, filament.ErrRecordNotFound
		}
		s, err := c.cfg.Meter.Settings(ctx.GoContext())
		if err != nil {
			return nil, err
		}
		if s.Profit.Kind == "" {
			s.Profit.Kind = credits.Markup
		}
		return &ProfitRow{ID: "profit", Percent: s.Profit.Percent, Kind: s.Profit.Kind,
			Example: "sold for " + Dollars(s.Profit.Sell(1_000_000_000))}, nil
	}
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*ProfitRow, int, error) {
		if !c.manages(ctx) {
			return nil, 0, nil
		}
		r, err := find(ctx)
		if err != nil {
			return nil, 0, err
		}
		return []*ProfitRow{r}, 1, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*ProfitRow, error) {
		if id != "profit" {
			return nil, filament.ErrRecordNotFound
		}
		return find(ctx)
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		return c.change(ctx, func(s *credits.Settings) error {
			next := s.Profit
			if v, ok := data["percent"]; ok {
				n, valid := number(v)
				if !valid {
					return invalid("percent", "Enter a percentage.")
				}
				next.Percent = n
			}
			if v, ok := data["kind"]; ok {
				next.Kind = text(v)
			}
			if next.Check() != nil {
				return invalid("percent", "Enter 0 to 1000, or 0 to 95 for a share of what the customer pays.")
			}
			s.Profit = next
			return nil
		})
	})
	return res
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
