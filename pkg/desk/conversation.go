package desk

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/guide"
	"github.com/hmmdlthf/golaravel/pkg/support"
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
				renderedEntry{name: "desk_assigned_to", render: d.renderAssignedTo, api: d.apiAssignedTo},
				renderedEntry{name: "desk_assignment_history", render: d.renderHistory, api: d.apiHistory},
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

// renderedEntry is an infolist entry drawn by render; "" hides it. For API
// clients, api describes it as data (nil hides it there) and audio, when
// set, serves its recordings.
type renderedEntry struct {
	name   string
	render func(record any) string
	api    func(ac infolists.APIContext, record any) (map[string]any, bool)
	audio  func(ctx context.Context, record any, index int) (src, mime string)
}

func (e renderedEntry) GetName() string          { return e.name }
func (e renderedEntry) Render(record any) string { return e.render(record) }

// APIData implements infolists.APIEntry.
func (e renderedEntry) APIData(ac infolists.APIContext, record any) (map[string]any, bool) {
	if e.api == nil {
		return nil, false
	}
	return e.api(ac, record)
}

// AudioSource implements infolists.AudioSourcer.
func (e renderedEntry) AudioSource(ctx context.Context, record any, index int) (src, mime string) {
	if e.audio == nil {
		return "", ""
	}
	return e.audio(ctx, record, index)
}

// apiContext is the context an API entry runs with: the signed-in user's
// request (APIContext.Ctx), or a background one when none came.
func apiContext(ac infolists.APIContext) context.Context {
	if ac.Ctx != nil {
		return ac.Ctx
	}
	return context.Background()
}

// assignee is who holds the ticket's open conversation: the agent's name,
// or waiting while it sits in a pool. ok is false when the desk has no
// open work for the ticket.
func (d *Desk) assignee(ctx context.Context, record any) (name string, waiting, ok bool) {
	t, _ := record.(*support.Ticket)
	if t == nil {
		return "", false, false
	}
	a := d.openChat(ctx, t.ID)
	if a == nil {
		return "", false, false
	}
	if a.AgentID == "" {
		return "", true, true
	}
	return d.names(ctx, []string{a.AgentID})[a.AgentID], false, true
}

// renderAssignedTo draws "Assigned to" for the ticket's open conversation.
func (d *Desk) renderAssignedTo(record any) string {
	name, waiting, ok := d.assignee(context.Background(), record)
	if !ok {
		return ""
	}
	shown := name
	if waiting {
		shown = "Waiting"
	}
	return infolists.TextEntry("assigned_to").Label("Assigned to").
		Render(map[string]any{"assigned_to": shown})
}

// apiAssignedTo sends the assignee, or that the conversation is waiting.
func (d *Desk) apiAssignedTo(ac infolists.APIContext, record any) (map[string]any, bool) {
	name, waiting, ok := d.assignee(apiContext(ac), record)
	if !ok {
		return nil, false
	}
	m := map[string]any{"name": "desk_assigned_to", "type": "assignee", "label": "Assigned to"}
	if waiting {
		m["waiting"] = true
	} else {
		m["agent"] = name
	}
	return m, true
}

// historyTimeline is the ticket's assignment history, newest first: when
// each of its assignments arrived, then every logged move. Nil when the
// ticket never reached the desk.
func (d *Desk) historyTimeline(ctx context.Context, record any) []infolists.TimelineItem {
	t, _ := record.(*support.Ticket)
	if t == nil {
		return nil
	}
	list, err := d.cfg.Store.Assignments(ctx, AssignmentFilter{RefID: t.ID})
	if err != nil {
		log.Printf("desk: assignments of ticket %s: %v", t.ID, err)
		return nil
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
		return nil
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
	return items
}

// historyEntry is the "Assignment history" timeline over items.
func historyEntry(items []infolists.TimelineItem) *infolists.TimelineEntryDef {
	return infolists.TimelineEntry("assignment_history").Label("Assignment history").
		Items(func(any) []infolists.TimelineItem { return items })
}

// renderHistory draws the ticket's assignment history.
func (d *Desk) renderHistory(record any) string {
	items := d.historyTimeline(context.Background(), record)
	if items == nil {
		return ""
	}
	return historyEntry(items).Render(record)
}

// apiHistory sends the history as a timeline, with the web's items.
func (d *Desk) apiHistory(ac infolists.APIContext, record any) (map[string]any, bool) {
	items := d.historyTimeline(apiContext(ac), record)
	if items == nil {
		return nil, false
	}
	m, ok := historyEntry(items).APIData(ac, record)
	if ok {
		m["name"] = "desk_assignment_history"
	}
	return m, ok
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
		me := d.userID(filament.FromContext(ctx))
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
		Form(func(f *forms.Form) *forms.Form { return f.Schema(moveFields(d.ticketColleagues)...) }).
		Handle(func(ctx context.Context, t *support.Ticket, data map[string]any) error {
			a := holds(ctx, t)
			if a == nil {
				return filament.ActionConflict(changedIt)
			}
			me := d.userID(filament.FromContext(ctx))
			return moveError(d.HandOver(ctx, me, a.ID, text(data["to"]), text(data["note"])))
		})
}

// reassignAction is the reassign row action, for leads of the
// conversation's pool.
func (d *Desk) reassignAction() *tables.TableAction[*support.Ticket] {
	leads := func(ctx context.Context, t *support.Ticket) *Assignment {
		fc := filament.FromContext(ctx)
		if t == nil || d.userID(fc) == "" {
			return nil
		}
		if a := d.openChat(ctx, t.ID); a != nil && coversAny(d.cfg.Hook.Me(fc).Leads, a.Pool) {
			return a
		}
		return nil
	}
	return tables.Action[*support.Ticket]("reassign").Label("Reassign").Color("warning").
		ModalHeading("Reassign").
		ModalDescription("Move this conversation to a member of its pool.").
		SuccessMessage("Reassigned").
		Authorize(func(ctx context.Context, t *support.Ticket) bool { return leads(ctx, t) != nil }).
		Form(func(f *forms.Form) *forms.Form { return f.Schema(moveFields(d.ticketColleagues)...) }).
		Handle(func(ctx context.Context, t *support.Ticket, data map[string]any) error {
			a := leads(ctx, t)
			if a == nil {
				return filament.ActionConflict(changedIt)
			}
			me := d.userID(filament.FromContext(ctx))
			return moveError(d.Reassign(ctx, me, a.ID, text(data["to"]), text(data["note"])))
		})
}

// moveFields is the form of hand_over and reassign (here and on My
// work): a colleague from colleagues, and a note.
func moveFields(colleagues func(ctx context.Context) []forms.Option) []forms.Component {
	return []forms.Component{
		forms.Select("to").Label("Colleague").Required().OptionsUsing(colleagues),
		forms.Textarea("note").Label("Note").Rows(3),
	}
}

// ticketColleagues lists the members of the pool of the ticket the action
// runs on, but its assignee (colleagueOptions). The ticket is the route's
// :id: the action's form and its check run on that record's routes, after
// the resource found the record and the action was allowed for it.
func (d *Desk) ticketColleagues(ctx context.Context) []forms.Option {
	fc := filament.FromContext(ctx)
	if fc == nil || fc.Context == nil {
		return nil
	}
	a := d.openChat(ctx, fc.Param("id"))
	if a == nil {
		return nil
	}
	return d.colleagueOptions(ctx, []Pool{a.Pool}, a.AgentID)
}

// moveError turns a HandOver or Reassign error into what the user sees.
func moveError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrConflict), errors.Is(err, ErrNotAssignee), errors.Is(err, ErrNotFound):
		return filament.ActionConflict(changedIt)
	case errors.Is(err, ErrNotMember):
		return &forms.ValidationError{Errors: map[string]string{"to": "Choose a member of this work's pool."}}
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
