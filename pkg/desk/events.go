package desk

import (
	"context"
	"time"

	"github.com/golaravel/golaravel/pkg/guide"
	"github.com/golaravel/golaravel/pkg/requests"
	"github.com/golaravel/golaravel/pkg/support"
)

// eventTimeout bounds the work one event handler does, so an event never
// holds up the service that emitted it for long.
const eventTimeout = 5 * time.Second

// Attach subscribes the desk to the support service's events
// (Support.OnEvent) and, when Config.Queue is set, to the queue's
// (Queue.OnEvent). Call it once.
//
// It cannot subscribe to the guide: guide.Config.OnEvent is a single func
// fixed when the app builds its Guide. The app passes Desk.GuideEvent as
// that func, or calls it from its own.
//
// Handlers run in the emitter's goroutine, each bounded by a short timeout.
// They never panic and never return an error to the emitter: a failure is
// logged and the next sweep (Reconcile with no users, see catchUp there)
// repairs what the event missed. The sweep also finds work handed off
// through a service the desk is not attached to; still, attach the desk to
// the service that hands conversations off (see support.WithService for
// the support screen's own buttons) so work is assigned at once.
func (d *Desk) Attach() {
	d.cfg.Support.OnEvent(d.supportEvent)
	if d.cfg.Queue != nil {
		d.cfg.Queue.OnEvent(d.queueEvent)
	}
}

// GuideEvent records the walk of a guide.WalkStartedEvent against its
// ticket (Store.AddWalk), for the walks view; every other event is
// ignored. The app passes it as guide.Config.OnEvent, or calls it from its
// own OnEvent func, since the guide has no way to add a listener later.
func (d *Desk) GuideEvent(event any) {
	var w *guide.Walk
	switch ev := event.(type) {
	case guide.WalkStartedEvent:
		w = ev.Walk
	case *guide.WalkStartedEvent:
		if ev != nil {
			w = ev.Walk
		}
	}
	if w == nil || w.ID == "" || w.TicketID == "" {
		return
	}
	ticketID, walkID := w.TicketID, w.ID
	d.handle("walk "+walkID+" started", func(ctx context.Context) error {
		return d.cfg.Store.AddWalk(ctx, ticketID, walkID)
	})
}

// supportEvent assigns a conversation handed off to staff in the pool of
// the panel it went to.
func (d *Desk) supportEvent(event any) {
	ev, ok := event.(*support.TicketEscalatedEvent)
	if !ok || ev == nil || ev.Ticket == nil {
		return
	}
	t := ev.Ticket
	pool := Pool{Kind: PoolConversation, Panel: ev.TargetPanel, TenantID: t.TenantID}
	if pool.Panel == "" {
		pool.Panel = t.TargetPanel
	}
	id, lang := t.ID, t.Language
	d.handle("ticket "+id+" escalated", func(ctx context.Context) error {
		_, err := d.Arrive(ctx, WorkTicket, id, StepChat, pool, lang)
		return err
	})
}

// queueEvent follows request-queue items from stage to stage.
func (d *Desk) queueEvent(event any) {
	switch ev := event.(type) {
	case *requests.ItemArrivedEvent:
		if ev == nil || ev.Item == nil {
			return
		}
		id, stage := ev.Item.ID, ev.Stage
		step := StepApprove
		if stage.Name == requests.StageDeveloper {
			step = StepDeveloper
		}
		d.handle("item "+id+" arrived", func(ctx context.Context) error {
			_, err := d.Arrive(ctx, WorkItem, id, step, stagePool(stage), "")
			return err
		})
	case *requests.ItemChangedEvent:
		if ev == nil || ev.Item == nil {
			return
		}
		item, from := *ev.Item, ev.From
		d.handle("item "+item.ID+" changed", func(ctx context.Context) error {
			return d.itemChanged(ctx, &item, from)
		})
	case *requests.PriceOfferedEvent:
		if ev == nil || ev.Item == nil {
			return
		}
		id := ev.Item.ID
		d.handle("price offered on "+id, func(ctx context.Context) error {
			return d.syncPrice(ctx, id)
		})
	}
}

// itemChanged keeps an item's assignment in step with its new state:
//
//   - pending: it waits at item.Stage(); work held at another stage closes.
//     The new stage's work comes with its ItemArrivedEvent.
//   - quoted: the price walk decides (syncPrice).
//   - with the developer, accepted or agreed: developer work. Coming back
//     from a later state (a price walk, done, rejected) it is assigned
//     here; arriving fresh (from pending, or ingested straight to the
//     developer) it waits for its ItemArrivedEvent like any stage.
//   - done, rejected, merged: the work ends.
func (d *Desk) itemChanged(ctx context.Context, item *requests.Item, from requests.State) error {
	switch {
	case item.State == requests.StatePending:
		return d.closeUnless(ctx, item.ID, StepApprove, stagePool(item.Stage()))
	case item.State == requests.StateQuoted:
		return d.syncPrice(ctx, item.ID)
	case item.AtDeveloper() && (from == "" || from == requests.StatePending):
		return d.closeUnless(ctx, item.ID, StepDeveloper, developerPool)
	case item.AtDeveloper():
		_, err := d.Arrive(ctx, WorkItem, item.ID, StepDeveloper, developerPool, "")
		return err
	}
	return d.Close(ctx, WorkItem, item.ID, "item "+string(item.State))
}

// closeUnless closes the item's open assignment unless it is step in pool.
// It runs for an item that went on from pending, which in v1.43.0 only an
// approval does, so the note says so.
func (d *Desk) closeUnless(ctx context.Context, itemID string, step Step, pool Pool) error {
	return d.closeIf(ctx, WorkItem, itemID, "approved", func(a *Assignment) bool {
		return a.Step != step || a.Pool != pool
	})
}

// developerPool is the pool of the developer stage, which belongs to no
// tenant.
var developerPool = stagePool(requests.Stage{Name: requests.StageDeveloper})

func stagePool(st requests.Stage) Pool {
	return Pool{Kind: PoolStage, Stage: st.Name, TenantID: st.TenantID}
}

// handle runs one event's work with a timeout, logging an error or a panic
// instead of passing it to the emitter.
func (d *Desk) handle(what string, fn func(ctx context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), eventTimeout)
	defer cancel()
	d.guard(context.Background(), what, func() error { return fn(ctx) })
}
