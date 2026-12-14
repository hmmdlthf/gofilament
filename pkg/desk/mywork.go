package desk

import (
	"context"
	"errors"
	"log"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/requests"
	"github.com/golaravel/golaravel/pkg/support"
)

// WorkRow is one record of the My work screen: an assignment with what it
// points at. Title is the ticket subject or the item summary, Subtitle who
// or what it is about, Link the page that opens the conversation or the
// approval view.
type WorkRow struct {
	Assignment            *Assignment
	Title, Subtitle, Link string
}

// The My work tabs, chosen with the "tab" query parameter (or the "tab"
// filter, filter_tab, on the web list). Mine is the default.
const (
	tabMine    = "mine"
	tabWaiting = "waiting"
)

// tookIt is the notice shown to an agent who lost a race to take work.
const tookIt = "Someone else already took this."

// myWork builds the My work screen (slug "desk-work"): the open work the
// signed-in user holds and the work waiting in their pools, with Take on
// waiting rows and a status header action. Users with no pool don't see it.
func (d *Desk) myWork(p *filament.Panel) *filament.BaseResource[*WorkRow] {
	res := filament.NewResource[*WorkRow]("desk-work")
	res.ModelName("Work").PluralModelName("My work").
		NavigationGroup(navGroup).
		NavigationIcon("heroicon-inbox-stack").
		RecordID(func(r *WorkRow) string { return r.Assignment.ID }).
		Tabs(
			filament.Tab("Mine").KeyName(tabMine).QueryParam("tab", tabMine),
			filament.Tab("Waiting").KeyName(tabWaiting).QueryParam("tab", tabWaiting),
		).
		CanViewAny(func(ctx *filament.Context) bool { return len(d.myPools(ctx)) > 0 }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(*filament.Context, *WorkRow) bool { return false }).
		CanDelete(func(*filament.Context, *WorkRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false }).
		NavigationBadge(func(ctx *filament.Context) string {
			me := userID(ctx)
			if me == "" {
				return ""
			}
			counts, err := d.cfg.Store.OpenCounts(ctx.GoContext(), []string{me})
			if err != nil || counts[me] == 0 {
				return ""
			}
			return strconv.Itoa(counts[me])
		})

	res.Table(func(t *tables.Table[*WorkRow]) *tables.Table[*WorkRow] {
		return t.
			Columns(
				tables.TextColumn[*WorkRow]("title").Label("Title").Weight("bold").
					Value(func(r *WorkRow) any { return r.Title }),
				tables.BadgeColumn[*WorkRow]("kind").Label("Kind").
					Value(func(r *WorkRow) any { return kindLabel(r.Assignment.Kind) }),
				tables.TextColumn[*WorkRow]("step").Label("Step").
					Value(func(r *WorkRow) any { return stepLabel(r.Assignment.Step) }),
				tables.TextColumn[*WorkRow]("language").Label("Language").
					Value(func(r *WorkRow) any { return languageLabel(r.Assignment.Language) }),
				tables.TextColumn[*WorkRow]("since").Label("Waiting since / assigned at").
					Value(func(r *WorkRow) any { return sinceLabel(r.Assignment) }),
			).
			Filters(
				tables.SelectFilter("tab").Label("Show").
					Options(map[string]string{tabMine: "Mine", tabWaiting: "Waiting"}),
			).
			Actions(
				tables.Action[*WorkRow]("take").Label("Take").Color("primary").
					RequiresConfirmation().SuccessMessage("It's yours").
					// Shown on work the user doesn't hold, so an agent who
					// lost the race still reaches Take and sees the notice.
					VisibleUsing(func(ctx context.Context, r *WorkRow) bool {
						return r != nil && r.Assignment.Open && r.Assignment.AgentID != userID(filament.FromContext(ctx))
					}).
					Handle(func(ctx context.Context, r *WorkRow, _ map[string]any) error {
						return d.take(ctx, r)
					}),
				tables.Action[*WorkRow]("open").Label("Open").
					Visible(func(r *WorkRow) bool { return r != nil && r.Link != "" }).
					URL(func(r *WorkRow) string { return r.Link }),
			).
			HeaderActions(
				tables.Action[*WorkRow]("status").Label("My status").
					ModalHeading("My status").SuccessMessage("Status saved").
					Authorize(func(ctx context.Context, _ *WorkRow) bool {
						return len(d.myPools(filament.FromContext(ctx))) > 0
					}).
					Form(func(f *forms.Form) *forms.Form { return f.Schema(d.statusFields()...) }).
					Handle(func(ctx context.Context, _ *WorkRow, data map[string]any) error {
						return d.saveStatus(ctx, userID(filament.FromContext(ctx)), data)
					}),
			).
			Poll("15s")
	})

	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, filters map[string]string) ([]*WorkRow, int, error) {
		me := userID(ctx)
		if me == "" {
			return nil, 0, nil
		}
		c := ctx.GoContext()
		if err := d.Reconcile(c, []string{me}); err != nil {
			log.Printf("desk: reconcile for %s before listing their work: %v", me, err)
		}
		tab := filters["tab"]
		if tab == "" {
			tab = ctx.Query("tab")
		}
		var list []*Assignment
		var err error
		if tab == tabWaiting {
			if pools := d.myPools(ctx); len(pools) > 0 {
				list, err = d.cfg.Store.Assignments(c, AssignmentFilter{Pools: pools, Waiting: true})
			}
		} else {
			list, err = d.cfg.Store.Assignments(c, AssignmentFilter{AgentID: me, OpenOnly: true})
		}
		if err != nil {
			return nil, 0, err
		}
		total := len(list)
		list = pageOf(list, page, perPage)
		rows := make([]*WorkRow, len(list))
		for i, a := range list {
			rows[i] = d.workRow(ctx, p, a)
		}
		return rows, total, nil
	})

	// Open work the user holds, or open work of a pool they are in now.
	// Anything else, closed work and other pools' work included, is not
	// found, the same as an unknown ID.
	res.OnFind(func(ctx *filament.Context, id string) (*WorkRow, error) {
		me := userID(ctx)
		if me == "" {
			return nil, filament.ErrRecordNotFound
		}
		a, err := d.cfg.Store.Assignment(ctx.GoContext(), id)
		if errors.Is(err, ErrNotFound) {
			return nil, filament.ErrRecordNotFound
		}
		if err != nil {
			return nil, err
		}
		if !a.Open || (a.AgentID != me && !slices.Contains(d.myPools(ctx), a.Pool)) {
			return nil, filament.ErrRecordNotFound
		}
		return d.workRow(ctx, p, a), nil
	})

	return res
}

// take runs the Take row action for the signed-in user.
func (d *Desk) take(ctx context.Context, r *WorkRow) error {
	me := userID(filament.FromContext(ctx))
	if me == "" || r == nil {
		return filament.ErrRecordNotFound
	}
	err := d.Take(ctx, me, r.Assignment.ID)
	switch {
	case errors.Is(err, ErrConflict):
		return filament.ActionConflict(tookIt)
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrNotMember):
		return filament.ErrRecordNotFound
	}
	return err
}

// statusFields is the form of the status action, filled with the
// signed-in user's current status.
func (d *Desk) statusFields() []forms.Component {
	agent := func(ctx context.Context) *Agent {
		if me := userID(filament.FromContext(ctx)); me != "" {
			if a, err := d.cfg.Store.Agent(ctx, me); err == nil {
				return a
			}
		}
		return &Agent{}
	}
	return []forms.Component{
		forms.Toggle("available").Label("Available").
			HelperText("Get new work as it arrives.").
			DefaultUsing(func(ctx context.Context) any { return agent(ctx).Available }),
		forms.CheckboxList("languages").Label("Languages").
			Options(support.SupportedLanguages).
			DefaultUsing(func(ctx context.Context) any { return slices.Clone(agent(ctx).Languages) }),
		forms.TextInput("cap").Label("Cap").Numeric().Required().
			HelperText("The most open work you hold at once; 0 means no cap.").
			DefaultUsing(func(ctx context.Context) any { return agent(ctx).Cap }),
	}
}

// saveStatus saves the status form's data for userID (SetStatus).
func (d *Desk) saveStatus(ctx context.Context, userID string, data map[string]any) error {
	if userID == "" {
		return filament.ErrRecordNotFound
	}
	cap, err := capOf(data["cap"])
	if err != nil {
		return &forms.ValidationError{Errors: map[string]string{"cap": err.Error()}}
	}
	return d.SetStatus(ctx, userID, truthy(data["available"]), stringsOf(data["languages"]), cap)
}

// myPools is every pool the signed-in user works now: the conversation
// pools Hook.Me names and the stage pool of their Approver (the developer
// pool for a developer).
func (d *Desk) myPools(ctx *filament.Context) []Pool {
	if ctx == nil || userID(ctx) == "" {
		return nil
	}
	pools := slices.Clone(d.cfg.Hook.Me(ctx).Pools)
	if d.cfg.Approver != nil {
		if a := d.cfg.Approver(ctx); a != nil {
			if a.Developer {
				pools = append(pools, developerPool)
			} else if a.Stage != "" {
				pools = append(pools, stagePool(requests.Stage{Name: a.Stage, TenantID: a.TenantID}))
			}
		}
	}
	return pools
}

// workRow fills an assignment's row: the ticket's subject or the item's
// summary as the item's approver sees it, and the page that opens it.
// What it points at can't be read, the row still shows, titled by its ID.
func (d *Desk) workRow(ctx *filament.Context, p *filament.Panel, a *Assignment) *WorkRow {
	row := &WorkRow{Assignment: a}
	c := ctx.GoContext()
	switch a.Kind {
	case WorkTicket:
		row.Title = "Conversation " + a.RefID
		row.Link = p.GetPath() + "/support-tickets/" + a.RefID
		if t, err := d.ticket(c, a.RefID); err == nil && t != nil {
			if t.Subject != "" {
				row.Title = t.Subject
			}
			row.Subtitle = t.UserName
		}
	case WorkItem:
		row.Title = "Request " + a.RefID
		if a.Step == StepDeveloper {
			row.Link = p.GetPath() + "/desk-developer/" + a.RefID
		} else {
			row.Link = p.GetPath() + "/desk-approvals/" + a.RefID
		}
		if d.cfg.Queue != nil && d.cfg.Approver != nil {
			if v, err := d.cfg.Queue.Open(c, d.cfg.Approver(ctx), a.RefID); err == nil && v.Item != nil {
				if v.Item.Summary != "" {
					row.Title = v.Item.Summary
				}
				row.Subtitle = v.Item.Kind
			}
		}
	}
	return row
}

// userID is the signed-in user's ID, or "".
func userID(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	return ctx.User().GetAuthIdentifier()
}

// pageOf is the page'th slice of perPage items (pages count from 1).
func pageOf[T any](list []T, page, perPage int) []T {
	if perPage <= 0 {
		return list
	}
	page = max(page, 1)
	from := (page - 1) * perPage
	if from >= len(list) {
		return nil
	}
	return list[from:min(from+perPage, len(list))]
}

func kindLabel(k WorkKind) string {
	switch k {
	case WorkTicket:
		return "Conversation"
	case WorkItem:
		return "Request"
	}
	return string(k)
}

func stepLabel(s Step) string {
	switch s {
	case StepChat:
		return "Answer"
	case StepApprove:
		return "Approve"
	case StepPrice:
		return "Price"
	case StepDeveloper:
		return "Developer"
	}
	return string(s)
}

func languageLabel(code string) string {
	if code == "" {
		return "—"
	}
	if name := support.SupportedLanguages[code]; name != "" {
		return name
	}
	return code
}

// sinceLabel is when held work was assigned, or since when waiting work
// has waited.
func sinceLabel(a *Assignment) string {
	at, what := a.WaitingSince, "waiting since"
	if a.AgentID != "" && !a.AssignedAt.IsZero() {
		at, what = a.AssignedAt, "assigned"
	}
	if at.IsZero() {
		return "—"
	}
	return what + " " + at.Format(time.DateTime)
}

// truthy reads a toggle's submitted value: a JSON bool, or "1", "on",
// "true" or "yes" from a web form.
func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "on", "true", "yes":
			return true
		}
	}
	return false
}

// stringsOf reads a multi-select's submitted value.
func stringsOf(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if x != "" {
			return []string{x}
		}
	}
	return nil
}

// capOf reads the cap field: a whole number, 0 or more.
func capOf(v any) (int, error) {
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case int:
		f = float64(x)
	case string:
		var err error
		if f, err = strconv.ParseFloat(strings.TrimSpace(x), 64); err != nil {
			return 0, errors.New("Cap must be a number.")
		}
	default:
		return 0, errors.New("Cap must be a number.")
	}
	if f < 0 || f != math.Trunc(f) || f > math.MaxInt32 {
		return 0, errors.New("Cap must be a whole number, 0 or more.")
	}
	return int(f), nil
}
