package planner

import (
	"context"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/planner"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/leads"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/gofilament/pkg/widgets"
)

// Row is one line of the plan.
type Row struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	What     string `json:"what"` // the kind in words
	When     string `json:"when"`
	Day      string `json:"day"`
	Time     string `json:"time"`
	State    string `json:"state"`
	UserID   string `json:"user_id"`
	Who      string `json:"who"`
	About    string `json:"about"`
	AboutKey string `json:"about_key"`
	Phone    string `json:"phone"`
	Place    string `json:"place"`
	Note     string `json:"note"`
	Repeat   string `json:"repeat"`
	Again    string `json:"again"` // Repeat in words
	By       string `json:"by"`
	Done     string `json:"done"`
	Result   string `json:"result"`

	item     planner.Item
	whatsapp string
}

func (r *Row) task() bool { return r.item.Task != nil }

// movable says it is a task or a line of a Source, not a day of leave.
func (r *Row) movable() bool { return r.item.Kind != planner.Away && !r.item.Done }

const (
	stateLate    = "Late"
	stateToday   = "Today"
	statePlanned = "Planned"
	stateDone    = "Done"
	stateAway    = "On leave"
)

var stateColors = map[string]string{stateLate: "danger", stateToday: "warning", statePlanned: "info", stateDone: "success", stateAway: "gray"}

var kinds = []forms.Option{{Value: planner.Todo, Label: "Something to do"}, {Value: planner.Visit, Label: "Visit"}, {Value: planner.Call, Label: "Call"}}

var repeats = []forms.Option{{Value: "", Label: "No, only once"}, {Value: planner.Daily, Label: "Every day"}, {Value: planner.Weekly, Label: "Every week"}, {Value: planner.Monthly, Label: "Every month"}}

func label(list []forms.Option, value string) string {
	for _, o := range list {
		if o.Value == value {
			return o.Label
		}
	}
	return ""
}

const ctxPlan = "planner.plan"

// Plan is what the signed-in user sees of the plan: their own, or everyone's.
func (s *Screens) Plan(ctx *filament.Context) ([]planner.Item, error) {
	if !s.sees(ctx) {
		return nil, nil
	}
	v, _ := ctx.Get(ctxPlan)
	if list, ok := v.([]planner.Item); ok { // the board asks once for each day
		return list, nil
	}
	list, err := s.cfg.Planner.Plan(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	all, user, shows := s.seesAll(ctx), me(ctx), func(planner.Item) bool { return true }
	if s.cfg.Shows != nil {
		shows = s.cfg.Shows(ctx)
	}
	list = slices.DeleteFunc(list, func(x planner.Item) bool { return !all && x.UserID != user || !shows(x) })
	ctx.Set(ctxPlan, list)
	return list, nil
}

// forget reads the plan again after a change.
func forget(ctx *filament.Context) { ctx.Set(ctxPlan, false) }

func (s *Screens) other(key string) (Other, string) {
	prefix, id, _ := strings.Cut(key, ":")
	return s.cfg.Others[prefix], id
}

func (s *Screens) row(ctx *filament.Context, x planner.Item) *Row {
	r := &Row{ID: x.Key, Title: x.Title, Kind: x.Kind, What: label(kinds, x.Kind), Day: x.Day, Time: x.Time, UserID: x.UserID, Who: s.person(ctx, x.UserID),
		When: s.dayName(x.Day), About: x.About, Phone: x.Phone, Place: x.Place, Note: x.Note, State: statePlanned, item: x}
	if x.Time != "" {
		r.When += ", " + x.Time
	}
	switch {
	case x.Done:
		r.State = stateDone
	case x.Kind == planner.Away:
		r.State, r.What = stateAway, "Leave"
	case x.Late:
		r.State = stateLate
	case x.Day == s.cfg.Planner.Today(0):
		r.State = stateToday
	}
	if x.Away {
		r.Who += " (on leave)"
	}
	if x.Kind == planner.FollowUp {
		o, _ := s.other(x.Key)
		if r.What = "Follow-up"; o.Label != "" {
			r.What = o.Label
		}
	}
	if t := x.Task; t != nil {
		r.AboutKey, r.Repeat, r.By, r.Result = t.AboutKey, t.Repeat, t.By, t.Result
		if t.Repeat != "" {
			r.Again = label(repeats, t.Repeat)
		}
		if t.IsDone() {
			r.Done = s.date(t.DoneAt.Format(time.DateOnly))
			if t.DoneBy != "" {
				r.Done += ", " + t.DoneBy
			}
		}
	}
	if n := leads.WhatsApp(x.Phone, s.cfg.CountryCode); n != "" {
		r.whatsapp = "https://wa.me/" + n
	}
	return r
}

func (s *Screens) find(ctx *filament.Context, id string) (*Row, error) {
	list, err := s.Plan(ctx)
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		if x.Key == id {
			return s.row(ctx, x), nil
		}
	}
	return nil, filament.ErrRecordNotFound
}

// ---- what can be done with a line, for the screens and for apps with another way in ----------

// Add plans a task as the signed-in user, for apps with another way in than
// the screen. Without a user it is for themselves.
func (s *Screens) Add(ctx *filament.Context, t planner.Task) (*planner.Task, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	if err := s.give(ctx, &t); err != nil {
		return nil, err
	}
	t.By = s.userName(ctx)
	out, err := s.cfg.Planner.Add(ctx.GoContext(), s.owner(ctx), t)
	if err == nil {
		s.given(ctx, out)
	}
	return out, err
}

// give checks who a task is for.
func (s *Screens) give(ctx *filament.Context, t *planner.Task) error {
	switch {
	case !s.seesAll(ctx):
		t.UserID = me(ctx)
	case t.UserID != "" && t.UserID != me(ctx) && !slices.ContainsFunc(s.users(ctx), func(u User) bool { return u.ID == t.UserID }):
		return wrong("user_id", "Choose someone of your team.")
	}
	return nil
}

func (s *Screens) given(ctx *filament.Context, t *planner.Task) {
	forget(ctx)
	if s.cfg.OnGiven != nil && t.UserID != "" && t.UserID != me(ctx) && !t.IsDone() {
		s.cfg.OnGiven(ctx.GoContext(), s.owner(ctx), t)
	}
}

// Finish says a line of the plan was done, and what came of it. next is the
// day to get back to a customer; a task doesn't use it.
func (s *Screens) Finish(ctx *filament.Context, key, result, next string) error {
	r, err := s.find(ctx, key)
	if err != nil {
		return err
	}
	defer forget(ctx)
	if r.task() {
		_, err := s.cfg.Planner.Done(ctx.GoContext(), s.owner(ctx), r.item.Task.ID, s.userName(ctx), result)
		return explain(err, "result")
	}
	o, id := s.other(key)
	if o.Done == nil || !r.movable() {
		return filament.ActionConflict("This can't be finished here.")
	}
	return o.Done(ctx, id, result, next)
}

// Move gives a line another day, and a task another time (nil: it stays).
func (s *Screens) Move(ctx *filament.Context, key, day string, clock *string) error {
	r, err := s.find(ctx, key)
	if err != nil {
		return err
	}
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return wrong("day", "Choose a day.")
	}
	defer forget(ctx)
	if r.task() && !r.item.Done {
		_, err := s.cfg.Planner.Update(ctx.GoContext(), s.owner(ctx), r.item.Task.ID, func(t *planner.Task) error {
			if t.Day = day; clock != nil {
				t.Time = *clock
			}
			return nil
		})
		return explain(err, "day", "time")
	}
	o, id := s.other(key)
	if o.Move == nil || !r.movable() {
		return filament.ActionConflict("This can't be moved.")
	}
	return o.Move(ctx, id, day)
}

// ---- the screen ---------------------------------------------------------------------------------

const late = "late"

func (s *Screens) columns(*filament.Context) []filament.KanbanColumn {
	out := []filament.KanbanColumn{{Value: late, Label: "Late", Color: "danger"}}
	for i := range 7 {
		d := s.cfg.Planner.Today(i)
		out = append(out, filament.KanbanColumn{Value: d, Label: s.dayName(d), Color: "info"})
	}
	return out
}

func (s *Screens) shown(x planner.Item, filters map[string]string) bool {
	today := s.cfg.Planner.Today(0)
	switch d := filters["day"]; d {
	case "":
	case late:
		return x.Late
	default:
		return !x.Done && x.Day == d
	}
	switch filters["show"] {
	case "today":
		return !x.Done && x.Day <= today
	case "week":
		return !x.Done && x.Day < s.cfg.Planner.Today(7)
	case "open":
		return !x.Done
	case "done":
		return x.Done
	}
	return true
}

func (s *Screens) plan() *filament.BaseResource[*Row] {
	res := resource[*Row](s, s.sees, SlugPlan, "Task", "Day plan", "calendar-days", 0)
	change := func(ctx *filament.Context, r *Row) bool {
		return s.sees(ctx) && (r == nil || r.task() && !r.item.Done)
	}
	res.RecordID(func(r *Row) string { return r.ID }).CanCreate(s.sees).CanEdit(change).
		CanDelete(func(ctx *filament.Context, r *Row) bool { return s.sees(ctx) && (r == nil || r.task()) }).
		NavigationBadge(func(ctx *filament.Context) string {
			if n := len(s.now(ctx)); n > 0 {
				return strconv.Itoa(n)
			}
			return ""
		}).
		Tabs(&filament.ResourceTab{Key: "today", Label: "Today", Query: map[string]string{"show": "today"}},
			&filament.ResourceTab{Key: "week", Label: "Next 7 days", Query: map[string]string{"show": "week"}},
			&filament.ResourceTab{Key: "open", Label: "All to do", Query: map[string]string{"show": "open"}},
			&filament.ResourceTab{Key: "done", Label: "Done", Query: map[string]string{"show": "done"}})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		cols := []tables.ColumnRenderer[*Row]{
			column("title", "What", func(r *Row) string { return r.Title }).Weight("bold").Searchable(),
			tables.BadgeColumn[*Row]("state").Label("Status").Colors(stateColors).Value(func(r *Row) any { return r.State }),
			column("when", "When", func(r *Row) string { return r.When }),
			column("about", "Customer", func(r *Row) string { return r.About }),
		}
		if s.cfg.Users != nil {
			cols = append(cols, column("who", "Who", func(r *Row) string { return r.Who }))
		}
		cols = append(cols,
			column("place", "Where", func(r *Row) string { return r.Place }).Toggleable(),
			column("what", "Kind", func(r *Row) string { return r.What }).Toggleable(),
			column("again", "Comes back", func(r *Row) string { return r.Again }).Toggleable().ToggledHiddenByDefault(),
			column("result", "What came of it", func(r *Row) string { return r.Result }).Toggleable())
		return t.Columns(cols...).Actions(s.actions()...)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(stateColors)
		state.Label("Status")
		return il.Schema(infolists.Section("What to do").Columns(3).Schema(
			infolists.TextEntry("title").Label("What").Weight("bold"), state, infolists.TextEntry("when").Label("When"),
			infolists.TextEntry("who").Label("Who"), infolists.TextEntry("about").Label("Customer"), infolists.TextEntry("phone").Label("Phone").Copyable(),
			infolists.TextEntry("place").Label("Where"), infolists.TextEntry("what").Label("Kind"), infolists.TextEntry("again").Label("Comes back"),
			infolists.TextEntry("note").Label("Note"), infolists.TextEntry("by").Label("Planned by"),
			infolists.TextEntry("done").Label("Done on"), infolists.TextEntry("result").Label("What came of it"),
		))
	})
	res.Form(s.form)
	res.Kanban(filament.KanbanConfig[*Row]{Field: "day", ColumnsUsing: s.columns,
		Title: func(r *Row) string { return r.Title },
		Description: func(r *Row) string {
			when := r.Time
			if r.item.Late {
				when = r.When
			}
			return strings.Join(slices.DeleteFunc([]string{when, r.About, r.Who}, func(x string) bool { return x == "" }), " · ")
		},
		Move: func(ctx *filament.Context, id, value string) error {
			if value == late {
				return filament.ActionConflict("Move it to a day.")
			}
			return s.Move(ctx, id, value, nil)
		}})
	res.OnList(func(ctx *filament.Context, search, _, _ string, n, perPage int, filters map[string]string) ([]*Row, int, error) {
		list, err := s.Plan(ctx)
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		var out []*Row
		for _, x := range list {
			if !s.shown(x, filters) {
				continue
			}
			if r := s.row(ctx, x); strings.Contains(strings.ToLower(strings.Join([]string{r.Title, r.About, r.Who, r.Place, r.Phone, r.Note, r.Result}, " ")), search) {
				out = append(out, r)
			}
		}
		rows, total := page(out, n, perPage)
		return rows, total, nil
	})
	res.OnFind(s.find)
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		t := planner.Task{UserID: me(ctx)}
		s.fill(ctx, &t, data)
		out, err := s.Add(ctx, t)
		if err != nil {
			return explainForm(err, taskFields...)
		}
		filament.SetCreatedID(ctx, "task:"+out.ID)
		return nil
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		r, err := s.find(ctx, id)
		if err != nil {
			return err
		}
		if !change(ctx, r) {
			return filament.ErrForbidden
		}
		was := r.item.UserID
		t, err := s.cfg.Planner.Update(ctx.GoContext(), s.owner(ctx), r.item.Task.ID, func(t *planner.Task) error {
			s.fill(ctx, t, data)
			if t.UserID == was {
				return nil
			}
			return s.give(ctx, t)
		})
		if err != nil {
			return explainForm(err, taskFields...)
		}
		if t.UserID != was {
			s.given(ctx, t)
		}
		forget(ctx)
		return nil
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		r, err := s.find(ctx, id)
		if err != nil {
			return err
		}
		if !r.task() {
			return filament.ErrForbidden
		}
		forget(ctx)
		return explain(s.cfg.Planner.Delete(ctx.GoContext(), s.owner(ctx), r.item.Task.ID))
	})
	return res
}

var taskFields = []string{"title", "kind", "day", "time", "repeat", "user_id", "about", "phone", "place", "note"}

func (s *Screens) fill(ctx *filament.Context, t *planner.Task, data map[string]any) {
	for k, to := range map[string]*string{"title": &t.Title, "kind": &t.Kind, "time": &t.Time, "repeat": &t.Repeat, "about": &t.About, "phone": &t.Phone,
		"place": &t.Place, "note": &t.Note} {
		if v, ok := data[k]; ok {
			*to = text(v)
		}
	}
	if v, ok := data["day"]; ok {
		t.Day = day(v)
	}
	if v, ok := data["user_id"]; ok && s.seesAll(ctx) {
		t.UserID = text(v)
	}
	if v, ok := data["about_key"]; ok && s.cfg.Customers != nil && text(v) != t.AboutKey {
		t.AboutKey, t.About = text(v), ""
		for _, c := range s.customers(ctx) {
			if c.Key == t.AboutKey {
				t.About = c.Name
				if t.Phone == "" {
					t.Phone = c.Phone
				}
				if t.Place == "" {
					t.Place = c.Place
				}
			}
		}
	}
}

// customers are who a task can be about, with those of the plan, so that a
// task about someone else's customer can still be saved.
func (s *Screens) customers(ctx *filament.Context) []Customer {
	if s.cfg.Customers == nil || !s.sees(ctx) {
		return nil
	}
	list, err := s.cfg.Customers(ctx)
	if err == nil {
		var plan []planner.Item
		plan, err = s.Plan(ctx)
		list = slices.Clone(list)
		for _, x := range plan {
			if x.Task != nil && x.Task.AboutKey != "" && !slices.ContainsFunc(list, func(c Customer) bool { return c.Key == x.Task.AboutKey }) {
				list = append(list, Customer{Key: x.Task.AboutKey, Name: x.About})
			}
		}
	}
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "planner: customers", "error", err)
	}
	return list
}

func (s *Screens) today(context.Context) any { return s.cfg.Planner.Today(0) }

func (s *Screens) form(f *forms.Form) *forms.Form {
	fields := []forms.Component{
		forms.TextInput("title").Label("What has to be done").Required().MaxLength(200).Placeholder("Install the receipt printer"),
		forms.Select("kind").Label("Kind").Required().Default(planner.Todo).OptionList(kinds...),
		forms.DatePicker("day").Label("Day").Required().DefaultUsing(s.today),
		help(forms.TimePicker("time").Label("Time"), "Leave it empty when any time is fine"),
	}
	if s.cfg.Users != nil {
		fields = append(fields, forms.Select("user_id").Label("Who does it").OptionsUsing(s.userOptions).Searchable().
			DefaultUsing(func(ctx context.Context) any { return me(filament.FromContext(ctx)) }).
			RequiresFeature(func(ctx context.Context) bool { return s.seesAll(filament.FromContext(ctx)) }))
	}
	more := []forms.Component{}
	if s.cfg.Customers != nil {
		more = append(more, help(forms.Select("about_key").Label("Customer").Searchable().OptionsUsing(func(ctx context.Context) []forms.Option {
			var out []forms.Option
			for _, c := range s.customers(filament.FromContext(ctx)) {
				out = append(out, forms.Option{Value: c.Key, Label: c.Name})
			}
			return out
		}), "Their phone and place are filled in when we know them"))
	} else {
		more = append(more, forms.TextInput("about").Label("Customer").MaxLength(200))
	}
	more = append(more,
		forms.TextInput("phone").Label("Phone").MaxLength(60),
		forms.TextInput("place").Label("Where").MaxLength(300),
		help(forms.Select("repeat").Label("Does it come back?").OptionList(repeats...).Default(""), "The next one is there as soon as this one is done"),
		forms.Textarea("note").Label("Note").Rows(3).ColumnSpan(2))
	return f.Schema(forms.Section("What and when").Columns(2).Schema(fields...), forms.Section("More, if you need it").Columns(2).Schema(more...))
}

func (s *Screens) actions() []*tables.TableAction[*Row] {
	act := func(name, label, icon string, visible func(*Row) bool) *tables.TableAction[*Row] {
		return tables.Action[*Row](name).Label(label).Icon("heroicon-" + icon).ModalHeading(label).Visible(visible).
			Authorize(func(ctx context.Context, _ *Row) bool { return s.sees(filament.FromContext(ctx)) })
	}
	openTask := func(r *Row) bool { return r.task() && !r.item.Done }
	follow := func(r *Row) bool { o, _ := s.other(r.ID); return !r.task() && r.movable() && o.Done != nil }
	return []*tables.TableAction[*Row]{
		act("done", "Done", "check-circle", openTask).Color("success").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.Textarea("result").Label("What came of it").Rows(3).Placeholder("You can leave this empty"))
			}).
			Handle(func(ctx context.Context, r *Row, data map[string]any) error {
				return s.Finish(filament.FromContext(ctx), r.ID, text(data["result"]), "")
			}).SuccessMessage("Done"),
		act("follow", "Write down", "check-circle", follow).Color("success").
			ModalDescription("What you talked about, and when to get back to them. Without a day it leaves your plan.").
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.Textarea("result").Label("What came of it").Rows(3).Required(),
					forms.DatePicker("next").Label("Get back to them on"))
			}).
			Handle(func(ctx context.Context, r *Row, data map[string]any) error {
				return s.Finish(filament.FromContext(ctx), r.ID, text(data["result"]), day(data["next"]))
			}).SuccessMessage("Written down"),
		act("move", "Another day", "calendar", func(r *Row) bool { o, _ := s.other(r.ID); return openTask(r) || r.movable() && o.Move != nil }).
			Form(func(f *forms.Form) *forms.Form {
				return f.Schema(forms.DatePicker("day").Label("Day").Required().DefaultUsing(func(context.Context) any { return s.cfg.Planner.Today(1) }))
			}).
			Handle(func(ctx context.Context, r *Row, data map[string]any) error {
				return s.Move(filament.FromContext(ctx), r.ID, day(data["day"]), nil)
			}).SuccessMessage("Moved"),
		tables.Action[*Row]("whatsapp").Label("WhatsApp").Icon("heroicon-chat-bubble-left-right").Color("success").
			Visible(func(r *Row) bool { return r.whatsapp != "" && !r.item.Done }).URL(func(r *Row) string { return r.whatsapp }),
		tables.Action[*Row]("map").Label("Map").Icon("heroicon-map-pin").
			Visible(func(r *Row) bool { return r.Place != "" && !r.item.Done }).
			URL(func(r *Row) string {
				return "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(r.Place)
			}),
		tables.ViewAction[*Row](),
		tables.EditAction[*Row]().Label("Change").Visible(openTask),
		act("reopen", "Not done yet", "arrow-uturn-left", func(r *Row) bool { return r.task() && r.item.Done }).
			Handle(func(ctx context.Context, r *Row, _ map[string]any) error {
				fc := filament.FromContext(ctx)
				if _, err := s.find(fc, r.ID); err != nil {
					return err
				}
				defer forget(fc)
				_, err := s.cfg.Planner.Reopen(ctx, s.owner(fc), r.item.Task.ID)
				return explain(err)
			}).SuccessMessage("On the plan again"),
		tables.DeleteAction[*Row]().Visible((*Row).task),
	}
}

// ---- the dashboard -------------------------------------------------------------------------------

// now is what the signed-in user has to do today, with what is late.
func (s *Screens) now(ctx *filament.Context) []planner.Item {
	list, err := s.Plan(ctx)
	if err != nil {
		slog.ErrorContext(ctx.GoContext(), "planner: today", "error", err)
	}
	var out []planner.Item
	for _, x := range list {
		if !x.Done && x.Kind != planner.Away && x.Day <= s.cfg.Planner.Today(0) && x.UserID == me(ctx) {
			out = append(out, x)
		}
	}
	return out
}

// Widget is the signed-in user's day on the dashboard. Who has nothing to do
// doesn't see it.
func (s *Screens) Widget() *widgets.TableWidget {
	w := widgets.NewTableWidget("Your day").
		Columns(widgets.TableWidgetColumn{Name: "title", Label: "What"}, widgets.TableWidgetColumn{Name: "about", Label: "Customer"},
			widgets.TableWidgetColumn{Name: "when", Label: "When"}).
		Rows(func(ctx *filament.Context) []map[string]any {
			var out []map[string]any
			list := s.now(ctx)
			for _, x := range list[:min(len(list), 8)] {
				r := s.row(ctx, x)
				when := r.When
				if x.Late {
					when += " (late)"
				}
				out = append(out, map[string]any{"title": r.Title, "about": r.About, "when": when, widgets.RowURL: link(ctx, SlugPlan, x.Key)})
			}
			return out
		})
	w.Span(3).Key("your-day").VisibleWhen(func(ctx *filament.Context) bool { return s.sees(ctx) && len(s.now(ctx)) > 0 })
	return w
}
