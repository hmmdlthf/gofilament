package desk

import (
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/requests"
	"github.com/hmmdlthf/golaravel/pkg/support"
)

// WorkRow is one record of the My work screen: an assignment with what it
// points at. Title is the ticket subject or the item summary, Subtitle who
// or what it is about, Link the page that opens the conversation or the
// approval view.
type WorkRow struct {
	Assignment            *Assignment
	Title, Subtitle, Link string
}

// The My work tabs. Each tab's Query sets the "tab" filter: the web list
// applies it for ?tab=<key>, the client sends it as filter_tab. Mine is the
// default.
const (
	tabMine    = "mine"
	tabWaiting = "waiting"
)

// tookIt is the notice shown to an agent who lost a race to take work.
const tookIt = "Someone else already took this."

// myWork builds the My work screen (slug "desk-work"): the open work the
// signed-in user holds and the work waiting in their pools, with Take on
// waiting rows, hand_over on the user's own work, reassign for leads of
// the work's pool, and a status header action. Users with no pool don't
// see it. A lead may open (and reassign) open work of the pools they
// lead even when they don't work them.
func (d *Desk) myWork(p *filament.Panel) *filament.BaseResource[*WorkRow] {
	res := filament.NewResource[*WorkRow]("desk-work")
	res.ModelName("Work").PluralModelName("My work").
		NavigationGroup(d.cfg.NavigationGroup).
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
			me := d.userID(ctx)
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
			Actions(
				tables.Action[*WorkRow]("take").Label("Take").Color("primary").
					RequiresConfirmation().SuccessMessage("It's yours").
					// Shown on work the user doesn't hold, so an agent who
					// lost the race still reaches Take and sees the notice,
					// but only in a pool they work: a lead outside it can
					// open the work but not take it.
					VisibleUsing(func(ctx context.Context, r *WorkRow) bool {
						fc := filament.FromContext(ctx)
						return r != nil && r.Assignment.Open && r.Assignment.AgentID != d.userID(fc) &&
							coversAny(d.myPools(fc), r.Assignment.Pool)
					}).
					Handle(func(ctx context.Context, r *WorkRow, _ map[string]any) error {
						return d.take(ctx, r)
					}),
				d.workHandOverAction(),
				d.workReassignAction(),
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
					Form(func(f *forms.Form) *forms.Form {
						return f.Schema(d.statusFields(func(ctx context.Context) string { return d.userID(filament.FromContext(ctx)) })...)
					}).
					Handle(func(ctx context.Context, _ *WorkRow, data map[string]any) error {
						return d.saveStatus(ctx, d.userID(filament.FromContext(ctx)), data)
					}),
			).
			Poll("15s")
	})

	res.OnList(func(ctx *filament.Context, _, _, _ string, page, perPage int, filters map[string]string) ([]*WorkRow, int, error) {
		me := d.userID(ctx)
		if me == "" {
			return nil, 0, nil
		}
		c := ctx.GoContext()
		// Only the user's own open work: ended conversations close and
		// price work follows the price walk. This runs on every 15 s poll,
		// so trying waiting work again and reopening conversations (which
		// scan the whole desk or the user's history) are left to the sweep.
		if err := d.reconcile(c, []string{me}, false); err != nil {
			log.Printf("desk: reconcile for %s before listing their work: %v", me, err)
		}
		var list []*Assignment
		var err error
		if filters["tab"] == tabWaiting {
			list, err = d.waitingIn(c, d.myPools(ctx))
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
		me := d.userID(ctx)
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
		if !a.Open || (a.AgentID != me && !coversAny(d.myPools(ctx), a.Pool) && !coversAny(d.myLeads(ctx), a.Pool)) {
			return nil, filament.ErrRecordNotFound
		}
		return d.workRow(ctx, p, a), nil
	})

	return res
}

// workHandOverAction is My work's hand_over row action: the holder passes
// the work, a conversation or queue work, to another member of its pool.
func (d *Desk) workHandOverAction() *tables.TableAction[*WorkRow] {
	held := func(ctx context.Context, r *WorkRow) bool {
		me := d.userID(filament.FromContext(ctx))
		return r != nil && me != "" && r.Assignment.Open && r.Assignment.AgentID == me
	}
	return tables.Action[*WorkRow]("hand_over").Label("Hand over").
		ModalHeading("Hand over").
		ModalDescription("Pass this work to a colleague in its pool.").
		SuccessMessage("Handed over").
		Authorize(held).
		Form(func(f *forms.Form) *forms.Form { return f.Schema(moveFields(d.workColleagues)...) }).
		Handle(func(ctx context.Context, r *WorkRow, data map[string]any) error {
			me := d.userID(filament.FromContext(ctx))
			return moveError(d.HandOver(ctx, me, r.Assignment.ID, text(data["to"]), text(data["note"])))
		})
}

// workReassignAction is My work's reassign row action, for leads of the
// work's pool: move it, held or waiting, to a member of the pool.
func (d *Desk) workReassignAction() *tables.TableAction[*WorkRow] {
	leads := func(ctx context.Context, r *WorkRow) bool {
		return r != nil && r.Assignment.Open && coversAny(d.myLeads(filament.FromContext(ctx)), r.Assignment.Pool)
	}
	return tables.Action[*WorkRow]("reassign").Label("Reassign").Color("warning").
		ModalHeading("Reassign").
		ModalDescription("Move this work to a member of its pool.").
		SuccessMessage("Reassigned").
		Authorize(leads).
		Form(func(f *forms.Form) *forms.Form { return f.Schema(moveFields(d.workColleagues)...) }).
		Handle(func(ctx context.Context, r *WorkRow, data map[string]any) error {
			me := d.userID(filament.FromContext(ctx))
			return moveError(d.Reassign(ctx, me, r.Assignment.ID, text(data["to"]), text(data["note"])))
		})
}

// workColleagues lists the members of the pool of the route's assignment
// (My work's :id), but its assignee. The action's form runs on that
// record's routes, after the resource found it and allowed the action.
func (d *Desk) workColleagues(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if fc == nil || fc.Context == nil {
		return nil
	}
	a, err := d.cfg.Store.Assignment(ctx, fc.Param("id"))
	if err != nil || !a.Open {
		return nil
	}
	return d.colleagueOptions(ctx, []Pool{a.Pool}, a.AgentID)
}

// waitingIn lists the waiting work pools cover, oldest first. A pool for
// all tenants ("") covers its panel's or stage's work of every tenant, so
// such pools are matched here rather than by the store.
func (d *Desk) waitingIn(ctx context.Context, pools []Pool) ([]*Assignment, error) {
	if len(pools) == 0 {
		return nil, nil
	}
	if !slices.ContainsFunc(pools, func(p Pool) bool { return p.TenantID == "" }) {
		return d.cfg.Store.Assignments(ctx, AssignmentFilter{Pools: pools, Waiting: true})
	}
	all, err := d.cfg.Store.Assignments(ctx, AssignmentFilter{Waiting: true})
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, a := range all {
		if coversAny(pools, a.Pool) {
			out = append(out, a)
		}
	}
	return out, nil
}

// take runs the Take row action for the signed-in user.
func (d *Desk) take(ctx context.Context, r *WorkRow) error {
	me := d.userID(filament.FromContext(ctx))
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

// myPools is every pool the signed-in user works now: the conversation
// pools Hook.Me names, the stage pool of their Approver and, for a
// developer, the developer pool. An Approver may be both.
func (d *Desk) myPools(ctx *filament.Context) []Pool {
	if ctx == nil || d.userID(ctx) == "" {
		return nil
	}
	pools := slices.Clone(d.cfg.Hook.Me(ctx).Pools)
	if d.cfg.Approver != nil {
		if a := d.cfg.Approver(ctx); a != nil {
			if a.Developer {
				pools = append(pools, developerPool)
			}
			if a.Stage != "" && a.Stage != requests.StageDeveloper {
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

// userID is the signed-in user's desk ID (Config.UserID, else their auth
// identifier), or "".
func (d *Desk) userID(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	if d.cfg.UserID != nil {
		return d.cfg.UserID(ctx)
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
