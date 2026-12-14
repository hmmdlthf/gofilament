package desk_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/desk"
)

// The store tests go through the desk.Store interface only, so the same
// tests can later run against every Store implementation.

func memoryStore() desk.Store { return desk.NewMemoryStore() }

var (
	convPool  = desk.Pool{Kind: desk.PoolConversation, Panel: "admin", TenantID: "t1"}
	stagePool = desk.Pool{Kind: desk.PoolStage, Stage: "finance", TenantID: "t1"}
	t0        = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
)

func TestPoolKey(t *testing.T) {
	if got := convPool.Key(); got != "conversation:admin:t1" {
		t.Fatalf("conversation key = %q", got)
	}
	if got := stagePool.Key(); got != "stage:finance:t1" {
		t.Fatalf("stage key = %q", got)
	}
	all := desk.Pool{Kind: desk.PoolConversation, Panel: "super"}
	if got := all.Key(); got != "conversation:super:" {
		t.Fatalf("all-tenants key = %q", got)
	}
}

func TestMemoryStoreAgentRoundTrip(t *testing.T) {
	runAgentRoundTrip(t, memoryStore)
}

func TestMemoryStoreOpenForFindsOnlyOpen(t *testing.T) {
	runOpenForFindsOnlyOpen(t, memoryStore)
}

func TestMemoryStoreStaleRevConflicts(t *testing.T) {
	runStaleRevConflicts(t, memoryStore)
}

func TestMemoryStoreWaitingOldestFirst(t *testing.T) {
	runWaitingOldestFirst(t, memoryStore)
}

func TestMemoryStoreAssignmentFilter(t *testing.T) {
	runAssignmentFilter(t, memoryStore)
}

func TestMemoryStoreOpenCounts(t *testing.T) {
	runOpenCounts(t, memoryStore)
}

func TestMemoryStoreLogs(t *testing.T) {
	runLogs(t, memoryStore)
}

func TestMemoryStoreWalks(t *testing.T) {
	runWalks(t, memoryStore)
}

func TestMemoryStoreCopiesRecords(t *testing.T) {
	runCopiesRecords(t, memoryStore)
}

func TestMemoryStoreOneOpenPerWork(t *testing.T) {
	runOneOpenPerWork(t, memoryStore)
}

func TestTakeRace(t *testing.T) {
	runTakeRace(t, memoryStore)
}

func runAgentRoundTrip(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	if _, err := s.Agent(ctx, "u1"); !errors.Is(err, desk.ErrNotFound) {
		t.Fatalf("missing agent: err = %v, want ErrNotFound", err)
	}

	in := &desk.Agent{UserID: "u1", Name: "Ana", Available: true, Languages: []string{"en", "fr"}, Cap: 3, LastAssignedAt: t0}
	if err := s.SaveAgent(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, err := s.Agent(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, in) {
		t.Fatalf("agent = %+v, want %+v", got, in)
	}

	// Saving again replaces the record.
	in.Available = false
	in.Languages = []string{"ar"}
	if err := s.SaveAgent(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Agent(ctx, "u1")
	if got.Available || !reflect.DeepEqual(got.Languages, []string{"ar"}) {
		t.Fatalf("after second save: %+v", got)
	}

	if err := s.SaveAgent(ctx, &desk.Agent{UserID: "u2", Name: "Bo"}); err != nil {
		t.Fatal(err)
	}
	list, err := s.Agents(ctx, []string{"u2", "missing", "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].UserID != "u2" || list[1].UserID != "u1" {
		t.Fatalf("Agents = %+v, want u2, u1 (missing skipped)", list)
	}

	if err := s.SaveAgent(ctx, &desk.Agent{Name: "nobody"}); err == nil {
		t.Fatal("SaveAgent without a user ID: want an error")
	}
}

func runOpenForFindsOnlyOpen(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	closed := &desk.Assignment{Kind: desk.WorkTicket, RefID: "tk1", Step: desk.StepChat, Pool: convPool, AgentID: "u1", Open: false, WaitingSince: t0, ClosedAt: t0.Add(time.Minute)}
	open := &desk.Assignment{Kind: desk.WorkTicket, RefID: "tk1", Step: desk.StepChat, Pool: convPool, Open: true, WaitingSince: t0.Add(2 * time.Minute)}
	other := &desk.Assignment{Kind: desk.WorkItem, RefID: "tk1", Step: desk.StepApprove, Pool: stagePool, Open: true, WaitingSince: t0}
	for _, a := range []*desk.Assignment{closed, open, other} {
		if err := s.CreateAssignment(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasPrefix(open.ID, "asg-") || open.ID == closed.ID {
		t.Fatalf("generated IDs: %q, %q", open.ID, closed.ID)
	}

	got, err := s.OpenFor(ctx, desk.WorkTicket, "tk1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != open.ID {
		t.Fatalf("OpenFor = %s, want the open ticket assignment %s", got.ID, open.ID)
	}
	if _, err := s.OpenFor(ctx, desk.WorkTicket, "tk2"); !errors.Is(err, desk.ErrNotFound) {
		t.Fatalf("OpenFor unknown: err = %v, want ErrNotFound", err)
	}

	byID, err := s.Assignment(ctx, closed.ID)
	if err != nil || byID.Open {
		t.Fatalf("Assignment(closed) = %+v, %v", byID, err)
	}
	if _, err := s.Assignment(ctx, "asg-nope"); !errors.Is(err, desk.ErrNotFound) {
		t.Fatalf("Assignment unknown: err = %v, want ErrNotFound", err)
	}

	// A caller-chosen ID is kept; reusing it is refused.
	fixed := &desk.Assignment{ID: "asg-fixed", Kind: desk.WorkItem, RefID: "it9", Pool: stagePool, Open: true}
	if err := s.CreateAssignment(ctx, fixed); err != nil || fixed.ID != "asg-fixed" {
		t.Fatalf("create with ID: %v, id %q", err, fixed.ID)
	}
	if err := s.CreateAssignment(ctx, &desk.Assignment{ID: "asg-fixed"}); err == nil {
		t.Fatal("duplicate ID: want an error")
	}
}

func runStaleRevConflicts(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	a := &desk.Assignment{Kind: desk.WorkTicket, RefID: "tk1", Pool: convPool, Open: true, WaitingSince: t0}
	if err := s.CreateAssignment(ctx, a); err != nil {
		t.Fatal(err)
	}
	rev := a.Rev

	a.AgentID = "u1"
	if err := s.UpdateAssignment(ctx, a, rev); err != nil {
		t.Fatal(err)
	}
	if a.Rev != rev+1 {
		t.Fatalf("passed Rev = %d, want %d", a.Rev, rev+1)
	}
	stored, _ := s.Assignment(ctx, a.ID)
	if stored.Rev != rev+1 || stored.AgentID != "u1" {
		t.Fatalf("stored = %+v, want Rev %d, agent u1", stored, rev+1)
	}

	stale := *stored
	stale.AgentID = "u2"
	if err := s.UpdateAssignment(ctx, &stale, rev); !errors.Is(err, desk.ErrConflict) {
		t.Fatalf("stale rev: err = %v, want ErrConflict", err)
	}
	if stale.Rev != rev+1 {
		t.Fatalf("a refused update changed the passed Rev to %d", stale.Rev)
	}
	stored, _ = s.Assignment(ctx, a.ID)
	if stored.AgentID != "u1" || stored.Rev != rev+1 {
		t.Fatalf("a refused update changed the record: %+v", stored)
	}

	if err := s.UpdateAssignment(ctx, &desk.Assignment{ID: "asg-nope"}, 0); !errors.Is(err, desk.ErrNotFound) {
		t.Fatalf("update unknown: err = %v, want ErrNotFound", err)
	}
}

func runWaitingOldestFirst(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	mk := func(ref string, since time.Duration, agent string, open bool) {
		t.Helper()
		a := &desk.Assignment{Kind: desk.WorkTicket, RefID: ref, Pool: convPool, AgentID: agent, Open: open, WaitingSince: t0.Add(since)}
		if err := s.CreateAssignment(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	mk("late", 3*time.Minute, "", true)
	mk("early", 1*time.Minute, "", true)
	mk("held", 0, "u1", true)
	mk("middle", 2*time.Minute, "", true)

	got, err := s.Assignments(ctx, desk.AssignmentFilter{Waiting: true})
	if err != nil {
		t.Fatal(err)
	}
	if refs := refIDs(got); !reflect.DeepEqual(refs, []string{"early", "middle", "late"}) {
		t.Fatalf("waiting = %v, want early, middle, late", refs)
	}
}

func runAssignmentFilter(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	otherConv := desk.Pool{Kind: desk.PoolConversation, Panel: "admin", TenantID: "t2"}
	rows := []*desk.Assignment{
		{Kind: desk.WorkTicket, RefID: "c-open-u1", Pool: convPool, AgentID: "u1", Open: true, WaitingSince: t0},
		{Kind: desk.WorkTicket, RefID: "c-closed-u1", Pool: convPool, AgentID: "u1", Open: false, WaitingSince: t0.Add(time.Minute)},
		{Kind: desk.WorkItem, RefID: "s-open-u2", Pool: stagePool, AgentID: "u2", Open: true, WaitingSince: t0.Add(2 * time.Minute)},
		{Kind: desk.WorkTicket, RefID: "o-wait", Pool: otherConv, Open: true, WaitingSince: t0.Add(3 * time.Minute)},
		{Kind: desk.WorkTicket, RefID: "o-closed-unowned", Pool: otherConv, Open: false, WaitingSince: t0.Add(4 * time.Minute)},
		{Kind: desk.WorkTicket, RefID: "c-open-u1", Pool: otherConv, AgentID: "u3", Open: false, WaitingSince: t0.Add(5 * time.Minute)},
	}
	for _, a := range rows {
		if err := s.CreateAssignment(ctx, a); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name string
		f    desk.AssignmentFilter
		want []string
	}{
		{"all", desk.AssignmentFilter{}, []string{"c-open-u1", "c-closed-u1", "s-open-u2", "o-wait", "o-closed-unowned", "c-open-u1"}},
		{"open only", desk.AssignmentFilter{OpenOnly: true}, []string{"c-open-u1", "s-open-u2", "o-wait"}},
		{"agent", desk.AssignmentFilter{AgentID: "u1"}, []string{"c-open-u1", "c-closed-u1"}},
		{"pools", desk.AssignmentFilter{Pools: []desk.Pool{convPool, stagePool}, OpenOnly: true}, []string{"c-open-u1", "s-open-u2"}},
		// Waiting implies open: closed, unowned work is not waiting.
		{"pool waiting", desk.AssignmentFilter{Pools: []desk.Pool{otherConv}, Waiting: true}, []string{"o-wait"}},
		{"waiting", desk.AssignmentFilter{Waiting: true}, []string{"o-wait"}},
		{"ref", desk.AssignmentFilter{RefID: "c-open-u1"}, []string{"c-open-u1", "c-open-u1"}},
		{"closed only", desk.AssignmentFilter{ClosedOnly: true}, []string{"c-closed-u1", "o-closed-unowned", "c-open-u1"}},
		{"ref closed in pool", desk.AssignmentFilter{Pools: []desk.Pool{otherConv}, RefID: "c-open-u1", ClosedOnly: true}, []string{"c-open-u1"}},
		{"no match", desk.AssignmentFilter{Pools: []desk.Pool{stagePool}, AgentID: "u1"}, nil},
	}
	for _, c := range cases {
		got, err := s.Assignments(ctx, c.f)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if refs := refIDs(got); !reflect.DeepEqual(refs, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, refs, c.want)
		}
	}
}

func runOpenCounts(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	rows := []*desk.Assignment{
		{Kind: desk.WorkTicket, RefID: "a", Pool: convPool, AgentID: "u1", Open: true},
		{Kind: desk.WorkItem, RefID: "b", Pool: stagePool, AgentID: "u1", Open: true},
		{Kind: desk.WorkTicket, RefID: "c", Pool: convPool, AgentID: "u1", Open: false},
		{Kind: desk.WorkTicket, RefID: "d", Pool: convPool, AgentID: "u2", Open: true},
		{Kind: desk.WorkTicket, RefID: "e", Pool: convPool, Open: true}, // waiting
		{Kind: desk.WorkTicket, RefID: "f", Pool: convPool, AgentID: "u4", Open: true},
	}
	for _, a := range rows {
		if err := s.CreateAssignment(ctx, a); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.OpenCounts(ctx, []string{"u1", "u2", "u3"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"u1": 2, "u2": 1, "u3": 0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OpenCounts = %v, want %v", got, want)
	}
}

func runLogs(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	first := &desk.LogEntry{AssignmentID: "asg-1", Action: "assigned", To: "u1", By: "desk", At: t0}
	second := &desk.LogEntry{AssignmentID: "asg-1", Action: "handed_over", From: "u1", To: "u2", By: "u1", Note: "off shift", At: t0.Add(time.Minute)}
	other := &desk.LogEntry{AssignmentID: "asg-2", Action: "taken", To: "u3", By: "u3", At: t0}
	for _, e := range []*desk.LogEntry{first, second, other} {
		if err := s.AddLog(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasPrefix(first.ID, "log-") || first.ID == second.ID {
		t.Fatalf("generated log IDs: %q, %q", first.ID, second.ID)
	}

	got, err := s.Logs(ctx, "asg-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !reflect.DeepEqual(got[0], first) || !reflect.DeepEqual(got[1], second) {
		t.Fatalf("Logs = %+v", got)
	}
	if got, _ := s.Logs(ctx, "asg-none"); len(got) != 0 {
		t.Fatalf("Logs for unknown assignment = %+v, want none", got)
	}
}

func runWalks(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	for _, w := range []string{"w2", "w1", "w2", "w3"} {
		if err := s.AddWalk(ctx, "tk1", w); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddWalk(ctx, "tk2", "w9"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Walks(ctx, "tk1")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"w2", "w1", "w3"}) {
		t.Fatalf("Walks = %v, want w2, w1, w3", got)
	}
	if got, _ := s.Walks(ctx, "tk-none"); len(got) != 0 {
		t.Fatalf("Walks for unknown ticket = %v", got)
	}
}

// Records go in and come out as copies: changing what the caller holds
// does not change what the store holds.
func runCopiesRecords(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	ag := &desk.Agent{UserID: "u1", Languages: []string{"en"}}
	if err := s.SaveAgent(ctx, ag); err != nil {
		t.Fatal(err)
	}
	ag.Languages[0] = "xx"
	got, _ := s.Agent(ctx, "u1")
	got.Languages[0] = "yy"
	got.Name = "changed"
	again, _ := s.Agent(ctx, "u1")
	if again.Languages[0] != "en" || again.Name != "" {
		t.Fatalf("stored agent changed through a caller's copy: %+v", again)
	}

	a := &desk.Assignment{Kind: desk.WorkTicket, RefID: "tk1", Pool: convPool, Open: true}
	if err := s.CreateAssignment(ctx, a); err != nil {
		t.Fatal(err)
	}
	a.AgentID = "u9"
	out, _ := s.Assignment(ctx, a.ID)
	out.AgentID = "u8"
	again2, _ := s.Assignment(ctx, a.ID)
	if again2.AgentID != "" {
		t.Fatalf("stored assignment changed through a caller's copy: %+v", again2)
	}

	if err := s.AddWalk(ctx, "tk1", "w1"); err != nil {
		t.Fatal(err)
	}
	w, _ := s.Walks(ctx, "tk1")
	w[0] = "changed"
	if w2, _ := s.Walks(ctx, "tk1"); w2[0] != "w1" {
		t.Fatalf("stored walks changed through a caller's copy: %v", w2)
	}
}

// Two agents Take the same waiting work from the same revision at once:
// exactly one wins, the other gets ErrConflict.
func runTakeRace(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	for round := 0; round < 50; round++ {
		a := &desk.Assignment{Kind: desk.WorkTicket, RefID: "tk-race", Pool: convPool, Open: true, WaitingSince: t0}
		if err := s.CreateAssignment(ctx, a); err != nil {
			t.Fatal(err)
		}
		base, err := s.Assignment(ctx, a.ID)
		if err != nil {
			t.Fatal(err)
		}

		var (
			wg    sync.WaitGroup
			start = make(chan struct{})
			errs  = make([]error, 2)
		)
		for i, agent := range []string{"u1", "u2"} {
			wg.Add(1)
			go func(i int, agent string) {
				defer wg.Done()
				mine := *base
				mine.AgentID = agent
				mine.AssignedAt = t0.Add(time.Minute)
				<-start
				errs[i] = s.UpdateAssignment(ctx, &mine, base.Rev)
			}(i, agent)
		}
		close(start)
		wg.Wait()

		wins, conflicts := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				wins++
			case errors.Is(err, desk.ErrConflict):
				conflicts++
			default:
				t.Fatalf("round %d: unexpected error %v", round, err)
			}
		}
		if wins != 1 || conflicts != 1 {
			t.Fatalf("round %d: %d wins, %d conflicts; want exactly one of each", round, wins, conflicts)
		}
		final, _ := s.Assignment(ctx, a.ID)
		if final.Rev != base.Rev+1 || (final.AgentID != "u1" && final.AgentID != "u2") {
			t.Fatalf("round %d: final = %+v", round, final)
		}

		// Close it so the next round's work is the only open one for the ref.
		final.Open = false
		if err := s.UpdateAssignment(ctx, final, final.Rev); err != nil {
			t.Fatal(err)
		}
	}
}

// Work has at most one open assignment: creating a second open one for the
// same (Kind, RefID) is refused; closed ones and other kinds don't count.
func runOneOpenPerWork(t *testing.T, newStore func() desk.Store) {
	ctx := context.Background()
	s := newStore()

	first := &desk.Assignment{Kind: desk.WorkTicket, RefID: "tk1", Pool: convPool, Open: true, WaitingSince: t0}
	if err := s.CreateAssignment(ctx, first); err != nil {
		t.Fatal(err)
	}
	dup := &desk.Assignment{Kind: desk.WorkTicket, RefID: "tk1", Pool: stagePool, Open: true, WaitingSince: t0}
	if err := s.CreateAssignment(ctx, dup); !errors.Is(err, desk.ErrConflict) {
		t.Fatalf("second open assignment: err = %v, want ErrConflict", err)
	}
	if got, _ := s.Assignments(ctx, desk.AssignmentFilter{RefID: "tk1"}); len(got) != 1 {
		t.Fatalf("a refused create was stored: %d assignments", len(got))
	}
	// Another kind with the same ref, and closed history, are fine.
	if err := s.CreateAssignment(ctx, &desk.Assignment{Kind: desk.WorkItem, RefID: "tk1", Pool: stagePool, Open: true}); err != nil {
		t.Fatalf("other kind: %v", err)
	}
	if err := s.CreateAssignment(ctx, &desk.Assignment{Kind: desk.WorkTicket, RefID: "tk1", Pool: convPool, Open: false}); err != nil {
		t.Fatalf("closed history: %v", err)
	}
	// Once the open one closes, a new open one may start.
	first.Open = false
	if err := s.UpdateAssignment(ctx, first, first.Rev); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateAssignment(ctx, dup); err != nil {
		t.Fatalf("after close: %v", err)
	}
}

func refIDs(as []*desk.Assignment) []string {
	var out []string
	for _, a := range as {
		out = append(out, a.RefID)
	}
	return out
}
