// Package aicredits is the screens for selling AI use with golaravel's
// pkg/ai/credits: what a customer used and has left, and, for the people who
// run the app, what the AI really cost, who used it, the profit, the credit
// packs for sale and giving credits away.
//
//	c, _ := aicredits.New(aicredits.Config{Meter: meter, Account: tenantOf, ...})
//	c.CustomerScreens(shopPanel)     // AI usage, credits added, buying; the balance in the top bar
//	c.OperatorScreens(platformPanel) // usage by customer, credits added, packs, profit
//
// Customers see tokens and credits. The real cost and the profit show only
// on the operator's screens.
package aicredits

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/ai/credits"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

// Slugs of the screens.
const (
	SlugUsage   = "ai-usage"          // customer: every AI call
	SlugAdded   = "ai-credits-added"  // both: credits bought, given and corrected
	SlugCalls   = "ai-platform-calls" // operator: every AI call
	SlugAccount = "ai-accounts"       // operator: use by account
	SlugPacks   = "ai-packs"          // operator: packs for sale
	SlugProfit  = "ai-profit"         // operator: the profit
)

// Config configures the screens. Meter is required, Account for the
// customer's and CanManage for the operator's.
type Config struct {
	Meter *credits.Meter

	// Account is the account the signed-in user belongs to ("": none).
	Account func(ctx *filament.Context) string
	// CanSee decides who on the customer's side sees the use (nil: everyone).
	CanSee func(ctx *filament.Context) bool
	// CanManage decides who sees and changes the operator's screens. nil:
	// nobody.
	CanManage func(ctx *filament.Context) bool

	// AccountNames names accounts by ID; missing ones show their ID.
	AccountNames func(ctx context.Context, ids []string) (map[string]string, error)
	// Accounts are the accounts credits can be given to. nil: only those
	// that used AI, from their row.
	Accounts forms.OptionsFunc
	// FeatureNames names the features calls are recorded under.
	FeatureNames map[string]string
	// UserName is written on credits given or corrected (nil: the user's ID).
	UserName func(ctx *filament.Context) string
	// Currencies are the codes packs have a price in, such as "LKR".
	Currencies []string
	// Buy lets customers buy packs through the app's payment gateways, on a
	// screen of its own (SlugBuy). nil: no such screen.
	Buy *Buy
	// BuyURL is the screen where the customer buys credits, for the user
	// ("": no link). It shows "Buy credits" in the top bar's details. nil:
	// the screen of Buy, when there is one.
	BuyURL func(ctx *filament.Context) string

	CustomerGroup, OperatorGroup string // navigation groups ("AI" when empty)
}

// Credits is the screens of one Meter.
type Credits struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Credits, error) {
	if cfg.Meter == nil {
		return nil, errors.New("aicredits: Meter is required")
	}
	if cfg.CustomerGroup == "" {
		cfg.CustomerGroup = "AI"
	}
	if cfg.OperatorGroup == "" {
		cfg.OperatorGroup = "AI"
	}
	if cfg.Buy != nil {
		if cfg.Buy.Sales == nil {
			return nil, errors.New("aicredits: Buy.Sales is required")
		}
		if cfg.Buy.Currency == nil && len(cfg.Currencies) == 0 {
			return nil, errors.New("aicredits: Buy needs Currency or Currencies")
		}
	}
	return &Credits{cfg}, nil
}

// CustomerScreens puts the balance in the panel's top bar and adds the
// customer's screens. Call it before p.Register.
func (c *Credits) CustomerScreens(p *filament.Panel) {
	if c.cfg.Account == nil {
		panic("aicredits: CustomerScreens needs Config.Account")
	}
	p.TopbarMeter(c.CustomerMeter(p.GetPath()))
	p.Resources(c.usage(), c.added(false))
	if c.cfg.Buy != nil {
		p.Resources(c.buy())
	}
}

// OperatorScreens puts this month's real AI cost in the panel's top bar and
// adds the operator's screens. Call it before p.Register.
func (c *Credits) OperatorScreens(p *filament.Panel) {
	p.TopbarMeter(c.OperatorMeter(p.GetPath()))
	p.Resources(c.accounts(), c.calls(), c.added(true), c.packs(), c.profit())
}

func (c *Credits) account(ctx *filament.Context) string {
	if ctx == nil || c.cfg.Account == nil {
		return ""
	}
	return c.cfg.Account(ctx)
}

func (c *Credits) sees(ctx *filament.Context) bool {
	return c.account(ctx) != "" && (c.cfg.CanSee == nil || c.cfg.CanSee(ctx))
}

func (c *Credits) manages(ctx *filament.Context) bool {
	return ctx != nil && c.cfg.CanManage != nil && c.cfg.CanManage(ctx)
}

func (c *Credits) userName(ctx *filament.Context) string {
	if c.cfg.UserName != nil {
		return c.cfg.UserName(ctx)
	}
	if ctx != nil && ctx.User() != nil {
		return ctx.User().GetAuthIdentifier()
	}
	return ""
}

func (c *Credits) featureName(key string) string {
	if n := c.cfg.FeatureNames[key]; n != "" {
		return n
	}
	n := strings.NewReplacer("-", " ", "_", " ").Replace(key)
	if n == "" {
		return key
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

// names looks up account names; an account without one shows its ID.
func (c *Credits) names(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if c.cfg.AccountNames != nil && len(ids) > 0 {
		found, err := c.cfg.AccountNames(ctx, ids)
		if err != nil {
			return nil, err
		}
		for id, n := range found {
			out[id] = n
		}
	}
	for _, id := range ids {
		if out[id] == "" {
			out[id] = id
		}
	}
	return out, nil
}

// CustomerMeter is the top bar's balance for the customer.
func (c *Credits) CustomerMeter(panelPath string) func(*filament.Context) (*filament.Meter, error) {
	return func(ctx *filament.Context) (*filament.Meter, error) {
		if !c.sees(ctx) {
			return nil, nil
		}
		b, err := c.cfg.Meter.Balance(ctx.GoContext(), c.account(ctx))
		if err != nil || !b.Pays {
			return nil, err
		}
		m := &filament.Meter{Label: "AI credits", Icon: "sparkles", Value: Amount(b.Left()),
			Links: []filament.MeterLink{{Label: "See usage", URL: panelPath + "/" + SlugUsage}}}
		if b.Unlimited {
			m.Value = "Unlimited"
			m.Rows = []filament.MeterRow{{Label: "Used this month", Value: Amount(b.FreeUsed)}}
			return m, nil
		}
		if b.Free > 0 {
			used := int(min(b.FreeUsed, b.Free) * 100 / b.Free)
			m.Percent = &used
			m.Rows = append(m.Rows,
				filament.MeterRow{Label: "Monthly credits", Value: Amount(b.Free)},
				filament.MeterRow{Label: "Monthly ones left", Value: Amount(b.FreeLeft())})
			m.Note = "New monthly credits on " + b.Renews.Format("2 January") + "."
		}
		m.Rows = append(m.Rows, filament.MeterRow{Label: "Bought ones left", Value: Amount(max(b.Bought, 0))})
		switch {
		case b.Empty():
			m.Color = "danger"
			m.Note = strings.TrimSpace("No credits left, so AI features are paused. " + m.Note)
		case b.Left() < max(b.Free/5, 20*credits.Credit):
			m.Color = "warning"
		}
		url := ""
		if c.cfg.BuyURL != nil {
			url = c.cfg.BuyURL(ctx)
		} else if c.cfg.Buy != nil && c.buys(ctx) {
			url = panelPath + "/" + SlugBuy
		}
		if url != "" {
			m.Links = append(m.Links, filament.MeterLink{Label: "Buy credits", URL: url})
		}
		return m, nil
	}
}

// OperatorMeter is the top bar's real AI cost of this month.
func (c *Credits) OperatorMeter(panelPath string) func(*filament.Context) (*filament.Meter, error) {
	return func(ctx *filament.Context) (*filament.Meter, error) {
		if !c.manages(ctx) {
			return nil, nil
		}
		from, to := c.cfg.Meter.Month()
		list, err := c.cfg.Meter.Totals(ctx.GoContext(), credits.ByModel, credits.Query{From: from, To: to})
		if err != nil {
			return nil, err
		}
		var sum credits.Total
		for _, t := range list {
			sum.Calls += t.Calls
			sum.Cost += t.Cost
			sum.Tokens.InputTokens += t.Tokens.Prompt()
			sum.Tokens.OutputTokens += t.Tokens.OutputTokens
		}
		return &filament.Meter{Label: "AI cost this month", Icon: "sparkles", Value: Dollars(sum.Cost),
			Rows: []filament.MeterRow{
				{Label: "AI calls", Value: Number(int64(sum.Calls))},
				{Label: "Tokens in", Value: Number(int64(sum.Tokens.InputTokens))},
				{Label: "Tokens out", Value: Number(int64(sum.Tokens.OutputTokens))},
			},
			Note:  "What the AI provider charges, before profit.",
			Links: []filament.MeterLink{{Label: "See usage", URL: panelPath + "/" + SlugAccount}},
		}, nil
	}
}

// Number writes n with thousands separators.
func Number(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}

// Amount writes credits: whole ones, and two decimals below ten.
func Amount(a credits.Amount) string {
	f := a.Float()
	if f != float64(int64(f)) && f < 10 && f > -10 {
		return strconv.FormatFloat(f, 'f', 2, 64)
	}
	return Number(int64(f))
}

// Dollars writes a cost: cents, and four decimals below a dollar.
func Dollars(n credits.Nano) string {
	d := n.Dollars()
	if d != 0 && d < 1 {
		return fmt.Sprintf("$%.4f", d)
	}
	cents := int64(d*100 + 0.5)
	return fmt.Sprintf("$%s.%02d", Number(cents/100), cents%100)
}

func (c *Credits) when(t time.Time) string {
	from, _ := c.cfg.Meter.Month()
	return t.In(from.Location()).Format("2006-01-02 15:04")
}
