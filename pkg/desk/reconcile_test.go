package desk

import (
	"context"
	"github.com/golaravel/golaravel/pkg/requests"
	"slices"
	"testing"
	"time"

	"github.com/golaravel/golaravel/pkg/support"
)

func TestReconcileClosesResolvedTicket(t *testing.T) {
	w := newWorld(t, false)
	w.hook.set(adminPool, "a1", "a2")
	w.agent(t, "a1", true, 0, "en")
	w.agent(t, "a2", true, 0, "en")

	for _, id := range []string{"T1", "T2", "T3"} {
		w.ticket(t, id, "en")
		w.chatTurn(t, id, "hello")
		w.escalate(t, id)
		w.clock.advance(time.Minute)
	}
	t1 := w.mustOpen(t, WorkTicket, "T1", StepChat, adminPool, "a1")
	w.mustOpen(t, WorkTicket, "T2", StepChat, adminPool, "a2")
	w.mustOpen(t, WorkTicket, "T3", StepChat, adminPool, "a1")

	// Resolved through the support service, not the desk: the desk has no
	// event for it.
	if err := w.svc.ResolveTicket(w.ctx, "T1", "fixed"); err != nil {
		t.Fatal(err)
	}
	if n := w.openCount(t, "a1"); n != 2 {
		t.Fatalf("a1 open before Reconcile = %d, want 2", n)
	}
	if err := w.d.Reconcile(w.ctx, []string{"a1"}); err != nil {
		t.Fatal(err)
	}
	if n := w.openCount(t, "a1"); n != 1 {
		t.Fatalf("a1 open after Reconcile = %d, want 1", n)
	}
	logs, err := w.s.Logs(w.ctx, t1.ID)
	if err != nil || len(logs) != 2 || logs[1].Action != ActionClosed || logs[1].Note != "ticket resolved" {
		t.Fatalf("T1 log = %+v, %v", logs, err)
	}

	// The next arrival counts load only after reconciling: with T3 closed
	// too, a1 holds nothing and a2 one, so a1 gets the next conversation.
	if err := w.svc.ResolveTicket(w.ctx, "T3", ""); err != nil {
		t.Fatal(err)
	}
	w.ticket(t, "T4", "en")
	w.chatTurn(t, "T4", "hello")
	w.escalate(t, "T4")
	w.mustOpen(t, WorkTicket, "T4", StepChat, adminPool, "a1")
	if a := w.open(t, WorkTicket, "T3"); a != nil {
		t.Fatalf("resolved T3 still open: %+v", a)
	}
}

func TestReopenedTicketReassigns(t *testing.T) {
	w := newWorld(t, false)
	w.hook.set(adminPool, "a1", "a2")
	w.agent(t, "a1", true, 0, "en")
	w.agent(t, "a2", true, 0, "en")

	w.ticket(t, "T1", "en")
	w.chatTurn(t, "T1", "hello")
	w.escalate(t, "T1")
	w.mustOpen(t, WorkTicket, "T1", StepChat, adminPool, "a1")
	if err := w.svc.ResolveTicket(w.ctx, "T1", ""); err != nil {
		t.Fatal(err)
	}
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	if a := w.open(t, WorkTicket, "T1"); a != nil {
		t.Fatalf("resolved T1 still open: %+v", a)
	}

	// The user writes again (back to the AI, not live: nothing to assign).
	w.clock.advance(time.Minute)
	w.chatTurn(t, "T1", "it broke again")
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	if a := w.open(t, WorkTicket, "T1"); a != nil {
		t.Fatalf("a conversation back with the AI was assigned: %+v", a)
	}

	// Handed to staff again while the desk missed the event: Reconcile
	// assigns it, to its last agent although a2 was never assigned.
	tk, err := w.chat.GetTicket(w.ctx, "T1")
	if err != nil {
		t.Fatal(err)
	}
	tk.Mode, tk.Status = support.ModeLive, support.StatusEscalated
	if err := w.chat.UpdateTicket(w.ctx, tk); err != nil {
		t.Fatal(err)
	}
	if err := w.d.Reconcile(w.ctx, []string{"a1"}); err != nil {
		t.Fatal(err)
	}
	again := w.mustOpen(t, WorkTicket, "T1", StepChat, adminPool, "a1")
	if got := w.actions(t, again.ID); !slices.Equal(got, []string{ActionReopened, ActionAssigned}) {
		t.Fatalf("reopened log = %v", got)
	}
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := w.open(t, WorkTicket, "T1"); got.ID != again.ID {
		t.Fatalf("a second Reconcile replaced the assignment: %+v", got)
	}

	// The same through the event: resolved, the user writes, staff again.
	if err := w.svc.ResolveTicket(w.ctx, "T1", ""); err != nil {
		t.Fatal(err)
	}
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	w.chatTurn(t, "T1", "and again")
	w.escalate(t, "T1")
	w.mustOpen(t, WorkTicket, "T1", StepChat, adminPool, "a1")
}

func TestRunSweepsLanguageFallback(t *testing.T) {
	w := newWorld(t, false)
	w.d.cfg.SweepEvery = 10 * time.Millisecond
	w.hook.set(adminPool, "none")
	w.agent(t, "none", true, 0) // speaks no language

	w.ticket(t, "T1", "ta")
	w.chatTurn(t, "T1", "vanakkam")
	w.escalate(t, "T1")
	waiting := w.mustOpen(t, WorkTicket, "T1", StepChat, adminPool, "")

	// An open conversation of another tenant whose ticket was resolved
	// meanwhile: the sweep on start closes it.
	t2Pool := Pool{Kind: PoolConversation, Panel: "admin", TenantID: "t2"}
	w.hook.set(t2Pool, "en1")
	w.agent(t, "en1", true, 0, "en")
	tk2 := w.ticket(t, "T2", "en")
	tk2.TenantID = "t2"
	if err := w.chat.UpdateTicket(w.ctx, tk2); err != nil {
		t.Fatal(err)
	}
	w.chatTurn(t, "T2", "hello")
	w.escalate(t, "T2")
	w.mustOpen(t, WorkTicket, "T2", StepChat, t2Pool, "en1")
	if err := w.svc.ResolveTicket(w.ctx, "T2", ""); err != nil {
		t.Fatal(err)
	}

	w.clock.advance(2 * time.Minute)
	ctx, cancel := context.WithCancel(w.ctx)
	done := make(chan struct{})
	go func() {
		w.d.Run(ctx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a := w.get(t, waiting.ID)
		if a.AgentID == "none" && w.open(t, WorkTicket, "T2") == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sweep did not run: T1 %+v, T2 %+v", a, w.open(t, WorkTicket, "T2"))
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop when its context was done")
	}
}

// otherService is a second support service on the world's ticket store
// that the desk does not listen to, like a support screen with a service
// of its own or another process: what it does reaches the desk only
// through the sweep.
func (w *world) otherService() *support.Service {
	svc := support.NewService(w.chat)
	svc.SetParent(func(context.Context, *support.Ticket) string { return "admin" })
	return svc
}

// dropOpen closes the work's open assignment behind the desk's back, as
// if its event was lost or Arrive failed after closing the old one.
func (w *world) dropOpen(t *testing.T, kind WorkKind, ref string) {
	t.Helper()
	a := w.open(t, kind, ref)
	if a == nil {
		t.Fatalf("nothing open for %s", ref)
	}
	c := *a
	c.Open, c.ClosedAt = false, w.clock.now()
	if err := w.s.UpdateAssignment(w.ctx, &c, a.Rev); err != nil {
		t.Fatal(err)
	}
}

func TestSweepAssignsMissedHandOff(t *testing.T) {
	w := newWorld(t, false)
	w.hook.set(adminPool, "a1")
	w.agent(t, "a1", true, 0, "en")

	w.ticket(t, "T1", "en")
	w.chatTurn(t, "T1", "hello")
	if err := w.otherService().EscalateToLive(w.ctx, "T1", "wants a person"); err != nil {
		t.Fatal(err)
	}
	if a := w.open(t, WorkTicket, "T1"); a != nil {
		t.Fatalf("the desk heard a hand-off it was not told about: %+v", a)
	}
	// An agent's own reconcile only looks at that agent's work.
	if err := w.d.Reconcile(w.ctx, []string{"a1"}); err != nil {
		t.Fatal(err)
	}
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	a := w.mustOpen(t, WorkTicket, "T1", StepChat, adminPool, "a1")
	if got := w.actions(t, a.ID); !slices.Equal(got, []string{ActionAssigned}) {
		t.Fatalf("caught-up log = %v", got)
	}
	// A second sweep changes nothing.
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := w.open(t, WorkTicket, "T1"); got.ID != a.ID || got.Rev != a.Rev {
		t.Fatalf("a second sweep changed the assignment: %+v → %+v", a, got)
	}

	// A resolved ticket and one still with the AI are left alone.
	w.ticket(t, "T2", "en")
	w.chatTurn(t, "T2", "hello")
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	if a := w.open(t, WorkTicket, "T2"); a != nil {
		t.Fatalf("an AI conversation was assigned: %+v", a)
	}
}

func TestSweepMovesHandOffToItsNewPool(t *testing.T) {
	w := newWorld(t, false)
	superT1 := Pool{Kind: PoolConversation, Panel: "super", TenantID: "t1"}
	w.hook.set(adminPool, "a1")
	w.hook.set(superT1, "s1")
	w.agent(t, "a1", true, 0, "en")
	w.agent(t, "s1", true, 0, "en")

	w.ticket(t, "T1", "en")
	w.chatTurn(t, "T1", "hello")
	w.escalate(t, "T1")
	first := w.mustOpen(t, WorkTicket, "T1", StepChat, adminPool, "a1")

	// Escalated to the super admin panel where the desk can't hear it.
	if err := w.otherService().EscalateToSuperAdmin(w.ctx, "T1", "super", "billing"); err != nil {
		t.Fatal(err)
	}
	w.clock.advance(time.Minute)
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	w.mustOpen(t, WorkTicket, "T1", StepChat, superT1, "s1")
	if old := w.get(t, first.ID); old.Open {
		t.Fatalf("the tenant agent's assignment is still open: %+v", old)
	}
	if w.openCount(t, "a1") != 0 {
		t.Fatalf("a1 still holds the conversation")
	}
}

func TestSweepAssignsMissedQueueWork(t *testing.T) {
	w := newWorld(t, false)
	w.hook.set(ownerPool, "own1")
	w.hook.set(developerPool, "dev1")

	feature := w.ingest(t, support.IntakeFeature)
	first := w.mustOpen(t, WorkItem, feature, StepApprove, ownerPool, "own1")
	w.dropOpen(t, WorkItem, feature)
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	if again := w.mustOpen(t, WorkItem, feature, StepApprove, ownerPool, "own1"); again.ID == first.ID {
		t.Fatalf("expected a new assignment, got the dropped one")
	}

	bug := w.ticket(t, "T-bug", "en")
	in := &support.Intake{ID: "IN-bug", TicketID: bug.ID, TenantID: "t1", Kind: support.IntakeBug, Summary: "Crash", Details: "It crashes", Level: "high"}
	if err := w.q.Ingest(w.ctx, bug, in); err != nil {
		t.Fatal(err)
	}
	w.work(t)
	items, err := w.qs.Items(w.ctx, requests.ItemFilter{States: []requests.State{requests.StateWithDeveloper}})
	if err != nil || len(items) != 1 {
		t.Fatalf("developer items = %v, %v", items, err)
	}
	bugID := items[0].ID
	w.mustOpen(t, WorkItem, bugID, StepDeveloper, developerPool, "dev1")
	w.dropOpen(t, WorkItem, bugID)
	if err := w.d.Reconcile(w.ctx, nil); err != nil {
		t.Fatal(err)
	}
	w.mustOpen(t, WorkItem, bugID, StepDeveloper, developerPool, "dev1")
}
