package payroll

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/payroll"
	"github.com/hmmdlthf/golaravel/pkg/taxes"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/xlsx"
)

// Lists for the funds and the tax office, and what people get when they
// leave.

const (
	listDue    = "due"
	listReturn = "return"
)

func (s *Screens) serveList(ctx context.Context, w http.ResponseWriter, owner, kind, id string) error {
	var sheets []taxes.Sheet
	var err error
	if kind == listReturn {
		sheets, err = s.cfg.Payroll.ReturnSheets(ctx, owner, id)
	} else {
		var one *taxes.Sheet
		if one, err = s.cfg.Payroll.DueSheet(ctx, owner, id); err == nil {
			sheets = append(sheets, *one)
		}
	}
	if err != nil {
		return err
	}
	out := make([]xlsx.Sheet, len(sheets))
	for i, x := range sheets {
		out[i] = xlsx.Sheet(x)
	}
	return xlsx.Serve(w, id, out...)
}

// employer asks how the fund knows the employer.
func (s *Screens) employer() *tables.TableAction[*DueRow] {
	is := func(ctx context.Context) (x payroll.Employer) {
		if fc := filament.FromContext(ctx); s.sees(fc) {
			var err error
			if x, err = s.cfg.Payroll.Employer(ctx, s.owner(fc)); err != nil {
				slog.ErrorContext(ctx, "payroll: employer", "error", err)
			}
		}
		return x
	}
	return action[*DueRow](s, "employer", "Your employer number", "identification").
		ModalDescription("The number the fund gave you, such as A/12345. It is written on the lists you download here.").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(
				forms.TextInput("zone").Label("Zone letter").MaxLength(2).Placeholder("A").DefaultUsing(func(ctx context.Context) any { return is(ctx).Zone }),
				forms.TextInput("number").Label("Number").MaxLength(12).Placeholder("12345").DefaultUsing(func(ctx context.Context) any { return is(ctx).Number }),
			)
		}).
		Handle(func(ctx context.Context, _ *DueRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.edits(fc) {
				return filament.ErrForbidden
			}
			return explain(s.cfg.Payroll.SaveEmployer(ctx, s.owner(fc), payroll.Employer{Zone: text(data["zone"]), Number: text(data["number"])}), "zone", "number")
		}).SuccessMessage("Saved")
}

// ---- half-yearly and yearly lists ---------------------------------------------

// PaperRow is a list to hand in.
type PaperRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	For    string `json:"for"`
	People int    `json:"people"`
	Amount string `json:"amount"`
	By     string `json:"by"`
	State  string `json:"state"`

	list string
}

const (
	paperRuns  = "Not over yet"
	paperReady = "Hand it in"
	paperPast  = "In the past"
)

func (s *Screens) papers() *filament.BaseResource[*PaperRow] {
	res := resource[*PaperRow](s, SlugPapers, "List to hand in", "Yearly lists", "document-chart-bar", 16)
	res.RecordID(func(r *PaperRow) string { return r.ID })
	sees := func(ctx *filament.Context) bool {
		r := s.rules(ctx)
		return s.sees(ctx) && (r.Tax != nil || len(r.Contributions) > 0)
	}
	res.CanViewAny(sees)
	res.Table(func(t *tables.Table[*PaperRow]) *tables.Table[*PaperRow] {
		return t.Columns(
			column("name", "List", func(r *PaperRow) string { return r.Name }).Weight("bold").Searchable(),
			column("for", "For", func(r *PaperRow) string { return r.For }),
			tables.TextColumn[*PaperRow]("people").Label("People"),
			column("amount", "Together", func(r *PaperRow) string { return r.Amount }),
			column("by", "Hand in by", func(r *PaperRow) string { return r.By }),
			tables.BadgeColumn[*PaperRow]("state").Label("Status").
				Colors(map[string]string{paperRuns: "gray", paperReady: "warning", paperPast: "success"}).
				Value(func(r *PaperRow) any { return r.State }),
		).Actions(tables.Action[*PaperRow]("list").Label("Get the list").Icon("heroicon-arrow-down-tray").ReadOnly().URL(func(r *PaperRow) string { return r.list }))
	})
	rows := func(ctx *filament.Context) ([]*PaperRow, error) {
		all, err := s.cfg.Payroll.Returns(ctx.GoContext(), s.owner(ctx))
		out, today := make([]*PaperRow, len(all)), s.cfg.Payroll.Today()
		for i, r := range all {
			x := &PaperRow{ID: r.ID, Name: r.Name, For: shortMonth(r.From) + " to " + shortMonth(r.To), People: r.People, Amount: money(r.Amount, r.Currency),
				By: r.By, State: paperReady, list: s.listLink(s.owner(ctx), listReturn, r.ID)}
			switch {
			case r.To >= today[:7]:
				x.State = paperRuns
			case r.By < today:
				x.State = paperPast
			}
			out[i] = x
		}
		return out, err
	}
	res.OnList(list(sees, rows, func(r *PaperRow) string { return r.Name + " " + r.For }, nil))
	res.OnFind(finder(sees, rows, func(r *PaperRow) string { return r.ID }))
	return res
}

// shortMonth fits two on a phone: "Apr 2026".
func shortMonth(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.Format("Jan 2006")
}

func finder[T any](sees func(*filament.Context) bool, rows func(*filament.Context) ([]T, error), id func(T) string) func(*filament.Context, string) (T, error) {
	return func(ctx *filament.Context, want string) (none T, err error) {
		if !sees(ctx) {
			return none, filament.ErrForbidden
		}
		all, err := rows(ctx)
		if err != nil {
			return none, err
		}
		for _, r := range all {
			if id(r) == want {
				return r, nil
			}
		}
		return none, filament.ErrRecordNotFound
	}
}

// ---- when someone leaves --------------------------------------------------------

// GratuityRow is what somebody gets when they leave.
type GratuityRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Start  string `json:"start"`
	Years  string `json:"years"`
	Pay    string `json:"pay"`
	Amount string `json:"amount"`
	State  string `json:"state"`
	By     string `json:"by"`
	How    string `json:"how"`
	Law    string `json:"law"`
}

const (
	gratuityYes     = "Gets it when they leave"
	gratuityPay     = "Pay it"
	gratuityNot     = "Not yet"
	gratuityNone    = "Left too early"
	gratuityUnknown = "First day missing"
)

func (s *Screens) gratuity() *filament.BaseResource[*GratuityRow] {
	res := resource[*GratuityRow](s, SlugGratuity, "Gratuity", "Gratuity", "gift", 17)
	res.RecordID(func(r *GratuityRow) string { return r.ID })
	sees := func(ctx *filament.Context) bool { return s.sees(ctx) && s.rules(ctx).Gratuity != nil }
	res.CanViewAny(sees)
	res.Table(func(t *tables.Table[*GratuityRow]) *tables.Table[*GratuityRow] {
		return t.Columns(
			column("name", "Name", func(r *GratuityRow) string { return r.Name }).Weight("bold").Searchable(),
			column("start", "First day", func(r *GratuityRow) string { return r.Start }),
			column("years", "Full years", func(r *GratuityRow) string { return r.Years }),
			column("pay", "Salary", func(r *GratuityRow) string { return r.Pay }).Toggleable(),
			column("amount", "Gratuity up to now", func(r *GratuityRow) string { return r.Amount }).Weight("bold"),
			tables.BadgeColumn[*GratuityRow]("state").Label("Status").
				Colors(map[string]string{gratuityYes: "info", gratuityPay: "warning", gratuityNot: "gray", gratuityNone: "gray", gratuityUnknown: "danger"}).
				Value(func(r *GratuityRow) any { return r.State }),
			column("by", "When", func(r *GratuityRow) string { return r.By }),
		).Actions(tables.ViewAction[*GratuityRow]().Label("How it is worked out")).BulkActions(tables.ExportBulkAction())
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("What they get").Columns(2).Schema(
			infolists.TextEntry("name").Label("Name"), infolists.TextEntry("state").Label("Status"), infolists.TextEntry("start").Label("First day"),
			infolists.TextEntry("years").Label("Full years"), infolists.TextEntry("pay").Label("Salary"), infolists.TextEntry("amount").Label("Gratuity up to now"),
			infolists.TextEntry("by").Label("When")),
			infolists.Section("How it works").Schema(infolists.TextEntry("how").Label("Worked out"), infolists.TextEntry("law").Label("The law")))
	})
	rows := func(ctx *filament.Context) ([]*GratuityRow, error) {
		all, people, err := s.cfg.Payroll.Leavings(ctx.GoContext(), s.owner(ctx))
		out, law := make([]*GratuityRow, len(all)), ""
		g := s.rules(ctx).Gratuity
		if g != nil {
			law = fmt.Sprintf("Employers who had %d people or more at once in the last 12 months must pay it. You had %d at most. Pay it within %d days after they leave.", g.People, people, g.Within)
		}
		for i, l := range all {
			r := &GratuityRow{ID: l.Person.ID, Name: l.Person.Name, Start: l.Person.Start, Pay: money(l.Person.Pay, l.Person.Currency) + " a " + string(l.Person.Per), Law: law}
			out[i] = r
			if l.Person.Per == payroll.PerDay {
				r.How = fmt.Sprintf("%d days' pay for each full year, when someone worked %d full years or more.", g.Days, g.Years)
			} else {
				r.How = fmt.Sprintf("%d%% of a month's salary for each full year, when someone worked %d full years or more.", g.Share/100, g.Years)
			}
			r.How += " On today's salary, without allowances: some of them count too, so ask your labour office."
			if !l.Known {
				r.State, r.By = gratuityUnknown, "Fill it in on Salaries"
				continue
			}
			r.Years, r.Amount = strconv.Itoa(l.Years), money(l.Amount, l.Person.Currency)
			switch {
			case l.By != "" && l.Entitled:
				r.State, r.By = gratuityPay, "By "+l.By
			case l.By != "":
				r.State, r.Amount = gratuityNone, ""
			case l.Entitled:
				r.State, r.By = gratuityYes, "Since "+l.Since
			default:
				r.State, r.By = gratuityNot, "From "+l.Since
			}
		}
		return out, err
	}
	res.OnList(list(sees, rows, func(r *GratuityRow) string { return r.Name }, nil))
	res.OnFind(finder(sees, rows, func(r *GratuityRow) string { return r.ID }))
	return res
}
