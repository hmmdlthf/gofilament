package payroll

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/payroll"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// PersonRow is someone on the payroll.
type PersonRow struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Title    string    `json:"title"`
	UserID   string    `json:"user_id"`
	Per      string    `json:"per"`
	Pay      float64   `json:"pay"`
	Currency string    `json:"currency"`
	HourRate float64   `json:"hour_rate,omitempty"`
	Items    []itemRow `json:"items"`
	Funds    bool      `json:"contributions"`
	Taxed    bool      `json:"taxed"`
	IDNo     string    `json:"id_no"`
	MemberNo string    `json:"member_no"`
	Phone    string    `json:"phone"`
	Bank     string    `json:"bank"`
	Start    string    `json:"start"`
	End      string    `json:"end"`

	Salary string `json:"salary"`
	Adds   string `json:"adds"`
	Law    string `json:"law"`
	State  string `json:"state"`
}

const (
	stateWorks = "Working"
	stateSoon  = "Starts later"
	stateLeft  = "Left"
)

func (s *Screens) personRow(x payroll.Person) *PersonRow {
	cur := x.Currency
	r := &PersonRow{ID: x.ID, Name: x.Name, Title: x.Title, UserID: x.UserID, Per: string(x.Per), Pay: units(x.Pay, cur), Currency: cur,
		HourRate: units(x.HourRate, cur), Items: itemRows(x.Items, cur), Funds: x.Contributions, Taxed: x.Taxed, IDNo: x.IDNo, MemberNo: x.MemberNo,
		Phone: x.Phone, Bank: x.Bank, Start: x.Start, End: x.End, State: stateWorks}
	r.Salary = money(x.Pay, cur) + " a " + string(x.Per)
	var adds []string
	for _, it := range x.Items {
		sign := "+"
		if it.Kind == payroll.Deduction {
			sign = "−"
		}
		adds = append(adds, it.Name+" "+sign+strings.TrimSpace(strings.TrimPrefix(money(it.Amount, cur), cur)))
	}
	r.Adds = strings.Join(adds, ", ")
	var law []string
	if x.Contributions {
		law = append(law, s.cfg.Contributions)
	}
	if x.Taxed {
		law = append(law, s.cfg.Tax)
	}
	r.Law = strings.Join(law, ", ")
	switch today := s.cfg.Payroll.Today(); {
	case x.End != "" && x.End < today:
		r.State = stateLeft
	case x.Start > today:
		r.State = stateSoon
	}
	return r
}

// law says what the rules of the owner's country have, for the form.
func (s *Screens) law(ctx context.Context) payroll.Rules { return s.rules(filament.FromContext(ctx)) }

func (s *Screens) rules(fc *filament.Context) (rules payroll.Rules) {
	if o := s.owner(fc); o != "" {
		rules = s.cfg.Payroll.Rules(fc.GoContext(), o)
	}
	return rules
}

func (s *Screens) currency(fc *filament.Context) string {
	owner := s.owner(fc)
	if owner == "" {
		return ""
	}
	if s.cfg.Currency != nil {
		return s.cfg.Currency(fc)
	}
	if s.cfg.Books != nil {
		if set, err := s.cfg.Books.Settings(s.cfg.BooksScope(fc.GoContext(), owner)); err == nil {
			return set.Base
		}
	}
	return s.rules(fc).Currency
}

func (s *Screens) userOptions(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if s.cfg.Users == nil || !s.sees(fc) {
		return nil
	}
	users, err := s.cfg.Users(fc)
	if err != nil {
		slog.ErrorContext(ctx, "payroll: users", "error", err)
		return nil
	}
	// someone who can no longer sign in keeps their choice, so that the rest
	// about them can still be changed
	people, err := s.cfg.Payroll.People(fc.GoContext(), s.owner(fc))
	if err != nil {
		slog.ErrorContext(ctx, "payroll: people", "error", err)
	}
	for _, x := range people {
		if x.UserID != "" && !slices.ContainsFunc(users, func(u User) bool { return u.ID == x.UserID }) {
			users = append(users, User{x.UserID, x.Name + " (can't sign in now)"})
		}
	}
	out := make([]forms.Option, len(users))
	for i, u := range users {
		out[i] = forms.Option{Value: u.ID, Label: u.Name}
	}
	return out
}

func (s *Screens) people() *filament.BaseResource[*PersonRow] {
	res := resource[*PersonRow](s, SlugPeople, "Employee", "Salaries", "banknotes", 11)
	res.RecordID(func(r *PersonRow) string { return r.ID }).
		CanCreate(s.edits).CanEdit(func(ctx *filament.Context, _ *PersonRow) bool { return s.edits(ctx) }).
		CanDelete(func(ctx *filament.Context, _ *PersonRow) bool { return s.edits(ctx) })
	res.Table(func(t *tables.Table[*PersonRow]) *tables.Table[*PersonRow] {
		return t.Columns(
			column("name", "Name", func(r *PersonRow) string { return r.Name }).Weight("bold").Searchable(),
			column("title", "Work", func(r *PersonRow) string { return r.Title }).Toggleable(),
			column("salary", "Salary", func(r *PersonRow) string { return r.Salary }),
			column("adds", "Every month", func(r *PersonRow) string { return r.Adds }).Toggleable(),
			column("law", "Taken off by law", func(r *PersonRow) string { return r.Law }).Toggleable(),
			tables.BadgeColumn[*PersonRow]("state").Label("Status").
				Colors(map[string]string{stateWorks: "success", stateSoon: "info", stateLeft: "gray"}).
				Value(func(r *PersonRow) any { return r.State }),
		).Filters(tables.RefinedFilter("state").Label("Status")).
			Actions(tables.ViewAction[*PersonRow](), tables.EditAction[*PersonRow]())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(
			infolists.Section("Salary").Columns(3).Schema(
				infolists.TextEntry("name").Label("Name"), infolists.TextEntry("title").Label("Work"), infolists.TextEntry("state").Label("Status"),
				infolists.TextEntry("salary").Label("Salary"), infolists.TextEntry("adds").Label("Every month"), infolists.TextEntry("law").Label("Taken off by law"),
				infolists.TextEntry("start").Label("First day"), infolists.TextEntry("end").Label("Last day"),
			),
			infolists.Section("Details").Columns(3).Schema(
				infolists.TextEntry("id_no").Label("Identity card"), infolists.TextEntry("member_no").Label("Member number"),
				infolists.TextEntry("phone").Label("Phone"), infolists.TextEntry("bank").Label("Bank account"),
			),
		)
	})
	res.Form(s.personForm)
	res.OnList(list(s.sees, func(ctx *filament.Context) ([]*PersonRow, error) {
		people, err := s.cfg.Payroll.People(ctx.GoContext(), s.owner(ctx))
		rows := make([]*PersonRow, len(people))
		for i, x := range people {
			rows[i] = s.personRow(x)
		}
		return rows, err
	}, func(r *PersonRow) string { return r.Name + " " + r.Title }, map[string]func(*PersonRow) string{"state": func(r *PersonRow) string { return r.State }}))
	res.OnFind(func(ctx *filament.Context, id string) (*PersonRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		x, err := s.cfg.Payroll.Person(ctx.GoContext(), s.owner(ctx), id)
		if err != nil {
			return nil, explain(err)
		}
		return s.personRow(*x), nil
	})
	save := func(ctx *filament.Context, id string, data map[string]any) (*payroll.Person, error) {
		if !s.edits(ctx) {
			return nil, filament.ErrForbidden
		}
		x := payroll.Person{Currency: s.currency(ctx)}
		if id != "" {
			old, err := s.cfg.Payroll.Person(ctx.GoContext(), s.owner(ctx), id)
			if err != nil {
				return nil, explain(err)
			}
			x = *old
		}
		if err := fillPerson(&x, data); err != nil {
			return nil, err
		}
		out, err := s.cfg.Payroll.SavePerson(ctx.GoContext(), s.owner(ctx), x)
		return out, explainForm(err, "name", "pay", "hour_rate", "per", "currency", "end", "start", "items", "user_id")
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		x, err := save(ctx, "", data)
		if err == nil {
			filament.SetCreatedID(ctx, x.ID)
		}
		return err
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		_, err := save(ctx, id, data)
		return err
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Payroll.DeletePerson(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

func fillPerson(x *payroll.Person, data map[string]any) error {
	for k, to := range map[string]*string{"name": &x.Name, "title": &x.Title, "user_id": &x.UserID, "id_no": &x.IDNo, "member_no": &x.MemberNo,
		"phone": &x.Phone, "bank": &x.Bank, "currency": &x.Currency} {
		if v, ok := data[k]; ok && (k != "currency" || text(v) != "") {
			*to = text(v)
		}
	}
	for k, to := range map[string]*string{"start": &x.Start, "end": &x.End} {
		if v, ok := data[k]; ok {
			*to = day(v)
		}
	}
	if v, ok := data["per"]; ok && text(v) != "" {
		x.Per = payroll.Per(text(v))
	}
	for k, to := range map[string]*int64{"pay": &x.Pay, "hour_rate": &x.HourRate} {
		if v, ok := data[k]; ok {
			n, err := minor(k, v, x.Currency)
			if err != nil {
				return err
			}
			*to = n
		}
	}
	for k, to := range map[string]*bool{"contributions": &x.Contributions, "taxed": &x.Taxed} {
		if v, ok := data[k]; ok {
			*to = truthy(v)
		}
	}
	if _, ok := data["items"]; ok {
		items, err := readItems(data, x.Currency)
		if err != nil {
			return err
		}
		x.Items = items
	}
	return nil
}

// help adds words under a field. HelperText alone returns only its base.
func help[F interface {
	forms.Component
	HelperText(string) *forms.BaseField
}](f F, words string) forms.Component {
	f.HelperText(words)
	return f
}

func (s *Screens) personForm(f *forms.Form) *forms.Form {
	who := []forms.Component{
		forms.TextInput("name").Label("Name").Required().MaxLength(100),
		forms.TextInput("title").Label("Work").MaxLength(80).Placeholder("Sales"),
	}
	if s.cfg.Users != nil {
		who = append(who, help(forms.Select("user_id").Label("Signs in as").OptionsUsing(s.userOptions).Searchable(),
			"Then they see their own payslips. Leave empty for someone without a sign-in"))
	}
	who = append(who,
		help(forms.DatePicker("start").Label("First day"), "Only when they start now. The first month counts from this day"),
		help(forms.DatePicker("end").Label("Last day"), "When they leave"))
	pay := []forms.Component{
		forms.TextInput("pay").Label("Salary").Numeric().Required(),
		forms.Select("per").Label("For").Required().Options(map[string]string{"month": "A month", "day": "A day worked"}).Default("month"),
		forms.TextInput("currency").Label("Currency").Required().MaxLength(3).
			DefaultUsing(func(ctx context.Context) any { return s.currency(filament.FromContext(ctx)) }),
		forms.TextInput("hour_rate").Label("Overtime, for an hour").Numeric(),
		forms.Toggle("contributions").Label(s.cfg.Contributions).Default(true).HelperText("Worked out as the law says").
			RequiresFeature(func(ctx context.Context) bool { return len(s.law(ctx).Contributions) > 0 }),
		forms.Toggle("taxed").Label(s.cfg.Tax).Default(true).
			HelperText("By the monthly table, for people whose main job this is. Turn it off for someone who has another main job").
			RequiresFeature(s.hasTax),
	}
	return f.Schema(
		forms.Section("Employee").Columns(2).Schema(who...),
		forms.Section("Salary").Columns(2).Schema(pay...),
		forms.Section("Every month").Description("Allowances added to each payslip, or amounts taken off, such as a loan.").
			Schema(itemsField("Add an amount")),
		forms.Section("For the payslip").Columns(2).Schema(
			forms.Textarea("bank").Label("Bank account").Rows(3).Placeholder("Bank, branch, name and account number"),
			forms.TextInput("phone").Label("Phone").MaxLength(40),
			forms.TextInput("id_no").Label("Identity card number").MaxLength(40),
			forms.TextInput("member_no").Label("Member number").MaxLength(40).Placeholder("EPF number"),
		),
	)
}

func (s *Screens) hasTax(ctx context.Context) bool { return s.law(ctx).Tax != nil }

// ---- advances ---------------------------------------------------------------

// AdvanceRow is money given before the salary.
type AdvanceRow struct {
	ID       string `json:"id"`
	Date     string `json:"date"`
	Name     string `json:"name"`
	Amount   string `json:"amount"`
	Monthly  string `json:"monthly"`
	Left     string `json:"left"`
	State    string `json:"state"`
	Note     string `json:"note"`
	By       string `json:"by"`
	personID string
	untaken  bool
}

const (
	advanceOpen = "To take back"
	advanceDone = "Paid back"
)

func (s *Screens) advances() *filament.BaseResource[*AdvanceRow] {
	res := resource[*AdvanceRow](s, SlugAdvances, "Advance", "Salary advances", "credit-card", 13)
	res.RecordID(func(r *AdvanceRow) string { return r.ID }).CanCreate(s.edits)
	res.Table(func(t *tables.Table[*AdvanceRow]) *tables.Table[*AdvanceRow] {
		return t.Columns(
			column("name", "To", func(r *AdvanceRow) string { return r.Name }).Weight("bold").Searchable(),
			column("date", "Given on", func(r *AdvanceRow) string { return r.Date }),
			column("amount", "Amount", func(r *AdvanceRow) string { return r.Amount }),
			column("monthly", "Taken back", func(r *AdvanceRow) string { return r.Monthly }).Toggleable(),
			column("left", "Left", func(r *AdvanceRow) string { return r.Left }),
			tables.BadgeColumn[*AdvanceRow]("state").Label("Status").Colors(map[string]string{advanceOpen: "warning", advanceDone: "success"}).
				Value(func(r *AdvanceRow) any { return r.State }),
			column("note", "Note", func(r *AdvanceRow) string { return r.Note }).Toggleable(),
		).Filters(tables.RefinedFilter("state").Label("Status")).
			Actions(action[*AdvanceRow](s, "undo", "Remove", "arrow-uturn-left").Color("danger").ModalHeading("Remove this advance").
				ModalDescription("For one recorded by mistake. The books get the opposite entry.").
				Visible(func(r *AdvanceRow) bool { return r.untaken }).
				Handle(func(ctx context.Context, r *AdvanceRow, _ map[string]any) error {
					fc := filament.FromContext(ctx)
					if !s.edits(fc) {
						return filament.ErrForbidden
					}
					if err := s.cfg.Payroll.UndoAdvance(fc.GoContext(), s.owner(fc), r.ID, s.userName(fc)); err != nil {
						return explain(err)
					}
					return filament.ActionNotice("Advance removed")
				}))
	})
	rows := func(ctx *filament.Context) ([]*AdvanceRow, error) {
		all, err := s.cfg.Payroll.Advances(ctx.GoContext(), s.owner(ctx))
		out := make([]*AdvanceRow, len(all))
		for i, a := range all {
			r := &AdvanceRow{ID: a.ID, Date: a.Date, Name: a.Name, Amount: money(a.Amount, a.Currency), Monthly: "All at once", Left: money(a.Left, a.Currency),
				State: advanceOpen, Note: a.Note, By: a.By, personID: a.PersonID, untaken: a.Left == a.Amount}
			if a.Monthly > 0 {
				r.Monthly = money(a.Monthly, a.Currency) + " a month"
			}
			if a.Left <= 0 {
				r.State = advanceDone
			}
			out[i] = r
		}
		return out, err
	}
	res.OnList(list(s.sees, rows, func(r *AdvanceRow) string { return r.Name + " " + r.Note },
		map[string]func(*AdvanceRow) string{"state": func(r *AdvanceRow) string { return r.State }}))
	res.OnFind(func(ctx *filament.Context, id string) (*AdvanceRow, error) {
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
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Section("Advance").Description("The next payslips take it back.").Columns(2).Schema(append([]forms.Component{
			forms.Select("person_id").Label("Who gets it").Required().Searchable().OptionsUsing(func(ctx context.Context) []forms.Option {
				fc := filament.FromContext(ctx)
				if !s.sees(fc) {
					return nil
				}
				people, err := s.cfg.Payroll.People(fc.GoContext(), s.owner(fc))
				if err != nil {
					slog.ErrorContext(ctx, "payroll: people", "error", err)
				}
				var out []forms.Option
				for _, x := range people {
					if s.personRow(x).State != stateLeft {
						out = append(out, forms.Option{Value: x.ID, Label: x.Name})
					}
				}
				return out
			}),
			forms.TextInput("amount").Label("Amount").Numeric().Required(),
			forms.TextInput("monthly").Label("Take back a month, at most").Numeric().HelperText("Leave empty to take it all from the next payslip"),
			forms.TextInput("note").Label("Note").MaxLength(200),
		}, s.paymentFields()...)...))
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		a := payroll.Advance{PersonID: text(data["person_id"]), Note: text(data["note"])}
		x, err := s.cfg.Payroll.Person(ctx.GoContext(), s.owner(ctx), a.PersonID)
		if err != nil {
			return wrong("person_id", "Choose who gets it.")
		}
		if a.Amount, err = minor("amount", data["amount"], x.Currency); err != nil {
			return err
		}
		if a.Monthly, err = minor("monthly", data["monthly"], x.Currency); err != nil {
			return err
		}
		out, err := s.cfg.Payroll.GiveAdvance(ctx.GoContext(), s.owner(ctx), a, s.payment(ctx, data))
		if err != nil {
			return explainForm(err, "amount", "monthly", "person_id", "date", "money", "reference")
		}
		filament.SetCreatedID(ctx, out.ID)
		return nil
	})
	return res
}
