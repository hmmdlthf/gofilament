package desk

import (
	"bytes"
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/guide"
	"github.com/hmmdlthf/golaravel/pkg/requests"
	"github.com/hmmdlthf/golaravel/pkg/support"
)

var (
	adminPool   = Pool{Kind: PoolConversation, Panel: "admin", TenantID: "t1"}
	ownerStage  = requests.Stage{Name: "owner", TenantID: "t1"}
	superStage  = requests.Stage{Name: "super_admin"}
	ownerPool   = Pool{Kind: PoolStage, Stage: "owner", TenantID: "t1"}
	superStPool = Pool{Kind: PoolStage, Stage: "super_admin"}

	owner = &requests.Approver{ID: "own1", Stage: "owner", TenantID: "t1"}
	super = &requests.Approver{ID: "sup1", Stage: "super_admin"}
	dev   = &requests.Approver{ID: "dev1", Developer: true}
)

// world is a desk attached to GoLaravel's real support service and request
// queue, both on their memory stores, with a fake AI provider.
type world struct {
	*rig
	chat *support.MemorySupportStore
	svc  *support.Service
	fake *ai.Fake
	qs   *requests.MemoryStore
	q    *requests.Queue
}

func newWorld(t *testing.T, pricing bool) *world {
	t.Helper()
	w := &world{
		rig: &rig{
			s:     NewMemoryStore(),
			hook:  &fakeHook{members: map[string][]Member{}},
			clock: &fakeClock{t: start},
			ctx:   context.Background(),
		},
		chat: support.NewMemorySupportStore(),
		fake: ai.NewFake(),
		qs:   requests.NewMemoryStore(),
	}
	w.svc = support.NewService(w.chat)
	w.svc.SetProvider(w.fake)
	w.svc.SetParent(func(context.Context, *support.Ticket) string { return "admin" })
	q, err := requests.New(requests.Config{
		Store: w.qs, Support: w.svc, Now: w.clock.now,
		Pricing: requests.Pricing{Enabled: pricing},
		Ladder: func(context.Context, *support.Ticket) []requests.Stage {
			return []requests.Stage{ownerStage, superStage}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	w.q = q
	d, err := New(Config{Store: w.s, Hook: w.hook, Support: w.svc, Queue: q, QueueStore: w.qs, Now: w.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	w.d = d
	d.Attach()
	return w
}

// ticket stores a chat ticket of tenant t1.
func (w *world) ticket(t *testing.T, id, lang string) *support.Ticket {
	t.Helper()
	tk := &support.Ticket{
		ID: id, TenantID: "t1", PanelID: "client", UserKey: "user-" + id, UserName: "User " + id,
		Subject: "help", Category: support.CategorySupport, Mode: support.ModeAI, Status: support.StatusOpen,
		Priority: support.PriorityNormal, Language: lang,
	}
	if err := w.chat.CreateTicket(w.ctx, tk); err != nil {
		t.Fatal(err)
	}
	return tk
}

// chatTurn has the user write once; the fake AI answers.
func (w *world) chatTurn(t *testing.T, id, text string) {
	t.Helper()
	w.fake.Push(&ai.Response{Text: "Let me check."})
	if _, _, err := w.svc.SendUserMessage(w.ctx, id, "user-"+id, "User "+id, text); err != nil {
		t.Fatal(err)
	}
}

// escalate hands a ticket to staff through the support service.
func (w *world) escalate(t *testing.T, id string) {
	t.Helper()
	if err := w.svc.EscalateToLive(w.ctx, id, "wants a person"); err != nil {
		t.Fatal(err)
	}
}

// ingest queues one intake and runs the queue's jobs; it returns the item ID.
func (w *world) ingest(t *testing.T, kind string) string {
	t.Helper()
	tk := w.ticket(t, "T-"+kind, "en")
	in := &support.Intake{
		ID: "IN-" + kind, TicketID: tk.ID, TenantID: "t1", Kind: kind,
		Summary: "Dark mode", Details: "Add a dark theme", Level: "medium",
	}
	if kind == support.IntakeBug {
		in.Level = "high"
	}
	if err := w.q.Ingest(w.ctx, tk, in); err != nil {
		t.Fatal(err)
	}
	items, err := w.qs.Items(w.ctx, requests.ItemFilter{})
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %v, %v", items, err)
	}
	w.work(t)
	return items[0].ID
}

func (w *world) work(t *testing.T) {
	t.Helper()
	if _, err := w.q.Work(w.ctx); err != nil {
		t.Fatal(err)
	}
}

// open returns the open assignment for the work, or nil.
func (w *world) open(t *testing.T, kind WorkKind, ref string) *Assignment {
	t.Helper()
	a, err := w.s.OpenFor(w.ctx, kind, ref)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (w *world) mustOpen(t *testing.T, kind WorkKind, ref string, step Step, p Pool, agent string) *Assignment {
	t.Helper()
	a := w.open(t, kind, ref)
	if a == nil || a.Step != step || a.Pool != p || a.AgentID != agent {
		t.Fatalf("open assignment for %s = %+v, want %s in %s to %q", ref, a, step, p.Key(), agent)
	}
	return a
}

func (w *world) openCount(t *testing.T, user string) int {
	t.Helper()
	n, err := w.s.OpenCounts(w.ctx, []string{user})
	if err != nil {
		t.Fatal(err)
	}
	return n[user]
}

func TestEscalationAssigns(t *testing.T) {
	w := newWorld(t, false)
	w.hook.set(adminPool, "en1", "ta1")
	superT1 := Pool{Kind: PoolConversation, Panel: "super", TenantID: "t1"}
	w.hook.set(superT1, "s1")
	w.agent(t, "en1", true, 0, "en")
	w.agent(t, "ta1", true, 0, "ta")
	w.agent(t, "s1", true, 0, "ta")

	w.ticket(t, "T1", "ta")
	w.chatTurn(t, "T1", "vanakkam")
	if a := w.open(t, WorkTicket, "T1"); a != nil {
		t.Fatalf("an AI conversation was assigned: %+v", a)
	}
	w.escalate(t, "T1")
	a := w.mustOpen(t, WorkTicket, "T1", StepChat, adminPool, "ta1")
	if a.Language != "ta" {
		t.Fatalf("language = %q, want ta", a.Language)
	}

	// Handed up to the super admin panel: the tenant agent's work closes.
	if err := w.svc.EscalateToSuperAdmin(w.ctx, "T1", "super", "billing"); err != nil {
		t.Fatal(err)
	}
	w.mustOpen(t, WorkTicket, "T1", StepChat, superT1, "s1")
	if w.openCount(t, "ta1") != 0 {
		t.Fatalf("ta1 still holds the conversation")
	}
}

func TestItemArrivedAssigns(t *testing.T) {
	w := newWorld(t, false)
	w.hook.set(ownerPool, "own1", "own2")
	w.agent(t, "own1", true, 0)
	w.agent(t, "own2", true, 0)

	id := w.ingest(t, support.IntakeFeature)
	a := w.mustOpen(t, WorkItem, id, StepApprove, ownerPool, "own1")
	if a.Language != "" {
		t.Fatalf("queue work keeps no language, got %q", a.Language)
	}

	// The dedupe job running again (a replayed arrival) changes nothing.
	w.d.queueEvent(&requests.ItemArrivedEvent{Item: &requests.Item{ID: id}, Stage: ownerStage})
	again := w.mustOpen(t, WorkItem, id, StepApprove, ownerPool, "own1")
	if again.ID != a.ID || again.Rev != a.Rev {
		t.Fatalf("replayed arrival changed the assignment: %+v → %+v", a, again)
	}
}

func TestItemApprovedCloses(t *testing.T) {
	w := newWorld(t, false)
	w.hook.set(ownerPool, "own1")
	w.hook.set(superStPool, "sup1")

	id := w.ingest(t, support.IntakeFeature)
	first := w.mustOpen(t, WorkItem, id, StepApprove, ownerPool, "own1")
	if err := w.q.Approve(w.ctx, owner, id); err != nil {
		t.Fatal(err)
	}
	if a := w.open(t, WorkItem, id); a != nil {
		t.Fatalf("after approval the owner's work is still open: %+v", a)
	}
	logs, err := w.s.Logs(w.ctx, first.ID)
	if err != nil || len(logs) != 2 || logs[1].Action != ActionClosed || logs[1].Note != "approved" {
		t.Fatalf("owner log = %+v, %v", logs, err)
	}

	// The next stage's arrival assigns it there; its rejection ends it.
	w.work(t)
	w.mustOpen(t, WorkItem, id, StepApprove, superStPool, "sup1")
	if err := w.q.Reject(w.ctx, super, id, "out of scope"); err != nil {
		t.Fatal(err)
	}
	if a := w.open(t, WorkItem, id); a != nil {
		t.Fatalf("after rejection work is still open: %+v", a)
	}
	if w.openCount(t, "sup1") != 0 || w.openCount(t, "own1") != 0 {
		t.Fatalf("open counts: own1 %d, sup1 %d", w.openCount(t, "own1"), w.openCount(t, "sup1"))
	}
}

func TestDeveloperStageAssigns(t *testing.T) {
	w := newWorld(t, false)
	w.hook.set(developerPool, "dev1")

	// A bug skips the ladder and goes straight to the developer.
	id := w.ingest(t, support.IntakeBug)
	a := w.mustOpen(t, WorkItem, id, StepDeveloper, Pool{Kind: PoolStage, Stage: requests.StageDeveloper}, "dev1")

	// Accepting keeps it at the developer stage: same assignment.
	if err := w.q.Accept(w.ctx, dev, id); err != nil {
		t.Fatal(err)
	}
	if got := w.mustOpen(t, WorkItem, id, StepDeveloper, developerPool, "dev1"); got.ID != a.ID {
		t.Fatalf("accept replaced the assignment: %+v", got)
	}
	// Starting keeps it there too, also for a reconcile.
	if err := w.q.Start(w.ctx, dev, id); err != nil {
		t.Fatal(err)
	}
	if err := w.d.Reconcile(w.ctx, []string{"dev1"}); err != nil {
		t.Fatal(err)
	}
	if got := w.mustOpen(t, WorkItem, id, StepDeveloper, developerPool, "dev1"); got.ID != a.ID {
		t.Fatalf("start replaced the assignment: %+v", got)
	}
	if err := w.q.Done(w.ctx, dev, id); err != nil {
		t.Fatal(err)
	}
	if a := w.open(t, WorkItem, id); a != nil {
		t.Fatalf("done item still assigned: %+v", a)
	}

	// Reopened by the developer: developer work again.
	if err := w.q.Reopen(w.ctx, dev, id); err != nil {
		t.Fatal(err)
	}
	w.mustOpen(t, WorkItem, id, StepDeveloper, developerPool, "dev1")
}

func TestPriceWaitingAssignsAndDecisionCloses(t *testing.T) {
	w := newWorld(t, true)
	w.hook.set(ownerPool, "own1", "own2")
	w.hook.set(superStPool, "sup1", "sup2")
	w.hook.set(developerPool, "dev1")
	w.agent(t, "own1", true, 0)
	w.agent(t, "own2", true, 0)
	w.agent(t, "sup1", true, 0)
	w.agent(t, "sup2", true, 0)

	id := w.ingest(t, support.IntakeFeature)
	w.mustOpen(t, WorkItem, id, StepApprove, ownerPool, "own1")
	if err := w.q.Approve(w.ctx, owner, id); err != nil {
		t.Fatal(err)
	}
	w.work(t)
	w.mustOpen(t, WorkItem, id, StepApprove, superStPool, "sup1")
	if err := w.q.Approve(w.ctx, super, id); err != nil {
		t.Fatal(err)
	}
	w.work(t)
	devWork := w.mustOpen(t, WorkItem, id, StepDeveloper, developerPool, "dev1")

	// The quote waits for the top stage first. own2 and sup2 have never been
	// assigned, so Pick alone would choose them: the approver is preferred.
	if err := w.q.SetQuote(w.ctx, dev, id, 5000, false); err != nil {
		t.Fatal(err)
	}
	w.mustOpen(t, WorkItem, id, StepPrice, superStPool, "sup1")
	if w.get(t, devWork.ID).Open {
		t.Fatalf("developer work stayed open while the price waits at a stage")
	}

	// A pass to the stage below has no event: the next Reconcile sees it.
	if err := w.q.DecidePrice(w.ctx, super, id, "pass", 6000); err != nil {
		t.Fatal(err)
	}
	if err := w.d.Reconcile(w.ctx, []string{"sup1"}); err != nil {
		t.Fatal(err)
	}
	w.mustOpen(t, WorkItem, id, StepPrice, ownerPool, "own1")
	if w.openCount(t, "sup1") != 0 {
		t.Fatalf("sup1 still holds the decided price")
	}

	// The owner passes it on to the requester: the offer event closes the work.
	if err := w.q.DecidePrice(w.ctx, owner, id, "pass", 7000); err != nil {
		t.Fatal(err)
	}
	if a := w.open(t, WorkItem, id); a != nil {
		t.Fatalf("after the last stage decided work is still open: %+v", a)
	}

	// The requester accepts: agreed, back to the developer.
	user := &support.Identity{UserKey: "user-T-feature", TenantID: "t1"}
	if err := w.q.RequesterAnswer(w.ctx, user, id, true); err != nil {
		t.Fatal(err)
	}
	w.mustOpen(t, WorkItem, id, StepDeveloper, developerPool, "dev1")
}

func TestWalkStartedRecorded(t *testing.T) {
	w := newWorld(t, false)
	g, err := guide.New(guide.Config{
		Support: w.svc,
		Screens: []guide.Screen{{Key: "orders", Title: "Orders", Path: "/admin/orders"}},
		CanOpen: func(context.Context, guide.Viewer, guide.Screen) bool { return true },
		OnEvent: w.d.GuideEvent,
	})
	if err != nil {
		t.Fatal(err)
	}
	tk := w.ticket(t, "T1", "en")
	var ids []string
	for range 2 {
		walk, err := g.StartWalk(w.ctx, tk, "orders", "find my order", guide.ModeGuide, "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, walk.ID)
	}
	w.d.GuideEvent(guide.WalkEndedEvent{Walk: &guide.Walk{ID: "W-other", TicketID: "T1"}}) // ignored
	got, err := w.s.Walks(w.ctx, "T1")
	if err != nil || !slices.Equal(got, ids) {
		t.Fatalf("walks = %v, %v; want %v", got, err, ids)
	}
}

// panicHook fails every pool lookup with a panic.
type panicHook struct{ fakeHook }

func (*panicHook) Members(context.Context, Pool) ([]Member, error) { panic("hook broke") }

func TestEventHandlersLogAndRecover(t *testing.T) {
	var buf bytes.Buffer
	out := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(out)

	w := newWorld(t, false)
	w.d.cfg.Hook = &panicHook{}
	w.ticket(t, "T1", "en")
	w.chatTurn(t, "T1", "hello")
	w.escalate(t, "T1") // must not panic into the support service
	if !strings.Contains(buf.String(), "desk: ticket T1 escalated: panic: hook broke") {
		t.Fatalf("log = %q", buf.String())
	}
}
