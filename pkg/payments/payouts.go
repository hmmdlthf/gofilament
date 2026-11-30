package payments

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/payment"
)

// PayoutAccountRow is a payout account as the panel shows it (secret bank
// details masked).
type PayoutAccountRow struct {
	*payment.PayoutAccount
	GatewayName   string `json:"gateway_name"`
	DriverLabel   string `json:"driver_label"`
	StatusLabel   string `json:"status_label"`
	RecipientName string `json:"recipient_name"`
	Owner         string `json:"owner"`
	Requirements  string `json:"requirements"`
	DetailsText   string `json:"details_text"`
	OnboardingURL string `json:"onboarding_url"`
	Created       string `json:"created"`
	features      payment.Features
}

// PayoutRow is a payout as the panel shows it.
type PayoutRow struct {
	*payment.Payout
	GatewayName string `json:"gateway_name"`
	Money       string `json:"money"`
	FeeMoney    string `json:"fee_money"`
	StatusLabel string `json:"status_label"`
	Recipient   string `json:"recipient"`
	Created     string `json:"created"`
	Paid        string `json:"paid"`
	// Waiting says why nothing happens yet (an unapproved batch).
	Waiting  string `json:"waiting"`
	features payment.Features
}

// PayoutBatchRow is a payout batch as the panel shows it.
type PayoutBatchRow struct {
	*payment.PayoutBatch
	GatewayName string `json:"gateway_name"`
	StatusLabel string `json:"status_label"`
	Count       int    `json:"count"`
	Total       string `json:"total"`
	PaidTotal   string `json:"paid_total"`
	Progress    string `json:"progress"`
	Created     string `json:"created"`
}

// PayoutEventRow is one history entry of a payout, account or batch.
type PayoutEventRow struct {
	*payment.PayoutEvent
	Change string `json:"change"`
	At     string `json:"at"`
}

var payoutStatusColors = map[string]string{"pending": "warning", "processing": "info", "paid": "success",
	"failed": "danger", "canceled": "gray", "returned": "danger"}

var payoutStatusLabels = map[string]string{"pending": "Pending", "processing": "Processing", "paid": "Paid",
	"failed": "Failed", "canceled": "Canceled", "returned": "Returned"}

var accountStatusColors = map[string]string{"pending_onboarding": "warning", "pending_verification": "info",
	"active": "success", "restricted": "danger", "disabled": "gray"}

var accountStatusLabels = map[string]string{"pending_onboarding": "Onboarding", "pending_verification": "Verifying",
	"active": "Active", "restricted": "Restricted", "disabled": "Disabled"}

var batchStatusColors = map[string]string{"draft": "warning", "submitted": "success", "canceled": "gray"}

var batchStatusLabels = map[string]string{"draft": "Draft", "submitted": "Sent", "canceled": "Canceled"}

// actor names the signed-in user for the audit trail: their email when the
// user has one, else their id.
func actor(ctx context.Context) string {
	if fc := filament.FromContext(ctx); fc != nil && fc.User() != nil {
		if u, ok := fc.User().(interface{ GetEmail() string }); ok && u.GetEmail() != "" {
			return u.GetEmail()
		}
		return fc.User().GetAuthIdentifier()
	}
	return "unknown"
}

func payoutDrivers(m *payment.Manager) []*payment.Driver {
	var out []*payment.Driver
	for _, d := range m.Drivers() {
		if d.Features.Payouts {
			out = append(out, d)
		}
	}
	return out
}

func accountRow(m *payment.Manager, ctx context.Context, a *payment.PayoutAccount, names map[string]string) *PayoutAccountRow {
	row := &PayoutAccountRow{PayoutAccount: a, GatewayName: payment.Pick(names[a.GatewayID], a.GatewayID),
		StatusLabel: accountStatusLabels[string(a.Status)], RecipientName: payment.Pick(a.Recipient.Name, a.Recipient.Email, a.ID),
		Requirements: strings.Join(a.RequirementsDue, ", "), Created: a.CreatedAt.Local().Format(timeLayout)}
	if a.Recipient.OwnerType != "" || a.Recipient.OwnerID != "" {
		row.Owner = strings.Trim(a.Recipient.OwnerType+" "+a.Recipient.OwnerID, " ")
	}
	if d, ok := m.Registry().Driver(a.Driver); ok {
		row.DriverLabel, row.features = d.Label, d.Features
		var parts []string
		for _, f := range d.PayoutFields {
			if v := a.Details[f.Name]; v != "" {
				parts = append(parts, f.Label+": "+v)
			}
		}
		row.DetailsText = strings.Join(parts, "\n")
		if d.Features.PayoutOnboarding && (a.Status == payment.AccountOnboarding || a.Status == payment.AccountRestricted) {
			row.OnboardingURL = m.URLFor(ctx, a.TenantID, "payout-accounts/"+url.PathEscape(a.ID)+"/refresh")
		}
	}
	return row
}

func payoutRow(m *payment.Manager, p *payment.Payout, names, recipients map[string]string) *PayoutRow {
	row := &PayoutRow{Payout: p, GatewayName: payment.Pick(names[p.GatewayID], p.GatewayID),
		Money: payment.FormatMoney(p.Amount, p.Currency), StatusLabel: payoutStatusLabels[string(p.Status)],
		Recipient: payment.Pick(recipients[p.AccountID], p.AccountID), Created: p.CreatedAt.Local().Format(timeLayout)}
	if p.Fee != 0 {
		row.FeeMoney = payment.FormatMoney(p.Fee, p.Currency)
	}
	if !p.PaidAt.IsZero() {
		row.Paid = p.PaidAt.Local().Format(timeLayout)
	}
	if p.Status == payment.PayoutPending && p.SubmittedAt.IsZero() && p.BatchID != "" {
		row.Waiting = "In a batch waiting for approval"
	}
	if d, ok := m.Registry().Driver(p.Driver); ok {
		row.features = d.Features
	}
	return row
}

// recipientNames maps account ids to recipient names for a page of payouts.
func recipientNames(ctx context.Context, m *payment.Manager, list []*payment.Payout) map[string]string {
	out := map[string]string{}
	for _, p := range list {
		if _, ok := out[p.AccountID]; ok {
			continue
		}
		if a, err := m.PayoutAccount(ctx, p.AccountID); err == nil {
			out[p.AccountID] = payment.Pick(a.Recipient.Name, a.Recipient.Email, a.ID)
		}
	}
	return out
}

func payoutHistory(m *payment.Manager, o *options) filament.RelationManager {
	return filament.NewRelationManager[*PayoutEventRow]("history", "History").
		Icon("heroicon-clock").
		RecordID(func(e *PayoutEventRow) string { return e.ID }).
		Table(func(t *tables.Table[*PayoutEventRow]) *tables.Table[*PayoutEventRow] {
			return t.Columns(
				tables.TextColumn[*PayoutEventRow]("at").Label("When"),
				tables.TextColumn[*PayoutEventRow]("event").Label("Event"),
				tables.TextColumn[*PayoutEventRow]("change").Label("Status"),
				tables.TextColumn[*PayoutEventRow]("by").Label("By"),
				tables.TextColumn[*PayoutEventRow]("message").Label("Details"),
			)
		}).
		OnList(func(ctx *filament.Context, parentID, _, _, _ string, page, perPage int) ([]*PayoutEventRow, int, error) {
			evs, err := m.PayoutEvents(o.ctx(ctx.GoContext()), parentID)
			if err != nil {
				return nil, 0, err
			}
			word := func(s string) string {
				return payment.Pick(payoutStatusLabels[s], accountStatusLabels[s], batchStatusLabels[s], s)
			}
			rows := make([]*PayoutEventRow, 0, len(evs))
			for i := len(evs) - 1; i >= 0; i-- { // newest first
				e := evs[i]
				change := ""
				if e.To != "" && e.To != e.From {
					change = word(e.To)
					if e.From != "" {
						change = word(e.From) + " → " + change
					}
				}
				rows = append(rows, &PayoutEventRow{PayoutEvent: e, Change: change, At: e.CreatedAt.Local().Format("2006-01-02 15:04:05")})
			}
			return pageOf(rows, page, perPage), len(rows), nil
		})
}

// payoutGatewayOptions lists the scope's enabled gateways whose driver pays
// out.
func payoutGatewayOptions(m *payment.Manager, o *options) forms.OptionsFunc {
	return func(ctx context.Context) []forms.Option {
		gs, err := m.GatewayConfigs(o.ctx(ctx))
		if err != nil {
			return nil
		}
		var out []forms.Option
		for _, g := range gs {
			if d, ok := m.Registry().Driver(g.Driver); ok && d.Features.Payouts && g.Enabled {
				label := g.Name + " (" + d.Label + ")"
				if g.Mode != payment.ModeLive {
					label += " · test mode"
				}
				out = append(out, forms.Option{Value: g.ID, Label: label})
			}
		}
		return out
	}
}

// PayoutAccountsResource is the "Payout Accounts" resource.
func PayoutAccountsResource(m *payment.Manager, opts ...Option) *filament.BaseResource[*PayoutAccountRow] {
	o := newOptions(opts)
	res := filament.NewResource[*PayoutAccountRow]("payout-accounts").
		ModelName("Payout Account").
		PluralModelName("Payout Accounts").
		NavigationGroup(Group).
		NavigationIcon("heroicon-building-library").
		NavigationSort(95).
		RecordID(func(a *PayoutAccountRow) string { return a.ID }).
		CanCreate(func(*filament.Context) bool { return o.money && !o.all }).
		CanEdit(func(*filament.Context, *PayoutAccountRow) bool { return false }).
		CanDelete(func(*filament.Context, *PayoutAccountRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	res.Table(func(t *tables.Table[*PayoutAccountRow]) *tables.Table[*PayoutAccountRow] {
		cols := []tables.ColumnRenderer[*PayoutAccountRow]{
			tables.TextColumn[*PayoutAccountRow]("recipient_name").Label("Recipient").Weight("bold").Searchable(),
			tables.TextColumn[*PayoutAccountRow]("owner").Label("Owner"),
			tables.BadgeColumn[*PayoutAccountRow]("status").Label("Status").Colors(accountStatusColors).Labels(accountStatusLabels),
			tables.TextColumn[*PayoutAccountRow]("gateway_name").Label("Gateway"),
			tables.TextColumn[*PayoutAccountRow]("requirements").Label("Needs").ToggledHiddenByDefault(true),
			tables.BadgeColumn[*PayoutAccountRow]("mode").Label("Mode").Colors(map[string]string{"test": "warning", "live": "success"}),
			tables.TextColumn[*PayoutAccountRow]("created").Label("Opened").ToggledHiddenByDefault(true),
		}
		if o.all {
			cols = append(cols, tables.TextColumn[*PayoutAccountRow]("tenant_id").Label("Tenant"))
		}
		return t.Columns(cols...).Filters(
			tables.SelectFilter("status").Label("Status").Options(accountStatusLabels),
			tables.SelectFilter("mode").Label("Mode").Options(map[string]string{"test": "Test", "live": "Live"}),
		).Actions(
			tables.ViewAction[*PayoutAccountRow](),
			tables.Action[*PayoutAccountRow]("onboarding_link").Label("Onboarding link").Icon("heroicon-link").
				Visible(func(a *PayoutAccountRow) bool { return a.OnboardingURL != "" }).
				URL(func(a *PayoutAccountRow) string { return a.OnboardingURL }),
			tables.Action[*PayoutAccountRow]("sync").Label("Sync with gateway").Icon("heroicon-arrow-path").
				Visible(func(a *PayoutAccountRow) bool {
					return a.features.PayoutOnboarding && a.Status != payment.AccountDisabled
				}).
				Handle(func(ctx context.Context, a *PayoutAccountRow, _ map[string]any) error {
					_, err := m.SyncPayoutAccount(o.ctx(ctx), a.ID)
					return trimErr(err)
				}).SuccessMessage("Synced"),
			tables.Action[*PayoutAccountRow]("disable").Label("Disable").Icon("heroicon-no-symbol").Color("danger").
				Visible(func(a *PayoutAccountRow) bool { return o.money && a.Status != payment.AccountDisabled }).
				ModalHeading("Disable payouts to this account").
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(forms.Textarea("reason").Label("Why").Required())
				}).
				Handle(func(ctx context.Context, a *PayoutAccountRow, data map[string]any) error {
					_, err := m.DisablePayoutAccount(o.ctx(ctx), a.ID, strOf(data["reason"])+" ("+actor(ctx)+")")
					return trimErr(err)
				}).SuccessMessage("Disabled"),
			tables.Action[*PayoutAccountRow]("enable").Label("Enable").Icon("heroicon-check-circle").
				Visible(func(a *PayoutAccountRow) bool { return o.money && a.Status == payment.AccountDisabled }).
				RequiresConfirmation().
				Handle(func(ctx context.Context, a *PayoutAccountRow, _ map[string]any) error {
					_, err := m.EnablePayoutAccount(o.ctx(ctx), a.ID)
					return trimErr(err)
				}).SuccessMessage("Enabled"),
		)
	})

	res.Form(func(f *forms.Form) *forms.Form {
		drivers := map[string]string{}
		var sections []forms.Component
		for _, d := range payoutDrivers(m) {
			drivers[d.Name] = d.Label
			if len(d.PayoutFields) == 0 {
				continue
			}
			var fields []forms.Component
			for _, fd := range d.PayoutFields {
				name := d.Name + "__" + fd.Name
				switch fd.Type {
				case payment.FieldSelect:
					s := forms.Select(name).Label(fd.Label).Options(fd.Options)
					if fd.Default != "" {
						s.Default(fd.Default)
					}
					fields = append(fields, s.Required(fd.Required))
				case payment.FieldTextarea:
					ta := forms.Textarea(name).Label(fd.Label).Required(fd.Required)
					ta.HelperText(fd.Help)
					fields = append(fields, ta)
				case payment.FieldSecret:
					fields = append(fields, forms.TextInput(name).Label(fd.Label).Password().Required(fd.Required).HelperText(fd.Help))
				default:
					fields = append(fields, forms.TextInput(name).Label(fd.Label).Required(fd.Required).HelperText(fd.Help))
				}
			}
			sections = append(sections, forms.Section(d.Label+" details").Columns(2).VisibleWhen("driver", d.Name).Schema(fields...))
		}
		driverSelect := forms.Select("driver").Label("Pay out by").Options(drivers).Required()
		driverSelect.HelperText("Stripe and PayPal accounts are usually opened by your app when a partner signs up; use this for bank details and one-offs.")
		schema := []forms.Component{
			forms.Section("Payout account").Columns(2).Schema(
				driverSelect,
				forms.Select("gateway_id").Label("Gateway").OptionsUsing(payoutGatewayOptions(m, o)).Required(),
			),
			forms.Section("Recipient").Columns(2).Schema(
				forms.TextInput("recipient__name").Label("Name").Required(),
				forms.TextInput("recipient__email").Label("Email").Email(),
				forms.TextInput("recipient__country").Label("Country").HelperText("ISO code, e.g. GB. Stripe needs it."),
				forms.TextInput("recipient__currency").Label("Currency"),
				forms.TextInput("recipient__owner_type").Label("Owner type").HelperText("Your record this account pays, e.g. partner."),
				forms.TextInput("recipient__owner_id").Label("Owner ID"),
			),
		}
		return f.Schema(append(schema, sections...)...)
	})
	res.Infolist(func(i *infolists.Infolist) *infolists.Infolist {
		return i.Schema(
			infolists.Section("Payout account").Columns(3).Schema(
				infolists.TextEntry("recipient_name").Label("Recipient").Weight("bold"),
				infolists.BadgeEntry("status").Colors(accountStatusColors),
				infolists.TextEntry("gateway_name").Label("Gateway"),
				infolists.TextEntry("owner").Label("Owner"),
				infolists.TextEntry("mode").Label("Mode"),
				infolists.TextEntry("gateway_ref").Label("Gateway account").Copyable(),
				infolists.TextEntry("requirements").Label("The gateway still needs"),
				infolists.TextEntry("status_reason").Label("Reason"),
				infolists.TextEntry("onboarding_url").Label("Onboarding link (send it to the recipient)").Copyable(),
			),
			infolists.Section("Details").Schema(
				infolists.TextEntry("details_text").Label("Details"),
			),
		)
	})
	res.Relations(payoutHistory(m, o))

	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*PayoutAccountRow, int, error) {
		gctx := o.ctx(ctx.GoContext())
		list, n, err := m.PayoutAccounts(gctx, payment.PayoutAccountQuery{Search: search, Status: payment.AccountStatus(filters["status"]),
			Mode: payment.Mode(filters["mode"]), Page: page, PerPage: perPage})
		if err != nil {
			return nil, 0, err
		}
		names := gatewayNames(gctx, m)
		rows := make([]*PayoutAccountRow, len(list))
		for i, a := range list {
			rows[i] = accountRow(m, gctx, a, names)
		}
		return rows, n, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*PayoutAccountRow, error) {
		gctx := o.ctx(ctx.GoContext())
		a, err := m.PayoutAccount(gctx, id)
		if err != nil {
			return nil, fmt.Errorf("record not found")
		}
		return accountRow(m, gctx, a, gatewayNames(gctx, m)), nil
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		gctx := o.ctx(ctx.GoContext())
		driver, gw := strOf(data["driver"]), strOf(data["gateway_id"])
		g, err := m.GatewayConfig(gctx, gw)
		if err != nil {
			return fieldError("gateway_id", errors.New("choose a gateway"))
		}
		if g.Driver != driver {
			return fieldError("gateway_id", fmt.Errorf("%s doesn't use the driver chosen above", g.Name))
		}
		details := map[string]string{}
		for k, v := range data {
			if name, ok := strings.CutPrefix(k, driver+"__"); ok {
				details[name] = strOf(v)
			}
		}
		_, err = m.CreatePayoutAccount(gctx, gw, payment.PayoutAccountRequest{
			Recipient: payment.Recipient{Name: strOf(data["recipient__name"]), Email: strOf(data["recipient__email"]),
				Country: strOf(data["recipient__country"]), Currency: strOf(data["recipient__currency"]),
				OwnerType: strOf(data["recipient__owner_type"]), OwnerID: strOf(data["recipient__owner_id"])},
			Details: details, Data: map[string]string{"created_by": actor(ctx.GoContext())}})
		if err != nil {
			return fieldError("driver", err)
		}
		return nil
	})
	res.NavigationBadge(func(ctx *filament.Context) string {
		_, n, err := m.PayoutAccounts(o.ctx(ctx.GoContext()), payment.PayoutAccountQuery{Status: payment.AccountRestricted, PerPage: 1})
		if err != nil || n == 0 {
			return ""
		}
		return fmt.Sprint(n) // need attention
	})
	return res
}

// PayoutsResource is the "Payouts" resource.
func PayoutsResource(m *payment.Manager, opts ...Option) *filament.BaseResource[*PayoutRow] {
	o := newOptions(opts)
	res := filament.NewResource[*PayoutRow]("payouts").
		ModelName("Payout").
		PluralModelName("Payouts").
		NavigationGroup(Group).
		NavigationIcon("heroicon-paper-airplane").
		NavigationSort(96).
		RecordID(func(p *PayoutRow) string { return p.ID }).
		CanCreate(func(*filament.Context) bool { return o.money && !o.all }).
		CanEdit(func(*filament.Context, *PayoutRow) bool { return false }).
		CanDelete(func(*filament.Context, *PayoutRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	// settled by hand: manual drivers, once the payout was sent (a draft
	// batch's payouts wait for the batch's approval)
	manual := func(p *PayoutRow) bool { return o.money && p.features.ManualPayouts && !p.SubmittedAt.IsZero() }
	res.Table(func(t *tables.Table[*PayoutRow]) *tables.Table[*PayoutRow] {
		cols := []tables.ColumnRenderer[*PayoutRow]{
			tables.TextColumn[*PayoutRow]("recipient").Label("Recipient").Weight("bold"),
			tables.TextColumn[*PayoutRow]("money").Label("Amount"),
			tables.BadgeColumn[*PayoutRow]("status").Label("Status").Colors(payoutStatusColors).Labels(payoutStatusLabels),
			tables.TextColumn[*PayoutRow]("reference").Label("Reference").Searchable(),
			tables.TextColumn[*PayoutRow]("gateway_name").Label("Gateway"),
			tables.TextColumn[*PayoutRow]("waiting").Label("Note").ToggledHiddenByDefault(true),
			tables.TextColumn[*PayoutRow]("created").Label("Created"),
			tables.TextColumn[*PayoutRow]("paid").Label("Paid").ToggledHiddenByDefault(true),
			tables.TextColumn[*PayoutRow]("approved_by").Label("Approved by").ToggledHiddenByDefault(true),
			tables.BadgeColumn[*PayoutRow]("mode").Label("Mode").Colors(map[string]string{"test": "warning", "live": "success"}).ToggledHiddenByDefault(true),
		}
		if o.all {
			cols = append(cols, tables.TextColumn[*PayoutRow]("tenant_id").Label("Tenant"))
		}
		return t.Columns(cols...).Filters(
			tables.SelectFilter("status").Label("Status").Options(payoutStatusLabels),
			tables.SelectFilter("mode").Label("Mode").Options(map[string]string{"test": "Test", "live": "Live"}),
		).Actions(
			tables.ViewAction[*PayoutRow](),
			tables.Action[*PayoutRow]("mark_paid").Label("Mark paid").Icon("heroicon-check-circle").Color("success").
				Visible(func(p *PayoutRow) bool {
					return manual(p) && (p.Status == payment.PayoutPending || p.Status == payment.PayoutProcessing)
				}).
				ModalHeading("Mark the transfer as made").
				ModalDescription("Only after the money was sent. Your name is recorded.").
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(forms.TextInput("reference").Label("Bank or cheque reference").Required())
				}).
				Handle(func(ctx context.Context, p *PayoutRow, data map[string]any) error {
					_, err := m.MarkPayoutPaid(o.ctx(ctx), p.ID, strOf(data["reference"]), actor(ctx))
					return trimErr(err)
				}).SuccessMessage("Marked paid"),
			tables.Action[*PayoutRow]("mark_failed").Label("Mark failed").Icon("heroicon-x-circle").Color("danger").
				Visible(func(p *PayoutRow) bool {
					return manual(p) && (p.Status == payment.PayoutPending || p.Status == payment.PayoutProcessing)
				}).
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(forms.Textarea("reason").Label("What went wrong").Required())
				}).
				Handle(func(ctx context.Context, p *PayoutRow, data map[string]any) error {
					_, err := m.MarkPayoutFailed(o.ctx(ctx), p.ID, strOf(data["reason"]), actor(ctx))
					return trimErr(err)
				}).SuccessMessage("Marked failed"),
			tables.Action[*PayoutRow]("mark_returned").Label("Mark returned").Icon("heroicon-arrow-uturn-left").Color("danger").
				Visible(func(p *PayoutRow) bool { return manual(p) && p.Status == payment.PayoutPaid }).
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(forms.Textarea("reason").Label("Why it came back").Required())
				}).
				Handle(func(ctx context.Context, p *PayoutRow, data map[string]any) error {
					_, err := m.MarkPayoutReturned(o.ctx(ctx), p.ID, strOf(data["reason"]), actor(ctx))
					return trimErr(err)
				}).SuccessMessage("Marked returned"),
			tables.Action[*PayoutRow]("retry").Label("Retry").Icon("heroicon-arrow-path").Color("primary").
				Visible(func(p *PayoutRow) bool {
					return o.money && (p.Status == payment.PayoutFailed || (p.Status == payment.PayoutPending && p.LastError != ""))
				}).
				RequiresConfirmation().ModalDescription("Send the payout again.").
				Handle(func(ctx context.Context, p *PayoutRow, _ map[string]any) error {
					_, err := m.RetryPayout(o.ctx(ctx), p.ID, actor(ctx))
					return trimErr(err)
				}).SuccessMessage("Sent again"),
			tables.Action[*PayoutRow]("sync").Label("Sync with gateway").Icon("heroicon-arrow-path").
				Visible(func(p *PayoutRow) bool {
					return !p.features.ManualPayouts && (p.Status == payment.PayoutProcessing || p.Status == payment.PayoutPaid ||
						(p.Status == payment.PayoutPending && !p.SubmittedAt.IsZero()))
				}).
				Handle(func(ctx context.Context, p *PayoutRow, _ map[string]any) error {
					_, err := m.SyncPayout(o.ctx(ctx), p.ID)
					return trimErr(err)
				}).SuccessMessage("Synced"),
			tables.Action[*PayoutRow]("cancel").Label("Cancel").Icon("heroicon-no-symbol").Color("danger").
				Visible(func(p *PayoutRow) bool {
					return o.money && (p.Status == payment.PayoutPending || p.Status == payment.PayoutProcessing)
				}).
				RequiresConfirmation().ModalDescription("Stop this payout. Gateways only cancel payouts they haven't paid yet.").
				Handle(func(ctx context.Context, p *PayoutRow, _ map[string]any) error {
					_, err := m.CancelPayout(o.ctx(ctx), p.ID, actor(ctx))
					return trimErr(err)
				}).SuccessMessage("Canceled"),
		)
	})

	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Section("Send a payout").Columns(2).Schema(
			forms.Select("account_id").Label("To").Required().OptionsUsing(func(ctx context.Context) []forms.Option {
				list, _, err := m.PayoutAccounts(o.ctx(ctx), payment.PayoutAccountQuery{Status: payment.AccountActive, PerPage: 500})
				if err != nil {
					return nil
				}
				out := make([]forms.Option, 0, len(list))
				for _, a := range list {
					out = append(out, forms.Option{Value: a.ID, Label: payment.Pick(a.Recipient.Name, a.Recipient.Email, a.ID),
						Description: a.Driver + " · " + string(a.Mode)})
				}
				sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
				return out
			}),
			forms.TextInput("amount").Label("Amount").Required().HelperText("For example 125.50"),
			forms.TextInput("currency").Label("Currency").Required().Default("USD"),
			forms.TextInput("reference").Label("Reference").HelperText("Shown in the payout list, e.g. March commission."),
			forms.TextInput("key").Label("Idempotency key").
				HelperText("Optional. A second payout with the same key is refused, e.g. statement:2026-03:partner-42."),
			forms.Textarea("description").Label("Note to the recipient"),
		))
	})
	res.Infolist(func(i *infolists.Infolist) *infolists.Infolist {
		return i.Schema(
			infolists.Section("Payout").Columns(3).Schema(
				infolists.TextEntry("money").Label("Amount").Weight("bold"),
				infolists.BadgeEntry("status").Colors(payoutStatusColors),
				infolists.TextEntry("recipient").Label("Recipient"),
				infolists.TextEntry("reference").Label("Reference"),
				infolists.TextEntry("gateway_name").Label("Gateway"),
				infolists.TextEntry("fee_money").Label("Gateway fee"),
				infolists.TextEntry("approved_by").Label("Approved by"),
				infolists.TextEntry("created").Label("Created"),
				infolists.TextEntry("paid").Label("Paid"),
				infolists.TextEntry("failure_reason").Label("Failure"),
				infolists.TextEntry("last_error").Label("Last send error"),
				infolists.TextEntry("waiting").Label("Waiting"),
				infolists.TextEntry("attempts").Label("Attempts"),
			),
			infolists.Section("Reference").Columns(3).Schema(
				infolists.TextEntry("id").Label("Payout ID").Copyable(),
				infolists.TextEntry("key").Label("Idempotency key").Copyable(),
				infolists.TextEntry("gateway_ref").Label("Gateway reference").Copyable(),
			),
		)
	})
	res.Relations(payoutHistory(m, o))

	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*PayoutRow, int, error) {
		gctx := o.ctx(ctx.GoContext())
		list, n, err := m.Payouts(gctx, payment.PayoutQuery{Search: search, Status: payment.PayoutStatus(filters["status"]),
			Mode: payment.Mode(filters["mode"]), Page: page, PerPage: perPage})
		if err != nil {
			return nil, 0, err
		}
		names, recips := gatewayNames(gctx, m), recipientNames(gctx, m, list)
		rows := make([]*PayoutRow, len(list))
		for i, p := range list {
			rows[i] = payoutRow(m, p, names, recips)
		}
		return rows, n, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*PayoutRow, error) {
		gctx := o.ctx(ctx.GoContext())
		p, err := m.Payout(gctx, id)
		if err != nil {
			return nil, fmt.Errorf("record not found")
		}
		return payoutRow(m, p, gatewayNames(gctx, m), recipientNames(gctx, m, []*payment.Payout{p})), nil
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		gctx := o.ctx(ctx.GoContext())
		cur := strings.ToUpper(strOf(data["currency"]))
		amount, err := payment.ParseDecimal(strOf(data["amount"]), cur)
		if err != nil || amount <= 0 {
			return fieldError("amount", errors.New("enter an amount, e.g. 125.50"))
		}
		_, err = m.SendPayout(gctx, payment.PayoutRequest{AccountID: strOf(data["account_id"]), Amount: amount, Currency: cur,
			Key: strOf(data["key"]), Reference: strOf(data["reference"]), Description: strOf(data["description"]),
			ApprovedBy: actor(ctx.GoContext())})
		switch {
		case err == nil:
			return nil
		case errors.Is(err, payment.ErrPayoutKeyConflict):
			return fieldError("key", err)
		case errors.Is(err, payment.ErrPayoutLimit):
			return fieldError("amount", err)
		}
		return fieldError("account_id", err)
	})
	res.NavigationBadge(func(ctx *filament.Context) string {
		_, n, err := m.Payouts(o.ctx(ctx.GoContext()), payment.PayoutQuery{Status: payment.PayoutFailed, PerPage: 1})
		if err != nil || n == 0 {
			return ""
		}
		return fmt.Sprint(n) // failed
	})
	return res
}

// PayoutBatchesResource is the "Payout Batches" resource: review a batch
// your app prepared (CreatePayoutBatch), then send or cancel it.
func PayoutBatchesResource(m *payment.Manager, opts ...Option) *filament.BaseResource[*PayoutBatchRow] {
	o := newOptions(opts)
	res := filament.NewResource[*PayoutBatchRow]("payout-batches").
		ModelName("Payout Batch").
		PluralModelName("Payout Batches").
		NavigationGroup(Group).
		NavigationIcon("heroicon-queue-list").
		NavigationSort(97).
		RecordID(func(b *PayoutBatchRow) string { return b.ID }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, *PayoutBatchRow) bool { return false }).
		CanDelete(func(*filament.Context, *PayoutBatchRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	row := func(ctx context.Context, b *payment.PayoutBatch, names map[string]string) *PayoutBatchRow {
		r := &PayoutBatchRow{PayoutBatch: b, GatewayName: payment.Pick(names[b.GatewayID], b.GatewayID),
			StatusLabel: batchStatusLabels[string(b.Status)], Created: b.CreatedAt.Local().Format(timeLayout)}
		if s, _, err := m.PayoutBatchSummary(ctx, b.ID); err == nil {
			r.Count = s.Count
			r.Total, r.PaidTotal = moneyList(s.Totals), moneyList(s.Paid)
			var parts []string
			for _, st := range []payment.PayoutStatus{payment.PayoutPaid, payment.PayoutProcessing, payment.PayoutPending,
				payment.PayoutFailed, payment.PayoutReturned, payment.PayoutCanceled} {
				if n := s.ByStatus[st]; n > 0 {
					parts = append(parts, fmt.Sprintf("%d %s", n, strings.ToLower(payoutStatusLabels[string(st)])))
				}
			}
			r.Progress = strings.Join(parts, ", ")
		}
		return r
	}
	res.Table(func(t *tables.Table[*PayoutBatchRow]) *tables.Table[*PayoutBatchRow] {
		return t.Columns(
			tables.TextColumn[*PayoutBatchRow]("note").Label("Batch").Weight("bold"),
			tables.BadgeColumn[*PayoutBatchRow]("status").Label("Status").Colors(batchStatusColors).Labels(batchStatusLabels),
			tables.TextColumn[*PayoutBatchRow]("count").Label("Payouts"),
			tables.TextColumn[*PayoutBatchRow]("total").Label("Total"),
			tables.TextColumn[*PayoutBatchRow]("progress").Label("Progress"),
			tables.TextColumn[*PayoutBatchRow]("gateway_name").Label("Gateway"),
			tables.TextColumn[*PayoutBatchRow]("created_by").Label("Prepared by").ToggledHiddenByDefault(true),
			tables.TextColumn[*PayoutBatchRow]("approved_by").Label("Approved by").ToggledHiddenByDefault(true),
			tables.TextColumn[*PayoutBatchRow]("created").Label("Created"),
		).Filters(
			tables.SelectFilter("status").Label("Status").Options(batchStatusLabels),
		).Actions(
			tables.ViewAction[*PayoutBatchRow](),
			tables.Action[*PayoutBatchRow]("send").Label("Approve and send").Icon("heroicon-paper-airplane").Color("success").
				Visible(func(b *PayoutBatchRow) bool { return o.money && b.Status == payment.BatchDraft }).
				RequiresConfirmation().ModalDescription("Send every payout in this batch. Your name is recorded as the approver.").
				Handle(func(ctx context.Context, b *PayoutBatchRow, _ map[string]any) error {
					_, err := m.SendPayoutBatch(o.ctx(ctx), b.ID, actor(ctx))
					return trimErr(err)
				}).SuccessMessage("Batch sent"),
			tables.Action[*PayoutBatchRow]("cancel").Label("Cancel").Icon("heroicon-x-circle").Color("danger").
				Visible(func(b *PayoutBatchRow) bool { return o.money && b.Status == payment.BatchDraft }).
				RequiresConfirmation().ModalDescription("Cancel the batch and its payouts. Nothing was sent yet.").
				Handle(func(ctx context.Context, b *PayoutBatchRow, _ map[string]any) error {
					_, err := m.CancelPayoutBatch(o.ctx(ctx), b.ID, actor(ctx))
					return trimErr(err)
				}).SuccessMessage("Batch canceled"),
		)
	})
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Section("Batch").Columns(2).Schema(
			forms.TextInput("note").Label("Batch").Disabled(),
			forms.TextInput("status_label").Label("Status").Disabled(),
		))
	})
	res.Infolist(func(i *infolists.Infolist) *infolists.Infolist {
		return i.Schema(infolists.Section("Batch").Columns(3).Schema(
			infolists.TextEntry("note").Label("Batch").Weight("bold"),
			infolists.BadgeEntry("status").Colors(batchStatusColors),
			infolists.TextEntry("gateway_name").Label("Gateway"),
			infolists.TextEntry("count").Label("Payouts"),
			infolists.TextEntry("total").Label("Total"),
			infolists.TextEntry("paid_total").Label("Paid so far"),
			infolists.TextEntry("progress").Label("Progress"),
			infolists.TextEntry("created_by").Label("Prepared by"),
			infolists.TextEntry("approved_by").Label("Approved by"),
		))
	})
	items := filament.NewRelationManager[*PayoutRow]("payouts", "Payouts").
		Icon("heroicon-paper-airplane").
		RecordID(func(p *PayoutRow) string { return p.ID }).
		Table(func(t *tables.Table[*PayoutRow]) *tables.Table[*PayoutRow] {
			return t.Columns(
				tables.TextColumn[*PayoutRow]("recipient").Label("Recipient"),
				tables.TextColumn[*PayoutRow]("money").Label("Amount"),
				tables.BadgeColumn[*PayoutRow]("status").Label("Status").Colors(payoutStatusColors).Labels(payoutStatusLabels),
				tables.TextColumn[*PayoutRow]("reference").Label("Reference"),
				tables.TextColumn[*PayoutRow]("failure_reason").Label("Failure"),
			)
		}).
		OnList(func(ctx *filament.Context, parentID, _, _, _ string, page, perPage int) ([]*PayoutRow, int, error) {
			gctx := o.ctx(ctx.GoContext())
			list, n, err := m.Payouts(gctx, payment.PayoutQuery{BatchID: parentID, Page: page, PerPage: perPage})
			if err != nil {
				return nil, 0, err
			}
			names, recips := gatewayNames(gctx, m), recipientNames(gctx, m, list)
			rows := make([]*PayoutRow, len(list))
			for i, p := range list {
				rows[i] = payoutRow(m, p, names, recips)
			}
			return rows, n, nil
		})
	res.Relations(items, payoutHistory(m, o))
	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, filters map[string]string) ([]*PayoutBatchRow, int, error) {
		gctx := o.ctx(ctx.GoContext())
		list, n, err := m.PayoutBatches(gctx, payment.PayoutBatchQuery{Status: payment.BatchStatus(filters["status"]), Page: page, PerPage: perPage})
		if err != nil {
			return nil, 0, err
		}
		names := gatewayNames(gctx, m)
		rows := make([]*PayoutBatchRow, len(list))
		for i, b := range list {
			rows[i] = row(gctx, b, names)
		}
		return rows, n, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*PayoutBatchRow, error) {
		gctx := o.ctx(ctx.GoContext())
		b, err := m.PayoutBatch(gctx, id)
		if err != nil {
			return nil, fmt.Errorf("record not found")
		}
		return row(gctx, b, gatewayNames(gctx, m)), nil
	})
	res.NavigationBadge(func(ctx *filament.Context) string {
		_, n, err := m.PayoutBatches(o.ctx(ctx.GoContext()), payment.PayoutBatchQuery{Status: payment.BatchDraft, PerPage: 1})
		if err != nil || n == 0 {
			return ""
		}
		return fmt.Sprint(n) // waiting for approval
	})
	return res
}

func moneyList(by map[string]int64) string {
	curs := make([]string, 0, len(by))
	for c := range by {
		curs = append(curs, c)
	}
	sort.Strings(curs)
	parts := make([]string, 0, len(curs))
	for _, c := range curs {
		parts = append(parts, payment.FormatMoney(by[c], c))
	}
	return strings.Join(parts, ", ")
}
