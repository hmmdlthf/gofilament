package wallets

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/wallet"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

var accessLabels = map[string]string{"default": "As the rules say", "on": "On", "off": "Off"}

func (s *Screens) allRows(ctx *filament.Context) ([]*WalletRow, error) {
	if !s.manages(ctx) {
		return nil, nil
	}
	gc := ctx.GoContext()
	names := s.names(gc)
	owners, err := s.cfg.Wallets.Owners(gc)
	if err != nil {
		return nil, err
	}
	var rows []*WalletRow
	add := func(x *wallet.Wallet, b wallet.Balance) error {
		set := owners[x.Owner]
		t, err := s.cfg.Wallets.Terms(gc, x.Owner)
		if err != nil {
			return err
		}
		r := s.row(gc, x, b, t)
		r.Name, r.Access = payment.Pick(names[x.Owner], x.Owner), payment.Pick(string(set.Access), "default")
		if set.Schedule != "" {
			r.Schedule = scheduleValue(set.Schedule, set.Weekday)
		}
		if set.HoldDays != nil {
			r.HoldDays = strconv.Itoa(*set.HoldDays)
		}
		if set.FeePercent != nil {
			r.FeePercent = num(*set.FeePercent)
		}
		if set.FeeFixed != nil {
			r.FeeFixed = num(*set.FeeFixed)
		}
		rows = append(rows, r)
		return nil
	}
	seen := map[string]bool{}
	for _, mode := range []payment.Mode{payment.ModeLive, payment.ModeTest} {
		all, err := s.cfg.Wallets.All(gc, mode)
		if err != nil {
			return nil, err
		}
		for _, x := range all {
			seen[x.Owner] = true
			for _, b := range x.Balances {
				if err := add(x, b); err != nil {
					return nil, err
				}
			}
		}
	}
	for id := range owners { // set up, but no money yet
		if !seen[id] {
			if err := add(&wallet.Wallet{Owner: id, Mode: s.startMode(gc, id)}, wallet.Balance{Currency: s.cfg.Currency}); err != nil {
				return nil, err
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b *WalletRow) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return rows, nil
}

func (s *Screens) wallets() *filament.BaseResource[*WalletRow] {
	res := resource[*WalletRow](s, SlugWallets, "Wallet", "Wallets", "wallet", 10, s.manages)
	res.RecordID(func(r *WalletRow) string { return r.ID }).Pagination(50).PerPageOptions(25, 50, 100, 200).
		CanCreate(s.manages).CanEdit(func(ctx *filament.Context, _ *WalletRow) bool { return s.manages(ctx) })
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Grid(2).Schema(
			forms.Select("owner").Label("Who").Required().Searchable().HiddenOnEdit().OptionsUsing(func(ctx context.Context) []forms.Option {
				if !allow(s.manages)(ctx) {
					return nil
				}
				var out []forms.Option
				for id, name := range s.names(ctx) {
					out = append(out, forms.Option{Value: id, Label: name})
				}
				slices.SortFunc(out, func(a, b forms.Option) int { return strings.Compare(a.Label, b.Label) })
				return out
			}),
			forms.Select("access").Label("Wallet").Required().Default("on").Options(accessLabels),
			hint(forms.Select("schedule").Label("Send the money").OptionList(scheduleOptions()...), "Empty: as the rules say. They can change it themselves."),
			forms.TextInput("hold_days").Label("Days on hold").Numeric().HelperText("Empty: as the rules say."),
			forms.TextInput("fee_percent").Label("Fee kept, percent").Numeric().HelperText("Empty: as the rules say."),
			forms.TextInput("fee_fixed").Label("Fee kept, per sale").Numeric().HelperText("Empty: as the rules say."),
		))
	})
	res.Table(func(t *tables.Table[*WalletRow]) *tables.Table[*WalletRow] {
		return t.Columns(
			col("name", "Who", func(r *WalletRow) string { return r.Name }).Weight("bold").Searchable(),
			col("available", "Can be sent", func(r *WalletRow) string { return r.Available }),
			col("held", "On hold", func(r *WalletRow) string { return r.Held }),
			col("on_the_way", "On its way", func(r *WalletRow) string { return r.OnTheWay }),
			col("paid_to", "Paid to", func(r *WalletRow) string { return r.PaidTo }),
			col("when", "When", func(r *WalletRow) string { return r.When }).Toggleable(),
			tables.BadgeColumn[*WalletRow]("wallet").Label("Wallet").Colors(map[string]string{"On": "success", "Off": "gray"}),
			modeColumn[*WalletRow](),
		).
			Filters(modeFilter(), tables.SelectFilter("show").Label("Show").Options(map[string]string{"available": "Money to send", "minus": "Below zero", "no_bank": "No bank details"})).
			HeaderActions(s.runNow()).
			Actions(tables.ViewAction[*WalletRow](), tables.EditAction[*WalletRow](), s.withdraw("Pay out now", s.manages), s.adjust()).
			BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("Wallet").Columns(3).Schema(
			infolists.TextEntry("name").Label("Who"), infolists.TextEntry("available").Label("Can be sent"),
			infolists.TextEntry("held").Label("On hold"), infolists.TextEntry("on_the_way").Label("On its way"),
			infolists.TextEntry("paid_to").Label("Paid to"), infolists.TextEntry("when").Label("When"),
			infolists.TextEntry("wallet").Label("Wallet"),
		))
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*WalletRow, int, error) {
		rows, err := s.allRows(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		rows = slices.DeleteFunc(rows, func(r *WalletRow) bool {
			return (search != "" && !strings.Contains(strings.ToLower(r.Name), search)) || (filters["mode"] != "" && filters["mode"] != r.Mode) ||
				(filters["show"] == "available" && r.balance.Available <= 0) || (filters["show"] == "minus" && r.balance.Total >= 0) ||
				(filters["show"] == "no_bank" && r.PaidTo != "No bank details yet")
		})
		return page(rows, n, perPage), len(rows), nil
	})
	find := func(ctx *filament.Context, id string) (*WalletRow, error) {
		rows, err := s.allRows(ctx)
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(rows, func(r *WalletRow) bool { return r.ID == id }); i >= 0 {
			return rows[i], nil
		}
		return nil, filament.ErrRecordNotFound
	}
	res.OnFind(find)
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		owner := text(data["owner"])
		if _, ok := s.names(ctx.GoContext())[owner]; !ok {
			return invalid("owner", "Choose who it is for.")
		}
		return s.saveOwner(ctx, owner, data)
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		r, err := find(ctx, id)
		if err != nil {
			return err
		}
		return s.saveOwner(ctx, r.Owner, data)
	})
	res.Relations(s.history())
	return res
}

func (s *Screens) saveOwner(ctx *filament.Context, owner string, data map[string]any) error {
	if !s.manages(ctx) {
		return filament.ErrForbidden
	}
	return explain("access", s.cfg.Wallets.UpdateOwner(ctx.GoContext(), owner, func(o *wallet.OwnerSettings) error {
		if v, ok := data["access"]; ok {
			o.Access = wallet.Access(text(v))
			if o.Access == "default" {
				o.Access = wallet.AccessDefault
			}
		}
		if v, ok := data["schedule"]; ok {
			o.Schedule, o.Weekday = "", 0
			if text(v) != "" {
				var err error
				if o.Schedule, o.Weekday, err = parseSchedule("schedule", text(v)); err != nil {
					return err
				}
			}
		}
		if v, ok := data["hold_days"]; ok {
			n, given, err := whole("hold_days", v)
			if err != nil {
				return err
			}
			o.HoldDays = nil
			if given {
				o.HoldDays = &n
			}
		}
		for name, to := range map[string]**float64{"fee_percent": &o.FeePercent, "fee_fixed": &o.FeeFixed} {
			v, ok := data[name]
			if !ok {
				continue
			}
			n, given, err := number(name, v)
			if err != nil {
				return err
			}
			*to = nil
			if given {
				*to = &n
			}
		}
		return nil
	}))
}

func (s *Screens) history() filament.RelationManager {
	rm := filament.NewRelationManager[*MovementRow]("movements", "Money in and out")
	rm.Icon("heroicon-arrows-right-left").RecordID(func(r *MovementRow) string { return r.ID })
	rm.Table(func(t *tables.Table[*MovementRow]) *tables.Table[*MovementRow] {
		return t.Columns(movementColumns()...)
	})
	rm.OnList(func(ctx *filament.Context, parentID string, _, _, _ string, n, perPage int) ([]*MovementRow, int, error) {
		owner, mode, _, ok := parseRowID(parentID)
		if !ok || !s.manages(ctx) {
			return nil, 0, nil
		}
		return s.list(ctx.GoContext(), owner, string(mode), n, perPage)
	})
	return rm
}

func (s *Screens) adjust() *tables.TableAction[*WalletRow] {
	return tables.Action[*WalletRow]("adjust").Label("Correct the balance").Icon("heroicon-pencil-square").
		Authorize(func(ctx context.Context, _ *WalletRow) bool { return allow(s.manages)(ctx) }).
		ModalHeading("Correct the balance").
		ModalDescription("For what the app can't know, such as a payment the bank took back. They see the reason.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(forms.Grid(2).Schema(
				forms.Select("way").Label("What").Required().Default("take").Options(map[string]string{"take": "Take from the wallet", "add": "Add to the wallet"}),
				forms.TextInput("amount").Label("Amount").Numeric().Required()),
				forms.TextInput("reason").Label("Reason").Required().MaxLength(200))
		}).
		Handle(func(ctx context.Context, r *WalletRow, data map[string]any) error {
			n, err := amount("amount", data["amount"], r.Currency)
			if err != nil {
				return err
			}
			if text(data["way"]) != "add" {
				n = -n
			}
			return explain("amount", s.cfg.Wallets.Adjust(ctx, r.Owner, payment.Mode(r.Mode), n, r.Currency, text(data["reason"]), s.userName(filament.FromContext(ctx)), ""))
		}).SuccessMessage("Corrected")
}

func (s *Screens) runNow() *tables.TableAction[*WalletRow] {
	return tables.Action[*WalletRow]("run").Label("Send what is due").Icon("heroicon-play").
		Authorize(func(ctx context.Context, _ *WalletRow) bool { return allow(s.manages)(ctx) }).
		RequiresConfirmation().
		ModalDescription("Starts the payouts whose day is today and checks payments again. It also runs by itself, and never pays the same day twice.").
		Handle(func(ctx context.Context, _ *WalletRow, _ map[string]any) error {
			rep, err := s.cfg.Wallets.Run(ctx)
			if err != nil {
				return err
			}
			msg := strconv.Itoa(len(rep.Sent)) + " payouts started."
			if len(rep.Sent) == 1 {
				msg = "1 payout started."
			}
			if n := len(rep.NoAccount); n > 0 {
				msg += " Without bank details: " + strconv.Itoa(n) + "."
			}
			return filament.ActionNotice(msg)
		})
}

func hint(f *forms.SelectField, help string) *forms.SelectField {
	f.HelperText(help)
	return f
}

// ---- the rules -------------------------------------------------------------------

// RulesRow is the one record of the rules screen.
type RulesRow struct {
	ID              string `json:"id"`
	Everyone        string `json:"everyone"`
	GatewayID       string `json:"gateway_id"`
	PayoutGatewayID string `json:"payout_gateway_id"`
	Schedule        string `json:"schedule"`
	Minimum         string `json:"minimum"`
	HoldDays        string `json:"hold_days"`
	FeePercent      string `json:"fee_percent"`
	FeeFixed        string `json:"fee_fixed"`
	Real            string `json:"real"`
	RealNote        string `json:"real_note"`

	approved bool
}

var everyoneLabels = map[string]string{"chosen": "Only for those switched on", "all": "For everyone, except those switched off"}

func (s *Screens) gatewayOptions(payouts bool) forms.OptionsFunc {
	return func(ctx context.Context) []forms.Option {
		if !allow(s.manages)(ctx) {
			return nil
		}
		m := s.cfg.Wallets.Payments()
		list, err := m.GatewayConfigs(payment.ForPlatform(ctx))
		if err != nil {
			return nil
		}
		var out []forms.Option
		for _, g := range list {
			d, ok := m.Registry().Driver(g.Driver)
			if !ok || (payouts && !d.Features.Payouts) || (!payouts && d.Features.PayoutsOnly) {
				continue
			}
			o := forms.Option{Value: g.ID, Label: g.Name, Description: modeLabels[string(g.Mode)]}
			if !g.Enabled {
				o.Description = "Switched off"
			}
			out = append(out, o)
		}
		return out
	}
}

func (s *Screens) rules() *filament.BaseResource[*RulesRow] {
	w := s.cfg.Wallets
	res := resource[*RulesRow](s, SlugRules, "Wallet rules", "Wallet rules", "adjustments-horizontal", 11, s.manages)
	res.RecordID(func(r *RulesRow) string { return r.ID }).CanEdit(func(ctx *filament.Context, _ *RulesRow) bool { return s.manages(ctx) })
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.Section("Who").Schema(
				hint(forms.Select("everyone").Label("Wallets are").Required().Options(everyoneLabels), "A payment gateway in test mode only serves those switched on by name.")),
			forms.Section("Gateways").Columns(2).Schema(
				hint(forms.Select("gateway_id").Label("Customers pay through").OptionsUsing(s.gatewayOptions(false)), "Empty: the first one that takes the currency."),
				hint(forms.Select("payout_gateway_id").Label("Money is sent through").OptionsUsing(s.gatewayOptions(true)), "Empty: the first one that can.")),
			forms.Section("Sending the money").Columns(3).Schema(
				forms.Select("schedule").Label("Send it").Required().OptionList(scheduleOptions()...),
				forms.TextInput("minimum").Label("Only from").Numeric().HelperText("Smaller amounts wait for the next time."),
				forms.TextInput("hold_days").Label("Days on hold").Numeric().Required().HelperText("Until the gateway has paid you.")),
			forms.Section("Fee").Description("What you keep of each sale. At zero you also bear what the gateway charges you.").Columns(2).Schema(
				forms.TextInput("fee_percent").Label("Percent").Numeric(),
				forms.TextInput("fee_fixed").Label("Per sale").Numeric()),
		)
	})
	res.Table(func(t *tables.Table[*RulesRow]) *tables.Table[*RulesRow] {
		return t.Columns(
			tables.TextColumn[*RulesRow]("everyone").Label("Wallets are").Weight("bold").Value(func(r *RulesRow) any { return everyoneLabels[r.Everyone] }),
			tables.TextColumn[*RulesRow]("schedule").Label("Money is sent").Value(func(r *RulesRow) any {
				when, d, _ := parseSchedule("", r.Schedule)
				return scheduleLabel(when, d)
			}),
			col("hold_days", "Days on hold", func(r *RulesRow) string { return r.HoldDays }),
			tables.TextColumn[*RulesRow]("fee_percent").Label("Fee").Value(func(r *RulesRow) any {
				switch {
				case r.FeeFixed == "0":
					return r.FeePercent + "%"
				case r.FeePercent == "0":
					return r.FeeFixed + " per sale"
				}
				return r.FeePercent + "% + " + r.FeeFixed + " per sale"
			}),
			tables.BadgeColumn[*RulesRow]("real").Label("Real money").Colors(map[string]string{"Allowed": "success", "Not allowed yet": "warning"}),
			col("real_note", "On what ground", func(r *RulesRow) string { return r.RealNote }),
		).Actions(tables.EditAction[*RulesRow](),
			tables.Action[*RulesRow]("allow_real").Label("Allow real money").Icon("heroicon-shield-check").Color("danger").
				Visible(func(r *RulesRow) bool { return !r.approved }).
				Authorize(func(ctx context.Context, _ *RulesRow) bool { return allow(s.manages)(ctx) }).
				ModalHeading("Allow real money in wallets").
				ModalDescription("Holding other businesses' money is regulated, and payment gateways often forbid it without an agreement. "+
					"Confirm this only with the gateway's written agreement and legal advice. Your name and the reason are kept.").
				Form(func(f *forms.Form) *forms.Form {
					return f.Schema(
						forms.Textarea("note").Label("What allows it").Required().Placeholder("The agreement with the gateway, who gave the advice, and when"),
						forms.Toggle("sure").Label("I have checked this and may decide it"))
				}).
				Handle(func(ctx context.Context, _ *RulesRow, data map[string]any) error {
					if !truthy(data["sure"]) {
						return invalid("sure", "Confirm it to go on.")
					}
					return explain("note", w.ApproveLive(ctx, s.userName(filament.FromContext(ctx)), text(data["note"])))
				}).SuccessMessage("Real money is allowed"),
			tables.Action[*RulesRow]("stop_real").Label("Stop real money").Icon("heroicon-no-symbol").
				Visible(func(r *RulesRow) bool { return r.approved }).
				Authorize(func(ctx context.Context, _ *RulesRow) bool { return allow(s.manages)(ctx) }).
				RequiresConfirmation().ModalDescription("No new payments go into wallets. What is in them can still be refunded and sent.").
				Handle(func(ctx context.Context, _ *RulesRow, _ map[string]any) error { return w.RevokeLive(ctx) }).SuccessMessage("Stopped"))
	})
	find := func(ctx *filament.Context) (*RulesRow, error) {
		x, err := w.Settings(ctx.GoContext())
		if err != nil {
			return nil, err
		}
		r := &RulesRow{ID: "rules", Everyone: "chosen", GatewayID: x.GatewayID, PayoutGatewayID: x.PayoutGatewayID,
			Schedule: scheduleValue(x.Schedule, x.Weekday), Minimum: num(x.Minimum), HoldDays: strconv.Itoa(x.HoldDays),
			FeePercent: num(x.FeePercent), FeeFixed: num(x.FeeFixed), Real: "Not allowed yet"}
		if x.Everyone {
			r.Everyone = "all"
		}
		if a := x.LiveApproval; a != nil {
			r.approved, r.Real = true, "Allowed"
			r.RealNote = a.Note + " (" + a.By + ", " + a.At.In(s.cfg.Location).Format(day) + ")"
		}
		return r, nil
	}
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*RulesRow, int, error) {
		if !s.manages(ctx) {
			return nil, 0, nil
		}
		r, err := find(ctx)
		if err != nil {
			return nil, 0, err
		}
		return []*RulesRow{r}, 1, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*RulesRow, error) {
		if id != "rules" || !s.manages(ctx) {
			return nil, filament.ErrRecordNotFound
		}
		return find(ctx)
	})
	res.OnUpdate(func(ctx *filament.Context, _ string, data map[string]any) error {
		if !s.manages(ctx) {
			return filament.ErrForbidden
		}
		return explain("everyone", w.UpdateSettings(ctx.GoContext(), func(x *wallet.Settings) error {
			if v, ok := data["everyone"]; ok {
				x.Everyone = text(v) == "all"
			}
			if v, ok := data["gateway_id"]; ok {
				x.GatewayID = text(v)
			}
			if v, ok := data["payout_gateway_id"]; ok {
				x.PayoutGatewayID = text(v)
			}
			if v, ok := data["schedule"]; ok {
				var err error
				if x.Schedule, x.Weekday, err = parseSchedule("schedule", text(v)); err != nil {
					return err
				}
			}
			if v, ok := data["hold_days"]; ok {
				n, _, err := whole("hold_days", v)
				if err != nil {
					return err
				}
				x.HoldDays = n
			}
			for name, to := range map[string]*float64{"minimum": &x.Minimum, "fee_percent": &x.FeePercent, "fee_fixed": &x.FeeFixed} {
				if v, ok := data[name]; ok {
					n, _, err := number(name, v)
					if err != nil {
						return err
					}
					*to = n
				}
			}
			return nil
		}))
	})
	return res
}
