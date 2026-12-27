package sales

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/invoice"
	"github.com/hmmdlthf/golaravel/pkg/sales"
	"github.com/hmmdlthf/golaravel/pkg/taxes"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

func linesTable(name string, columns ...infolists.Entry) infolists.Entry {
	return infolists.RepeatableEntry(name).Columns(len(columns)).Schema(columns...)
}

// shown is a line on the page of a paper.
type shown struct {
	Name     string `json:"name"`
	Quantity string `json:"quantity"`
	Price    string `json:"price"`
	Amount   string `json:"amount"`
}

func showLines(p sales.Paper, currency string) []shown {
	out := make([]shown, len(p.Lines))
	for i, l := range p.Lines {
		out[i] = shown{l.Name, strconv.FormatInt(l.Quantity, 10), money(l.Price, currency), money(l.Quantity*l.Price, currency)}
	}
	return out
}

func whatSection() infolists.Entry {
	return infolists.Section("What they pay for").Schema(linesTable("shown", infolists.TextEntry("name").Label("What"),
		infolists.TextEntry("quantity").Label("How many"), infolists.TextEntry("price").Label("Price of one"), infolists.TextEntry("amount").Label("Amount")))
}

// ---- quotes ------------------------------------------------------------------

// QuoteRow is a quote on the screen.
type QuoteRow struct {
	ID       string  `json:"id"`
	Number   string  `json:"number"`
	Total    string  `json:"total"`
	Discount string  `json:"discount_text"`
	Tax      string  `json:"tax"`
	State    string  `json:"state"`
	Date     string  `json:"date"`
	SentOn   string  `json:"sent_on"`
	Answer   string  `json:"answer"`
	By       string  `json:"by"`
	Shown    []shown `json:"shown"`

	// what is filled in
	Paper
	Until string `json:"until"`
	Plus  string `json:"plus"`

	q          *sales.Quote
	open, over bool
	link, pdf  string
	wa         string
}

const (
	quoteDraft    = "Not sent"
	quoteSent     = "Waiting for an answer"
	quoteAccepted = "Said yes"
	quoteDeclined = "Said no"
	quoteBilled   = "Invoice made"
	quoteExpired  = "Too late"
)

var quoteColors = map[string]string{quoteDraft: "gray", quoteSent: "info", quoteAccepted: "success", quoteDeclined: "danger", quoteBilled: "success", quoteExpired: "warning"}

func (s *Screens) quoteRow(owner, base string, q *sales.Quote) *QuoteRow {
	sum := q.Sums
	r := &QuoteRow{ID: q.ID, Number: q.Number, Total: money(sum.Total, q.Currency), Date: s.cfg.Sales.Day(q.CreatedAt), By: q.By,
		Shown: showLines(q.Paper, q.Currency), Paper: paperOf(q.Paper, q.Currency), Until: q.Until, Plus: q.Plus, q: q,
		open: q.Status == sales.Draft || q.Status == sales.Sent, link: s.cfg.Site.Link(base, owner, sales.QuotePaper, q.ID),
		pdf: s.cfg.Site.PDF(base, owner, sales.QuotePaper, q.ID), wa: s.whatsapp(owner, sales.QuotePaper, q.ID, q.Customer.Phone)}
	r.over = r.open && s.cfg.Sales.Expired(q)
	r.Discount, r.Tax = extras(q.Discount, sum)
	if !q.SentAt.IsZero() {
		r.SentOn = s.cfg.Sales.Day(q.SentAt)
	}
	switch q.Status {
	case sales.Draft:
		r.State = quoteDraft
	case sales.Sent:
		r.State = quoteSent
	case sales.Accepted:
		r.State = quoteAccepted
	case sales.Declined:
		r.State = quoteDeclined
	case sales.Billed:
		r.State = quoteBilled
	}
	if r.over {
		r.State = quoteExpired
	}
	if !q.Answered.IsZero() {
		r.Answer = strings.Join(notEmpty(s.cfg.Sales.Day(q.Answered), q.AnswerBy, q.Reason), ", ")
	}
	return r
}

func notEmpty(list ...string) []string {
	var out []string
	for _, x := range list {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func extras(discount int64, sum *invoice.Invoice) (off, tax string) {
	if discount > 0 {
		off = money(discount, sum.Currency)
	}
	if sum.TaxTotal > 0 {
		tax = money(sum.TaxTotal, sum.Currency)
	}
	return off, tax
}

func (s *Screens) quotes() *filament.BaseResource[*QuoteRow] {
	res := resource[*QuoteRow](s, SlugQuotes, "Quote", "Quotes", "document-text", 1)
	res.RecordID(func(r *QuoteRow) string { return r.ID }).ViewAfterCreate().
		CanEdit(func(ctx *filament.Context, r *QuoteRow) bool { return s.edits(ctx) && (r == nil || r.open) }).
		CanDelete(func(ctx *filament.Context, r *QuoteRow) bool {
			return s.edits(ctx) && (r == nil || r.q.Status != sales.Billed)
		}).
		Tabs(&filament.ResourceTab{Key: "open", Label: "Open", Query: map[string]string{"show": "open"}},
			&filament.ResourceTab{Key: "yes", Label: "Said yes", Query: map[string]string{"show": "yes"}},
			&filament.ResourceTab{Key: "all", Label: "All"}).
		NavigationBadge(func(ctx *filament.Context) string {
			return s.count(ctx, func(owner string) (n int, err error) {
				list, err := s.cfg.Sales.Quotes(ctx.GoContext(), owner)
				for _, q := range list {
					if q.Status == sales.Accepted {
						n++
					}
				}
				return n, err
			})
		})
	res.Table(func(t *tables.Table[*QuoteRow]) *tables.Table[*QuoteRow] {
		return t.Columns(
			column("name", "Customer", func(r *QuoteRow) string { return r.Name }).Weight("bold").Searchable(),
			column("number", "Number", func(r *QuoteRow) string { return r.Number }),
			column("total", "Total", func(r *QuoteRow) string { return r.Total }),
			tables.BadgeColumn[*QuoteRow]("state").Label("Status").Colors(quoteColors).Value(func(r *QuoteRow) any { return r.State }),
			column("until", "Stands until", func(r *QuoteRow) string { return r.Until }).Toggleable(),
			column("date", "Written on", func(r *QuoteRow) string { return r.Date }).Toggleable(),
			column("sent_on", "Sent on", func(r *QuoteRow) string { return r.SentOn }).Toggleable().ToggledHiddenByDefault(),
			column("by", "By", func(r *QuoteRow) string { return r.By }).Toggleable().ToggledHiddenByDefault(),
		).HeaderActions(settingsAction[*QuoteRow](s)).Actions(s.quoteActions()...)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(quoteColors)
		state.Label("Status")
		return il.Schema(
			infolists.Section("Quote").Columns(3).Schema(
				infolists.TextEntry("name").Label("Customer").Weight("bold"), infolists.TextEntry("number").Label("Number"), state,
				infolists.TextEntry("total").Label("Total").Weight("bold"), infolists.TextEntry("discount_text").Label("Discount"), infolists.TextEntry("tax").Label("Tax"),
				infolists.TextEntry("until").Label("Stands until"), infolists.TextEntry("sent_on").Label("Sent on"), infolists.TextEntry("answer").Label("Their answer"),
				infolists.TextEntry("plus").Label(s.cfg.OnTop), infolists.TextEntry("phone").Label("Phone").Copyable(), infolists.TextEntry("email").Label("Email").Copyable(),
				infolists.TextEntry("note").Label("Note"), infolists.TextEntry("by").Label("Written by"),
			), whatSection())
	})
	res.Form(func(f *forms.Form) *forms.Form {
		extra := []forms.Component{forms.DatePicker("until").Label("Stands until").DefaultUsing(func(ctx context.Context) any {
			t, err := time.Parse(time.DateOnly, s.cfg.Sales.Today())
			if err != nil {
				return ""
			}
			return t.AddDate(0, 0, s.settings(filament.FromContext(ctx)).QuoteDays).Format(time.DateOnly)
		})}
		if s.cfg.Offers != nil {
			extra = append(extra, help(forms.Select("plus").Label(s.cfg.OnTop).OptionsUsing(s.offers).Searchable(), "Written on the quote, and not part of its total"))
		}
		return s.paperForm(f, extra...)
	})
	rows := func(ctx *filament.Context) ([]*QuoteRow, error) {
		owner := s.owner(ctx)
		all, err := s.cfg.Sales.Quotes(ctx.GoContext(), owner)
		if err != nil {
			return nil, err
		}
		base, err := s.cfg.Base(ctx.GoContext(), owner)
		out := make([]*QuoteRow, len(all))
		for i, q := range all {
			out[i] = s.quoteRow(owner, base, q)
		}
		return out, err
	}
	res.OnList(list(s, rows, func(r *QuoteRow) string { return r.Name + " " + r.Number + " " + r.Phone },
		func(r *QuoteRow, tab string) bool {
			return tab == "open" && r.open || tab == "yes" && (r.q.Status == sales.Accepted || r.q.Status == sales.Billed)
		}))
	res.OnFind(func(ctx *filament.Context, id string) (*QuoteRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		owner := s.owner(ctx)
		q, err := s.cfg.Sales.Quote(ctx.GoContext(), owner, id)
		if err != nil {
			return nil, explain(err)
		}
		base, err := s.cfg.Base(ctx.GoContext(), owner)
		return s.quoteRow(owner, base, q), err
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		q := sales.Quote{Currency: s.currency(ctx)}
		if id != "" {
			old, err := s.cfg.Sales.Quote(ctx.GoContext(), s.owner(ctx), id)
			if err != nil {
				return explain(err)
			}
			q = *old
		}
		if err := s.fill(ctx, &q.Paper, q.Currency, data); err != nil {
			return err
		}
		if v, ok := data["until"]; ok {
			q.Until = day(v)
		}
		if v, ok := data["plus"]; ok {
			q.Plus = text(v)
		}
		out, err := s.cfg.Sales.SaveQuote(ctx.GoContext(), s.owner(ctx), q)
		if err == nil && id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return explainForm(err, paperErrors...)
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Sales.DeleteQuote(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

func (s *Screens) offers(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if !s.edits(fc) {
		return nil
	}
	list, err := s.cfg.Offers(fc)
	if err != nil {
		slog.ErrorContext(ctx, "sales: offers", "error", err)
	}
	out := make([]forms.Option, len(list))
	for i, o := range list {
		out[i] = forms.Option{Value: o, Label: o}
	}
	return out
}

// count is a number for the menu, "" for none.
func (s *Screens) count(ctx *filament.Context, of func(owner string) (int, error)) string {
	if !s.sees(ctx) {
		return ""
	}
	n, err := of(s.owner(ctx))
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "sales: count", "error", err)
	}
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (s *Screens) quoteActions() []*tables.TableAction[*QuoteRow] {
	open := func(r *QuoteRow) bool { return r.open && !r.over }
	answered := func(yes bool) tables.ActionHandler[*QuoteRow] {
		return handle(s, func(ctx context.Context, fc *filament.Context, owner string, r *QuoteRow, data map[string]any) error {
			q, err := s.cfg.Sales.Answer(ctx, owner, r.ID, yes, "", text(data["reason"]))
			if err != nil {
				return explain(err, "reason")
			}
			s.event(ctx, owner, q)
			return nil
		})
	}
	out := sendActions(s, sales.QuotePaper, func(r *QuoteRow) string { return r.ID }, func(r *QuoteRow) string { return r.wa }, open)
	return append(out,
		tables.ViewAction[*QuoteRow](),
		tables.Action[*QuoteRow]("pdf").Label("PDF").Icon("heroicon-document-arrow-down").ReadOnly().URL(func(r *QuoteRow) string { return r.pdf }),
		tables.Action[*QuoteRow]("page").Label("Your customer's page").Icon("heroicon-arrow-top-right-on-square").ReadOnly().URL(func(r *QuoteRow) string { return r.link }),
		tables.EditAction[*QuoteRow]().Label("Change").Visible(func(r *QuoteRow) bool { return r.open }),
		action[*QuoteRow](s, "yes", "They said yes", "check-circle").Color("success").Visible(open).RequiresConfirmation().
			ModalDescription("When your customer told you, instead of answering on their page.").Handle(answered(true)).SuccessMessage("Well done! Now make the invoice."),
		action[*QuoteRow](s, "no", "They said no", "x-circle").Color("danger").Visible(func(r *QuoteRow) bool { return r.open }).
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.TextInput("reason").Label("Why").MaxLength(500).Placeholder("Too expensive"))
			}).Handle(answered(false)).SuccessMessage("Written down"),
		action[*QuoteRow](s, "bill", "Make the invoice", "receipt-tax").Color("primary").RequiresConfirmation().
			ModalDescription("It gets the lines of the quote. You can still change it before it gets its number.").
			Visible(func(r *QuoteRow) bool { return r.q.Status == sales.Accepted }).
			Handle(handle(s, func(ctx context.Context, fc *filament.Context, owner string, r *QuoteRow, _ map[string]any) error {
				if _, err := s.cfg.Sales.Bill(ctx, owner, r.ID, s.userName(fc)); err != nil {
					return explain(err)
				}
				if q, err := s.cfg.Sales.Quote(ctx, owner, r.ID); err == nil {
					s.event(ctx, owner, q)
				}
				return filament.ActionNotice("The invoice is on your Invoices screen. Give it its number and send it.")
			})),
		action[*QuoteRow](s, "reopen", "Take the answer back", "arrow-uturn-left").RequiresConfirmation().
			Visible(func(r *QuoteRow) bool { return r.q.Status == sales.Accepted || r.q.Status == sales.Declined }).
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *QuoteRow, _ map[string]any) error {
				_, err := s.cfg.Sales.Reopen(ctx, owner, r.ID)
				return explain(err)
			})).SuccessMessage("The quote is open again"),
	)
}

// ---- invoices ----------------------------------------------------------------

// InvoiceRow is an invoice on the screen.
type InvoiceRow struct {
	ID       string        `json:"id"`
	Number   string        `json:"number"`
	Total    string        `json:"total"`
	Discount string        `json:"discount_text"`
	Tax      string        `json:"tax"`
	Due      string        `json:"due"`
	Owed     string        `json:"owed"`
	PaidSum  string        `json:"paid"`
	Credited string        `json:"credited"`
	State    string        `json:"state"`
	Date     string        `json:"date"`
	SentOn   string        `json:"sent_on"`
	Quote    string        `json:"quote"`
	Why      string        `json:"why"`
	By       string        `json:"by"`
	Shown    []shown       `json:"shown"`
	Payments []paymentLine `json:"payments"`

	Paper

	inv       *invoice.Invoice
	link, pdf string
	wa        string
}

type paymentLine struct {
	Date      string `json:"date"`
	Amount    string `json:"amount"`
	Reference string `json:"reference"`
}

const (
	stateDraft    = "Draft"
	stateOpen     = "To be paid"
	stateLate     = "Late"
	statePaid     = "Paid"
	stateCanceled = "Canceled"
	stateLost     = "Given up"
)

var invoiceColors = map[string]string{stateDraft: "gray", stateOpen: "info", stateLate: "danger", statePaid: "success", stateCanceled: "gray", stateLost: "warning"}

func (s *Screens) state(inv *invoice.Invoice) string {
	switch inv.Status {
	case invoice.Draft:
		return stateDraft
	case invoice.Paid:
		return statePaid
	case invoice.Void:
		return stateCanceled
	case invoice.Uncollectible:
		return stateLost
	}
	if s.cfg.Sales.Overdue(inv) {
		return stateLate
	}
	return stateOpen
}

func (s *Screens) invoiceRow(owner, base string, inv *invoice.Invoice) *InvoiceRow {
	p, cur := sales.PaperOf(inv), inv.Currency
	r := &InvoiceRow{ID: inv.ID, Number: cmp.Or(inv.Number, "No number yet"), Total: money(inv.Total, cur), State: s.state(inv), Date: s.cfg.Sales.Day(inv.CreatedAt),
		SentOn: sales.SentOn(inv), Quote: sales.QuoteNumber(inv), Why: inv.StatusReason, By: sales.By(inv), Shown: showLines(p, cur), Paper: paperOf(p, cur), inv: inv}
	r.Discount, r.Tax = extras(p.Discount, inv)
	if inv.Number == "" {
		return r
	}
	r.Date, r.Due = s.cfg.Sales.Day(inv.IssuedAt), s.cfg.Sales.Day(inv.DueAt)
	if inv.Status == invoice.Open || inv.Status == invoice.Uncollectible {
		r.Owed = money(inv.AmountDue, cur)
	}
	if inv.AmountPaid > 0 {
		r.PaidSum = money(inv.AmountPaid, cur)
	}
	if inv.AmountCredited > 0 {
		r.Credited = money(inv.AmountCredited, cur)
	}
	for _, x := range inv.Payments {
		note := x.Note
		if x.Method == taxes.HeldAccount {
			note = strings.TrimPrefix(note+", tax they kept back", ", ")
		}
		r.Payments = append(r.Payments, paymentLine{s.cfg.Sales.Day(x.At), money(x.Amount, cur), note})
	}
	r.link, r.pdf = s.cfg.Site.Link(base, owner, sales.InvoicePaper, inv.ID), s.cfg.Site.PDF(base, owner, sales.InvoicePaper, inv.ID)
	r.wa = s.whatsapp(owner, sales.InvoicePaper, inv.ID, p.Customer.Phone)
	return r
}

func (s *Screens) invoices() *filament.BaseResource[*InvoiceRow] {
	res := resource[*InvoiceRow](s, SlugInvoices, "Invoice", "Invoices", "receipt-tax", 2)
	draft := func(ctx *filament.Context, r *InvoiceRow) bool {
		return s.edits(ctx) && (r == nil || r.inv.Status == invoice.Draft)
	}
	shows := func(r *InvoiceRow, tab string) bool {
		switch tab {
		case "owed":
			return r.inv.Status == invoice.Open
		case "late":
			return r.State == stateLate
		case "draft":
			return r.inv.Status == invoice.Draft
		case "paid":
			return r.inv.Status == invoice.Paid
		}
		return true
	}
	res.RecordID(func(r *InvoiceRow) string { return r.ID }).CanEdit(draft).CanDelete(draft).ViewAfterCreate().
		Tabs(&filament.ResourceTab{Key: "all", Label: "All"},
			&filament.ResourceTab{Key: "draft", Label: "Drafts", Query: map[string]string{"show": "draft"}},
			&filament.ResourceTab{Key: "owed", Label: "To be paid", Query: map[string]string{"show": "owed"}},
			&filament.ResourceTab{Key: "late", Label: "Late", Query: map[string]string{"show": "late"}},
			&filament.ResourceTab{Key: "paid", Label: "Paid", Query: map[string]string{"show": "paid"}}).
		NavigationBadge(func(ctx *filament.Context) string {
			return s.count(ctx, func(owner string) (n int, err error) {
				list, err := s.cfg.Sales.Invoices(ctx.GoContext(), owner)
				for _, inv := range list {
					if inv.Status == invoice.Draft || s.cfg.Sales.Overdue(inv) {
						n++
					}
				}
				return n, err
			})
		})
	res.Table(func(t *tables.Table[*InvoiceRow]) *tables.Table[*InvoiceRow] {
		return t.Columns(
			column("name", "Customer", func(r *InvoiceRow) string { return r.Name }).Weight("bold").Searchable(),
			column("number", "Number", func(r *InvoiceRow) string { return r.Number }),
			column("total", "Total", func(r *InvoiceRow) string { return r.Total }),
			column("owed", "Still to pay", func(r *InvoiceRow) string { return r.Owed }),
			tables.BadgeColumn[*InvoiceRow]("state").Label("Status").Colors(invoiceColors).Value(func(r *InvoiceRow) any { return r.State }),
			column("due", "Pay by", func(r *InvoiceRow) string { return r.Due }),
			column("date", "Date", func(r *InvoiceRow) string { return r.Date }).Toggleable(),
			column("sent_on", "Sent on", func(r *InvoiceRow) string { return r.SentOn }).Toggleable(),
			column("quote", "Quote", func(r *InvoiceRow) string { return r.Quote }).Toggleable().ToggledHiddenByDefault(),
			column("by", "By", func(r *InvoiceRow) string { return r.By }).Toggleable().ToggledHiddenByDefault(),
		).HeaderActions(settingsAction[*InvoiceRow](s)).Actions(s.invoiceActions()...).BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(invoiceColors)
		state.Label("Status")
		return il.Schema(
			infolists.Section("Invoice").Columns(3).Schema(
				infolists.TextEntry("name").Label("Customer").Weight("bold"), infolists.TextEntry("number").Label("Number"), state,
				infolists.TextEntry("total").Label("Total").Weight("bold"), infolists.TextEntry("owed").Label("Still to pay").Weight("bold"), infolists.TextEntry("paid").Label("Paid"),
				infolists.TextEntry("discount_text").Label("Discount"), infolists.TextEntry("tax").Label("Tax"), infolists.TextEntry("credited").Label("Credited"),
				infolists.TextEntry("date").Label("Date"), infolists.TextEntry("due").Label("Pay by"), infolists.TextEntry("sent_on").Label("Sent on"),
				infolists.TextEntry("phone").Label("Phone").Copyable(), infolists.TextEntry("email").Label("Email").Copyable(), infolists.TextEntry("quote").Label("From quote"),
				infolists.TextEntry("why").Label("Why"), infolists.TextEntry("note").Label("Note"), infolists.TextEntry("by").Label("Written by"),
			), whatSection(),
			infolists.Section("Payments").Schema(linesTable("payments", infolists.TextEntry("date").Label("Day"),
				infolists.TextEntry("amount").Label("Amount"), infolists.TextEntry("reference").Label("Reference"))))
	})
	res.Form(func(f *forms.Form) *forms.Form { return s.paperForm(f, daysField()) })
	rows := func(ctx *filament.Context) ([]*InvoiceRow, error) {
		owner := s.owner(ctx)
		all, err := s.cfg.Sales.Invoices(ctx.GoContext(), owner)
		if err != nil {
			return nil, err
		}
		base, err := s.cfg.Base(ctx.GoContext(), owner)
		out := make([]*InvoiceRow, len(all))
		for i, inv := range all {
			out[i] = s.invoiceRow(owner, base, inv)
		}
		return out, err
	}
	res.OnList(list(s, rows, func(r *InvoiceRow) string { return r.Name + " " + r.Number + " " + r.Phone }, shows))
	res.OnFind(func(ctx *filament.Context, id string) (*InvoiceRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		owner := s.owner(ctx)
		inv, err := s.cfg.Sales.Invoice(ctx.GoContext(), owner, id)
		if err != nil {
			return nil, explain(err)
		}
		base, err := s.cfg.Base(ctx.GoContext(), owner)
		return s.invoiceRow(owner, base, inv), err
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		p, cur := sales.Paper{}, ""
		if id != "" {
			old, err := s.cfg.Sales.Invoice(ctx.GoContext(), s.owner(ctx), id)
			if err != nil {
				return explain(err)
			}
			p, cur = sales.PaperOf(old), old.Currency
		} else {
			cur = s.currency(ctx)
		}
		if err := s.fill(ctx, &p, cur, data); err != nil {
			return err
		}
		out, err := s.cfg.Sales.SaveInvoice(ctx.GoContext(), s.owner(ctx), id, p)
		if err == nil && id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return explainForm(err, paperErrors...)
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Sales.DeleteInvoice(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

func (s *Screens) invoiceActions() []*tables.TableAction[*InvoiceRow] {
	is := func(want ...invoice.Status) func(*InvoiceRow) bool {
		return func(r *InvoiceRow) bool {
			for _, x := range want {
				if r.inv.Status == x {
					return true
				}
			}
			return false
		}
	}
	numbered := func(r *InvoiceRow) bool { return r.inv.Number != "" }
	reason := func(label, hint string) func(f *forms.Form) *forms.Form {
		return func(f *forms.Form) *forms.Form {
			return f.Schema(forms.TextInput("reason").Label(label).MaxLength(300).Placeholder(hint))
		}
	}
	out := []*tables.TableAction[*InvoiceRow]{
		action[*InvoiceRow](s, "issue", "Give it its number", "check-circle").Color("primary").Visible(is(invoice.Draft)).RequiresConfirmation().
			ModalDescription("Then it can't be changed any more, and you can send it. It goes into your accounting.").
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *InvoiceRow, _ map[string]any) error {
				inv, err := s.cfg.Sales.Issue(ctx, owner, r.ID)
				if err != nil {
					return explain(err)
				}
				return filament.ActionNotice("It is invoice " + inv.Number + " now. Send it to your customer.")
			})),
	}
	out = append(out, sendActions(s, sales.InvoicePaper, func(r *InvoiceRow) string { return r.ID }, func(r *InvoiceRow) string { return r.wa }, is(invoice.Open, invoice.Paid))...)
	return append(out,
		action[*InvoiceRow](s, "pay", "They paid", "banknotes").Color("success").Visible(is(invoice.Open, invoice.Uncollectible)).
			ModalHeading("Write down a payment").ModalDescription("It goes into your accounting.").
			Form(func(f *forms.Form) *forms.Form {
				fields := []forms.Component{
					forms.TextInput("amount").Label("Amount").Numeric().HelperText("Empty: all that is still to pay"),
					forms.DatePicker("date").Label("Paid on").Required().DefaultUsing(func(context.Context) any { return s.cfg.Sales.Today() }),
				}
				if s.cfg.Books != nil {
					fields = append(fields, forms.Select("money").Label("Where the money went").Required().OptionsUsing(s.moneyAccounts).
						DefaultUsing(func(ctx context.Context) any {
							if list := s.moneyAccounts(ctx); len(list) > 0 {
								return list[0].Value
							}
							return ""
						}))
				}
				return f.Schema(append(fields, forms.TextInput("reference").Label("Reference").MaxLength(100).Placeholder("Bank reference or cheque number"),
					forms.TextInput("held").Label("Of this, tax they kept back").Numeric().HelperText(cmp.Or(s.cfg.HeldHelp, "Leave empty when you got it all")).
						RequiresFeature(func(ctx context.Context) bool { return s.cfg.Sales.HoldsTax(ctx, s.owner(filament.FromContext(ctx))) }))...)
			}).
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *InvoiceRow, data map[string]any) error {
				inv, err := s.cfg.Sales.Invoice(ctx, owner, r.ID)
				if err != nil {
					return explain(err)
				}
				amount := inv.AmountDue
				if text(data["amount"]) != "" {
					if amount, err = minor("amount", data["amount"], inv.Currency); err != nil {
						return err
					}
				}
				held, err := minor("held", data["held"], inv.Currency)
				if err != nil {
					return err
				}
				inv, err = s.cfg.Sales.Pay(ctx, owner, r.ID, sales.Payment{Amount: amount, Held: held, Date: day(data["date"]), Money: text(data["money"]), Reference: text(data["reference"])})
				if err != nil {
					return explain(err, "amount", "held", "date", "money", "reference")
				}
				if inv.AmountDue > 0 {
					return filament.ActionNotice(money(amount, inv.Currency) + " written down. " + money(inv.AmountDue, inv.Currency) + " is still to pay.")
				}
				return filament.ActionNotice("Invoice " + inv.Number + " is paid")
			})),
		tables.ViewAction[*InvoiceRow](),
		tables.Action[*InvoiceRow]("pdf").Label("PDF").Icon("heroicon-document-arrow-down").ReadOnly().Visible(numbered).URL(func(r *InvoiceRow) string { return r.pdf }),
		tables.Action[*InvoiceRow]("page").Label("Your customer's page").Icon("heroicon-arrow-top-right-on-square").ReadOnly().Visible(numbered).
			URL(func(r *InvoiceRow) string { return r.link }),
		tables.EditAction[*InvoiceRow]().Label("Change").Visible(is(invoice.Draft)),
		action[*InvoiceRow](s, "undo", "Take the last payment back", "arrow-uturn-left").
			ModalDescription("For a payment written down by mistake. Your accounting gets the opposite entry.").RequiresConfirmation().
			Visible(func(r *InvoiceRow) bool { return len(r.inv.Payments) > 0 }).
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *InvoiceRow, _ map[string]any) error {
				_, err := s.cfg.Sales.UndoPayment(ctx, owner, r.ID)
				return explain(err)
			})).SuccessMessage("Payment taken back"),
		action[*InvoiceRow](s, "credit", "Take something off", "receipt-percent").Visible(is(invoice.Open)).ModalHeading("Write a credit note").
			ModalDescription("Your customer pays less. They can open the credit note on the invoice's page.").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.TextInput("amount").Label("How much less, tax included").Numeric().Required(),
					forms.TextInput("reason").Label("Why").MaxLength(300).Placeholder("One visit less"))
			}).
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *InvoiceRow, data map[string]any) error {
				amount, err := minor("amount", data["amount"], r.inv.Currency)
				if err != nil {
					return err
				}
				cn, err := s.cfg.Sales.Credit(ctx, owner, r.ID, amount, text(data["reason"]))
				if err != nil {
					return explain(err, "amount", "reason")
				}
				return filament.ActionNotice("Credit note " + cn.Number + " written")
			})),
		action[*InvoiceRow](s, "cancel", "Cancel the invoice", "x-circle").Color("danger").
			Visible(func(r *InvoiceRow) bool { return r.inv.Status == invoice.Open && r.inv.AmountPaid == 0 }).
			ModalDescription("Nobody has to pay it any more. It keeps its number.").Form(reason("Why", "Written by mistake")).
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *InvoiceRow, data map[string]any) error {
				_, err := s.cfg.Sales.Cancel(ctx, owner, r.ID, text(data["reason"]))
				return explain(err, "reason")
			})).SuccessMessage("Invoice canceled"),
		action[*InvoiceRow](s, "give_up", "They will never pay", "x-mark").Color("danger").Visible(func(r *InvoiceRow) bool { return r.State == stateLate }).
			ModalDescription("What is still to pay becomes a loss in your accounting. If they pay after all, you can still write it down.").Form(reason("Why", "The shop has closed")).
			Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *InvoiceRow, data map[string]any) error {
				_, err := s.cfg.Sales.GiveUp(ctx, owner, r.ID, text(data["reason"]))
				return explain(err, "reason")
			})).SuccessMessage("Written down as a loss"),
	)
}

// ---- repeating invoices --------------------------------------------------------

// RepeatRow is a repeating invoice on the screen.
type RepeatRow struct {
	ID    string  `json:"id"`
	Total string  `json:"total"`
	Every string  `json:"every"`
	State string  `json:"state"`
	Made  int     `json:"made"`
	Shown []shown `json:"shown"`

	Paper
	Months string `json:"months"`
	Next   string `json:"next"`
	Last   string `json:"last"`

	off, over bool
}

var often = []forms.Option{{Value: "1", Label: "Every month"}, {Value: "2", Label: "Every 2 months"}, {Value: "3", Label: "Every 3 months"},
	{Value: "6", Label: "Every 6 months"}, {Value: "12", Label: "Every year"}}

const (
	repeatOn   = "Running"
	repeatOff  = "Stopped"
	repeatOver = "Ended"
)

func repeatRow(x *sales.Repeat) *RepeatRow {
	r := &RepeatRow{ID: x.ID, Total: money(x.Total, x.Currency), State: repeatOn, Made: x.Made, Shown: showLines(x.Paper, x.Currency), Paper: paperOf(x.Paper, x.Currency),
		Months: strconv.Itoa(x.Months), Next: x.Next, Last: x.Last, off: x.Off, over: x.Over() && !x.Off}
	for _, o := range often {
		if o.Value == r.Months {
			r.Every = o.Label
		}
	}
	switch {
	case x.Off:
		r.State = repeatOff
	case r.over:
		r.State = repeatOver
	}
	return r
}

func (s *Screens) repeats() *filament.BaseResource[*RepeatRow] {
	res := resource[*RepeatRow](s, SlugRepeats, "Repeating invoice", "Repeating invoices", "arrow-path", 3)
	colors := map[string]string{repeatOn: "success", repeatOff: "gray", repeatOver: "gray"}
	edit := func(ctx *filament.Context, _ *RepeatRow) bool { return s.edits(ctx) }
	res.RecordID(func(r *RepeatRow) string { return r.ID }).CanEdit(edit).CanDelete(edit)
	res.Table(func(t *tables.Table[*RepeatRow]) *tables.Table[*RepeatRow] {
		return t.Columns(
			column("name", "Customer", func(r *RepeatRow) string { return r.Name }).Weight("bold").Searchable(),
			column("total", "Total", func(r *RepeatRow) string { return r.Total }),
			column("every", "How often", func(r *RepeatRow) string { return r.Every }),
			column("next", "Next one", func(r *RepeatRow) string {
				if r.off || r.over {
					return ""
				}
				return r.Next
			}),
			tables.BadgeColumn[*RepeatRow]("state").Label("Status").Colors(colors).Value(func(r *RepeatRow) any { return r.State }),
			column("made", "Written so far", func(r *RepeatRow) string { return strconv.Itoa(r.Made) }).Toggleable(),
		).Actions(tables.ViewAction[*RepeatRow](), tables.EditAction[*RepeatRow]().Label("Change"),
			s.stop("stop", "Stop", "x-circle", true, "No more invoices are written until you start it again."),
			s.stop("start", "Start again", "arrow-path", false, "The next invoice is written on its day. Change the day first if it is over."))
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(colors)
		state.Label("Status")
		return il.Schema(infolists.Section("Repeating invoice").Columns(3).Schema(
			infolists.TextEntry("name").Label("Customer").Weight("bold"), infolists.TextEntry("total").Label("Total").Weight("bold"), state,
			infolists.TextEntry("every").Label("How often"), infolists.TextEntry("next").Label("Next one"), infolists.TextEntry("last").Label("Last day"),
			infolists.TextEntry("made").Label("Written so far"), infolists.TextEntry("phone").Label("Phone"), infolists.TextEntry("email").Label("Email"),
			infolists.TextEntry("note").Label("Note"),
		), whatSection())
	})
	res.Form(func(f *forms.Form) *forms.Form {
		next := forms.DatePicker("next").Label("Next invoice on").Required().DefaultUsing(func(context.Context) any { return s.cfg.Sales.Today() })
		next.HelperText("It is written as a draft that day, for you to look at and send")
		return s.paperForm(f, forms.Select("months").Label("How often").Required().OptionList(often...).Default("1"), next,
			help(forms.DatePicker("last").Label("Until"), "Empty: until you stop it"), daysField())
	})
	res.OnList(list(s, func(ctx *filament.Context) ([]*RepeatRow, error) {
		all, err := s.cfg.Sales.Repeats(ctx.GoContext(), s.owner(ctx))
		out := make([]*RepeatRow, len(all))
		for i, x := range all {
			out[i] = repeatRow(x)
		}
		return out, err
	}, func(r *RepeatRow) string { return r.Name }, func(*RepeatRow, string) bool { return true }))
	res.OnFind(func(ctx *filament.Context, id string) (*RepeatRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		x, err := s.cfg.Sales.Repeat(ctx.GoContext(), s.owner(ctx), id)
		if err != nil {
			return nil, explain(err)
		}
		return repeatRow(x), nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		x := sales.Repeat{Currency: s.currency(ctx)}
		if id != "" {
			old, err := s.cfg.Sales.Repeat(ctx.GoContext(), s.owner(ctx), id)
			if err != nil {
				return explain(err)
			}
			x = *old
		}
		if err := s.fill(ctx, &x.Paper, x.Currency, data); err != nil {
			return err
		}
		if v, ok := data["months"]; ok {
			n, err := whole("months", v)
			if err != nil {
				return err
			}
			x.Months = n
		}
		for k, to := range map[string]*string{"next": &x.Next, "last": &x.Last} {
			if v, ok := data[k]; ok {
				*to = day(v)
			}
		}
		out, err := s.cfg.Sales.SaveRepeat(ctx.GoContext(), s.owner(ctx), x)
		if err == nil && id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return explainForm(err, paperErrors...)
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Sales.DeleteRepeat(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

func (s *Screens) stop(name, label, icon string, off bool, what string) *tables.TableAction[*RepeatRow] {
	return action[*RepeatRow](s, name, label, icon).RequiresConfirmation().ModalDescription(what).
		Visible(func(r *RepeatRow) bool { return r.off != off && !r.over }).
		Handle(handle(s, func(ctx context.Context, _ *filament.Context, owner string, r *RepeatRow, _ map[string]any) error {
			x, err := s.cfg.Sales.Repeat(ctx, owner, r.ID)
			if err != nil {
				return explain(err)
			}
			x.Off = off
			_, err = s.cfg.Sales.SaveRepeat(ctx, owner, *x)
			return explain(err)
		}))
}

// ---- price list ----------------------------------------------------------------

// ItemRow is something on the price list.
type ItemRow struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
	About string  `json:"about"`
	shown string
}

func (s *Screens) items() *filament.BaseResource[*ItemRow] {
	res := resource[*ItemRow](s, SlugItems, "Service or product", "Price list", "tag", 4)
	edit := func(ctx *filament.Context, _ *ItemRow) bool { return s.edits(ctx) }
	res.RecordID(func(r *ItemRow) string { return r.ID }).CanEdit(edit).CanDelete(edit)
	row := func(it sales.Item, cur string) *ItemRow {
		return &ItemRow{it.ID, it.Name, units(it.Price, cur), it.About, money(it.Price, cur)}
	}
	res.Table(func(t *tables.Table[*ItemRow]) *tables.Table[*ItemRow] {
		return t.Columns(
			column("name", "Name", func(r *ItemRow) string { return r.Name }).Weight("bold").Searchable(),
			column("price", "Price", func(r *ItemRow) string { return r.shown }),
			column("about", "For your team", func(r *ItemRow) string { return r.About }).Toggleable(),
		).Actions(tables.EditAction[*ItemRow]().Label("Change"))
	})
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Section("Service or product").Description("Something you sell yourself, such as setup, training, a visit or a printer.").Columns(2).Schema(
			forms.TextInput("name").Label("Name").Required().MaxLength(200).Placeholder("Setup and training"),
			forms.TextInput("price").Label("Price").Numeric().Required(),
			forms.Textarea("about").Label("For your team").Rows(3).ColumnSpan(2).HelperText("What is part of it. Customers don't see this")))
	})
	res.OnList(list(s, func(ctx *filament.Context) ([]*ItemRow, error) {
		all, err := s.cfg.Sales.Items(ctx.GoContext(), s.owner(ctx))
		cur, out := s.currency(ctx), make([]*ItemRow, len(all))
		for i, it := range all {
			out[i] = row(it, cur)
		}
		return out, err
	}, func(r *ItemRow) string { return r.Name }, func(*ItemRow, string) bool { return true }))
	res.OnFind(func(ctx *filament.Context, id string) (*ItemRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		it, err := s.cfg.Sales.Item(ctx.GoContext(), s.owner(ctx), id)
		if err != nil {
			return nil, explain(err)
		}
		return row(*it, s.currency(ctx)), nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		it := sales.Item{}
		if id != "" {
			old, err := s.cfg.Sales.Item(ctx.GoContext(), s.owner(ctx), id)
			if err != nil {
				return explain(err)
			}
			it = *old
		}
		if v, ok := data["name"]; ok {
			it.Name = text(v)
		}
		if v, ok := data["about"]; ok {
			it.About = text(v)
		}
		if v, ok := data["price"]; ok {
			n, err := minor("price", v, s.currency(ctx))
			if err != nil {
				return err
			}
			it.Price = n
		}
		out, err := s.cfg.Sales.SaveItem(ctx.GoContext(), s.owner(ctx), it)
		if err == nil && id == "" {
			filament.SetCreatedID(ctx, out.ID)
		}
		return explainForm(err, "name", "price")
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Sales.DeleteItem(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

// ---- dashboard -----------------------------------------------------------------

// Widget shows on the dashboard who owes the owner money, who should have paid first at the top.
func (s *Screens) Widget() *widgets.TableWidget {
	owed := func(ctx *filament.Context) []*invoice.Invoice {
		if !s.sees(ctx) {
			return nil
		}
		all, err := s.cfg.Sales.Invoices(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			slog.ErrorContext(ctx.GoContext(), "sales: who owes", "error", err)
		}
		var out []*invoice.Invoice
		for _, inv := range all {
			if inv.Status == invoice.Open {
				out = append(out, inv)
			}
		}
		slices.SortFunc(out, func(a, b *invoice.Invoice) int { return a.DueAt.Compare(b.DueAt) })
		return out
	}
	w := widgets.NewTableWidget("Who still has to pay you").
		Columns(widgets.TableWidgetColumn{Name: "name", Label: "Customer"}, widgets.TableWidgetColumn{Name: "number", Label: "Invoice"},
			widgets.TableWidgetColumn{Name: "owed", Label: "Still to pay"}, widgets.TableWidgetColumn{Name: "due", Label: "Pay by"}).
		Rows(func(ctx *filament.Context) []map[string]any {
			var out []map[string]any
			for _, inv := range owed(ctx) {
				if len(out) == 5 {
					break
				}
				due := s.cfg.Sales.Day(inv.DueAt)
				if s.cfg.Sales.Overdue(inv) {
					due = fmt.Sprintf("%s (late)", due)
				}
				out = append(out, map[string]any{"name": sales.Who(inv).Name, "number": inv.Number, "owed": money(inv.AmountDue, inv.Currency), "due": due,
					widgets.RowURL: strings.TrimRight(ctx.Panel().GetPath(), "/") + "/resources/" + SlugInvoices + "/" + url.PathEscape(inv.ID)})
			}
			return out
		})
	w.Span(3).Key("sales-owed").VisibleWhen(func(ctx *filament.Context) bool { return len(owed(ctx)) > 0 })
	return w
}
