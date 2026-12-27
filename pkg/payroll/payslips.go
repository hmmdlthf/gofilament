package payroll

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/payroll"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// PayslipRow is one person's salary for one month.
type PayslipRow struct {
	ID        string `json:"id"`
	Month     string `json:"month"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	Earned    string `json:"earned"`
	TakenOff  string `json:"taken_off"`
	Net       string `json:"net"`
	Cost      string `json:"cost"`
	State     string `json:"state"`
	Problem   string `json:"problem"`
	PaidOn    string `json:"paid_on"`
	Reference string `json:"reference"`
	By        string `json:"by"`
	Bank      string `json:"bank"`

	// what is filled in
	Per          string    `json:"per"`
	Days         float64   `json:"days,omitempty"`
	UnpaidDays   float64   `json:"unpaid_days,omitempty"`
	Hours        float64   `json:"hours,omitempty"`
	Items        []itemRow `json:"items"`
	Tax          *float64  `json:"tax"`
	KeepAdvances bool      `json:"keep_advances"`
	Note         string    `json:"note"`

	slip payroll.Payslip
	link string
}

const (
	statePaid  = "Paid"
	stateReady = "To pay"
	stateStuck = "Not ready"
)

func (s *Screens) payslipRow(owner string, x payroll.Payslip) *PayslipRow {
	cur, in := x.Person.Currency, x.Input
	r := &PayslipRow{ID: x.ID, Month: monthName(x.Month), Name: x.Person.Name, Title: x.Person.Title, Earned: money(x.Sheet.Gross, cur),
		TakenOff: money(x.Sheet.Gross-x.Sheet.Net, cur), Net: money(x.Sheet.Net, cur), Cost: money(x.Sheet.Cost, cur), State: stateReady,
		Problem: x.Problem, PaidOn: x.PaidOn, Reference: x.Reference, By: x.By, Bank: strings.ReplaceAll(x.Person.Bank, "\n", ", "),
		Per: string(x.Person.Per), Days: in.Days, UnpaidDays: in.UnpaidDays, Hours: in.Hours, Items: itemRows(in.Items, cur), KeepAdvances: in.KeepAdvances,
		Note: in.Note, slip: x, link: s.link(owner, x.ID)}
	if in.Tax != nil {
		n := units(*in.Tax, cur)
		r.Tax = &n
	}
	if x.Person.Per == payroll.PerDay && in.Days == 0 && r.Problem == "" {
		r.Problem = "Fill in the days they worked"
	}
	if r.Problem != "" {
		r.Problem = strings.ToUpper(r.Problem[:1]) + r.Problem[1:]
	}
	switch {
	case x.Paid:
		r.State, r.Problem = statePaid, ""
	case r.Problem != "":
		r.State = stateStuck
	}
	return r
}

func payslipTable(t *tables.Table[*PayslipRow]) *tables.Table[*PayslipRow] {
	return t.Columns(
		column("name", "Name", func(r *PayslipRow) string { return r.Name }).Weight("bold").Searchable(),
		column("month", "Month", func(r *PayslipRow) string { return r.Month }),
		column("earned", "Earned", func(r *PayslipRow) string { return r.Earned }),
		column("taken_off", "Taken off", func(r *PayslipRow) string { return r.TakenOff }),
		column("net", "They get", func(r *PayslipRow) string { return r.Net }).Weight("bold"),
		tables.BadgeColumn[*PayslipRow]("state").Label("Status").
			Colors(map[string]string{statePaid: "success", stateReady: "warning", stateStuck: "danger"}).
			Value(func(r *PayslipRow) any { return r.State }),
		column("problem", "To do", func(r *PayslipRow) string { return r.Problem }).Toggleable(),
		column("paid_on", "Paid on", func(r *PayslipRow) string { return r.PaidOn }).Toggleable(),
		column("cost", "Costs you", func(r *PayslipRow) string { return r.Cost }).Toggleable().ToggledHiddenByDefault(),
		column("bank", "Bank account", func(r *PayslipRow) string { return r.Bank }).Toggleable().ToggledHiddenByDefault(),
	)
}

func pdfAction() *tables.TableAction[*PayslipRow] {
	return tables.Action[*PayslipRow]("pdf").Label("Payslip").Icon("heroicon-document-text").ReadOnly().
		URL(func(r *PayslipRow) string { return r.link }).
		Visible(func(r *PayslipRow) bool { return r.State != stateStuck })
}

func payslipInfo(sections ...infolists.Entry) func(il *infolists.Infolist) *infolists.Infolist {
	return func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("Payslip").Columns(3).Schema(append([]infolists.Entry{
			infolists.TextEntry("name").Label("Name"), infolists.TextEntry("month").Label("Month"), infolists.TextEntry("state").Label("Status"),
			infolists.TextEntry("earned").Label("Earned"), infolists.TextEntry("taken_off").Label("Taken off"), infolists.TextEntry("net").Label("To pay out"),
			infolists.TextEntry("paid_on").Label("Paid on"), infolists.TextEntry("reference").Label("Reference"),
		}, sections...)...))
	}
}

// SheetRow is a line of a payslip.
type SheetRow struct {
	ID      string `json:"id"`
	What    string `json:"what"`
	Earned  string `json:"earned"`
	Taken   string `json:"taken"`
	OnTop   string `json:"on_top"`
	Counted string `json:"counted"`
}

func rate(n int64) string { return strconv.FormatFloat(float64(n)/100, 'f', -1, 64) + "%" }

func sheetRows(x *payroll.Payslip) []*SheetRow {
	cur := x.Person.Currency
	var out []*SheetRow
	add := func(r SheetRow) {
		r.ID = strconv.Itoa(len(out) + 1)
		out = append(out, &r)
	}
	taken := func(advanceOrDeduction bool) {
		for _, l := range x.Sheet.Lines {
			if off := l.AdvanceID != "" || l.Kind == payroll.Deduction; off != advanceOrDeduction {
				continue
			} else if off {
				add(SheetRow{What: l.Name, Taken: money(-l.Amount, cur)})
			} else {
				add(SheetRow{What: l.Name, Earned: money(l.Amount, cur)})
			}
		}
	}
	taken(false)
	for _, h := range x.Sheet.Shares {
		r := SheetRow{What: h.Name, Counted: "On " + money(x.Sheet.Counted, cur)}
		if h.Employee > 0 {
			r.Taken = money(h.Employee, cur) + " (" + rate(h.Rate) + ")"
		}
		if h.Employer > 0 {
			r.OnTop = money(h.Employer, cur) + " (" + rate(h.EmpRate) + ")"
		}
		add(r)
	}
	if x.Sheet.Tax > 0 {
		add(SheetRow{What: x.Sheet.TaxName, Taken: money(x.Sheet.Tax, cur), Counted: "On " + money(x.Sheet.Taxable, cur)})
	}
	taken(true)
	return out
}

// lines shows how a payslip was worked out.
func (s *Screens) lines(find func(ctx *filament.Context, id string) (*PayslipRow, error)) filament.RelationManager {
	rm := filament.NewRelationManager[*SheetRow]("lines", "How it is worked out")
	rm.Icon("calculator").RecordID(func(r *SheetRow) string { return r.ID })
	rm.Table(func(t *tables.Table[*SheetRow]) *tables.Table[*SheetRow] {
		return t.Columns(
			tables.TextColumn[*SheetRow]("what").Label("What").Weight("bold"),
			tables.TextColumn[*SheetRow]("earned").Label("Earned"),
			tables.TextColumn[*SheetRow]("taken").Label("Taken off"),
			tables.TextColumn[*SheetRow]("on_top").Label("The employer pays on top"),
			tables.TextColumn[*SheetRow]("counted").Label("Counted"),
		)
	})
	rm.OnList(func(ctx *filament.Context, parentID string, _, _, _ string, _, _ int) ([]*SheetRow, int, error) {
		r, err := find(ctx, parentID)
		if err != nil {
			return nil, 0, err
		}
		rows := sheetRows(&r.slip)
		return rows, len(rows), nil
	})
	return rm
}

// months are offered newest first: this one, and the five before.
func (s *Screens) months(context.Context) []forms.Option {
	first, _ := time.Parse("2006-01", s.cfg.Payroll.Today()[:7])
	var out []forms.Option
	for i := range 6 {
		m := first.AddDate(0, -i, 0).Format("2006-01")
		out = append(out, forms.Option{Value: m, Label: monthName(m)})
	}
	return out
}

// usualMonth is this month in its second half, else the one before.
func (s *Screens) usualMonth(context.Context) any {
	today, _ := time.Parse("2006-01-02", s.cfg.Payroll.Today())
	return today.AddDate(0, 0, -15).Format("2006-01")
}

func (s *Screens) monthField() forms.Component {
	return forms.Select("month").Label("Month").Required().OptionsUsing(s.months).DefaultUsing(s.usualMonth)
}

func (s *Screens) payslips() *filament.BaseResource[*PayslipRow] {
	res := resource[*PayslipRow](s, SlugPayslips, "Payslip", "Payslips", "document-text", 12)
	open := func(ctx *filament.Context, r *PayslipRow) bool { return s.edits(ctx) && (r == nil || !r.slip.Paid) }
	res.RecordID(func(r *PayslipRow) string { return r.ID }).CanEdit(open).CanDelete(open)
	res.Table(func(t *tables.Table[*PayslipRow]) *tables.Table[*PayslipRow] {
		return payslipTable(t).
			Filters(tables.RefinedFilter("month").Label("Month"), tables.RefinedFilter("state").Label("Status"), tables.RefinedFilter("name").Label("Name")).
			HeaderActions(s.make(), s.payAll()).
			Actions(tables.ViewAction[*PayslipRow](), tables.EditAction[*PayslipRow](), s.pay(), pdfAction(), s.undoPay()).
			BulkActions(tables.ExportBulkAction())
	})
	rows := func(ctx *filament.Context) ([]*PayslipRow, error) {
		owner := s.owner(ctx)
		all, err := s.cfg.Payroll.Payslips(ctx.GoContext(), owner)
		out := make([]*PayslipRow, len(all))
		for i, x := range all {
			out[i] = s.payslipRow(owner, x)
		}
		return out, err
	}
	find := func(ctx *filament.Context, id string) (*PayslipRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		x, err := s.cfg.Payroll.Payslip(ctx.GoContext(), s.owner(ctx), id)
		if err != nil {
			return nil, explain(err)
		}
		return s.payslipRow(s.owner(ctx), *x), nil
	}
	res.OnList(list(s.sees, rows, func(r *PayslipRow) string { return r.Name + " " + r.Reference }, map[string]func(*PayslipRow) string{
		"month": func(r *PayslipRow) string { return r.Month }, "state": func(r *PayslipRow) string { return r.State },
		"name": func(r *PayslipRow) string { return r.Name }}))
	res.OnFind(find)
	res.Infolist(payslipInfo(infolists.TextEntry("cost").Label("Costs you, with contributions"), infolists.TextEntry("problem").Label("To do"),
		infolists.TextEntry("bank").Label("Bank account"), infolists.TextEntry("note").Label("Note"), infolists.TextEntry("by").Label("Paid by")))
	res.Relations(s.lines(find))
	res.Form(s.payslipForm)
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		r, err := find(ctx, id)
		if err != nil {
			return err
		}
		in, err := readInput(r.slip.Input, data, r.slip.Person.Currency)
		if err != nil {
			return err
		}
		_, err = s.cfg.Payroll.FillPayslip(ctx.GoContext(), s.owner(ctx), id, in)
		return explainForm(err, "items", "days", "unpaid_days", "hours", "tax")
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Payroll.DeletePayslip(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

func readInput(in payroll.Input, data map[string]any, currency string) (payroll.Input, error) {
	for k, to := range map[string]*float64{"days": &in.Days, "unpaid_days": &in.UnpaidDays, "hours": &in.Hours} {
		if v, ok := data[k]; ok {
			n, err := number(k, v)
			if err != nil {
				return in, err
			}
			*to = n
		}
	}
	if v, ok := data["tax"]; ok {
		in.Tax = nil
		if text(v) != "" {
			n, err := minor("tax", v, currency)
			if err != nil {
				return in, err
			}
			in.Tax = &n
		}
	}
	if v, ok := data["keep_advances"]; ok {
		in.KeepAdvances = truthy(v)
	}
	if v, ok := data["note"]; ok {
		in.Note = text(v)
	}
	if _, ok := data["items"]; ok {
		items, err := readItems(data, currency)
		if err != nil {
			return in, err
		}
		in.Items = items
	}
	return in, nil
}

func (s *Screens) payslipForm(f *forms.Form) *forms.Form {
	unpaid := "Each takes off one day of this month's salary"
	if s.cfg.CountsLeave {
		unpaid = "Only what isn't in Leave: approved unpaid leave is off already"
	}
	return f.Schema(
		forms.Hidden("per"),
		forms.Section("This month").Columns(2).Schema(
			forms.TextInput("days").Label("Days worked").Numeric().VisibleWhen("per", string(payroll.PerDay)),
			forms.TextInput("unpaid_days").Label("Days of unpaid leave").Numeric().VisibleWhen("per", string(payroll.PerMonth)).
				HelperText(unpaid),
			forms.TextInput("hours").Label("Hours of overtime").Numeric(),
		),
		forms.Section("Only this month").Description("Commission, a bonus, expenses you pay back, or something to take off.").
			Schema(itemsField("Add an amount")),
		forms.Section("Other").Columns(2).Schema(
			forms.Toggle("keep_advances").Label("Take nothing back of advances this month"),
			forms.TextInput("note").Label("Note on the payslip").MaxLength(300),
			forms.TextInput("tax").Label(s.cfg.Tax).Numeric().RequiresFeature(s.hasTax).
				HelperText("Leave empty to work it out. Type it for a month with a yearly bonus, which has its own tax table"),
		),
	)
}

// make adds the drafts of a month.
func (s *Screens) make() *tables.TableAction[*PayslipRow] {
	return action[*PayslipRow](s, "make", "Make payslips", "document-plus").Color("primary").
		ModalDescription("One for everyone who worked that month. You can fill in overtime, commission and leave before you pay.").
		Form(func(f *forms.Form) *forms.Form { return f.Schema(s.monthField()) }).
		Handle(func(ctx context.Context, _ *PayslipRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return filament.ErrForbidden
			}
			n, err := s.cfg.Payroll.MakePayslips(fc.GoContext(), s.owner(fc), text(data["month"]))
			switch {
			case err != nil:
				return explain(err, "month")
			case n == 0:
				return filament.ActionNotice("Everyone has a payslip for that month. Add people on Salaries first if someone is missing.")
			case n == 1:
				return filament.ActionNotice("1 payslip made")
			}
			return filament.ActionNotice(fmt.Sprintf("%d payslips made", n))
		})
}

// pay records that one was paid.
func (s *Screens) pay() *tables.TableAction[*PayslipRow] {
	return action[*PayslipRow](s, "pay", "Pay", "banknotes").Color("success").ModalHeading("Record the payment").
		ModalDescription("Pay the salary from your bank or in cash, then record it here. It goes into your accounting, and the payslip is final.").
		Visible(func(r *PayslipRow) bool { return r.State == stateReady }).
		Form(func(f *forms.Form) *forms.Form { return f.Schema(s.paymentFields()...) }).
		Handle(func(ctx context.Context, r *PayslipRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return filament.ErrForbidden
			}
			x, err := s.cfg.Payroll.Pay(fc.GoContext(), s.owner(fc), r.ID, s.payment(fc, data))
			if err != nil {
				return explain(err, paymentErrors...)
			}
			return filament.ActionNotice(money(x.Sheet.Net, x.Person.Currency) + " paid to " + x.Person.Name)
		})
}

// payAll pays everyone who is ready in a month.
func (s *Screens) payAll() *tables.TableAction[*PayslipRow] {
	return action[*PayslipRow](s, "pay_month", "Pay everyone", "banknotes").Color("primary").ModalHeading("Pay everyone of a month").
		ModalDescription("Pay the salaries from your bank or in cash, then record them all here at once. Payslips that aren't ready are left out.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(append([]forms.Component{s.monthField()}, s.paymentFields()...)...)
		}).
		Handle(func(ctx context.Context, _ *PayslipRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return filament.ErrForbidden
			}
			owner, month := s.owner(fc), text(data["month"])
			slips, err := s.cfg.Payroll.Payslips(fc.GoContext(), owner)
			if err != nil {
				return err
			}
			total, paid := map[string]int64{}, 0
			var out []string
			for _, x := range slips {
				if x.Paid || x.Month != month {
					continue
				}
				if r := s.payslipRow(owner, x); r.State == stateStuck {
					out = append(out, x.Person.Name)
					continue
				}
				done, err := s.cfg.Payroll.Pay(fc.GoContext(), owner, x.ID, s.payment(fc, data))
				if err != nil {
					err = explain(err, paymentErrors...)
					if paid == 0 {
						return err
					}
					return filament.ActionConflict(fmt.Sprintf("%d paid, then it stopped at %s: %v", paid, x.Person.Name, err))
				}
				paid++
				total[done.Person.Currency] += done.Sheet.Net
			}
			if paid+len(out) == 0 {
				return wrong("month", "There is nothing to pay for this month. Make the payslips first.")
			}
			msg := fmt.Sprintf("%d paid", paid)
			var sums []string
			for cur, n := range total {
				sums = append(sums, money(n, cur))
			}
			if len(sums) > 0 {
				msg += ", " + strings.Join(sums, " and ")
			}
			if len(out) > 0 {
				msg += ". Not ready: " + strings.Join(out, ", ")
			}
			return filament.ActionNotice(msg)
		})
}

func (s *Screens) undoPay() *tables.TableAction[*PayslipRow] {
	return action[*PayslipRow](s, "undo", "Undo payment", "arrow-uturn-left").Color("danger").ModalHeading("Undo this payment").
		ModalDescription("The payslip can be changed and paid again. Your accounting gets the opposite entry.").
		Visible(func(r *PayslipRow) bool { return r.State == statePaid }).
		Handle(func(ctx context.Context, r *PayslipRow, _ map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return filament.ErrForbidden
			}
			if err := s.cfg.Payroll.UndoPay(fc.GoContext(), s.owner(fc), r.ID, s.userName(fc)); err != nil {
				return explain(err)
			}
			return filament.ActionNotice("Payment undone")
		})
}

// ---- my payslips ------------------------------------------------------------

const ctxMe = "payroll.me"

// me is the signed-in user's own record on the payroll ("": none).
func (s *Screens) me(ctx *filament.Context) string {
	owner := s.owner(ctx)
	if owner == "" {
		return ""
	}
	if v, ok := ctx.Get(ctxMe); ok {
		id, _ := v.(string)
		return id
	}
	id := ""
	people, err := s.cfg.Payroll.People(ctx.GoContext(), owner)
	if err != nil {
		return ""
	}
	for _, x := range people {
		if x.UserID != "" && x.UserID == ctx.User().GetAuthIdentifier() {
			id = x.ID
		}
	}
	ctx.Set(ctxMe, id)
	return id
}

// mine is everyone's own: paid payslips only.
func (s *Screens) mine() *filament.BaseResource[*PayslipRow] {
	res := resource[*PayslipRow](s, SlugMine, "Payslip", "My payslips", "document-text", 14)
	sees := func(ctx *filament.Context) bool { return s.me(ctx) != "" }
	own := func(ctx *filament.Context) ([]*PayslipRow, error) {
		owner, me := s.owner(ctx), s.me(ctx)
		all, err := s.cfg.Payroll.Payslips(ctx.GoContext(), owner)
		var out []*PayslipRow
		for _, x := range all {
			if x.Paid && me != "" && x.Person.ID == me {
				r := s.payslipRow(owner, x)
				r.By = ""
				out = append(out, r)
			}
		}
		return out, err
	}
	find := func(ctx *filament.Context, id string) (*PayslipRow, error) {
		rows, err := own(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	}
	res.RecordID(func(r *PayslipRow) string { return r.ID }).CanViewAny(sees).
		CanView(func(ctx *filament.Context, _ *PayslipRow) bool { return sees(ctx) })
	res.Table(func(t *tables.Table[*PayslipRow]) *tables.Table[*PayslipRow] {
		return t.Columns(
			column("month", "Month", func(r *PayslipRow) string { return r.Month }).Weight("bold"),
			column("earned", "Earned", func(r *PayslipRow) string { return r.Earned }),
			column("taken_off", "Taken off", func(r *PayslipRow) string { return r.TakenOff }),
			column("net", "You got", func(r *PayslipRow) string { return r.Net }).Weight("bold"),
			column("paid_on", "Paid on", func(r *PayslipRow) string { return r.PaidOn }),
		).Actions(tables.ViewAction[*PayslipRow](), pdfAction())
	})
	res.OnList(list(sees, own, func(r *PayslipRow) string { return r.Month }, nil))
	res.OnFind(find)
	res.Infolist(payslipInfo(infolists.TextEntry("note").Label("Note")))
	res.Relations(s.lines(find))
	return res
}

// ---- contributions and tax --------------------------------------------------

// DueRow is what must be paid to a fund or the tax office for a month.
type DueRow struct {
	ID     string `json:"id"`
	Month  string `json:"month"`
	Name   string `json:"name"`
	People int    `json:"people"`
	Amount string `json:"amount"`
	Yours  string `json:"yours"`
	Theirs string `json:"theirs"`
	Left   string `json:"left"`
	By     string `json:"by"`
	State  string `json:"state"`
	PaidOn string `json:"paid_on"`

	list string // the link to who is in it
}

const (
	dueOpen = "To pay"
	dueLate = "Late"
	dueOver = "Paid too much"
)

func (s *Screens) dueRow(d payroll.Due) *DueRow {
	r := &DueRow{ID: d.ID(), Month: monthName(d.Month), Name: d.Name, People: d.People, Amount: money(d.Amount, d.Currency),
		Yours: money(d.Amount-d.Employees, d.Currency), Theirs: money(d.Employees, d.Currency), Left: money(d.Left, d.Currency), By: d.By,
		State: statePaid, PaidOn: d.PaidOn}
	switch {
	case d.Left > 0 && d.By < s.cfg.Payroll.Today():
		r.State = dueLate
	case d.Left > 0:
		r.State = dueOpen
	case d.Left < 0:
		r.State = dueOver
	}
	return r
}

func (s *Screens) dues() *filament.BaseResource[*DueRow] {
	res := resource[*DueRow](s, SlugDues, "Contribution", "Contributions and tax", "building-library", 15)
	res.RecordID(func(r *DueRow) string { return r.ID })
	res.Table(func(t *tables.Table[*DueRow]) *tables.Table[*DueRow] {
		return t.Columns(
			column("month", "Month", func(r *DueRow) string { return r.Month }),
			column("name", "For", func(r *DueRow) string { return r.Name }).Weight("bold").Searchable(),
			tables.TextColumn[*DueRow]("people").Label("People"),
			column("theirs", "Taken off salaries", func(r *DueRow) string { return r.Theirs }).Toggleable(),
			column("yours", "You pay on top", func(r *DueRow) string { return r.Yours }).Toggleable(),
			column("amount", "Together", func(r *DueRow) string { return r.Amount }).Weight("bold"),
			column("left", "Left", func(r *DueRow) string { return r.Left }).Toggleable(),
			column("by", "Pay by", func(r *DueRow) string { return r.By }),
			tables.BadgeColumn[*DueRow]("state").Label("Status").
				Colors(map[string]string{statePaid: "success", dueOpen: "warning", dueLate: "danger", dueOver: "info"}).
				Value(func(r *DueRow) any { return r.State }),
			column("paid_on", "Paid on", func(r *DueRow) string { return r.PaidOn }).Toggleable(),
		).Filters(tables.RefinedFilter("month").Label("Month"), tables.RefinedFilter("name").Label("For"), tables.RefinedFilter("state").Label("Status")).
			HeaderActions(s.employer()).
			Actions(
				tables.Action[*DueRow]("list").Label("Get the list").Icon("heroicon-arrow-down-tray").ReadOnly().
					Visible(func(r *DueRow) bool { return r.People > 0 }).URL(func(r *DueRow) string { return r.list }),
				action[*DueRow](s, "pay", "Record payment", "banknotes").Color("success").
					ModalDescription("Pay it as you always do, then record it here. It goes into your accounting.").
					Visible(func(r *DueRow) bool { return r.State == dueOpen || r.State == dueLate }).
					Form(func(f *forms.Form) *forms.Form { return f.Schema(s.paymentFields()...) }).
					Handle(func(ctx context.Context, r *DueRow, data map[string]any) error {
						fc := filament.FromContext(ctx)
						if !s.edits(fc) {
							return filament.ErrForbidden
						}
						if err := s.cfg.Payroll.PayDue(fc.GoContext(), s.owner(fc), r.ID, s.payment(fc, data)); err != nil {
							return explain(err, paymentErrors...)
						}
						return filament.ActionNotice(r.Name + " for " + r.Month + " recorded")
					}),
				action[*DueRow](s, "undo", "Undo payment", "arrow-uturn-left").Color("danger").
					ModalDescription("Takes back the last payment. Your accounting gets the opposite entry.").
					Visible(func(r *DueRow) bool { return r.PaidOn != "" }).
					Handle(func(ctx context.Context, r *DueRow, _ map[string]any) error {
						fc := filament.FromContext(ctx)
						if !s.edits(fc) {
							return filament.ErrForbidden
						}
						if err := s.cfg.Payroll.UndoDue(fc.GoContext(), s.owner(fc), r.ID, s.userName(fc)); err != nil {
							return explain(err)
						}
						return filament.ActionNotice("Payment undone")
					}),
			).BulkActions(tables.ExportBulkAction())
	})
	rows := func(ctx *filament.Context) ([]*DueRow, error) {
		all, err := s.cfg.Payroll.Dues(ctx.GoContext(), s.owner(ctx))
		out := make([]*DueRow, len(all))
		for i, d := range all {
			out[i] = s.dueRow(d)
			out[i].list = s.listLink(s.owner(ctx), listDue, d.ID())
		}
		return out, err
	}
	res.OnList(list(s.sees, rows, func(r *DueRow) string { return r.Name + " " + r.Month }, map[string]func(*DueRow) string{
		"month": func(r *DueRow) string { return r.Month }, "name": func(r *DueRow) string { return r.Name },
		"state": func(r *DueRow) string { return r.State }}))
	res.OnFind(func(ctx *filament.Context, id string) (*DueRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		all, err := rows(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range all {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	return res
}
