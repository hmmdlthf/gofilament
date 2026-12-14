package desk

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/guide"
	"github.com/golaravel/golaravel/pkg/support"
)

// changedIt is the notice shown when the work moved while the user was
// handing it over or reassigning it.
const changedIt = "Someone else already changed this."

// Extension adds the desk to the support ticket resource. Pass it to
// support.NewSupportResource:
//
//	support.NewSupportResource(..., support.WithExtension(d.Extension()))
//
// It adds to the view page:
//
//   - "Assigned to": the agent holding the open conversation, or
//     "Waiting" while it waits in a pool; hidden when the desk has no open
//     work for the ticket;
//   - "Assignment history": every move the desk logged for the ticket
//     (hidden when the ticket never reached the desk);
//   - "Walks", when Config.Guide is set: one item per walk the AI ran in
//     the conversation (screen and mode, its actions in order, how it
//     ended). Walks come from the IDs GuideEvent recorded; with none
//     recorded, the guide's latest walk for the ticket. Read-only.
//
// and the row actions:
//
//   - hand_over, for the agent holding the conversation: pass it to
//     another member of its pool (HandOver);
//   - reassign, for leads of its pool (Hook.Me(ctx).Leads): move it, held
//     or waiting, to a member of the pool (Reassign).
//
// Both ask for a colleague (the pool's members but the current assignee,
// each shown with availability and open work against cap) and a note.
// Work that moved meanwhile shows the notice "Someone else already changed
// this." Neither closes the conversation.
func (d *Desk) Extension() func(res *filament.BaseResource[*support.Ticket]) {
	return func(res *filament.BaseResource[*support.Ticket]) {
		res.ExtendInfolist(func(il *infolists.Infolist) *infolists.Infolist {
			il.Append(
				renderedEntry{name: "desk_assigned_to", render: d.renderAssignedTo},
				renderedEntry{name: "desk_assignment_history", render: d.renderHistory},
			)
			if d.cfg.Guide != nil {
				il.Append(infolists.TimelineEntry("desk_walks").Label("Walks").Items(d.walkItems))
			}
			return il
		})
		res.ExtendTable(func(t *tables.Table[*support.Ticket]) *tables.Table[*support.Ticket] {
			return t.AppendActions(d.handOverAction(), d.reassignAction())
		})
	}
}

// renderedEntry is an infolist entry drawn by render; "" hides it.
type renderedEntry struct {
	name   string
	render func(record any) string
}

func (e renderedEntry) GetName() string          { return e.name }
func (e renderedEntry) Render(record any) string { return e.render(record) }

// renderAssignedTo draws "Assigned to" for the ticket's open conversation.
func (d *Desk) renderAssignedTo(record any) string {
	t, _ := record.(*support.Ticket)
	if t == nil {
		return ""
	}
	ctx := context.Background()
	a := d.openChat(ctx, t.ID)
	if a == nil {
		return ""
	}
	shown := "Waiting"
	if a.AgentID != "" {
		shown = d.names(ctx, []string{a.AgentID})[a.AgentID]
	}
	return infolists.TextEntry("assigned_to").Label("Assigned to").
		Render(map[string]any{"assigned_to": shown})
}

// renderHistory draws the ticket's assignment history: when each of its
// assignments arrived, then every logged move.
func (d *Desk) renderHistory(record any) string {
	t, _ := record.(*support.Ticket)
	if t == nil {
		return ""
	}
	ctx := context.Background()
	list, err := d.cfg.Store.Assignments(ctx, AssignmentFilter{RefID: t.ID})
	if err != nil {
		log.Printf("desk: assignments of ticket %s: %v", t.ID, err)
		return ""
	}
	type move struct {
		a *Assignment
		e *LogEntry
	}
	var moves []move
	var ids []string
	for _, a := range list {
		if a.Kind != WorkTicket {
			continue
		}
		moves = append(moves, move{a: a})
		logs, err := d.cfg.Store.Logs(ctx, a.ID)
		if err != nil {
			log.Printf("desk: log of assignment %s: %v", a.ID, err)
		}
		for _, e := range logs {
			moves = append(moves, move{a: a, e: e})
			ids = append(ids, e.From, e.To, e.By)
		}
	}
	if len(moves) == 0 {
		return ""
	}
	names := d.names(ctx, ids)
	// The timeline shows newest first and keeps the given order for equal
	// times, so hand it the moves newest first: an assignment made the
	// moment its work arrived then still shows above the arrival.
	items := make([]infolists.TimelineItem, 0, len(moves))
	for i := len(moves) - 1; i >= 0; i-- {
		m := moves[i]
		if m.e == nil {
			items = append(items, infolists.TimelineItem{At: m.a.WaitingSince, Title: "Arrived in " + poolLabel(m.a.Pool), Color: "gray"})
			continue
		}
		items = append(items, historyItem(m.e, names))
	}
	return infolists.TimelineEntry("assignment_history").Label("Assignment history").
		Items(func(any) []infolists.TimelineItem { return items }).
		Render(record)
}

// historyItem is one logged move as a timeline item, the note as its body.
func historyItem(e *LogEntry, names map[string]string) infolists.TimelineItem {
	it := infolists.TimelineItem{At: e.At, Body: e.Note, Color: "info"}
	from, to, by := names[e.From], names[e.To], names[e.By]
	switch e.Action {
	case ActionAssigned:
		it.Title, it.Color = "Assigned to "+to, "primary"
	case ActionTaken:
		it.Title, it.Color = "Taken by "+to, "primary"
	case ActionHandedOver:
		it.Title = "Handed over from " + from + " to " + to
	case ActionReassigned:
		it.Title = "Reassigned to " + to + " by " + by
		if e.From != "" {
			it.Title = "Reassigned from " + from + " to " + to + " by " + by
		}
	case ActionClosed:
		it.Title, it.Color = "Closed", "gray"
	case ActionReopened:
		it.Title, it.Color = "Reopened", "warning"
	default:
		it.Title = e.Action
	}
	return it
}

// names maps user IDs to their desk names (the ID when they have none,
// "the desk" for moves the desk made).
func (d *Desk) names(ctx context.Context, userIDs []string) map[string]string {
	out := map[string]string{byDesk: "the desk"}
	var ids []string
	for _, id := range userIDs {
		if _, seen := out[id]; !seen && id != "" {
			out[id] = id
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out
	}
	agents, err := d.cfg.Store.Agents(ctx, ids)
	if err != nil {
		log.Printf("desk: agents %v: %v", ids, err)
	}
	for _, a := range agents {
		if a.Name != "" {
			out[a.UserID] = a.Name
		}
	}
	return out
}

// poolLabel names a pool in the history: the panel or the stage.
func poolLabel(p Pool) string {
	if p.Kind == PoolStage {
		return p.Stage
	}
	return p.Panel
}

// openChat is the open assignment of the ticket's conversation, or nil.
func (d *Desk) openChat(ctx context.Context, ticketID string) *Assignment {
	a, err := d.cfg.Store.OpenFor(ctx, WorkTicket, ticketID)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			log.Printf("desk: open work of ticket %s: %v", ticketID, err)
		}
		return nil
	}
	return a
}

// handOverAction is the hand_over row action, for the conversation's
// assignee.
func (d *Desk) handOverAction() *tables.TableAction[*support.Ticket] {
	holds := func(ctx context.Context, t *support.Ticket) *Assignment {
		me := userID(filament.FromContext(ctx))
		if t == nil || me == "" {
			return nil
		}
		if a := d.openChat(ctx, t.ID); a != nil && a.AgentID == me {
			return a
		}
		return nil
	}
	return tables.Action[*support.Ticket]("hand_over").Label("Hand over").
		ModalHeading("Hand over").
		ModalDescription("Pass this conversation to a colleague.").
		SuccessMessage("Handed over").
		Authorize(func(ctx context.Context, t *support.Ticket) bool { return holds(ctx, t) != nil }).
		Form(func(f *forms.Form) *forms.Form { return f.Schema(d.moveFields()...) }).
		Handle(func(ctx context.Context, t *support.Ticket, data map[string]any) error {
			a := holds(ctx, t)
			if a == nil {
				return filament.ActionConflict(changedIt)
			}
			me := userID(filament.FromContext(ctx))
			return moveError(d.HandOver(ctx, me, a.ID, text(data["to"]), text(data["note"])))
		})
}

// reassignAction is the reassign row action, for leads of the
// conversation's pool.
func (d *Desk) reassignAction() *tables.TableAction[*support.Ticket] {
	leads := func(ctx context.Context, t *support.Ticket) *Assignment {
		fc := filament.FromContext(ctx)
		if t == nil || userID(fc) == "" {
			return nil
		}
		if a := d.openChat(ctx, t.ID); a != nil && slices.Contains(d.cfg.Hook.Me(fc).Leads, a.Pool) {
			return a
		}
		return nil
	}
	return tables.Action[*support.Ticket]("reassign").Label("Reassign").Color("warning").
		ModalHeading("Reassign").
		ModalDescription("Move this conversation to a member of its pool.").
		SuccessMessage("Reassigned").
		Authorize(func(ctx context.Context, t *support.Ticket) bool { return leads(ctx, t) != nil }).
		Form(func(f *forms.Form) *forms.Form { return f.Schema(d.moveFields()...) }).
		Handle(func(ctx context.Context, t *support.Ticket, data map[string]any) error {
			a := leads(ctx, t)
			if a == nil {
				return filament.ActionConflict(changedIt)
			}
			me := userID(filament.FromContext(ctx))
			return moveError(d.Reassign(ctx, me, a.ID, text(data["to"]), text(data["note"])))
		})
}

// moveFields is the form of hand_over and reassign.
func (d *Desk) moveFields() []forms.Component {
	return []forms.Component{
		forms.Select("to").Label("Colleague").Required().OptionsUsing(d.colleagueOptions),
		forms.Textarea("note").Label("Note").Rows(3),
	}
}

// colleagueOptions lists the members of the pool of the ticket the action
// runs on, but its assignee, as "Dana — available — 3/8" (open work
// against cap; "3 open, no cap" without one). The ticket is the route's
// :id: the action's form and its check run on that record's routes, after
// the resource found the record and the action was allowed for it.
func (d *Desk) colleagueOptions(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if fc == nil || fc.Context == nil {
		return nil
	}
	a := d.openChat(ctx, fc.Param("id"))
	if a == nil {
		return nil
	}
	members, err := d.cfg.Hook.Members(ctx, a.Pool)
	if err != nil {
		log.Printf("desk: members of %s: %v", a.Pool.Key(), err)
		return nil
	}
	var ids []string
	byID := map[string]Member{}
	for _, m := range members {
		if _, dup := byID[m.UserID]; dup || m.UserID == "" || m.UserID == a.AgentID {
			continue
		}
		byID[m.UserID] = m
		ids = append(ids, m.UserID)
	}
	if len(ids) == 0 {
		return nil
	}
	known, err := d.cfg.Store.Agents(ctx, ids)
	if err != nil {
		log.Printf("desk: agents of %s: %v", a.Pool.Key(), err)
		return nil
	}
	agents := make(map[string]*Agent, len(known))
	for _, ag := range known {
		agents[ag.UserID] = ag
	}
	counts, err := d.cfg.Store.OpenCounts(ctx, ids)
	if err != nil {
		log.Printf("desk: open counts of %s: %v", a.Pool.Key(), err)
		return nil
	}
	out := make([]forms.Option, 0, len(ids))
	for _, id := range ids {
		// A member with no desk record yet gets the default one (available,
		// no cap) when work first reaches them.
		ag := agents[id]
		if ag == nil {
			ag = &Agent{UserID: id, Available: true}
		}
		name := byID[id].Name
		if name == "" {
			name = ag.Name
		}
		if name == "" {
			name = id
		}
		status := "away"
		if ag.Available {
			status = "available"
		}
		load := fmt.Sprintf("%d open, no cap", counts[id])
		if ag.Cap > 0 {
			load = fmt.Sprintf("%d/%d", counts[id], ag.Cap)
		}
		out = append(out, forms.Option{Value: id, Label: name + " — " + status + " — " + load})
	}
	return out
}

// moveError turns a HandOver or Reassign error into what the user sees.
func moveError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrConflict), errors.Is(err, ErrNotAssignee), errors.Is(err, ErrNotFound):
		return filament.ActionConflict(changedIt)
	case errors.Is(err, ErrNotMember):
		return &forms.ValidationError{Errors: map[string]string{"to": "Choose a member of this conversation's pool."}}
	}
	return err
}

// text reads a submitted text value.
func text(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// walkItems are the ticket's walks, one timeline item each.
func (d *Desk) walkItems(record any) []infolists.TimelineItem {
	t, _ := record.(*support.Ticket)
	if t == nil || d.cfg.Guide == nil {
		return nil
	}
	ctx := context.Background()
	ids, err := d.cfg.Store.Walks(ctx, t.ID)
	if err != nil {
		log.Printf("desk: walks of ticket %s: %v", t.ID, err)
		return nil
	}
	var walks []*guide.Walk
	for _, id := range ids {
		w, err := d.cfg.Guide.Walk(ctx, id)
		if err != nil {
			if !errors.Is(err, guide.ErrNotFound) {
				log.Printf("desk: walk %s: %v", id, err)
			}
			continue
		}
		if w.TicketID == t.ID {
			walks = append(walks, w)
		}
	}
	if len(ids) == 0 {
		w, err := d.cfg.Guide.Latest(ctx, t.ID)
		if err != nil {
			log.Printf("desk: latest walk of ticket %s: %v", t.ID, err)
		}
		if w != nil {
			walks = append(walks, w)
		}
	}
	items := make([]infolists.TimelineItem, 0, len(walks))
	for _, w := range walks {
		actions, err := d.cfg.Guide.Actions(ctx, w.ID)
		if err != nil {
			log.Printf("desk: actions of walk %s: %v", w.ID, err)
		}
		items = append(items, infolists.TimelineItem{
			At:    w.CreatedAt,
			Title: w.Screen + " — " + modeLabel(w.Mode),
			Body:  walkBody(w, actions),
			Color: walkColor(w.State),
		})
	}
	return items
}

// walkBody is a walk's actions in order, one per line, then how it ended.
func walkBody(w *guide.Walk, actions []*guide.Action) string {
	var lines []string
	for _, a := range actions {
		if line := actionLine(a); line != "" {
			lines = append(lines, line)
		}
	}
	switch w.State {
	case guide.StateActive:
		lines = append(lines, "In progress")
	case guide.StatePaused:
		lines = append(lines, "Paused")
	default:
		lines = append(lines, "Ended: "+w.State)
	}
	return strings.Join(lines, "\n")
}

// actionLine is one walk action as text, e.g. "AI: fill amount (done)".
// End actions are left out: the walk's state says how it ended.
func actionLine(a *guide.Action) string {
	reason := ""
	if a.Detail != "" {
		reason = " (" + a.Detail + ")"
	}
	switch a.Kind {
	case guide.ActionStep:
		do := a.Do
		if do == "" {
			do = "step"
		}
		return actorLabel(a.By) + ": " + do + " " + a.Control + reason
	case guide.ActionPress:
		return actorLabel(a.By) + ": pressed " + a.Control + reason
	case guide.ActionMode:
		return "Switched to " + modeLabel(a.Detail)
	case guide.ActionMismatch:
		at := ""
		if a.Control != "" {
			at = " at " + a.Control
		}
		return "Page did not match" + at + reason
	case guide.ActionEnd:
		return ""
	}
	return strings.TrimSpace(a.Kind + " " + a.Control + reason)
}

func modeLabel(mode string) string {
	if mode == guide.ModeDo {
		return "do-it"
	}
	return mode
}

func actorLabel(by string) string {
	switch by {
	case guide.ActorAI:
		return "AI"
	case guide.ActorUser:
		return "User"
	}
	return by
}

func walkColor(state string) string {
	switch state {
	case guide.StateDone:
		return "success"
	case guide.StateActive, guide.StatePaused:
		return "info"
	case guide.StateStuck, guide.StateFailed, guide.StateMismatch:
		return "danger"
	}
	return "gray"
}
