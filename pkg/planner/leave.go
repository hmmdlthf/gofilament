package planner

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/planner"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// LeaveRow is one leave.
type LeaveRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	UserID string `json:"user_id"`
	Kind   string `json:"kind"`
	Type   string `json:"type"`
	Days   string `json:"days"`
	Count  string `json:"count"`
	From   string `json:"from"`
	To     string `json:"to"`
	State  string `json:"state"`
	Left   string `json:"left"`
	Note   string `json:"note"`
	Answer string `json:"answer"`
	By     string `json:"by"`
	Asked  string `json:"asked"`

	l *planner.Leave
}

const (
	leaveAsked    = "Waiting"
	leaveApproved = "Approved"
	leaveRefused  = "Refused"
)

var leaveStates = map[string]string{planner.Asked: leaveAsked, planner.Approved: leaveApproved, planner.Refused: leaveRefused}
var leaveColors = map[string]string{leaveAsked: "warning", leaveApproved: "success", leaveRefused: "gray"}

func left(b planner.Balance) string {
	if !b.Counted {
		return quantity(b.Taken) + " taken"
	}
	return quantity(b.Left()) + " of " + quantity(b.Days) + " left"
}

func (s *Screens) typeName(key string) string {
	for _, t := range s.cfg.Planner.Types() {
		if t.Key == key {
			return t.Label
		}
	}
	return key
}

// leaves are the rows of everyone, or of one user.
func (s *Screens) leaves(ctx *filament.Context, user string) ([]*LeaveRow, error) {
	owner := s.owner(ctx)
	list, err := s.cfg.Planner.Leaves(ctx.GoContext(), owner)
	if err != nil {
		return nil, err
	}
	rules, err := s.cfg.Planner.Rules(ctx.GoContext(), owner)
	if err != nil {
		return nil, err
	}
	years := map[int]map[string][]planner.Balance{}
	var out []*LeaveRow
	for _, l := range list {
		if user != "" && l.UserID != user {
			continue
		}
		r := &LeaveRow{ID: l.ID, Name: s.person(ctx, l.UserID), UserID: l.UserID, Kind: s.typeName(l.Type), Type: l.Type, From: l.From, To: l.To,
			Days: s.date(l.From), Count: days(rules.Count(l)), State: leaveStates[l.State], Note: l.Note, Answer: l.Answer, By: l.DecidedBy,
			Asked: s.date(l.AskedAt.Format(time.DateOnly)), l: l}
		if l.To != l.From {
			r.Days += " to " + s.date(l.To)
		}
		if l.Half {
			r.Count = "Half a day"
		}
		year, _ := strconv.Atoi(l.From[:4])
		if years[year] == nil {
			if years[year], err = s.cfg.Planner.AllBalances(ctx.GoContext(), owner, year); err != nil {
				return nil, err
			}
		}
		for _, b := range years[year][l.UserID] {
			if b.Type.Key == l.Type {
				r.Left = left(b)
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Screens) findLeave(ctx *filament.Context, id, user string) (*LeaveRow, error) {
	list, err := s.leaves(ctx, user)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(list, func(r *LeaveRow) bool { return r.ID == id }); i >= 0 {
		return list[i], nil
	}
	return nil, filament.ErrRecordNotFound
}

func (s *Screens) event(ctx context.Context, owner string, l *planner.Leave) {
	if s.cfg.OnLeave != nil {
		s.cfg.OnLeave(ctx, owner, l)
	}
}

func leaveState() *tables.BadgeColumnDef[*LeaveRow] {
	return tables.BadgeColumn[*LeaveRow]("state").Label("Status").Colors(leaveColors).Value(func(r *LeaveRow) any { return r.State })
}

func leaveInfo(who bool) func(il *infolists.Infolist) *infolists.Infolist {
	return func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(leaveColors)
		state.Label("Status")
		fields := []infolists.Entry{}
		if who {
			fields = append(fields, infolists.TextEntry("name").Label("Who").Weight("bold"))
		}
		return il.Schema(infolists.Section("Leave").Columns(3).Schema(append(fields,
			infolists.TextEntry("days").Label("Days").Weight("bold"), state, infolists.TextEntry("kind").Label("Kind"),
			infolists.TextEntry("count").Label("Takes"), infolists.TextEntry("left").Label("This year"), infolists.TextEntry("note").Label("Note"),
			infolists.TextEntry("answer").Label("Answer"), infolists.TextEntry("by").Label("Answered by"), infolists.TextEntry("asked").Label("Asked on"))...))
	}
}

func readLeave(data map[string]any) planner.Leave {
	return planner.Leave{Type: text(data["type"]), From: day(data["from"]), To: day(data["to"]), Half: yes(data["half"]), Note: text(data["note"])}
}

var leaveFields = []string{"from", "to", "type", "half", "note", "user_id"}

func (s *Screens) leaveForm(types func(ctx context.Context) []forms.Option, first ...forms.Component) []forms.Component {
	return append(first,
		forms.Select("type").Label("Kind of leave").Required().OptionsUsing(types),
		forms.DatePicker("from").Label("First day").Required().DefaultUsing(s.today),
		help(forms.DatePicker("to").Label("Last day"), "Empty when it is one day"),
		forms.Toggle("half").Label("Only half of the day"),
		forms.Textarea("note").Label("Note").Rows(2).ColumnSpan(2))
}

// ---- my leave ------------------------------------------------------------------------------------

// myTypes say how many days of each kind are left this year.
func (s *Screens) myTypes(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if !s.asks(fc) {
		return nil
	}
	year, _ := strconv.Atoi(s.cfg.Planner.Today(0)[:4])
	balances, err := s.cfg.Planner.Balances(ctx, s.owner(fc), me(fc), year)
	if err != nil {
		slog.ErrorContext(ctx, "planner: leave left", "error", err)
	}
	var out []forms.Option
	for _, t := range s.cfg.Planner.Types() {
		o := forms.Option{Value: t.Key, Label: t.Label}
		for _, b := range balances {
			if b.Type.Key == t.Key && b.Counted {
				o.Label = fmt.Sprintf("%s (%s)", t.Label, left(b))
			}
		}
		out = append(out, o)
	}
	return out
}

func (s *Screens) mine() *filament.BaseResource[*LeaveRow] {
	res := resource[*LeaveRow](s, s.asks, SlugMine, "Leave", "My leave", "sun", 1)
	back := func(ctx *filament.Context, r *LeaveRow) bool {
		return s.asks(ctx) && (r == nil || r.State == leaveAsked || r.From > s.cfg.Planner.Today(0))
	}
	res.RecordID(func(r *LeaveRow) string { return r.ID }).CanCreate(s.asks).CanEdit(func(*filament.Context, *LeaveRow) bool { return false }).CanDelete(back)
	res.Table(func(t *tables.Table[*LeaveRow]) *tables.Table[*LeaveRow] {
		return t.Columns(
			column("days", "Days", func(r *LeaveRow) string { return r.Days }).Weight("bold"),
			leaveState(),
			column("kind", "Kind", func(r *LeaveRow) string { return r.Kind }),
			column("count", "Takes", func(r *LeaveRow) string { return r.Count }),
			column("left", "This year", func(r *LeaveRow) string { return r.Left }),
			column("answer", "Answer", func(r *LeaveRow) string { return r.Answer }),
		).Actions(tables.ViewAction[*LeaveRow](), tables.DeleteAction[*LeaveRow]().Label("Take back").
			Visible(func(r *LeaveRow) bool { return r.State == leaveAsked || r.From > s.cfg.Planner.Today(0) }))
	})
	res.Infolist(leaveInfo(false))
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Section("Ask for leave").Description("You get an answer here and by email.").Columns(2).Schema(s.leaveForm(s.myTypes)...))
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, n, perPage int, _ map[string]string) ([]*LeaveRow, int, error) {
		if !s.asks(ctx) {
			return nil, 0, nil
		}
		rows, err := s.leaves(ctx, me(ctx))
		if err != nil {
			return nil, 0, err
		}
		out, total := page(rows, n, perPage)
		return out, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*LeaveRow, error) {
		if !s.asks(ctx) {
			return nil, filament.ErrForbidden
		}
		return s.findLeave(ctx, id, me(ctx))
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		if !s.asks(ctx) {
			return filament.ErrForbidden
		}
		l := readLeave(data)
		l.UserID = me(ctx)
		out, err := s.cfg.Planner.Ask(ctx.GoContext(), s.owner(ctx), l)
		if err != nil {
			return explainForm(err, leaveFields[:5]...)
		}
		filament.SetCreatedID(ctx, out.ID)
		s.event(ctx.GoContext(), s.owner(ctx), out)
		return nil
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.asks(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Planner.TakeBack(ctx.GoContext(), s.owner(ctx), id, me(ctx)))
	})
	return res
}

// ---- everyone's ----------------------------------------------------------------------------------

func (s *Screens) leave() *filament.BaseResource[*LeaveRow] {
	res := resource[*LeaveRow](s, s.seesLeave, SlugLeave, "Leave", "Leave", "sun", 2)
	res.RecordID(func(r *LeaveRow) string { return r.ID }).CanCreate(s.decides).CanEdit(func(*filament.Context, *LeaveRow) bool { return false }).
		CanDelete(func(ctx *filament.Context, _ *LeaveRow) bool { return s.decides(ctx) }).
		NavigationBadge(func(ctx *filament.Context) string {
			if !s.decides(ctx) {
				return ""
			}
			list, err := s.cfg.Planner.Leaves(ctx.GoContext(), s.owner(ctx))
			if err != nil {
				slog.ErrorContext(ctx.GoContext(), "planner: leave", "error", err)
			}
			n := 0
			for _, l := range list {
				if l.State == planner.Asked {
					n++
				}
			}
			if n == 0 {
				return ""
			}
			return strconv.Itoa(n)
		}).
		Tabs(&filament.ResourceTab{Key: "all", Label: "All"},
			&filament.ResourceTab{Key: "waiting", Label: "Waiting for you", Query: map[string]string{"show": "waiting"}},
			&filament.ResourceTab{Key: "next", Label: "Now and later", Query: map[string]string{"show": "next"}})
	res.Table(func(t *tables.Table[*LeaveRow]) *tables.Table[*LeaveRow] {
		return t.Columns(
			column("name", "Who", func(r *LeaveRow) string { return r.Name }).Weight("bold").Searchable(),
			leaveState(),
			column("days", "Days", func(r *LeaveRow) string { return r.Days }),
			column("kind", "Kind", func(r *LeaveRow) string { return r.Kind }),
			column("count", "Takes", func(r *LeaveRow) string { return r.Count }),
			column("left", "This year", func(r *LeaveRow) string { return r.Left }),
			column("note", "Note", func(r *LeaveRow) string { return r.Note }).Toggleable(),
		).HeaderActions(s.rulesAction()).Actions(s.leaveActions()...)
	})
	res.Infolist(leaveInfo(true))
	res.Form(func(f *forms.Form) *forms.Form {
		types := func(context.Context) []forms.Option {
			var out []forms.Option
			for _, t := range s.cfg.Planner.Types() {
				out = append(out, forms.Option{Value: t.Key, Label: t.Label})
			}
			return out
		}
		return f.Schema(forms.Section("Write down leave").Description("For leave you agreed on already, such as when someone calls in sick.").Columns(2).
			Schema(s.leaveForm(types, forms.Select("user_id").Label("Who").Required().OptionsUsing(s.userOptions).Searchable())...))
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*LeaveRow, int, error) {
		if !s.seesLeave(ctx) {
			return nil, 0, nil
		}
		rows, err := s.leaves(ctx, "")
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		rows = slices.DeleteFunc(rows, func(r *LeaveRow) bool {
			return filters["show"] == "waiting" && r.State != leaveAsked ||
				filters["show"] == "next" && (r.State == leaveRefused || r.To < s.cfg.Planner.Today(0)) ||
				!strings.Contains(strings.ToLower(r.Name+" "+r.Kind+" "+r.Note), search)
		})
		out, total := page(rows, n, perPage)
		return out, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*LeaveRow, error) {
		if !s.seesLeave(ctx) {
			return nil, filament.ErrForbidden
		}
		return s.findLeave(ctx, id, "")
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		if !s.decides(ctx) {
			return filament.ErrForbidden
		}
		l := readLeave(data)
		if l.UserID = text(data["user_id"]); !slices.ContainsFunc(s.users(ctx), func(u User) bool { return u.ID == l.UserID }) {
			return wrong("user_id", "Choose someone of your team.")
		}
		out, err := s.cfg.Planner.Give(ctx.GoContext(), s.owner(ctx), s.userName(ctx), l)
		if err != nil {
			return explainForm(err, leaveFields...)
		}
		filament.SetCreatedID(ctx, out.ID)
		s.event(ctx.GoContext(), s.owner(ctx), out)
		return nil
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.decides(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Planner.TakeBack(ctx.GoContext(), s.owner(ctx), id, ""))
	})
	return res
}

func (s *Screens) leaveAct(name, label, icon string) *tables.TableAction[*LeaveRow] {
	return tables.Action[*LeaveRow](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).
		Authorize(func(ctx context.Context, _ *LeaveRow) bool { return s.decides(filament.FromContext(ctx)) })
}

func (s *Screens) leaveActions() []*tables.TableAction[*LeaveRow] {
	decide := func(yes bool) tables.ActionHandler[*LeaveRow] {
		return func(ctx context.Context, r *LeaveRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.decides(fc) {
				return filament.ErrForbidden
			}
			l, err := s.cfg.Planner.Decide(ctx, s.owner(fc), r.ID, yes, s.userName(fc), text(data["answer"]))
			if err != nil {
				return explain(err, "answer")
			}
			s.event(ctx, s.owner(fc), l)
			return nil
		}
	}
	answer := func(placeholder string) func(f *forms.Form) *forms.Form {
		return func(f *forms.Form) *forms.Form {
			return f.Schema(forms.TextInput("answer").Label("What you want to say").MaxLength(500).Placeholder(placeholder))
		}
	}
	return []*tables.TableAction[*LeaveRow]{
		s.leaveAct("approve", "Approve", "check-circle").Color("success").Visible(func(r *LeaveRow) bool { return r.State != leaveApproved }).
			Form(answer("You can leave this empty")).Handle(decide(true)).SuccessMessage("Approved"),
		s.leaveAct("refuse", "Refuse", "x-circle").Color("danger").Visible(func(r *LeaveRow) bool { return r.State != leaveRefused }).
			Form(answer("Why, so that they understand")).Handle(decide(false)).SuccessMessage("Refused"),
		tables.ViewAction[*LeaveRow](),
		tables.DeleteAction[*LeaveRow](),
	}
}

var weekdays = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday}

// rulesAction is how many days there are and when nobody works.
func (s *Screens) rulesAction() *tables.TableAction[*LeaveRow] {
	rules := func(ctx context.Context) planner.Rules {
		fc := filament.FromContext(ctx)
		if fc == nil || fc.User() == nil {
			return planner.Rules{}
		}
		r, err := s.cfg.Planner.Rules(ctx, s.owner(fc))
		if err != nil {
			slog.ErrorContext(ctx, "planner: rules", "error", err)
		}
		return r
	}
	return s.leaveAct("rules", "Days a year", "cog-6-tooth").
		ModalDescription("How many days everyone can take in a year. Leave a kind empty when you don't count it. Ask your labour office what the law says.").
		Form(func(f *forms.Form) *forms.Form {
			var fields []forms.Component
			for _, t := range s.cfg.Planner.Types() {
				if t.Unpaid {
					continue
				}
				fields = append(fields, forms.TextInput("days_"+t.Key).Label(t.Label).Numeric().DefaultUsing(func(ctx context.Context) any {
					if n, ok := rules(ctx).Days[t.Key]; ok {
						return n
					}
					return nil
				}))
			}
			return f.Schema(append(fields, forms.CheckboxList("rest").Label("Days nobody works").OptionsUsing(func(context.Context) []forms.Option {
				var out []forms.Option
				for _, d := range weekdays {
					out = append(out, forms.Option{Value: strconv.Itoa(int(d)), Label: d.String()})
				}
				return out
			}).DefaultUsing(func(ctx context.Context) any {
				out := []string{}
				for _, d := range rules(ctx).Rest {
					out = append(out, strconv.Itoa(int(d)))
				}
				return out
			}).HelperText("They take no leave"))...)
		}).
		Handle(func(ctx context.Context, _ *LeaveRow, data map[string]any) error {
			fc := filament.FromContext(ctx)
			if !s.decides(fc) {
				return filament.ErrForbidden
			}
			r, err := s.cfg.Planner.Rules(ctx, s.owner(fc))
			if err != nil {
				return err
			}
			set := map[string]float64{}
			for _, t := range s.cfg.Planner.Types() {
				v, ok := data["days_"+t.Key]
				if !ok {
					if n, had := r.Days[t.Key]; had {
						set[t.Key] = n
					}
					continue
				}
				if text(v) == "" {
					continue
				}
				n, err := strconv.ParseFloat(text(v), 64)
				if err != nil || !(n >= 0 && n <= 366) {
					return wrong("days_"+t.Key, "Enter a number of days from 0 to 366.")
				}
				set[t.Key] = n
			}
			r.Days = set
			if v, ok := data["rest"]; ok {
				r.Rest = nil
				var list []string
				switch v := v.(type) {
				case []string:
					list = v
				case []any:
					for _, x := range v {
						list = append(list, text(x))
					}
				}
				for _, x := range list {
					if n, err := strconv.Atoi(x); err == nil && n >= 0 && n < 7 {
						r.Rest = append(r.Rest, time.Weekday(n))
					}
				}
			}
			return explain(s.cfg.Planner.SaveRules(ctx, s.owner(fc), r), "rest")
		}).SuccessMessage("Saved")
}
