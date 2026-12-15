package desk

// The engine tests are internal so they can run the sweep's retry
// (retryWaiting) directly with a fake clock.

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/support"
)

var (
	tenantPool  = Pool{Kind: PoolConversation, Panel: "admin", TenantID: "t1"}
	superPool   = Pool{Kind: PoolConversation, Panel: "super"}
	financePool = Pool{Kind: PoolStage, Stage: "finance", TenantID: "t1"}
	start       = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
)

// fakeHook lists pool members from a map the test changes as it goes.
type fakeHook struct {
	mu      sync.Mutex
	members map[string][]Member
}

func (h *fakeHook) Me(*filament.Context) Membership { return Membership{} }

func (h *fakeHook) Members(_ context.Context, p Pool) ([]Member, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.members[p.Key()]), nil
}

func (h *fakeHook) set(p Pool, userIDs ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var ms []Member
	for _, id := range userIDs {
		ms = append(ms, Member{UserID: id, Name: "Name " + id})
	}
	h.members[p.Key()] = ms
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type rig struct {
	d     *Desk
	s     *MemoryStore
	hook  *fakeHook
	clock *fakeClock
	ctx   context.Context
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{
		s:     NewMemoryStore(),
		hook:  &fakeHook{members: map[string][]Member{}},
		clock: &fakeClock{t: start},
		ctx:   context.Background(),
	}
	d, err := New(Config{
		Store:   r.s,
		Hook:    r.hook,
		Support: support.NewService(support.NewMemorySupportStore()),
		Now:     r.clock.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	r.d = d
	return r
}

// agent saves a desk record directly, without SetStatus's Fill.
func (r *rig) agent(t *testing.T, id string, available bool, cap int, langs ...string) {
	t.Helper()
	if err := r.s.SaveAgent(r.ctx, &Agent{UserID: id, Available: available, Cap: cap, Languages: langs}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) arrive(t *testing.T, kind WorkKind, ref string, step Step, p Pool, lang string) *Assignment {
	t.Helper()
	a, err := r.d.Arrive(r.ctx, kind, ref, step, p, lang)
	if err != nil {
		t.Fatalf("Arrive %s: %v", ref, err)
	}
	return a
}

func (r *rig) get(t *testing.T, id string) *Assignment {
	t.Helper()
	a, err := r.s.Assignment(r.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (r *rig) actions(t *testing.T, id string) []string {
	t.Helper()
	logs, err := r.s.Logs(r.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range logs {
		out = append(out, e.Action)
	}
	return out
}

func TestNewRequiresStoreHookSupport(t *testing.T) {
	svc := support.NewService(support.NewMemorySupportStore())
	hook := &fakeHook{}
	store := NewMemoryStore()
	for name, cfg := range map[string]Config{
		"no store":   {Hook: hook, Support: svc},
		"no hook":    {Store: store, Support: svc},
		"no support": {Store: store, Hook: hook},
	} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	d, err := New(Config{Store: store, Hook: hook, Support: svc})
	if err != nil {
		t.Fatal(err)
	}
	if d.cfg.LanguageWait != 2*time.Minute || d.cfg.SweepEvery != 3*time.Minute || d.cfg.Now == nil {
		t.Fatalf("defaults: wait %v, sweep %v, now set %v", d.cfg.LanguageWait, d.cfg.SweepEvery, d.cfg.Now != nil)
	}
}

func TestArriveAssigns(t *testing.T) {
	r := newRig(t)
	r.hook.set(financePool, "u1", "u2", "u3")
	r.agent(t, "u1", true, 0)
	r.agent(t, "u2", true, 0)
	// u3 has no desk record yet: they get a default one (available).
	busy := r.arrive(t, WorkItem, "it0", StepApprove, financePool, "")
	if busy.AgentID != "u1" {
		t.Fatalf("first item went to %q, want u1", busy.AgentID)
	}

	r.clock.advance(time.Minute)
	a := r.arrive(t, WorkItem, "it1", StepApprove, financePool, "ta")
	if a.AgentID != "u2" || !a.Open || !a.AssignedAt.Equal(r.clock.now()) {
		t.Fatalf("assignment = %+v, want open, u2, assigned now", a)
	}
	if a.Language != "" {
		t.Fatalf("queue work keeps no language, got %q", a.Language)
	}
	stored := r.get(t, a.ID)
	if stored.AgentID != "u2" || stored.Kind != WorkItem || stored.RefID != "it1" || stored.Step != StepApprove || stored.Pool != financePool {
		t.Fatalf("stored = %+v", stored)
	}
	ag, err := r.s.Agent(r.ctx, "u2")
	if err != nil || !ag.LastAssignedAt.Equal(r.clock.now()) {
		t.Fatalf("u2 LastAssignedAt = %v, %v; want now", ag, err)
	}
	if got := r.actions(t, a.ID); !slices.Equal(got, []string{ActionAssigned}) {
		t.Fatalf("log = %v", got)
	}

	// u3 got a default record and is next in line.
	u3, err := r.s.Agent(r.ctx, "u3")
	if err != nil || !u3.Available || u3.Cap != 0 || len(u3.Languages) != 0 || u3.Name != "Name u3" {
		t.Fatalf("u3 default record = %+v, %v", u3, err)
	}
	if a := r.arrive(t, WorkItem, "it2", StepApprove, financePool, ""); a.AgentID != "u3" {
		t.Fatalf("third item went to %q, want u3", a.AgentID)
	}
}

func TestArriveWaitsWhenNobody(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "u1", "u2")
	r.agent(t, "u1", false, 0, "en")
	r.agent(t, "u2", true, 1, "en")
	r.arrive(t, WorkTicket, "tk0", StepChat, tenantPool, "en") // fills u2's cap

	a := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "EN ")
	if a.AgentID != "" || !a.Open || !a.WaitingSince.Equal(start) || a.Language != "en" {
		t.Fatalf("assignment = %+v, want open, waiting since start, language en", a)
	}
	if got := r.actions(t, a.ID); len(got) != 0 {
		t.Fatalf("waiting work logged %v", got)
	}
	waiting, _ := r.s.Assignments(r.ctx, AssignmentFilter{Waiting: true})
	if len(waiting) != 1 || waiting[0].ID != a.ID {
		t.Fatalf("waiting = %+v", waiting)
	}
}

func TestFillTakesOldestFirst(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "u1")
	r.agent(t, "u1", false, 1)
	var ids []string
	for _, ref := range []string{"tk-b", "tk-a", "tk-c"} {
		ids = append(ids, r.arrive(t, WorkTicket, ref, StepChat, tenantPool, "").ID)
		r.clock.advance(time.Minute)
	}

	// Going available fills u1 up to the cap with the oldest work.
	if err := r.d.SetStatus(r.ctx, "u1", true, nil, 1); err != nil {
		t.Fatal(err)
	}
	if got := r.get(t, ids[0]).AgentID; got != "u1" {
		t.Fatalf("oldest (tk-b) agent = %q, want u1", got)
	}
	for _, id := range ids[1:] {
		if got := r.get(t, id).AgentID; got != "" {
			t.Fatalf("%s went to %q past the cap", id, got)
		}
	}

	// Closing frees the slot: the next oldest follows.
	if err := r.d.Close(r.ctx, WorkTicket, "tk-b", "resolved"); err != nil {
		t.Fatal(err)
	}
	if got := r.get(t, ids[1]).AgentID; got != "u1" {
		t.Fatalf("next oldest (tk-a) agent = %q, want u1", got)
	}
	if got := r.get(t, ids[2]).AgentID; got != "" {
		t.Fatalf("tk-c agent = %q, want still waiting", got)
	}

	// Fill on its own does nothing more while u1 is at the cap.
	if err := r.d.Fill(r.ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	if got := r.get(t, ids[2]).AgentID; got != "" {
		t.Fatalf("tk-c agent = %q after Fill at cap", got)
	}
}

func TestLanguageFallbackAfterWait(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "en", "none")
	r.agent(t, "en", true, 0, "en")
	r.agent(t, "none", true, 0)
	r.agent(t, "ta", true, 0, "ta") // speaks it, but not in the pool

	a := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "ta")
	if a.AgentID != "" || a.Language != "ta" {
		t.Fatalf("assignment = %+v, want waiting with language ta", a)
	}

	r.clock.advance(time.Minute + 59*time.Second)
	if err := r.d.retryWaiting(r.ctx); err != nil {
		t.Fatal(err)
	}
	if got := r.get(t, a.ID).AgentID; got != "" {
		t.Fatalf("at 1m59s agent = %q, want still waiting", got)
	}
	// Fill keeps the language rule before the wait is over too.
	if err := r.d.Fill(r.ctx, "en"); err != nil {
		t.Fatal(err)
	}
	if got := r.get(t, a.ID).AgentID; got != "" {
		t.Fatalf("Fill at 1m59s gave it to %q", got)
	}

	r.clock.advance(time.Second)
	if err := r.d.retryWaiting(r.ctx); err != nil {
		t.Fatal(err)
	}
	got := r.get(t, a.ID)
	if got.AgentID != "en" || !got.AssignedAt.Equal(start.Add(2*time.Minute)) {
		t.Fatalf("at 2m: %+v, want assigned to en (first non-speaker, least loaded)", got)
	}
	if got := r.actions(t, a.ID); !slices.Equal(got, []string{ActionAssigned}) {
		t.Fatalf("log = %v", got)
	}
}

func TestRemovedMemberGetsNothingNew(t *testing.T) {
	r := newRig(t)
	r.hook.set(financePool, "u1", "u2")
	r.agent(t, "u1", true, 0)
	r.agent(t, "u2", true, 0)

	held := r.arrive(t, WorkItem, "it1", StepApprove, financePool, "")
	if held.AgentID != "u1" {
		t.Fatalf("first item went to %q, want u1", held.AgentID)
	}

	r.hook.set(financePool, "u2") // u1 leaves the pool
	for _, ref := range []string{"it2", "it3"} {
		if a := r.arrive(t, WorkItem, ref, StepApprove, financePool, ""); a.AgentID != "u2" {
			t.Fatalf("%s went to %q, want u2", ref, a.AgentID)
		}
	}
	if got := r.get(t, held.ID); got.AgentID != "u1" || !got.Open {
		t.Fatalf("u1's held work = %+v, want still theirs and open", got)
	}

	// Waiting work is not filled to a former member either, nor taken.
	if err := r.d.SetStatus(r.ctx, "u2", false, nil, 0); err != nil {
		t.Fatal(err)
	}
	w := r.arrive(t, WorkItem, "it4", StepApprove, financePool, "")
	if w.AgentID != "" {
		t.Fatalf("it4 went to %q, want waiting", w.AgentID)
	}
	if err := r.d.Fill(r.ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	if got := r.get(t, w.ID).AgentID; got != "" {
		t.Fatalf("Fill gave it4 to former member %q", got)
	}
	if err := r.d.Take(r.ctx, "u1", w.ID); !errors.Is(err, ErrNotMember) {
		t.Fatalf("former member Take: err = %v, want ErrNotMember", err)
	}
}

func TestHandOverIgnoresCap(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "u1", "u2")
	r.agent(t, "u1", true, 0)
	r.agent(t, "u2", true, 1)
	full := r.arrive(t, WorkTicket, "tk0", StepChat, tenantPool, "")
	if full.AgentID != "u1" {
		t.Fatalf("tk0 went to %q", full.AgentID)
	}
	if err := r.d.HandOver(r.ctx, "u1", full.ID, "u2", "fill u2"); err != nil {
		t.Fatal(err)
	}
	// u2 is now at the cap; make them away too.
	if err := r.d.SetStatus(r.ctx, "u2", false, nil, 1); err != nil {
		t.Fatal(err)
	}
	a := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "")
	if a.AgentID != "u1" {
		t.Fatalf("tk1 went to %q", a.AgentID)
	}

	r.clock.advance(time.Minute)
	if err := r.d.HandOver(r.ctx, "u1", a.ID, "u2", "off shift"); err != nil {
		t.Fatalf("hand over to a capped, away colleague: %v", err)
	}
	got := r.get(t, a.ID)
	if got.AgentID != "u2" || !got.AssignedAt.Equal(r.clock.now()) {
		t.Fatalf("after hand-over: %+v", got)
	}
	logs, _ := r.s.Logs(r.ctx, a.ID)
	last := logs[len(logs)-1]
	if last.Action != ActionHandedOver || last.From != "u1" || last.To != "u2" || last.By != "u1" || last.Note != "off shift" {
		t.Fatalf("hand-over log = %+v", last)
	}

	if err := r.d.HandOver(r.ctx, "u1", a.ID, "u1", ""); !errors.Is(err, ErrNotAssignee) {
		t.Fatalf("hand over work you no longer hold: err = %v, want ErrNotAssignee", err)
	}
	if err := r.d.HandOver(r.ctx, "u2", a.ID, "u9", ""); !errors.Is(err, ErrNotMember) {
		t.Fatalf("hand over outside the pool: err = %v, want ErrNotMember", err)
	}
}

func TestTakeNotMemberRefused(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "u1", "u2")
	r.agent(t, "u1", false, 0)
	r.agent(t, "u2", false, 0)
	w := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "")

	if err := r.d.Take(r.ctx, "outsider", w.ID); !errors.Is(err, ErrNotMember) {
		t.Fatalf("outsider Take: err = %v, want ErrNotMember", err)
	}
	if got := r.get(t, w.ID).AgentID; got != "" {
		t.Fatalf("refused Take changed the agent to %q", got)
	}

	r.clock.advance(time.Minute)
	if err := r.d.Take(r.ctx, "u1", w.ID); err != nil {
		t.Fatal(err)
	}
	got := r.get(t, w.ID)
	if got.AgentID != "u1" || !got.AssignedAt.Equal(r.clock.now()) {
		t.Fatalf("after Take: %+v", got)
	}
	if err := r.d.Take(r.ctx, "u2", w.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("Take of taken work: err = %v, want ErrConflict", err)
	}
	if err := r.d.Take(r.ctx, "u2", "asg-missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Take of unknown work: err = %v, want ErrNotFound", err)
	}
}

// Many agents Take the same waiting work at once: exactly one owns it.
func TestEngineTakeRace(t *testing.T) {
	r := newRig(t)
	users := []string{"u1", "u2", "u3", "u4"}
	r.hook.set(tenantPool, users...)
	for _, u := range users {
		r.agent(t, u, false, 0)
	}
	w := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "")

	errs := make([]error, len(users))
	var wg sync.WaitGroup
	for i, u := range users {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = r.d.Take(r.ctx, u, w.ID)
		}()
	}
	wg.Wait()
	wins := 0
	for _, err := range errs {
		switch {
		case err == nil:
			wins++
		case !errors.Is(err, ErrConflict):
			t.Fatalf("unexpected error %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("%d takes won, want exactly one", wins)
	}
	if got := r.actions(t, w.ID); !slices.Equal(got, []string{ActionTaken}) {
		t.Fatalf("log = %v", got)
	}
}

func TestEscalateToSuperAdminMovesPool(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "tenant-agent")
	r.hook.set(superPool, "super-agent")
	r.agent(t, "tenant-agent", true, 0)
	r.agent(t, "super-agent", true, 0)

	first := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "")
	if first.AgentID != "tenant-agent" {
		t.Fatalf("first arrival went to %q", first.AgentID)
	}
	r.clock.advance(time.Minute)
	moved := r.arrive(t, WorkTicket, "tk1", StepChat, superPool, "")
	if moved.AgentID != "super-agent" || moved.Pool != superPool || moved.ID == first.ID {
		t.Fatalf("escalated assignment = %+v", moved)
	}
	old := r.get(t, first.ID)
	if old.Open || !old.ClosedAt.Equal(r.clock.now()) {
		t.Fatalf("tenant assignment = %+v, want closed now", old)
	}
	if got := r.actions(t, first.ID); !slices.Equal(got, []string{ActionAssigned, ActionClosed}) {
		t.Fatalf("tenant log = %v", got)
	}
	open, _ := r.s.Assignments(r.ctx, AssignmentFilter{RefID: "tk1", OpenOnly: true})
	if len(open) != 1 || open[0].ID != moved.ID {
		t.Fatalf("open assignments for tk1 = %+v, want only the super one", open)
	}
	counts, _ := r.s.OpenCounts(r.ctx, []string{"tenant-agent"})
	if counts["tenant-agent"] != 0 {
		t.Fatalf("tenant agent still counts %d open", counts["tenant-agent"])
	}
}

func TestPriceStepPrefersApprover(t *testing.T) {
	r := newRig(t)
	r.hook.set(financePool, "u1", "u2")
	r.agent(t, "u1", true, 0)
	r.agent(t, "u2", true, 0)

	appr := r.arrive(t, WorkItem, "it1", StepApprove, financePool, "")
	if appr.AgentID != "u1" {
		t.Fatalf("approval went to %q", appr.AgentID)
	}
	r.clock.advance(time.Minute)
	if err := r.d.Close(r.ctx, WorkItem, "it1", "approved"); err != nil {
		t.Fatal(err)
	}
	// u1 was assigned more recently than u2, so Pick alone would choose u2.
	r.clock.advance(time.Minute)
	price := r.arrive(t, WorkItem, "it1", StepPrice, financePool, "")
	if price.AgentID != "u1" {
		t.Fatalf("price went to %q, want u1 (approved it)", price.AgentID)
	}

	// When the approver no longer qualifies, the normal rules apply.
	r.clock.advance(time.Minute)
	appr2 := r.arrive(t, WorkItem, "it2", StepApprove, financePool, "")
	if appr2.AgentID != "u2" {
		t.Fatalf("it2 approval went to %q, want u2", appr2.AgentID)
	}
	if err := r.d.Close(r.ctx, WorkItem, "it2", "approved"); err != nil {
		t.Fatal(err)
	}
	if err := r.d.SetStatus(r.ctx, "u2", false, nil, 0); err != nil {
		t.Fatal(err)
	}
	if p := r.arrive(t, WorkItem, "it2", StepPrice, financePool, ""); p.AgentID != "u1" {
		t.Fatalf("it2 price went to %q, want u1 (approver away)", p.AgentID)
	}
}

func TestReopenedTicketPrefersLastAgent(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "u1", "u2")
	r.agent(t, "u1", true, 0, "en")
	r.agent(t, "u2", true, 0, "en")

	a := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "en")
	if a.AgentID != "u1" {
		t.Fatalf("tk1 went to %q", a.AgentID)
	}
	r.clock.advance(time.Minute)
	if err := r.d.Close(r.ctx, WorkTicket, "tk1", "resolved"); err != nil {
		t.Fatal(err)
	}
	r.clock.advance(time.Minute)
	if again := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "en"); again.AgentID != "u1" {
		t.Fatalf("reopened tk1 went to %q, want its last agent u1", again.AgentID)
	}
}

func TestEveryChangeLogged(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "u1", "u2") // the lead need not work the pool
	r.agent(t, "u1", false, 0)
	r.agent(t, "u2", false, 0)

	// Waiting, then taken, handed over, reassigned, closed.
	w := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "")
	if err := r.d.Take(r.ctx, "u1", w.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.d.HandOver(r.ctx, "u1", w.ID, "u2", "needs billing"); err != nil {
		t.Fatal(err)
	}
	if err := r.d.Reassign(r.ctx, "lead", w.ID, "u1", "u2 is out"); err != nil {
		t.Fatal(err)
	}
	if err := r.d.Reassign(r.ctx, "lead", w.ID, "stranger", ""); !errors.Is(err, ErrNotMember) {
		t.Fatalf("reassign outside the pool: err = %v, want ErrNotMember", err)
	}
	if err := r.d.Close(r.ctx, WorkTicket, "tk1", "resolved by customer"); err != nil {
		t.Fatal(err)
	}
	// Closing work that has nothing open is a no-op.
	if err := r.d.Close(r.ctx, WorkTicket, "tk1", "again"); err != nil {
		t.Fatal(err)
	}

	logs, _ := r.s.Logs(r.ctx, w.ID)
	type row struct{ action, from, to, by, note string }
	var got []row
	for _, e := range logs {
		got = append(got, row{e.Action, e.From, e.To, e.By, e.Note})
	}
	want := []row{
		{ActionTaken, "", "u1", "u1", ""},
		{ActionHandedOver, "u1", "u2", "u1", "needs billing"},
		{ActionReassigned, "u2", "u1", "lead", "u2 is out"},
		{ActionClosed, "u1", "", "desk", "resolved by customer"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("log =\n%v\nwant\n%v", got, want)
	}

	// The assign path logs too.
	r.agent(t, "u2", true, 0)
	a := r.arrive(t, WorkTicket, "tk2", StepChat, tenantPool, "")
	logs, _ = r.s.Logs(r.ctx, a.ID)
	if len(logs) != 1 || logs[0].Action != ActionAssigned || logs[0].To != a.AgentID || logs[0].By != "desk" {
		t.Fatalf("assign log = %+v", logs)
	}
}

func TestSetStatusChecksLanguages(t *testing.T) {
	r := newRig(t)
	if err := r.d.SetStatus(r.ctx, "u1", true, []string{"EN", "ta"}, 2); err != nil {
		t.Fatal(err)
	}
	ag, err := r.s.Agent(r.ctx, "u1")
	if err != nil || !ag.Available || ag.Cap != 2 || !slices.Equal(ag.Languages, []string{"en", "ta"}) {
		t.Fatalf("agent = %+v, %v", ag, err)
	}
	if err := r.d.SetStatus(r.ctx, "u1", true, []string{"fr"}, 0); err == nil {
		t.Fatal("unsupported language: want an error")
	}
	if err := r.d.SetStatus(r.ctx, "u1", true, nil, -1); err == nil {
		t.Fatal("negative cap: want an error")
	}
}

func TestArriveSamePoolAndStepKeepsAssignment(t *testing.T) {
	r := newRig(t)
	r.hook.set(financePool, "u1", "u2")
	r.agent(t, "u1", true, 0)
	r.agent(t, "u2", true, 0)
	first := r.arrive(t, WorkItem, "it1", StepApprove, financePool, "")

	// The same event again, later: nothing moves, nothing is logged.
	r.clock.advance(time.Minute)
	again := r.arrive(t, WorkItem, "it1", StepApprove, financePool, "")
	if again.ID != first.ID || again.AgentID != first.AgentID || again.Rev != first.Rev {
		t.Fatalf("replayed arrival = %+v, want the same assignment %+v unchanged", again, first)
	}
	stored := r.get(t, first.ID)
	if !stored.Open || stored.Rev != first.Rev || !stored.AssignedAt.Equal(start) {
		t.Fatalf("stored after replay = %+v", stored)
	}
	if got := r.actions(t, first.ID); !slices.Equal(got, []string{ActionAssigned}) {
		t.Fatalf("log after replay = %v", got)
	}

	// Another step in the same pool is new work.
	price := r.arrive(t, WorkItem, "it1", StepPrice, financePool, "")
	if price.ID == first.ID || r.get(t, first.ID).Open {
		t.Fatalf("price step reused or kept the approve step open: %+v", price)
	}
}

func TestRetryPrefersSpeakerAfterWait(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "ta", "none")
	r.agent(t, "ta", true, 1, "ta")
	r.agent(t, "none", true, 0)
	r.arrive(t, WorkTicket, "tk0", StepChat, tenantPool, "ta") // fills ta's cap

	a := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "ta")
	if a.AgentID != "" {
		t.Fatalf("tk1 went to %q, want waiting", a.AgentID)
	}

	// The speaker gets room without Fill running (a cap raised elsewhere).
	r.agent(t, "ta", true, 2, "ta")
	r.clock.advance(3 * time.Minute)
	if err := r.d.retryWaiting(r.ctx); err != nil {
		t.Fatal(err)
	}
	// "none" holds less, but speakers come first even after the wait.
	if got := r.get(t, a.ID).AgentID; got != "ta" {
		t.Fatalf("after the wait tk1 went to %q, want the speaker ta", got)
	}
}

// TestReassignFromRefusesMovedWork: reassign_all moves only work its agent
// still holds; work handed on since it was listed is left alone.
func TestReassignFromRefusesMovedWork(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "u1", "u2", "u3")
	r.agent(t, "u1", true, 0)
	r.agent(t, "u2", false, 0)
	r.agent(t, "u3", false, 0)
	a := r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "")
	if a.AgentID != "u1" {
		t.Fatalf("tk1 went to %q", a.AgentID)
	}
	if err := r.d.HandOver(r.ctx, "u1", a.ID, "u2", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.d.reassignFrom(r.ctx, "lead", a.ID, "u1", "u3", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("reassign work u1 no longer holds: err = %v, want ErrConflict", err)
	}
	if got := r.get(t, a.ID); got.AgentID != "u2" {
		t.Fatalf("tk1 agent = %q, want u2", got.AgentID)
	}
	if err := r.d.reassignFrom(r.ctx, "lead", a.ID, "u2", "u3", ""); err != nil {
		t.Fatal(err)
	}
	if got := r.get(t, a.ID); got.AgentID != "u3" {
		t.Fatalf("tk1 agent = %q, want u3", got.AgentID)
	}
}

// TestAgentNameFilledFromPool: a desk record first made by SetStatus has
// no name; the pool's name for the member fills it once they are assigned.
func TestAgentNameFilledFromPool(t *testing.T) {
	r := newRig(t)
	r.hook.set(tenantPool, "a1")
	if err := r.d.SetStatus(r.ctx, "a1", true, nil, 0); err != nil {
		t.Fatal(err)
	}
	if a, _ := r.s.Agent(r.ctx, "a1"); a.Name != "" {
		t.Fatalf("SetStatus named the agent %q", a.Name)
	}
	r.arrive(t, WorkTicket, "tk1", StepChat, tenantPool, "")
	a, err := r.s.Agent(r.ctx, "a1")
	if err != nil || a.Name != "Name a1" {
		t.Fatalf("agent after assignment = %+v, %v; want Name a1", a, err)
	}
	if !a.Available {
		t.Fatalf("filling the name changed the status: %+v", a)
	}
}
