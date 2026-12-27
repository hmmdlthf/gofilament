package costs

import (
	"cmp"
	"context"
	"log/slog"
	"net/url"
	"strconv"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/costs"
	"github.com/hmmdlthf/golaravel/pkg/storage"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// ---- costs -----------------------------------------------------------------------

// CostRow is a cost on the screen.
type CostRow struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Category string        `json:"category"`
	Total    string        `json:"total"`
	TaxText  string        `json:"tax_text"`
	Owed     string        `json:"owed"`
	State    string        `json:"state"`
	Claimant string        `json:"claimant"`
	Decided  string        `json:"decided"`
	Reason   string        `json:"reason"`
	PayTo    string        `json:"pay_to"`
	By       string        `json:"by"`
	Payments []paymentLine `json:"payments"`

	// what is filled in
	Amount     float64 `json:"amount"`
	Tax        float64 `json:"tax,omitempty"`
	For        string  `json:"for"`
	SupplierID string  `json:"supplier_id"`
	Supplier   string  `json:"supplier"`
	Date       string  `json:"date"`
	Due        string  `json:"due"`
	Number     string  `json:"number"`
	Note       string  `json:"note"`
	File       string  `json:"file"`

	c      *costs.Cost
	status costs.Status
}

type paymentLine struct {
	Date      string `json:"date"`
	Amount    string `json:"amount"`
	From      string `json:"from"`
	Reference string `json:"reference"`
}

var states = map[costs.Status]string{costs.Waiting: "Waiting for a yes", costs.Declined: "Not paid back", costs.Owed: "To pay", costs.Late: "Late", costs.Paid: "Paid"}

var colors = map[string]string{states[costs.Waiting]: "warning", states[costs.Declined]: "gray", states[costs.Owed]: "info", states[costs.Late]: "danger", states[costs.Paid]: "success"}

func (s *Screens) row(c *costs.Cost, names, payTo map[string]string) *CostRow {
	cur := c.Currency
	r := &CostRow{ID: c.ID, Category: cmp.Or(names[c.For], c.For), Total: money(c.Amount, cur), By: c.By, Reason: c.Reason, PayTo: payTo[c.SupplierID],
		Amount: units(c.Amount, cur), Tax: units(c.Tax, cur), For: c.For, SupplierID: c.SupplierID, Date: c.Date, Due: c.Due, Number: c.Number, Note: c.Note,
		File: c.File, c: c, status: s.cfg.Costs.Status(c)}
	r.State, r.Title = states[r.status], cmp.Or(c.Supplier, r.Category)
	if c.SupplierID == "" {
		r.Supplier = c.Supplier
	}
	if c.Tax > 0 {
		r.TaxText = money(c.Tax, cur)
	}
	if r.status == costs.Owed || r.status == costs.Late {
		r.Owed = money(c.Left(), cur)
	}
	if c.ClaimBy != nil {
		r.Claimant = c.ClaimBy.Name
		if c.DecidedBy != "" {
			r.Decided = c.DecidedBy + ", " + s.cfg.Costs.Day(c.DecidedAt)
		}
	}
	for _, p := range c.Payments {
		if !p.Undone {
			note := p.Reference
			if p.Held > 0 {
				note = strings.TrimPrefix(note+", "+money(p.Held, cur)+" kept back as tax", ", ")
			}
			r.Payments = append(r.Payments, paymentLine{p.Date, money(p.Amount, cur), cmp.Or(names[p.Money], p.Money), note})
		}
	}
	return r
}

func (s *Screens) rows(ctx *filament.Context, all []*costs.Cost) ([]*CostRow, error) {
	names, payTo := s.labels(ctx), map[string]string{}
	if s.sees(ctx) {
		list, err := s.cfg.Costs.Suppliers(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, err
		}
		for _, x := range list {
			payTo[x.ID] = x.PayTo
		}
	}
	out := make([]*CostRow, len(all))
	for i, c := range all {
		out[i] = s.row(c, names, payTo)
	}
	return out, nil
}

func (r *CostRow) words() string {
	return strings.Join([]string{r.Title, r.Category, r.Claimant, r.Number, r.Note}, " ")
}

// notPaid is chosen under "Paid from" for a bill to pay later.
const notPaid = "later"

var costErrors = []string{"amount", "for", "supplier", "date", "due", "number", "tax", "note", "file"}

func (s *Screens) costForm(f *forms.Form) *forms.Form {
	from := forms.Select("money").Label("Paid from").Required().HiddenOnEdit().OptionsUsing(func(ctx context.Context) []forms.Option {
		return append(s.moneyAccounts()(ctx), forms.Option{Value: notPaid, Label: "Not paid yet"})
	}).DefaultUsing(s.firstAccount)
	due := forms.DatePicker("due").Label("Pay by")
	due.HelperText("For a bill that isn't paid yet. The dashboard reminds you")
	more := []forms.Component{
		forms.TextInput("number").Label("Number on the bill").MaxLength(60),
		forms.TextInput("tax").Label("Tax in it").Numeric().HelperText("Only when you can claim it back from the tax office"),
		forms.Textarea("note").Label("Note").Rows(2).ColumnSpan(2),
	}
	if s.cfg.Disk != "" {
		more = append([]forms.Component{s.receipt()}, more...)
	}
	return f.Schema(
		forms.Section("What you paid").Columns(2).Schema(
			forms.TextInput("amount").Label("Amount").Numeric().Required(),
			forms.Select("for").Label("What for").Required().OptionsUsing(s.categories()).Searchable(),
			from,
			forms.DatePicker("date").Label("Date").Required().DefaultUsing(today(s)),
			due,
		),
		forms.Section("Who you paid").Columns(2).Schema(
			forms.Select("supplier_id").Label("Supplier").OptionsUsing(s.supplierOptions).Searchable(),
			forms.TextInput("supplier").Label("Or type a name").MaxLength(200).Placeholder("Dialog"),
		),
		forms.Section("The receipt").Columns(2).Schema(more...),
	)
}

func (s *Screens) read(ctx *filament.Context, c *costs.Cost, data map[string]any) error {
	take(data, map[string]*string{"for": &c.For, "date": &c.Date, "due": &c.Due, "number": &c.Number, "note": &c.Note, "file": &c.File})
	c.Date, c.Due = day(c.Date), day(c.Due)
	supplier(data, &c.SupplierID, &c.Supplier)
	return s.fill(ctx, data, c.Currency, &c.Amount, &c.Tax)
}

// supplier reads who was chosen, or typed. A name typed over the one chosen
// before wins, and so does a new choice over what is typed.
func supplier(data map[string]any, id, name *string) {
	was, typed := *id, text(data["supplier"])
	take(data, map[string]*string{"supplier_id": id})
	switch _, asked := data["supplier"]; {
	case typed != "" && *id == was:
		*id, *name = "", typed
	case *id != "" && *id != was:
		*name = "" // pkg/costs looks it up
	case *id == "" && asked:
		*name = typed
	}
}

func (s *Screens) costs() *filament.BaseResource[*CostRow] {
	res := resource[*CostRow](s, s.sees, s.edits, SlugCosts, "Cost", "Costs", "credit-card", 1)
	shows := func(r *CostRow, tab string) bool {
		switch tab {
		case "owed":
			return r.status == costs.Owed || r.status == costs.Late
		case "late":
			return r.status == costs.Late
		case "claims":
			return r.status == costs.Waiting
		case "paid":
			return r.status == costs.Paid
		}
		return true
	}
	edit := func(ctx *filament.Context, _ *CostRow) bool { return s.edits(ctx) }
	res.RecordID(func(r *CostRow) string { return r.ID }).CanEdit(edit).CanDelete(edit).
		Tabs(&filament.ResourceTab{Key: "all", Label: "All"},
			&filament.ResourceTab{Key: "owed", Label: "To pay", Query: map[string]string{"show": "owed"}},
			&filament.ResourceTab{Key: "late", Label: "Late", Query: map[string]string{"show": "late"}},
			&filament.ResourceTab{Key: "claims", Label: "From your team", Query: map[string]string{"show": "claims"}},
			&filament.ResourceTab{Key: "paid", Label: "Paid", Query: map[string]string{"show": "paid"}}).
		NavigationBadge(func(ctx *filament.Context) string {
			if sum := s.summary(ctx); sum != nil && sum.LateBills+sum.Waiting > 0 {
				return strconv.Itoa(sum.LateBills + sum.Waiting)
			}
			return ""
		})
	res.Table(func(t *tables.Table[*CostRow]) *tables.Table[*CostRow] {
		return t.Columns(
			column("title", "Paid to", func(r *CostRow) string { return r.Title }).Weight("bold").Searchable(),
			column("category", "What for", func(r *CostRow) string { return r.Category }),
			column("total", "Amount", func(r *CostRow) string { return r.Total }),
			column("owed", "Still to pay", func(r *CostRow) string { return r.Owed }),
			tables.BadgeColumn[*CostRow]("state").Label("Status").Colors(colors).Value(func(r *CostRow) any { return r.State }),
			column("due", "Pay by", func(r *CostRow) string {
				if r.Owed == "" {
					return ""
				}
				return r.Due
			}),
			column("date", "Date", func(r *CostRow) string { return r.Date }),
			column("claimant", "Paid by your employee", func(r *CostRow) string { return r.Claimant }).Toggleable(),
			column("number", "Number", func(r *CostRow) string { return r.Number }).Toggleable().ToggledHiddenByDefault(),
			column("by", "Written by", func(r *CostRow) string { return r.By }).Toggleable().ToggledHiddenByDefault(),
		).Actions(s.costActions()...).BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist { return s.details(il, true) })
	res.Form(s.costForm)
	res.OnList(list(s.sees, func(ctx *filament.Context) ([]*CostRow, error) {
		all, err := s.cfg.Costs.Costs(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, err
		}
		return s.rows(ctx, all)
	}, (*CostRow).words, shows))
	res.OnFind(func(ctx *filament.Context, id string) (*CostRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		c, err := s.cfg.Costs.Cost(ctx.GoContext(), s.owner(ctx), id)
		if err != nil {
			return nil, explain(err)
		}
		rows, err := s.rows(ctx, []*costs.Cost{c})
		if err != nil {
			return nil, err
		}
		return rows[0], nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		c, owner := costs.Cost{Currency: s.currency(ctx), By: s.person(ctx).Name}, s.owner(ctx)
		var paid *costs.Payment
		if id != "" {
			old, err := s.cfg.Costs.Cost(ctx.GoContext(), owner, id)
			if err != nil {
				return explain(err)
			}
			c = *old
		} else if from := text(data["money"]); from != notPaid {
			paid = &costs.Payment{Money: from, By: c.By}
			data["due"] = "" // paid already
		}
		if err := s.read(ctx, &c, data); err != nil {
			return err
		}
		out, err := s.cfg.Costs.Save(ctx.GoContext(), owner, c, paid)
		if err == nil && id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return explainForm(err, append(costErrors, "money")...)
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return s.drop(ctx, id, func(ctx context.Context, owner string) error { return s.cfg.Costs.Delete(ctx, owner, id) })
	})
	return res
}

// drop deletes a cost, and then its receipt.
func (s *Screens) drop(ctx *filament.Context, id string, del func(ctx context.Context, owner string) error) error {
	owner := s.owner(ctx)
	c, err := s.cfg.Costs.Cost(ctx.GoContext(), owner, id)
	if err != nil {
		return explain(err)
	}
	if err := del(ctx.GoContext(), owner); err != nil {
		return explain(err)
	}
	if d := storage.Disk(s.cfg.Disk); s.cfg.Disk != "" && c.File != "" && d != nil {
		if err := d.Delete(c.File); err != nil {
			slog.WarnContext(ctx.GoContext(), "costs: a deleted cost's receipt", "path", c.File, "error", err)
		}
	}
	return nil
}

func (s *Screens) details(il *infolists.Infolist, all bool) *infolists.Infolist {
	state := infolists.BadgeEntry("state").Colors(colors)
	state.Label("Status")
	first := []infolists.Entry{
		infolists.TextEntry("title").Label("Paid to").Weight("bold"), infolists.TextEntry("category").Label("What for"), state,
		infolists.TextEntry("total").Label("Amount").Weight("bold"), infolists.TextEntry("owed").Label("Still to pay").Weight("bold"), infolists.TextEntry("tax_text").Label("Tax in it"),
		infolists.TextEntry("date").Label("Date"), infolists.TextEntry("number").Label("Number on the bill"),
	}
	if all {
		first = append(first, infolists.TextEntry("due").Label("Pay by"), infolists.TextEntry("pay_to").Label("Their bank account").Copyable(), infolists.TextEntry("claimant").Label("Paid by your employee"))
	}
	first = append(first, infolists.TextEntry("decided").Label("Decided by"), infolists.TextEntry("reason").Label("Why not"), infolists.TextEntry("note").Label("Note"))
	if all {
		first = append(first, infolists.TextEntry("by").Label("Written by"))
	}
	pays := infolists.RepeatableEntry("payments").Schema(infolists.TextEntry("date").Label("Day"), infolists.TextEntry("amount").Label("Amount"),
		infolists.TextEntry("from").Label("From"), infolists.TextEntry("reference").Label("Reference"))
	return il.Schema(infolists.Section("Cost").Columns(3).Schema(first...), infolists.Section("Payments").Schema(pays))
}

func (s *Screens) receiptAction() *tables.TableAction[*CostRow] {
	return tables.Action[*CostRow]("receipt").Label("The receipt").Icon("heroicon-photo").ReadOnly().
		Visible(func(r *CostRow) bool { return s.cfg.Disk != "" && r.File != "" }).
		URL(func(r *CostRow) string { return tables.StorageURL(s.cfg.Disk, r.File) })
}

func (s *Screens) costActions() []*tables.TableAction[*CostRow] {
	is := func(want ...costs.Status) func(*CostRow) bool {
		return func(r *CostRow) bool {
			for _, x := range want {
				if r.status == x {
					return true
				}
			}
			return false
		}
	}
	return []*tables.TableAction[*CostRow]{
		action[*CostRow](s, "approve", "Yes, pay it back", "check-circle").Color("success").Visible(is(costs.Waiting)).RequiresConfirmation().
			ModalDescription("It becomes a cost of yours, and you owe the money to your employee.").
			Handle(handle(s, func(ctx context.Context, fc *filament.Context, owner string, r *CostRow, _ map[string]any) error {
				c, err := s.cfg.Costs.Approve(ctx, owner, r.ID, s.person(fc).Name)
				if err != nil {
					return explain(err)
				}
				s.event(ctx, owner, c)
				return filament.ActionNotice("Press \"Paid\" when you gave " + c.To() + " the money.")
			})),
		action[*CostRow](s, "decline", "No", "x-circle").Color("danger").Visible(is(costs.Waiting)).ModalHeading("Don't pay it back").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.TextInput("reason").Label("Why not").Required().MaxLength(300).Placeholder("It was not for work").HelperText("Your employee reads this"))
			}).
			Handle(handle(s, func(ctx context.Context, fc *filament.Context, owner string, r *CostRow, data map[string]any) error {
				c, err := s.cfg.Costs.Decline(ctx, owner, r.ID, s.person(fc).Name, text(data["reason"]))
				if err != nil {
					return explain(err, "reason")
				}
				s.event(ctx, owner, c)
				return nil
			})).SuccessMessage("Your employee can see it"),
		action[*CostRow](s, "pay", "Paid", "banknotes").Color("success").Visible(is(costs.Owed, costs.Late)).
			ModalHeading("Write down a payment").ModalDescription("It goes into your accounting. No money is sent from here.").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(
					forms.TextInput("amount").Label("Amount").Numeric().HelperText("Empty: all that is still to pay"),
					forms.DatePicker("date").Label("Paid on").Required().DefaultUsing(today(s)),
					forms.Select("money").Label("Paid from").Required().OptionsUsing(s.moneyAccounts()).DefaultUsing(s.firstAccount),
					forms.TextInput("reference").Label("Reference").MaxLength(100).Placeholder("Bank reference or cheque number"),
					forms.TextInput("held").Label("Of this, tax you kept back").Numeric().HelperText(s.cfg.KeptHelp).RequiresFeature(func(ctx context.Context) bool {
						return s.cfg.Costs.KeepsTax(ctx, s.owner(filament.FromContext(ctx)))
					}),
				)
			}).
			Handle(handle(s, func(ctx context.Context, fc *filament.Context, owner string, r *CostRow, data map[string]any) error {
				p := costs.Payment{Date: day(data["date"]), Money: text(data["money"]), Reference: text(data["reference"]), By: s.person(fc).Name}
				var err error
				if p.Amount, err = minor("amount", data["amount"], r.c.Currency); err != nil {
					return err
				}
				if p.Amount == 0 && text(data["amount"]) != "" {
					return wrong("amount", "Type how much was paid.")
				}
				if p.Held, err = minor("held", data["held"], r.c.Currency); err != nil {
					return err
				}
				c, err := s.cfg.Costs.Pay(ctx, owner, r.ID, p)
				if err != nil {
					return explain(err, "amount", "held", "date", "money", "reference")
				}
				if left := c.Left(); left > 0 {
					return filament.ActionNotice(money(left, c.Currency) + " is still to pay.")
				}
				return filament.ActionNotice("Paid, and in your accounting")
			})),
		s.receiptAction(),
		tables.ViewAction[*CostRow](),
		tables.EditAction[*CostRow]().Label("Change"),
		action[*CostRow](s, "undo", "Take the last payment back", "arrow-uturn-left").RequiresConfirmation().
			ModalDescription("For a payment written down by mistake. Your accounting gets the opposite entry.").
			Visible(func(r *CostRow) bool { return len(r.Payments) > 0 }).
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *CostRow, _ map[string]any) error {
				_, err := s.cfg.Costs.UndoPayment(ctx, owner, r.ID)
				return explain(err)
			})).SuccessMessage("Payment taken back"),
	}
}

// ---- what an employee paid ---------------------------------------------------------

func (s *Screens) claims() *filament.BaseResource[*CostRow] {
	res := resource[*CostRow](s, s.claimed, s.claimed, SlugClaims, "Cost I paid", "Costs I paid", "wallet", 4)
	open := func(ctx *filament.Context, r *CostRow) bool {
		return s.claimed(ctx) && (r == nil || r.status == costs.Waiting)
	}
	res.RecordID(func(r *CostRow) string { return r.ID }).CanEdit(open).CanDelete(open)
	res.Table(func(t *tables.Table[*CostRow]) *tables.Table[*CostRow] {
		return t.Columns(
			column("title", "Paid to", func(r *CostRow) string { return r.Title }).Weight("bold").Searchable(),
			column("category", "What for", func(r *CostRow) string { return r.Category }),
			column("total", "Amount", func(r *CostRow) string { return r.Total }),
			tables.BadgeColumn[*CostRow]("state").Label("Status").Colors(claimColors).Value(func(r *CostRow) any { return r.claimState() }),
			column("reason", "Why not", func(r *CostRow) string { return r.Reason }),
			column("date", "Date", func(r *CostRow) string { return r.Date }),
		).Actions(s.receiptAction(), tables.ViewAction[*CostRow](), tables.EditAction[*CostRow]().Label("Change").
			Visible(func(r *CostRow) bool { return r.status == costs.Waiting }))
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist { return s.details(il, false) })
	res.Form(func(f *forms.Form) *forms.Form {
		fields := []forms.Component{
			forms.TextInput("amount").Label("Amount").Numeric().Required(),
			forms.Select("for").Label("What for").Required().OptionsUsing(s.categories()).Searchable(),
			forms.TextInput("supplier").Label("Where you paid").MaxLength(200).Placeholder("Filling station"),
			forms.DatePicker("date").Label("Date").Required().DefaultUsing(today(s)),
		}
		if s.cfg.Disk != "" {
			fields = append(fields, s.receipt())
		}
		return f.Schema(forms.Section("What you paid for the business").Description("With your own money. When the owner says yes, you get it back.").Columns(2).
			Schema(append(fields, forms.Textarea("note").Label("Note").Rows(2).ColumnSpan(2))...))
	})
	rows := func(ctx *filament.Context) ([]*CostRow, error) {
		all, err := s.cfg.Costs.Claims(ctx.GoContext(), s.owner(ctx), s.person(ctx).ID)
		if err != nil {
			return nil, err
		}
		out, err := s.rows(ctx, all)
		for _, r := range out { // one field for the name here
			r.Supplier, r.SupplierID = r.c.Supplier, ""
			r.State = r.claimState()
		}
		return out, err
	}
	res.OnList(list(s.claimed, rows, (*CostRow).words, func(*CostRow, string) bool { return true }))
	res.OnFind(func(ctx *filament.Context, id string) (*CostRow, error) {
		if !s.claimed(ctx) {
			return nil, filament.ErrForbidden
		}
		all, err := rows(ctx)
		if err != nil {
			return nil, explain(err)
		}
		for _, r := range all {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.claimed(ctx) {
			return filament.ErrForbidden
		}
		c, owner, me := costs.Cost{Currency: s.currency(ctx)}, s.owner(ctx), s.person(ctx)
		if id != "" {
			old, err := s.cfg.Costs.Cost(ctx.GoContext(), owner, id)
			if err != nil {
				return explain(err)
			}
			c = *old
		}
		delete(data, "supplier_id")
		if _, ok := data["supplier"]; ok {
			c.SupplierID = ""
		}
		if err := s.read(ctx, &c, data); err != nil {
			return err
		}
		out, err := s.cfg.Costs.Claim(ctx.GoContext(), owner, me, c)
		if err != nil {
			return explainForm(err, costErrors...)
		}
		if id == "" {
			filament.SetCreatedID(ctx, out.ID)
			s.event(ctx.GoContext(), owner, out)
		}
		return nil
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.claimed(ctx) {
			return filament.ErrForbidden
		}
		return s.drop(ctx, id, func(c context.Context, owner string) error {
			return s.cfg.Costs.DeleteClaim(c, owner, s.person(ctx).ID, id)
		})
	})
	return res
}

var claimColors = map[string]string{"Waiting": "warning", "Not paid back": "gray", "You get it back": "info", "Paid back": "success"}

// claimState is the status in the employee's words.
func (r *CostRow) claimState() string {
	switch r.status {
	case costs.Waiting:
		return "Waiting"
	case costs.Declined:
		return "Not paid back"
	case costs.Paid:
		return "Paid back"
	}
	return "You get it back"
}

// ---- repeating costs ------------------------------------------------------------------

// RepeatRow is a repeating cost on the screen.
type RepeatRow struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Total    string `json:"total"`
	Every    string `json:"every"`
	State    string `json:"state"`
	Made     int    `json:"made"`

	Amount     float64 `json:"amount"`
	Tax        float64 `json:"tax,omitempty"`
	For        string  `json:"for"`
	SupplierID string  `json:"supplier_id"`
	Supplier   string  `json:"supplier"`
	Months     string  `json:"months"`
	Days       int     `json:"days"`
	Next       string  `json:"next"`
	Last       string  `json:"last"`
	Note       string  `json:"note"`

	off, over bool
}

var often = []forms.Option{{Value: "1", Label: "Every month"}, {Value: "2", Label: "Every 2 months"}, {Value: "3", Label: "Every 3 months"},
	{Value: "6", Label: "Every 6 months"}, {Value: "12", Label: "Every year"}}

func repeatRow(x *costs.Repeat, names map[string]string) *RepeatRow {
	r := &RepeatRow{ID: x.ID, Category: cmp.Or(names[x.For], x.For), Total: money(x.Amount, x.Currency), State: "Running", Made: x.Made,
		Amount: units(x.Amount, x.Currency), Tax: units(x.Tax, x.Currency), For: x.For, SupplierID: x.SupplierID, Months: strconv.Itoa(x.Months), Days: x.Days,
		Next: x.Next, Last: x.Last, Note: x.Note, off: x.Off, over: x.Over() && !x.Off}
	r.Title = cmp.Or(x.Supplier, r.Category)
	if x.SupplierID == "" {
		r.Supplier = x.Supplier
	}
	for _, o := range often {
		if o.Value == r.Months {
			r.Every = o.Label
		}
	}
	switch {
	case x.Off:
		r.State = "Stopped"
	case r.over:
		r.State = "Over"
	}
	return r
}

func (s *Screens) repeats() *filament.BaseResource[*RepeatRow] {
	res := resource[*RepeatRow](s, s.sees, s.edits, SlugRepeats, "Repeating cost", "Repeating costs", "arrow-path", 2)
	edit := func(ctx *filament.Context, _ *RepeatRow) bool { return s.edits(ctx) }
	stop := func(name, label, icon string, off bool, says string) *tables.TableAction[*RepeatRow] {
		return action[*RepeatRow](s, name, label, icon).RequiresConfirmation().ModalDescription(says).
			Visible(func(r *RepeatRow) bool { return r.off != off && !r.over }).
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *RepeatRow, _ map[string]any) error {
				_, err := s.cfg.Costs.StopRepeat(ctx, owner, r.ID, off)
				return explain(err)
			}))
	}
	res.RecordID(func(r *RepeatRow) string { return r.ID }).CanEdit(edit).CanDelete(edit)
	res.Table(func(t *tables.Table[*RepeatRow]) *tables.Table[*RepeatRow] {
		return t.Columns(
			column("title", "Paid to", func(r *RepeatRow) string { return r.Title }).Weight("bold").Searchable(),
			column("category", "What for", func(r *RepeatRow) string { return r.Category }),
			column("total", "Amount", func(r *RepeatRow) string { return r.Total }),
			column("every", "How often", func(r *RepeatRow) string { return r.Every }),
			column("next", "Next one", func(r *RepeatRow) string {
				if r.off || r.over {
					return ""
				}
				return r.Next
			}),
			tables.BadgeColumn[*RepeatRow]("state").Label("Status").Colors(map[string]string{"Running": "success", "Stopped": "gray", "Over": "gray"}).
				Value(func(r *RepeatRow) any { return r.State }),
		).Actions(tables.EditAction[*RepeatRow]().Label("Change"),
			stop("stop", "Stop", "x-circle", true, "It isn't written any more until you start it again."),
			stop("start", "Start again", "arrow-path", false, "What was missed meanwhile isn't written."))
	})
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.Section("What you pay").Description("Such as the rent, the internet or the electricity.").Columns(2).Schema(
				forms.TextInput("amount").Label("Amount").Numeric().Required(),
				forms.Select("for").Label("What for").Required().OptionsUsing(s.categories()).Searchable(),
				forms.Select("supplier_id").Label("Supplier").OptionsUsing(s.supplierOptions).Searchable(),
				forms.TextInput("supplier").Label("Or type a name").MaxLength(200).Placeholder("Landlord"),
			),
			forms.Section("When").Columns(2).Schema(
				forms.Select("months").Label("How often").Required().OptionList(often...).Default("1"),
				help(forms.DatePicker("next").Label("Next one on").Required().DefaultUsing(today(s)), "It is written under Costs that day, to pay"),
				forms.TextInput("days").Label("Days to pay").Numeric().Default(7),
				help(forms.DatePicker("last").Label("Until"), "Empty: until you stop it"),
				forms.TextInput("tax").Label("Tax in it").Numeric().HelperText("Only when you can claim it back from the tax office"),
				forms.Textarea("note").Label("Note").Rows(2).ColumnSpan(2),
			))
	})
	res.OnList(list(s.sees, func(ctx *filament.Context) ([]*RepeatRow, error) {
		all, err := s.cfg.Costs.Repeats(ctx.GoContext(), s.owner(ctx))
		names, out := s.labels(ctx), make([]*RepeatRow, len(all))
		for i, x := range all {
			out[i] = repeatRow(x, names)
		}
		return out, err
	}, func(r *RepeatRow) string { return r.Title + " " + r.Category }, func(*RepeatRow, string) bool { return true }))
	res.OnFind(func(ctx *filament.Context, id string) (*RepeatRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		x, err := s.cfg.Costs.Repeat(ctx.GoContext(), s.owner(ctx), id)
		if err != nil {
			return nil, explain(err)
		}
		return repeatRow(x, s.labels(ctx)), nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		r, owner := costs.Repeat{Currency: s.currency(ctx), By: s.person(ctx).Name}, s.owner(ctx)
		if id != "" {
			old, err := s.cfg.Costs.Repeat(ctx.GoContext(), owner, id)
			if err != nil {
				return explain(err)
			}
			r = *old
		}
		take(data, map[string]*string{"for": &r.For, "next": &r.Next, "last": &r.Last, "note": &r.Note})
		r.Next, r.Last = day(r.Next), day(r.Last)
		supplier(data, &r.SupplierID, &r.Supplier)
		if err := s.fill(ctx, data, r.Currency, &r.Amount, &r.Tax); err != nil {
			return err
		}
		for k, to := range map[string]*int{"months": &r.Months, "days": &r.Days} {
			if v, ok := data[k]; ok {
				n, err := whole(k, v)
				if err != nil {
					return err
				}
				*to = n
			}
		}
		out, err := s.cfg.Costs.SaveRepeat(ctx.GoContext(), owner, r)
		if err == nil && id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return explainForm(err, "amount", "for", "supplier", "months", "next", "days", "last", "tax", "note")
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Costs.DeleteRepeat(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

// ---- suppliers -------------------------------------------------------------------------

// SupplierRow is a supplier on the screen.
type SupplierRow struct {
	costs.Supplier
	Owed string `json:"owed"`
}

func (s *Screens) suppliers() *filament.BaseResource[*SupplierRow] {
	res := resource[*SupplierRow](s, s.sees, s.edits, SlugSuppliers, "Supplier", "Suppliers", "truck", 3)
	edit := func(ctx *filament.Context, _ *SupplierRow) bool { return s.edits(ctx) }
	res.RecordID(func(r *SupplierRow) string { return r.ID }).CanEdit(edit).CanDelete(edit)
	res.Table(func(t *tables.Table[*SupplierRow]) *tables.Table[*SupplierRow] {
		return t.Columns(
			column("name", "Name", func(r *SupplierRow) string { return r.Name }).Weight("bold").Searchable(),
			column("owed", "You owe them", func(r *SupplierRow) string { return r.Owed }),
			column("phone", "Phone", func(r *SupplierRow) string { return r.Phone }),
			column("pay_to", "Bank account", func(r *SupplierRow) string { return r.PayTo }).Toggleable(),
			column("email", "Email", func(r *SupplierRow) string { return r.Email }).Toggleable().ToggledHiddenByDefault(),
		).Actions(tables.EditAction[*SupplierRow]().Label("Change"))
	})
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Section("Supplier").Description("Who you buy from.").Columns(2).Schema(
			forms.TextInput("name").Label("Name").Required().MaxLength(200),
			forms.TextInput("phone").Label("Phone").Tel().MaxLength(40),
			forms.TextInput("email").Label("Email").Email().MaxLength(200),
			forms.Textarea("pay_to").Label("Where you pay them").Rows(3).ColumnSpan(2).Placeholder("Bank, branch, name and account number"),
			forms.Textarea("note").Label("Note").Rows(2).ColumnSpan(2),
		))
	})
	res.OnList(list(s.sees, func(ctx *filament.Context) ([]*SupplierRow, error) {
		all, err := s.cfg.Costs.Suppliers(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, err
		}
		bills, err := s.cfg.Costs.Costs(ctx.GoContext(), s.owner(ctx))
		owed, cur := map[string]int64{}, s.currency(ctx)
		for _, c := range bills {
			if st := s.cfg.Costs.Status(c); c.ClaimBy == nil && c.Currency == cur && (st == costs.Owed || st == costs.Late) {
				owed[c.SupplierID] += c.Left()
			}
		}
		out := make([]*SupplierRow, len(all))
		for i, x := range all {
			out[i] = &SupplierRow{Supplier: *x}
			if n := owed[x.ID]; n > 0 {
				out[i].Owed = money(n, cur)
			}
		}
		return out, err
	}, func(r *SupplierRow) string { return r.Name + " " + r.Phone }, func(*SupplierRow, string) bool { return true }))
	res.OnFind(func(ctx *filament.Context, id string) (*SupplierRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		x, err := s.cfg.Costs.Supplier(ctx.GoContext(), s.owner(ctx), id)
		if err != nil {
			return nil, explain(err)
		}
		return &SupplierRow{Supplier: *x}, nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		x := costs.Supplier{}
		if id != "" {
			old, err := s.cfg.Costs.Supplier(ctx.GoContext(), s.owner(ctx), id)
			if err != nil {
				return explain(err)
			}
			x = *old
		}
		take(data, map[string]*string{"name": &x.Name, "phone": &x.Phone, "email": &x.Email, "pay_to": &x.PayTo, "note": &x.Note})
		out, err := s.cfg.Costs.SaveSupplier(ctx.GoContext(), s.owner(ctx), x)
		if err == nil && id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return explainForm(err, "name", "phone", "email", "pay_to", "note")
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Costs.DeleteSupplier(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

// ---- dashboard ---------------------------------------------------------------------------

func (s *Screens) summary(ctx *filament.Context) *costs.Summary {
	if !s.sees(ctx) {
		return nil
	}
	sum, err := s.cfg.Costs.Summary(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "costs: summary", "error", err)
	}
	return sum
}

// Widget shows on the dashboard what the owner has to pay, the most urgent
// first.
func (s *Screens) Widget() *widgets.TableWidget {
	w := widgets.NewTableWidget("What you have to pay").
		Columns(widgets.TableWidgetColumn{Name: "to", Label: "To"}, widgets.TableWidgetColumn{Name: "owed", Label: "Still to pay"},
			widgets.TableWidgetColumn{Name: "due", Label: "Pay by"}).
		Rows(func(ctx *filament.Context) []map[string]any {
			sum := s.summary(ctx)
			if sum == nil {
				return nil
			}
			names := s.labels(ctx)
			var out []map[string]any
			for _, c := range sum.Next[:min(len(sum.Next), 5)] {
				due := c.Due
				if s.cfg.Costs.Status(c) == costs.Late {
					due += " (late)"
				}
				out = append(out, map[string]any{"to": cmp.Or(c.To(), names[c.For], c.For), "owed": money(c.Left(), c.Currency), "due": due,
					widgets.RowURL: strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + SlugCosts + "/" + url.PathEscape(c.ID)})
			}
			return out
		})
	w.Span(3).Key("costs-owed").VisibleWhen(func(ctx *filament.Context) bool {
		sum := s.summary(ctx)
		return sum != nil && len(sum.Next) > 0
	})
	return w
}
