package desk

import (
	"context"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/requests"
	"github.com/hmmdlthf/golaravel/pkg/support"
)

// retryEvery is how often Run tries waiting work again between sweeps, so
// the language fallback lands soon after LanguageWait is over.
const retryEvery = 30 * time.Second

// deskDeveloper is the desk reading the queue as the developer: it may see
// every item that reached the developer, and their history.
var deskDeveloper = &requests.Approver{ID: byDesk, Name: "Desk", Developer: true}

// Reconcile brings assignments in step with the work they point at: the
// work the given users hold (open) or held (closed), or all work when
// userIDs is empty, which is what the sweep does.
//
//   - An open conversation whose ticket is resolved or closed closes.
//   - A conversation whose ticket is open and live again, with nothing
//     open for it, is assigned again through Arrive's path, preferring its
//     last agent; the log records it as reopened.
//   - Open price work follows the price walk: it closes once its stage has
//     decided and moves to the stage that waits next. GoLaravel announces
//     some decisions with no event (a pass to a lower stage, a pay while
//     other requesters are still in the walk), so this is how the desk
//     sees them. With userIDs empty every quoted item is checked as well.
//   - Waiting work is tried again, including the language fallback.
//
// With userIDs empty Reconcile also catches up on work the desk was never
// told about (catchUp): a live conversation with nothing open is assigned
// (logged as reopened when it was assigned before), one open in another
// panel's pool than its ticket's moves there, and, with Config.Queue, an
// item pending at a stage or with the developer that has no open work
// there is assigned there. Pending items are found through
// Config.QueueStore, so without it only developer work is caught up. This
// is how a hand-off made through a service the desk does not listen to, a
// lost event or a restart is repaired.
//
// A ticket the support store does not know is left alone. Reconcile does
// all it can and returns every error met, joined.
func (d *Desk) Reconcile(ctx context.Context, userIDs []string) error {
	if len(userIDs) == 0 {
		return errors.Join(
			d.reconcile(ctx, nil, false),
			d.catchUp(ctx),
			d.syncQuoted(ctx),
			d.retryWaiting(ctx),
		)
	}
	return errors.Join(d.reconcile(ctx, userIDs, true), d.retryWaiting(ctx))
}

// Run keeps the desk in step until ctx is done: a full Reconcile on start
// and every SweepEvery, and waiting work tried again every 30 seconds (or
// SweepEvery, if that is shorter) in between. Errors are logged.
func (d *Desk) Run(ctx context.Context) {
	sweep := func() {
		d.guard(ctx, "sweep", func() error { return d.Reconcile(ctx, nil) })
	}
	sweep()
	sweeps := time.NewTicker(d.cfg.SweepEvery)
	defer sweeps.Stop()
	var retries <-chan time.Time
	if every := min(retryEvery, d.cfg.SweepEvery); every < d.cfg.SweepEvery {
		t := time.NewTicker(every)
		defer t.Stop()
		retries = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-sweeps.C:
			sweep()
		case <-retries:
			d.guard(ctx, "retry waiting work", func() error { return d.retryWaiting(ctx) })
		}
	}
}

// reconcilePool is what Arrive runs before it counts load: the open work
// of the pool's members, brought in step (closing ended conversations and
// decided prices). Reopening is left to Reconcile and the sweep, which scan
// closed work too.
func (d *Desk) reconcilePool(ctx context.Context, p Pool) error {
	members, err := d.cfg.Hook.Members(ctx, p)
	if err != nil {
		return err
	}
	var ids []string
	for _, m := range members {
		if m.UserID != "" {
			ids = append(ids, m.UserID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return d.reconcile(ctx, ids, false)
}

// reconcile checks the open work of userIDs (all open work when empty) and,
// when reopen is set, their closed conversations too.
func (d *Desk) reconcile(ctx context.Context, userIDs []string, reopen bool) error {
	open, err := d.assignmentsOf(ctx, userIDs, AssignmentFilter{OpenOnly: true})
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range open {
		switch {
		case a.Kind == WorkTicket && a.Step == StepChat:
			errs = append(errs, d.reconcileChat(ctx, a))
		case a.Kind == WorkItem && a.Step == StepPrice:
			errs = append(errs, d.syncPrice(ctx, a.RefID))
		}
	}
	if !reopen {
		return errors.Join(errs...)
	}
	closed, err := d.assignmentsOf(ctx, userIDs, AssignmentFilter{ClosedOnly: true})
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	seen := map[string]bool{}
	for _, a := range closed {
		if a.Kind != WorkTicket || a.Step != StepChat || seen[a.RefID] {
			continue
		}
		seen[a.RefID] = true
		errs = append(errs, d.reopenChat(ctx, a))
	}
	return errors.Join(errs...)
}

// assignmentsOf lists the assignments f matches that userIDs hold, or all
// of them when userIDs is empty.
func (d *Desk) assignmentsOf(ctx context.Context, userIDs []string, f AssignmentFilter) ([]*Assignment, error) {
	if len(userIDs) == 0 {
		return d.cfg.Store.Assignments(ctx, f)
	}
	var out []*Assignment
	for _, id := range userIDs {
		if id == "" {
			continue
		}
		f.AgentID = id
		as, err := d.cfg.Store.Assignments(ctx, f)
		if err != nil {
			return nil, err
		}
		out = append(out, as...)
	}
	return out, nil
}

// reconcileChat closes an open conversation assignment whose ticket is
// resolved or closed.
func (d *Desk) reconcileChat(ctx context.Context, a *Assignment) error {
	t, err := d.ticket(ctx, a.RefID)
	if t == nil || err != nil {
		return err
	}
	if !ended(t) {
		return nil
	}
	id := a.ID
	return d.closeIf(ctx, WorkTicket, a.RefID, "ticket "+t.Status, func(o *Assignment) bool { return o.ID == id })
}

// reopenChat assigns a conversation again when its ticket is open and live
// and nothing is open for it.
func (d *Desk) reopenChat(ctx context.Context, a *Assignment) error {
	switch _, err := d.cfg.Store.OpenFor(ctx, WorkTicket, a.RefID); {
	case err == nil:
		return nil
	case !errors.Is(err, ErrNotFound):
		return err
	}
	t, err := d.ticket(ctx, a.RefID)
	if t == nil || err != nil {
		return err
	}
	if t.Mode != support.ModeLive || ended(t) {
		return nil
	}
	pool := Pool{Kind: PoolConversation, Panel: t.TargetPanel, TenantID: t.TenantID}
	if pool.Panel == "" {
		pool.Panel = a.Pool.Panel
	}
	_, err = d.arriveNow(ctx, WorkTicket, t.ID, StepChat, pool, t.Language, true)
	return err
}

// arrival is where catch-up wants a piece of work: its step and pool, the
// conversation's language, and whether it was assigned before (reopen).
type arrival struct {
	step     Step
	pool     Pool
	language string
	reopen   bool
}

// catchUp assigns the work no assignment points at, and moves
// conversations whose ticket went to another panel: live tickets, then
// pending items (with Config.QueueStore) and items with the developer.
// Each piece is decided under its work's lock from what the support store
// and the queue hold then, so a sweep never undoes a move an event made
// meanwhile.
func (d *Desk) catchUp(ctx context.Context) error {
	tickets, err := d.cfg.Support.Store().ListTickets(ctx, support.TicketFilter{Mode: support.ModeLive})
	errs := []error{err}
	for _, t := range tickets {
		if ended(t) {
			continue
		}
		id := t.ID
		errs = append(errs, d.arriveAt(ctx, WorkTicket, id, func(ctx context.Context) (*arrival, error) {
			return d.ticketArrival(ctx, id)
		}))
	}
	if d.cfg.Queue == nil {
		return errors.Join(errs...)
	}
	var items []*requests.Item
	if d.cfg.QueueStore != nil {
		pending, err := d.cfg.QueueStore.Items(ctx, requests.ItemFilter{States: []requests.State{requests.StatePending}})
		errs = append(errs, err)
		items = append(items, pending...)
	}
	atDev, err := d.cfg.Queue.DeveloperItems(ctx, deskDeveloper, []requests.State{requests.StateWithDeveloper, requests.StateAccepted, requests.StateAgreed, requests.StateInProgress})
	errs = append(errs, err)
	items = append(items, atDev...)
	for _, i := range items {
		id := i.ID
		errs = append(errs, d.arriveAt(ctx, WorkItem, id, func(ctx context.Context) (*arrival, error) {
			return d.itemArrival(ctx, id)
		}))
	}
	return errors.Join(errs...)
}

// ticketArrival is where a ticket's conversation belongs now, or nil when
// it is fine as it is (or not live): the pool of the panel it was handed
// to. An open conversation stays put when the ticket names no panel.
func (d *Desk) ticketArrival(ctx context.Context, id string) (*arrival, error) {
	t, err := d.ticket(ctx, id)
	if t == nil || err != nil || t.Mode != support.ModeLive || ended(t) {
		return nil, err
	}
	pool := Pool{Kind: PoolConversation, Panel: t.TargetPanel, TenantID: t.TenantID}
	open, err := d.cfg.Store.OpenFor(ctx, WorkTicket, id)
	switch {
	case err == nil:
		if pool.Panel == "" || (open.Pool == pool && open.Step == StepChat) {
			return nil, nil
		}
		return &arrival{step: StepChat, pool: pool, language: t.Language}, nil
	case !errors.Is(err, ErrNotFound):
		return nil, err
	}
	past, err := d.cfg.Store.Assignments(ctx, AssignmentFilter{RefID: id, ClosedOnly: true})
	if err != nil {
		return nil, err
	}
	var last *Assignment
	for _, p := range past {
		if p.Kind == WorkTicket && p.Step == StepChat {
			last = p
		}
	}
	if pool.Panel == "" && last != nil {
		pool.Panel = last.Pool.Panel
	}
	if pool.Panel == "" {
		pool.Panel = d.cfg.Support.DefaultPanel()
	}
	return &arrival{step: StepChat, pool: pool, language: t.Language, reopen: last != nil}, nil
}

// itemArrival is where an item's work belongs now, or nil when it is fine
// as it is: a pending item at its stage (the developer's when its ladder is
// used up), an item with the developer, accepted or agreed at the
// developer stage. Quoted items follow the price walk (syncPrice).
func (d *Desk) itemArrival(ctx context.Context, id string) (*arrival, error) {
	v, err := d.cfg.Queue.Open(ctx, deskDeveloper, id)
	var item *requests.Item
	switch {
	case err == nil:
		item = v.Item
	case errors.Is(err, requests.ErrNotFound) && d.cfg.QueueStore != nil:
		// A pending item the developer may not open yet.
		if item, err = d.cfg.QueueStore.Item(ctx, id); errors.Is(err, requests.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	case errors.Is(err, requests.ErrNotFound):
		return nil, nil
	default:
		return nil, err
	}
	var want *arrival
	switch {
	case item.State == requests.StatePending:
		st := item.Stage()
		want = &arrival{step: StepApprove, pool: stagePool(st)}
		if st.Name == requests.StageDeveloper {
			want.step = StepDeveloper
		}
	case item.AtDeveloper() && item.State != requests.StateQuoted:
		want = &arrival{step: StepDeveloper, pool: developerPool}
	default:
		return nil, nil
	}
	switch open, err := d.cfg.Store.OpenFor(ctx, WorkItem, id); {
	case err == nil && open.Step == want.step && open.Pool == want.pool:
		return nil, nil
	case err != nil && !errors.Is(err, ErrNotFound):
		return nil, err
	}
	return want, nil
}

// arriveAt runs Arrive's path for the work, without the pool reconcile,
// to where want says under the work's lock; nothing when want says nil.
func (d *Desk) arriveAt(ctx context.Context, kind WorkKind, refID string, want func(ctx context.Context) (*arrival, error)) error {
	unlock := d.locks.lock(workKey(kind, refID))
	w, err := want(ctx)
	if w == nil || err != nil {
		unlock()
		return err
	}
	language := ""
	if kind == WorkTicket {
		language = support.NormalizeLanguage(w.language)
	}
	_, freed, err := d.arrive(ctx, kind, refID, w.step, w.pool, language, w.reopen)
	unlock()
	if err != nil {
		return err
	}
	if freed != "" {
		return d.Fill(ctx, freed)
	}
	return nil
}

// ticket reads a ticket from the support store; nil, nil when it is unknown.
func (d *Desk) ticket(ctx context.Context, id string) (*support.Ticket, error) {
	t, err := d.cfg.Support.Store().GetTicket(ctx, id)
	if errors.Is(err, support.ErrTicketNotFound) {
		return nil, nil
	}
	return t, err
}

func ended(t *support.Ticket) bool {
	return t.Status == support.StatusResolved || t.Status == support.StatusClosed
}

// syncQuoted brings the price work of every quoted item in step.
func (d *Desk) syncQuoted(ctx context.Context) error {
	if d.cfg.Queue == nil {
		return nil
	}
	items, err := d.cfg.Queue.DeveloperItems(ctx, deskDeveloper, []requests.State{requests.StateQuoted})
	if err != nil {
		return err
	}
	var errs []error
	for _, i := range items {
		errs = append(errs, d.syncPrice(ctx, i.ID))
	}
	return errors.Join(errs...)
}

// syncPrice keeps an item's price work where the price walk waits: open
// price work at a stage that still waits stays; otherwise the work moves to
// the first stage that waits (top of the ladder first) through Arrive's
// path, which prefers the agent who approved the item there; when no stage
// waits, open price work closes.
//
// A walk can wait at two stages at once when merged requesters climbed
// different ladders; the desk keeps one open assignment per item, so the
// other stage is assigned once the first decides.
func (d *Desk) syncPrice(ctx context.Context, itemID string) error {
	if d.cfg.Queue == nil {
		return nil
	}
	waiting, err := d.priceStages(ctx, itemID)
	if err != nil {
		return err
	}
	open, err := d.cfg.Store.OpenFor(ctx, WorkItem, itemID)
	switch {
	case errors.Is(err, ErrNotFound):
		open = nil
	case err != nil:
		return err
	}
	if open != nil && open.Step == StepPrice && slices.Contains(waiting, open.Pool) {
		return nil
	}
	if len(waiting) == 0 {
		return d.closeIf(ctx, WorkItem, itemID, "price decided", func(a *Assignment) bool { return a.Step == StepPrice })
	}
	_, err = d.arriveNow(ctx, WorkItem, itemID, StepPrice, waiting[0], "", false)
	return err
}

// priceStages lists the pools of the stages where the item's price waits
// for a decision, top of the ladder first. The stages a price can wait at
// are those the item was approved at (its history, as the developer sees
// it); PriceFor tells which of them wait now.
func (d *Desk) priceStages(ctx context.Context, itemID string) ([]Pool, error) {
	q := d.cfg.Queue
	v, err := q.Open(ctx, deskDeveloper, itemID)
	if errors.Is(err, requests.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if v.Item.State != requests.StateQuoted {
		return nil, nil
	}
	var out []Pool
	for i := len(v.History) - 1; i >= 0; i-- {
		h := v.History[i]
		st := h.Stage
		if h.From != requests.StatePending || st.Name == "" || st.Name == requests.StageDeveloper {
			continue
		}
		p := stagePool(st)
		if slices.Contains(out, p) {
			continue
		}
		_, err := q.PriceFor(ctx, &requests.Approver{ID: byDesk, Name: "Desk", Stage: st.Name, TenantID: st.TenantID}, itemID)
		switch {
		case err == nil:
			out = append(out, p)
		case errors.Is(err, requests.ErrNotFound), errors.Is(err, requests.ErrConflict),
			errors.Is(err, requests.ErrInvalid), errors.Is(err, requests.ErrPricingOff):
			// no price waits at this stage now
		default:
			return nil, err
		}
	}
	return out, nil
}

// guard runs fn, logging an error or a panic. An error after ctx is done
// is not logged: it is the shutdown, not a fault.
func (d *Desk) guard(ctx context.Context, what string, fn func() error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("desk: %s: panic: %v", what, r)
		}
	}()
	if err := fn(); err != nil && ctx.Err() == nil {
		log.Printf("desk: %s: %v", what, err)
	}
}
