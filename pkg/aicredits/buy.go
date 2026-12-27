package aicredits

import (
	"context"
	"errors"

	"github.com/hmmdlthf/golaravel/pkg/ai/credits/packs"
	"github.com/hmmdlthf/golaravel/pkg/payment"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// SlugBuy is the customer's screen to buy credits. It is also the slug of
// gofilament-saas's, which sells the packs on invoices: use one of the two.
const SlugBuy = "ai-buy"

// Buy adds a screen where customers buy packs through the app's payment
// gateways.
type Buy struct {
	Sales *packs.Sales
	// CanBuy decides who may buy (nil: everyone who sees the use).
	CanBuy func(ctx *filament.Context) bool
	// Currency is what the customer pays in (nil: the first of
	// Config.Currencies).
	Currency func(ctx *filament.Context) string
	// Customer is who pays, for the gateway's checkout (nil: the signed-in
	// user's name and email).
	Customer func(ctx *filament.Context) payment.Customer
	// ReturnURL is the full address the customer comes back to after paying,
	// such as "https://app.example.com/shop/ai-buy". nil: the gateway's own
	// end page.
	ReturnURL func(ctx *filament.Context) string
}

// BuyRow is a pack the customer can buy.
type BuyRow struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Credits string `json:"credits"`
	Price   string `json:"price"`
	Status  string `json:"status"` // "available" or "to_pay"
	payURL  string
}

func (c *Credits) buys(ctx *filament.Context) bool {
	return ctx != nil && c.sees(ctx) && (c.cfg.Buy.CanBuy == nil || c.cfg.Buy.CanBuy(ctx))
}

func (c *Credits) currency(ctx *filament.Context) string {
	if c.cfg.Buy.Currency != nil {
		return c.cfg.Buy.Currency(ctx)
	}
	return c.cfg.Currencies[0]
}

func (c *Credits) buy() *filament.BaseResource[*BuyRow] {
	res := filament.NewResource[*BuyRow](SlugBuy)
	res.ModelName("AI credit pack").PluralModelName("Buy AI credits").
		NavigationGroup(c.cfg.CustomerGroup).NavigationIcon("heroicon-shopping-cart").
		RecordID(func(r *BuyRow) string { return r.Key }).
		CanViewAny(c.buys).
		CanView(func(ctx *filament.Context, _ *BuyRow) bool { return c.buys(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, *BuyRow) bool { return false }).
		CanDelete(func(*filament.Context, *BuyRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
	may := func(ctx context.Context, _ *BuyRow) bool { return c.buys(filament.FromContext(ctx)) }
	res.Table(func(t *tables.Table[*BuyRow]) *tables.Table[*BuyRow] {
		return t.Columns(
			tables.TextColumn[*BuyRow]("name").Label("Pack").Weight("bold"),
			tables.TextColumn[*BuyRow]("credits").Label("Credits"),
			tables.TextColumn[*BuyRow]("price").Label("Price"),
			tables.BadgeColumn[*BuyRow]("status").Label("Order").
				Labels(map[string]string{"available": "Not ordered", "to_pay": "To pay"}).
				Colors(map[string]string{"available": "gray", "to_pay": "warning"}),
		).Actions(
			tables.Action[*BuyRow]("pay").Label("Pay").Icon("heroicon-banknotes").Color("primary").
				Visible(func(r *BuyRow) bool { return r.payURL != "" }).
				URL(func(r *BuyRow) string { return r.payURL }).RefreshOnReturn(),
			tables.Action[*BuyRow]("buy").Label("Buy").Icon("heroicon-shopping-cart").Color("primary").
				Visible(func(r *BuyRow) bool { return r.payURL == "" }).
				Authorize(may).
				ModalHeading("Buy AI credits").
				ModalDescription("The credits are added as soon as you have paid, and they keep until you use them.").
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(forms.Select("gateway").Label("Pay with").Required().OptionsUsing(c.gateways))
				}).
				Handle(c.order).SuccessMessage("Ordered. Press Pay to get the credits."),
		)
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*BuyRow, int, error) {
		rows, err := c.offers(ctx)
		return rows, len(rows), err
	})
	res.OnFind(func(ctx *filament.Context, id string) (*BuyRow, error) {
		rows, err := c.offers(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Key == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	return res
}

// offers are the packs, with the customer's unpaid order of each.
func (c *Credits) offers(ctx *filament.Context) ([]*BuyRow, error) {
	if !c.buys(ctx) {
		return nil, nil
	}
	gc, account, sales := ctx.GoContext(), c.account(ctx), c.cfg.Buy.Sales
	// credits paid for while the credits store was down
	if err := sales.Settle(gc, account); err != nil {
		return nil, err
	}
	list, err := sales.Offers(gc, c.currency(ctx))
	if err != nil {
		return nil, err
	}
	open, err := sales.Open(gc, account)
	if err != nil {
		return nil, err
	}
	rows := make([]*BuyRow, len(list))
	for i, o := range list {
		r := &BuyRow{Key: o.Key, Name: o.Name, Credits: Number(o.Credits), Price: Money(o.Currency, o.Price), Status: "available"}
		for _, p := range open {
			// an order from before the price changed is not offered again
			if packs.PackOf(p) == o.Key && p.Amount == o.Price && p.Currency == o.Currency {
				r.Status, r.payURL = "to_pay", sales.PayURL(p)
				break
			}
		}
		rows[i] = r
	}
	return rows, nil
}

func (c *Credits) gateways(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if !c.buys(fc) {
		return nil
	}
	list, err := c.cfg.Buy.Sales.Gateways(ctx, c.currency(fc))
	if err != nil {
		return nil // the form then has no choice, and buying says why
	}
	out := make([]forms.Option, len(list))
	for i, g := range list {
		out[i] = forms.Option{Value: g.ID, Label: g.Name}
	}
	return out
}

func (c *Credits) order(ctx context.Context, r *BuyRow, data map[string]any) error {
	fc := filament.FromContext(ctx)
	if !c.buys(fc) {
		return filament.ErrForbidden
	}
	o := packs.Order{Account: c.account(fc), Pack: r.Key, Currency: c.currency(fc), Gateway: text(data["gateway"])}
	if o.Gateway == "" {
		return invalid("gateway", "Choose how to pay.")
	}
	if c.cfg.Buy.Customer != nil {
		o.Customer = c.cfg.Buy.Customer(fc)
	} else {
		o.Customer.FirstName, o.Customer.Email = filament.UserLabel(fc.User())
	}
	if c.cfg.Buy.ReturnURL != nil {
		o.SuccessURL = c.cfg.Buy.ReturnURL(fc)
		o.CancelURL = o.SuccessURL
	}
	_, err := c.cfg.Buy.Sales.Buy(ctx, o)
	switch {
	case errors.Is(err, packs.ErrNotForSale):
		return invalid("gateway", "This pack is no longer for sale.")
	case errors.Is(err, packs.ErrTestMode), errors.Is(err, payment.ErrNotFound):
		return invalid("gateway", "Choose another way to pay.")
	}
	return err
}
