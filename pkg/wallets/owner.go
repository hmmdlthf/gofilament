package wallets

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/wallet"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/payments"
	"github.com/golaravel/gofilament/pkg/tables"
)

// WalletRow is an owner's money in one currency, test money apart.
type WalletRow struct {
	ID        string `json:"id"`
	Owner     string `json:"owner"`
	Name      string `json:"name"`
	Mode      string `json:"mode"`
	Currency  string `json:"currency"`
	Total     string `json:"total"`
	Held      string `json:"held"`
	Available string `json:"available"`
	OnTheWay  string `json:"on_the_way"`
	PaidTo    string `json:"paid_to"`
	When      string `json:"when"`
	Wallet    string `json:"wallet"` // "On" or "Off"

	// the owner's exceptions, for the operator's form
	Access     string `json:"access"`
	Schedule   string `json:"schedule"`
	HoldDays   string `json:"hold_days"`
	FeePercent string `json:"fee_percent"`
	FeeFixed   string `json:"fee_fixed"`

	balance wallet.Balance
}

func rowID(owner string, mode payment.Mode, currency string) string {
	return owner + "~" + string(mode) + "~" + currency
}

func parseRowID(id string) (owner string, mode payment.Mode, currency string, ok bool) {
	p := strings.Split(id, "~")
	if len(p) != 3 {
		return "", "", "", false
	}
	return p[0], payment.Mode(p[1]), p[2], true
}

func (s *Screens) row(ctx context.Context, x *wallet.Wallet, b wallet.Balance, t wallet.Terms) *WalletRow {
	r := &WalletRow{ID: rowID(x.Owner, x.Mode, b.Currency), Owner: x.Owner, Mode: string(x.Mode), Currency: b.Currency,
		Total: money(b.Total, b.Currency), Held: money(b.Held, b.Currency), Available: money(b.Available, b.Currency),
		OnTheWay: money(b.OnTheWay, b.Currency), PaidTo: payment.Pick(s.paidTo(ctx, x.Owner, x.Mode), "No bank details yet"),
		When: scheduleLabel(t.Schedule, t.Weekday), Wallet: "Off", balance: b}
	if t.On {
		r.Wallet = "On"
	}
	return r
}

// startMode is the kind of money an empty wallet will first get: that of the
// gateway its customers pay through.
func (s *Screens) startMode(ctx context.Context, owner string) payment.Mode {
	if g, err := s.cfg.Wallets.Gateway(ctx, owner, s.cfg.Currency); err == nil && g.Test {
		return payment.ModeTest
	}
	return payment.ModeLive
}

func (s *Screens) ownRows(ctx *filament.Context) ([]*WalletRow, error) {
	owner := s.owner(ctx)
	if owner == "" {
		return nil, nil
	}
	gc := ctx.GoContext()
	t, err := s.cfg.Wallets.Terms(gc, owner)
	if err != nil {
		return nil, err
	}
	var rows []*WalletRow
	for _, mode := range []payment.Mode{payment.ModeLive, payment.ModeTest} {
		x, err := s.cfg.Wallets.Balance(gc, owner, mode)
		if err != nil {
			return nil, err
		}
		if len(x.Balances) == 0 && mode == s.startMode(gc, owner) {
			x.Balances = []wallet.Balance{{Currency: s.cfg.Currency}}
		}
		for _, b := range x.Balances {
			rows = append(rows, s.row(gc, x, b, t))
		}
	}
	return rows, nil
}

func (s *Screens) wallet() *filament.BaseResource[*WalletRow] {
	res := resource[*WalletRow](s, SlugWallet, "Wallet", "Wallet", "wallet", 1, s.sees)
	res.RecordID(func(r *WalletRow) string { return r.ID })
	res.Table(func(t *tables.Table[*WalletRow]) *tables.Table[*WalletRow] {
		return t.Columns(
			col("available", "Can be sent to you", func(r *WalletRow) string { return r.Available }).Weight("bold"),
			col("held", "On hold", func(r *WalletRow) string { return r.Held }),
			col("on_the_way", "On its way to you", func(r *WalletRow) string { return r.OnTheWay }),
			col("total", "Yours in all", func(r *WalletRow) string { return money(r.balance.Total+r.balance.OnTheWay, r.Currency) }).Toggleable(),
			col("paid_to", "Paid to", func(r *WalletRow) string { return r.PaidTo }),
			col("when", "When", func(r *WalletRow) string { return r.When }),
			modeColumn[*WalletRow](),
		).
			HeaderActions(s.bankDetails(), s.whenPaid()).
			Actions(s.withdraw("Send it to me", s.edits))
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*WalletRow, int, error) {
		rows, err := s.ownRows(ctx)
		return rows, len(rows), err
	})
	res.OnFind(func(ctx *filament.Context, id string) (*WalletRow, error) {
		rows, err := s.ownRows(ctx)
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(rows, func(r *WalletRow) bool { return r.ID == id }); i >= 0 {
			return rows[i], nil
		}
		return nil, filament.ErrRecordNotFound
	})
	return res
}

// withdraw sends what is available of a row, or a part of it.
func (s *Screens) withdraw(label string, may func(*filament.Context) bool) *tables.TableAction[*WalletRow] {
	return tables.Action[*WalletRow]("withdraw").Label(label).Icon("heroicon-paper-airplane").Color("primary").
		Authorize(func(ctx context.Context, r *WalletRow) bool { return allow(may)(ctx) && r.balance.Available > 0 }).
		ModalHeading(label).ModalDescription("Leave the amount empty to send everything that can be sent.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(forms.TextInput("amount").Label("Amount").Numeric().Placeholder("Everything"))
		}).
		Handle(func(ctx context.Context, r *WalletRow, data map[string]any) error {
			n, err := amount("amount", data["amount"], r.Currency)
			if err != nil {
				return err
			}
			p, err := s.cfg.Wallets.Withdraw(ctx, wallet.Withdrawal{Owner: r.Owner, Mode: payment.Mode(r.Mode), Currency: r.Currency,
				Amount: n, By: s.userName(filament.FromContext(ctx))})
			if err != nil {
				return explain("amount", err)
			}
			return filament.ActionNotice(money(p.Amount, p.Currency) + " is on its way.")
		})
}

// bankDetails asks for the payout gateway's own fields: what they are
// depends on the gateway the platform chose, so they are read per request.
func (s *Screens) bankDetails() *tables.TableAction[*WalletRow] {
	const prefix = "to__"
	w := s.cfg.Wallets
	return tables.Action[*WalletRow]("bank_details").Label("Change bank details").Icon("heroicon-building-library").
		Authorize(func(ctx context.Context, _ *WalletRow) bool {
			if !allow(s.edits)(ctx) {
				return false
			}
			_, _, err := w.PayoutGateway(ctx)
			return err == nil
		}).
		ModalHeading("Where should your money go?").
		ModalDescription("These take the place of the details you gave before. Payouts already on their way still go to the old ones.").
		Form(func(f *forms.Form) *forms.Form {
			var fields []forms.Component
			if _, d, err := w.PayoutGateway(context.Background()); err == nil {
				fields = payments.Fields(prefix, d.PayoutFields, true)
				if len(d.PayoutFields) == 0 {
					fields = append(fields, forms.TextInput("email").Label("Email of your account there").Email().Required())
				}
			}
			return f.Schema(forms.Grid(2).Schema(fields...))
		}).
		Handle(func(ctx context.Context, _ *WalletRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			owner := s.owner(fc)
			_, d, err := w.PayoutGateway(ctx)
			if owner == "" || err != nil {
				return errors.Join(filament.ErrForbidden, err)
			}
			details := payments.FieldValues(prefix, d.PayoutFields, data)
			first := "email"
			if len(d.PayoutFields) > 0 {
				first = prefix + d.PayoutFields[0].Name
			}
			name := payment.Pick(s.names(ctx)[owner], details["account_holder"], owner)
			_, err = w.SetPayoutAccount(ctx, owner, name, text(data["email"]), details)
			return explain(first, err)
		}).SuccessMessage("Bank details saved")
}

func (s *Screens) whenPaid() *tables.TableAction[*WalletRow] {
	return tables.Action[*WalletRow]("when_paid").Label("When to be paid").Icon("heroicon-calendar-days").
		Authorize(func(ctx context.Context, _ *WalletRow) bool { return allow(s.edits)(ctx) }).
		ModalHeading("When should your money be sent?").
		ModalDescription("You can always ask for it in between.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(forms.Select("schedule").Label("Send it").Required().OptionList(scheduleOptions()...).
				DefaultUsing(func(ctx context.Context) any {
					t, err := s.cfg.Wallets.Terms(ctx, s.owner(filament.FromContext(ctx)))
					if err != nil {
						return ""
					}
					return scheduleValue(t.Schedule, t.Weekday)
				}))
		}).
		Handle(func(ctx context.Context, _ *WalletRow, data map[string]any) error {
			when, d, err := parseSchedule("schedule", text(data["schedule"]))
			if err != nil {
				return err
			}
			return explain("schedule", s.cfg.Wallets.UpdateOwner(ctx, s.owner(filament.FromContext(ctx)), func(o *wallet.OwnerSettings) error {
				o.Schedule, o.Weekday = when, d
				return nil
			}))
		}).SuccessMessage("Saved")
}

// ---- what changed it ---------------------------------------------------------------

// MovementRow is one change of a wallet.
type MovementRow struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	Kind      string `json:"kind"`
	What      string `json:"what"`
	Reference string `json:"reference"`
	Amount    string `json:"amount"`
	Fee       string `json:"fee"`
	Mode      string `json:"mode"`
	By        string `json:"by"`

	m wallet.Movement
}

var kindLabels = map[string]string{wallet.KindSale: "Sale", wallet.KindRefund: "Refund", wallet.KindPayout: "Sent to you",
	wallet.KindPayoutBack: "Came back", wallet.KindAdjustment: "Correction"}

var kindColors = map[string]string{wallet.KindSale: "success", wallet.KindRefund: "danger", wallet.KindPayout: "primary",
	wallet.KindPayoutBack: "warning", wallet.KindAdjustment: "gray"}

func (s *Screens) movementRow(m wallet.Movement, mode payment.Mode) *MovementRow {
	r := &MovementRow{ID: string(mode) + "~" + m.ID, Date: m.At.In(s.cfg.Location).Format("2006-01-02 15:04"), Kind: m.Kind, What: m.Description,
		Reference: m.Reference, Amount: money(m.Amount, m.Currency), Mode: string(mode), By: m.By, m: m}
	if m.Fee != 0 {
		r.Fee = money(m.Fee, m.Currency)
	}
	return r
}

func movementColumns() []tables.ColumnRenderer[*MovementRow] {
	return []tables.ColumnRenderer[*MovementRow]{
		col("date", "Date", func(r *MovementRow) string { return r.Date }),
		tables.BadgeColumn[*MovementRow]("kind").Label("Kind").Colors(kindColors).Labels(kindLabels),
		col("what", "What", func(r *MovementRow) string { return r.What }).Weight("bold"),
		col("amount", "Amount", func(r *MovementRow) string { return r.Amount }),
		col("fee", "Fee kept", func(r *MovementRow) string { return r.Fee }).Toggleable(),
		col("by", "By", func(r *MovementRow) string { return r.By }).Toggleable(),
	}
}

// list returns movements of one kind of money; test money when nothing else
// is asked for and there is no real money yet.
func (s *Screens) list(ctx context.Context, owner, mode string, n, perPage int) ([]*MovementRow, int, error) {
	if perPage <= 0 {
		perPage = 25
	}
	m := payment.Mode(mode)
	if mode == "" {
		m = payment.ModeLive
	}
	list, total, err := s.cfg.Wallets.Movements(ctx, owner, m, perPage, (max(n, 1)-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 && mode == "" {
		return s.list(ctx, owner, string(payment.ModeTest), n, perPage)
	}
	rows := make([]*MovementRow, len(list))
	for i, x := range list {
		rows[i] = s.movementRow(x, m)
	}
	return rows, total, nil
}

func modeFilter() tables.FilterInterface {
	return tables.SelectFilter("mode").Label("Kind of money").Options(modeLabels)
}

func (s *Screens) movements() *filament.BaseResource[*MovementRow] {
	res := resource[*MovementRow](s, SlugMovements, "Wallet entry", "Money in and out", "arrows-right-left", 2, s.sees)
	res.RecordID(func(r *MovementRow) string { return r.ID }).Pagination(25).PerPageOptions(25, 50, 100)
	res.Table(func(t *tables.Table[*MovementRow]) *tables.Table[*MovementRow] {
		return t.Columns(append(movementColumns(), modeColumn[*MovementRow]())...).
			Filters(modeFilter()).
			Actions(tables.ViewAction[*MovementRow](), s.refund()).
			BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("Entry").Columns(3).Schema(
			infolists.TextEntry("what").Label("What"), infolists.TextEntry("date").Label("Date"),
			infolists.TextEntry("amount").Label("Amount"), infolists.TextEntry("fee").Label("Fee kept"),
			infolists.TextEntry("reference").Label("Reference"), infolists.TextEntry("by").Label("By"),
		))
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, n, perPage int, filters map[string]string) ([]*MovementRow, int, error) {
		owner := s.owner(ctx)
		if owner == "" {
			return nil, 0, nil
		}
		mode := filters["mode"]
		if modeLabels[mode] == "" {
			mode = ""
		}
		return s.list(ctx.GoContext(), owner, mode, n, perPage)
	})
	res.OnFind(func(ctx *filament.Context, id string) (*MovementRow, error) {
		owner := s.owner(ctx)
		mode, tx, ok := strings.Cut(id, "~")
		if owner == "" || !ok || modeLabels[mode] == "" {
			return nil, filament.ErrRecordNotFound
		}
		m, err := s.cfg.Wallets.Movement(ctx.GoContext(), owner, payment.Mode(mode), tx)
		if errors.Is(err, wallet.ErrNotFound) {
			return nil, filament.ErrRecordNotFound
		}
		if err != nil {
			return nil, err
		}
		return s.movementRow(*m, payment.Mode(mode)), nil
	})
	return res
}

func (s *Screens) refund() *tables.TableAction[*MovementRow] {
	return tables.Action[*MovementRow]("refund").Label("Refund").Icon("heroicon-arrow-uturn-left").Color("danger").
		Authorize(func(ctx context.Context, r *MovementRow) bool {
			return allow(s.edits)(ctx) && r.m.Kind == wallet.KindSale
		}).
		ModalHeading("Give the customer their money back").
		ModalDescription("It is taken from your wallet. Leave the amount empty to refund all that is left of the payment.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(
				forms.TextInput("amount").Label("Amount").Numeric().Placeholder("All of it"),
				forms.TextInput("reason").Label("Reason").MaxLength(200).Required())
		}).
		Handle(func(ctx context.Context, r *MovementRow, data map[string]any) error {
			n, err := amount("amount", data["amount"], r.m.Currency)
			if err != nil {
				return err
			}
			fc := filament.FromContext(ctx)
			_, err = s.cfg.Wallets.Refund(ctx, s.owner(fc), r.m.PaymentID, n, text(data["reason"]), s.userName(fc))
			return explain("amount", err)
		}).SuccessMessage("Refunded")
}

// ---- payouts ---------------------------------------------------------------------

// PayoutRow is a payout to an owner.
type PayoutRow struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	Amount    string `json:"amount"`
	Status    string `json:"status"`
	Reference string `json:"reference"`
	Note      string `json:"note"`
	By        string `json:"by"`
	Mode      string `json:"mode"`
}

func (s *Screens) payoutRow(p *payment.Payout) *PayoutRow {
	r := &PayoutRow{ID: p.ID, Date: p.CreatedAt.In(s.cfg.Location).Format(day), Amount: money(p.Amount, p.Currency), Status: statusLabel(p),
		Reference: p.GatewayRef, Note: p.FailureReason, By: p.ApprovedBy, Mode: string(p.Mode)}
	if p.ApprovedBy == "schedule" {
		r.By = "Schedule"
	}
	return r
}

func (s *Screens) payouts() *filament.BaseResource[*PayoutRow] {
	res := resource[*PayoutRow](s, SlugPayouts, "Payout", "Payouts to you", "paper-airplane", 3, s.sees)
	res.RecordID(func(r *PayoutRow) string { return r.ID }).Pagination(25).PerPageOptions(25, 50, 100)
	res.Table(func(t *tables.Table[*PayoutRow]) *tables.Table[*PayoutRow] {
		return t.Columns(
			col("date", "Asked for", func(r *PayoutRow) string { return r.Date }),
			col("amount", "Amount", func(r *PayoutRow) string { return r.Amount }).Weight("bold"),
			tables.BadgeColumn[*PayoutRow]("status").Label("Status").Colors(statusColors),
			col("reference", "Bank reference", func(r *PayoutRow) string { return r.Reference }),
			col("note", "Note", func(r *PayoutRow) string { return r.Note }),
			col("by", "Asked by", func(r *PayoutRow) string { return r.By }).Toggleable(),
			modeColumn[*PayoutRow](),
		).Filters(modeFilter()).BulkActions(tables.ExportBulkAction())
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, n, perPage int, filters map[string]string) ([]*PayoutRow, int, error) {
		owner := s.owner(ctx)
		if owner == "" {
			return nil, 0, nil
		}
		list, err := s.cfg.Wallets.Payouts(ctx.GoContext(), owner, payment.Mode(filters["mode"]), 0)
		if err != nil {
			return nil, 0, err
		}
		rows := make([]*PayoutRow, len(list))
		for i, p := range list {
			rows[i] = s.payoutRow(p)
		}
		return page(rows, n, perPage), len(rows), nil
	})
	return res
}
