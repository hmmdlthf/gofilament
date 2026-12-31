package quotes

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/approval"
	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/quotes"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// ---- what is done with a quotation -------------------------------------------------------

type does func(ctx context.Context, fc *filament.Context, owner string, r *Row, data map[string]any) error

func act(may func(*filament.Context) bool, s *Screens, name, label, icon string, shown func(*Row) bool, fn does) *tables.TableAction[*Row] {
	return tables.Action[*Row](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).Visible(shown).
		Authorize(func(ctx context.Context, _ *Row) bool { return may(filament.FromContext(ctx)) }).
		Handle(func(ctx context.Context, r *Row, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !may(fc) {
				return filament.ErrForbidden
			}
			return fn(fc.GoContext(), fc, s.owner(fc), r, data)
		})
}

// where says what happened to a quotation that was sent or approved.
func where(q *quotes.Quote) error {
	if q.Step == quotes.Approval {
		return filament.ActionNotice("It waits for an approval now: " + q.Approval.Next().Stage.Name + ".")
	}
	return filament.ActionNotice("It is sent to the customer.")
}

func (s *Screens) actions() []*tables.TableAction[*Row] {
	c := s.cfg.Quotes
	state := func(want ...quotes.State) func(*Row) bool {
		return func(r *Row) bool { return slices.Contains(want, r.q.State(r.today)) }
	}
	mine := func(r *Row) bool { return r.mine }
	list := []*tables.TableAction[*Row]{
		act(s.sees, s, "approve", "Approve", "check-circle", mine, func(ctx context.Context, fc *filament.Context, owner string, r *Row, data map[string]any) error {
			q, err := c.Approve(ctx, owner, r.ID, s.cfg.Person(fc), text(data["note"]))
			if err != nil {
				return s.explain(err)
			}
			return where(q)
		}).Color("success").ModalDescription("It goes to the next stage. After the last one the customer gets it.").
			Form(fields(forms.TextInput("note").Label("Note").MaxLength(500))).SuccessMessage("Approved"),
		act(s.sees, s, "return", "Send back", "arrow-uturn-left", mine, func(ctx context.Context, fc *filament.Context, owner string, r *Row, data map[string]any) error {
			_, err := c.Return(ctx, owner, r.ID, s.cfg.Person(fc), text(data["why"]))
			return s.explain(err, "why")
		}).Color("danger").ModalDescription("Whoever wrote it changes it and asks for the approvals again.").
			Form(fields(forms.Textarea("why").Label("What should change").Rows(3).Required())).SuccessMessage("Sent back"),
		act(s.edits, s, "send", "Send", "paper-airplane", state(quotes.Asked, quotes.Writing, quotes.Returned, quotes.Change, quotes.Expired),
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, _ map[string]any) error {
				q, err := c.Send(ctx, owner, r.ID, s.cfg.Person(fc))
				if err != nil {
					return s.explain(err)
				}
				return where(q)
			}).Color("success").RequiresConfirmation().ModalDescription("Check the prices first. The customer gets it when everyone who has to approve it has done so.").SuccessMessage("Sent"),
		act(s.edits, s, "make", "Make the order", "shopping-bag", func(r *Row) bool { return r.q.Problem != "" && r.q.Made == nil },
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, _ map[string]any) error {
				q, err := c.Make(ctx, owner, r.ID)
				if err != nil {
					return s.explain(err)
				}
				if q.Made == nil {
					return nil
				}
				return filament.ActionNotice("Order " + q.Made.Number + " is made.")
			}).Color("success").RequiresConfirmation().ModalDescription("The customer accepted it, but the order could not be made then.").SuccessMessage("Done"),
		tables.ViewAction[*Row](),
		tables.EditAction[*Row]().Label("Write or change").Visible(func(r *Row) bool { return r.q.Step != quotes.Accepted }),
		act(s.edits, s, "extend", "Give more time", "clock", state(quotes.Sent, quotes.Expired),
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, data map[string]any) error {
				_, err := c.Extend(ctx, owner, r.ID, s.cfg.Person(fc).Name, day(data["until"]))
				return s.explain(err, "until")
			}).ModalDescription("With the same prices.").Form(fields(forms.DatePicker("until").Label("Can be accepted until").Required())).SuccessMessage("Saved"),
	}
	if s.cfg.MadeURL != nil {
		list = append(list, tables.Action[*Row]("open").Label("Open the order").Icon("heroicon-arrow-top-right-on-square").
			Visible(func(r *Row) bool { return r.q.Made != nil && s.cfg.MadeURL(*r.q.Made) != "" }).
			URL(func(r *Row) string { return s.cfg.MadeURL(*r.q.Made) }))
	}
	if s.cfg.CustomerURL != nil {
		list = append(list, tables.Action[*Row]("page").Label("What the customer sees").Icon("heroicon-eye").
			Visible(func(r *Row) bool { return r.Link != "" }).URL(func(r *Row) string { return r.Link }))
	}
	return append(list,
		act(s.edits, s, "close", "Close", "x-circle", func(r *Row) bool { return r.q.Step != quotes.Accepted && r.q.Step != quotes.Closed },
			func(ctx context.Context, fc *filament.Context, owner string, r *Row, data map[string]any) error {
				_, err := c.Close(ctx, owner, r.ID, s.cfg.Person(fc).Name, text(data["why"]))
				return s.explain(err)
			}).Color("danger").ModalDescription("When there will be no order. The customer can't accept it any more, and isn't told.").
			Form(fields(forms.TextInput("why").Label("Why").MaxLength(500))).SuccessMessage("Closed"))
}

func (s *Screens) settings() *tables.TableAction[*Row] {
	now := func(ctx context.Context) quotes.Settings {
		x, err := s.cfg.Quotes.Settings(ctx, s.owner(filament.FromContext(ctx)))
		log(ctx, "settings", err)
		return x
	}
	return act(s.manages, s, "settings", "Settings", "cog-6-tooth", nil, func(ctx context.Context, _ *filament.Context, owner string, _ *Row, data map[string]any) error {
		x, err := s.cfg.Quotes.Settings(ctx, owner)
		if err != nil {
			return err
		}
		if v, ok := data["days"]; ok {
			n, err := number("days", v)
			if err != nil {
				return err
			}
			x.Days = int(n)
		}
		if v, ok := data["terms"]; ok {
			x.Note = text(v)
		}
		_, err = s.cfg.Quotes.SaveSettings(ctx, owner, x)
		return s.explain(err, "days")
	}).Form(fields(
		help(forms.TextInput("days").Label("Days a quotation can be accepted").Numeric().DefaultUsing(func(ctx context.Context) any { return now(ctx).Days }), "Counted from the day it is sent"),
		help(forms.Textarea("terms").Label("Note on every new quotation").Rows(4).DefaultUsing(func(ctx context.Context) any { return now(ctx).Note }), "Such as how you want to be paid. It can be changed on each one"),
	)).SuccessMessage("Saved")
}

// ---- stages ------------------------------------------------------------------------------

// StageRow is a stage of the approval.
type StageRow struct {
	ID       string   `json:"id"`
	Place    int      `json:"place"`
	Name     string   `json:"name"`
	Who      string   `json:"who"`
	Roles    []string `json:"roles"`
	Needed   string   `json:"needed"`
	Amount   float64  `json:"amount"`
	Discount float64  `json:"discount"`
	Last     string   `json:"last"`
}

// roles are the names of roles.
func (s *Screens) roles(ctx context.Context, codes []string) []string {
	var known []forms.Option
	if s.cfg.Roles != nil {
		known = s.cfg.Roles(ctx)
	}
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = c
		for _, o := range known {
			if strings.EqualFold(o.Value, c) {
				out[i] = o.Label
			}
		}
	}
	return out
}

func (s *Screens) stages() *filament.BaseResource[*StageRow] {
	res := resource[*StageRow](s, SlugStages, "Approval stage", "Approval stages", "shield-check", 2)
	may := func(ctx *filament.Context, _ *StageRow) bool { return s.manages(ctx) }
	res.CanViewAny(s.manages).CanView(may).CanCreate(s.manages).CanEdit(may).CanDelete(may).RecordID(func(r *StageRow) string { return r.ID })
	res.Table(func(t *tables.Table[*StageRow]) *tables.Table[*StageRow] {
		move := func(name, label, icon string, by int) *tables.TableAction[*StageRow] {
			return tables.Action[*StageRow](name).Label(label).Icon("heroicon-" + icon).
				Visible(func(r *StageRow) bool { return by < 0 && r.Place > 1 || by > 0 && r.Last == "" }).
				Authorize(func(ctx context.Context, _ *StageRow) bool { return s.manages(filament.FromContext(ctx)) }).
				Handle(func(ctx context.Context, r *StageRow, _ map[string]any) error {
					return s.changeStages(filament.FromContext(ctx), func(list []approval.Stage) ([]approval.Stage, error) {
						i := slices.IndexFunc(list, func(x approval.Stage) bool { return x.ID == r.ID })
						if j := i + by; i >= 0 && j >= 0 && j < len(list) {
							list[i], list[j] = list[j], list[i]
						}
						return list, nil
					})
				}).SuccessMessage("Moved")
		}
		return t.Columns(
			column("place", "Order", func(r *StageRow) any { return r.Place }),
			column("name", "Stage", func(r *StageRow) any { return r.Name }).Weight("bold"),
			column("who", "Who approves", func(r *StageRow) any { return r.Who }),
			column("needed", "When it is needed", func(r *StageRow) any { return r.Needed }),
			column("last", "Final say", func(r *StageRow) any { return r.Last }),
		).Actions(move("up", "Move up", "arrow-up", -1), move("down", "Move down", "arrow-down", 1), tables.EditAction[*StageRow](), tables.DeleteAction[*StageRow]())
	})
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Section("Approval stage").Description("A quotation goes through the stages in order before the customer gets it. The last stage has the final say. Without stages it is sent at once.").Columns(2).Schema(
			forms.TextInput("name").Label("Name").Required().MaxLength(100).Placeholder("Sales manager"),
			help(forms.CheckboxList("roles").Label("Who approves").OptionsUsing(func(ctx context.Context) []forms.Option {
				if s.cfg.Roles == nil {
					return nil
				}
				return s.cfg.Roles(ctx)
			}), "Any one person with one of these roles can approve it. They need to be able to see quotation requests"),
			help(forms.TextInput("amount").Label("Only from this total").Numeric(), "Empty: always"),
			help(forms.TextInput("discount").Label("Or from this discount, in percent").Numeric(), "Below your usual prices. Empty: the discount doesn't matter"),
		))
	})
	rows := func(ctx *filament.Context) ([]*StageRow, error) {
		if !s.manages(ctx) {
			return nil, filament.ErrForbidden
		}
		x, err := s.cfg.Quotes.Settings(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, err
		}
		cur, out := s.currency(ctx), []*StageRow{}
		for i, g := range x.Approval.Stages {
			r := &StageRow{ID: g.ID, Place: i + 1, Name: g.Name, Roles: g.Roles, Who: strings.Join(s.roles(ctx.GoContext(), g.Roles), ", "),
				Amount: units(g.Amount, cur), Discount: g.Discount, Needed: "Always"}
			var from []string
			if g.Amount > 0 {
				from = append(from, payment.FormatMoney(g.Amount, cur)+"+")
			}
			if g.Discount > 0 {
				from = append(from, "-"+strconv.FormatFloat(g.Discount, 'f', -1, 64)+"%")
			}
			if len(from) > 0 {
				r.Needed = strings.Join(from, " / ")
			}
			if i == len(x.Approval.Stages)-1 {
				r.Last = "Yes"
			}
			out = append(out, r)
		}
		return out, nil
	}
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, _ map[string]string) ([]*StageRow, int, error) {
		list, err := rows(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		return page(slices.DeleteFunc(list, func(r *StageRow) bool { return !strings.Contains(strings.ToLower(r.Name+" "+r.Who), search) }), n, perPage)
	})
	res.OnFind(func(ctx *filament.Context, id string) (*StageRow, error) {
		list, err := rows(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	save := func(ctx *filament.Context, id string, data map[string]any) error {
		return s.changeStages(ctx, func(list []approval.Stage) ([]approval.Stage, error) {
			i := slices.IndexFunc(list, func(x approval.Stage) bool { return x.ID == id })
			if i < 0 {
				if id != "" {
					return nil, filament.ErrRecordNotFound
				}
				list, i = append(list, approval.Stage{}), len(list)
			}
			g := &list[i]
			if v, ok := data["name"]; ok {
				g.Name = text(v)
			}
			if v, ok := data["roles"]; ok {
				g.Roles = nil
				for _, code := range texts(v) { // only roles there are
					if s.cfg.Roles != nil && slices.ContainsFunc(s.cfg.Roles(ctx.GoContext()), func(o forms.Option) bool { return o.Value == code }) {
						g.Roles = append(g.Roles, code)
					}
				}
			}
			if len(g.Roles) == 0 {
				return nil, wrong("roles", "Choose who approves it.")
			}
			var err error
			if v, ok := data["amount"]; ok {
				if g.Amount, err = minor("amount", v, s.currency(ctx)); err != nil {
					return nil, err
				}
			}
			if v, ok := data["discount"]; ok {
				if g.Discount, err = number("discount", v); err != nil {
					return nil, err
				}
			}
			return list, nil
		})
	}
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return save(ctx, "", data) })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return save(ctx, id, data) })
	res.OnDelete(func(ctx *filament.Context, id string) error {
		return s.changeStages(ctx, func(list []approval.Stage) ([]approval.Stage, error) {
			return slices.DeleteFunc(list, func(x approval.Stage) bool { return x.ID == id }), nil
		})
	})
	return res
}

func (s *Screens) changeStages(ctx *filament.Context, fn func([]approval.Stage) ([]approval.Stage, error)) error {
	if !s.manages(ctx) {
		return filament.ErrForbidden
	}
	owner := s.owner(ctx)
	x, err := s.cfg.Quotes.Settings(ctx.GoContext(), owner)
	if err != nil {
		return err
	}
	if x.Approval.Stages, err = fn(x.Approval.Stages); err != nil {
		return err
	}
	if _, err = s.cfg.Quotes.SaveSettings(ctx.GoContext(), owner, x); err != nil {
		return s.explainForm(err, "name")
	}
	return nil
}
