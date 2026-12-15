package tests

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/golaravel/gofilament/pkg/desk"
)

// allAdmin is the admin panel's conversations of every tenant.
var allAdmin = desk.Pool{Kind: desk.PoolConversation, Panel: "admin"}

// TestAllTenantPoolSeesAndTakes: a pool with TenantID "" covers the
// panel's work of every tenant, on the Waiting tab and for Take.
func TestAllTenantPoolSeesAndTakes(t *testing.T) {
	r := newDeskRig(t)
	r.hook.mu.Lock()
	r.hook.pools["sa"] = []desk.Pool{allAdmin}
	r.hook.mu.Unlock()
	if err := r.store.SaveAgent(r.ctx, &desk.Agent{UserID: "sa", Name: "sa"}); err != nil {
		t.Fatal(err)
	}

	got := r.apiTitles(t, "sa", "?filter_tab=waiting")
	slices.Sort(got)
	if want := []string{"Invoice is wrong", "Other tenant problem", "Printer on fire"}; !slices.Equal(got, want) {
		t.Fatalf("Waiting for an all-tenant agent = %v, want %v", got, want)
	}
	if code, out := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.ticket["tk3"]+"/actions/take", "tok-sa", nil); code != http.StatusOK {
		t.Fatalf("all-tenant take of t2's work: %d %v", code, out)
	}
	if got := r.agentOf(t, r.ticket["tk3"]); got != "sa" {
		t.Fatalf("tk3 agent = %q, want sa", got)
	}
	// A one-tenant agent still sees only their tenant's work.
	if got := r.apiTitles(t, "ana", "?filter_tab=waiting"); !slices.Equal(got, []string{"Printer on fire", "Invoice is wrong"}) {
		t.Errorf("Waiting for ana = %v", got)
	}
}

// TestAllTenantLeadReassigns: a lead of an all-tenant pool may reassign a
// conversation of any tenant, and move a member's work from Team.
func TestAllTenantLeadReassigns(t *testing.T) {
	r := newConvRig(t, false)
	r.hook.mu.Lock()
	r.hook.leads["sl"] = []desk.Pool{allAdmin}
	r.hook.mu.Unlock()

	code, out := relDo(t, r.app, "POST", "/admin/api/resources/support-tickets/tk1/actions/reassign", "tok-sl", map[string]any{"to": "bo", "note": "covering"})
	if code != http.StatusOK {
		t.Fatalf("all-tenant lead reassign: %d %v", code, out)
	}
	if got := r.agentOf(t, "tk1"); got != "bo" {
		t.Fatalf("tk1 agent = %q, want bo", got)
	}


	// From Team: the lead's all-tenant pool covers dana's work of every
	// tenant; ana works only t1, so only that moves.
	tr := newTeamRig(t)
	tr.hook.mu.Lock()
	tr.hook.leads["sl"] = []desk.Pool{allAdmin}
	tr.hook.mu.Unlock()
	code, out = relDo(t, tr.app, "POST", "/admin/api/resources/desk-team/dana/actions/reassign_all", "tok-sl", map[string]any{"to": "ana"})
	if code != http.StatusOK || fmt.Sprint(out["message"]) != "Moved 2 of 4; 2 couldn't move." {
		t.Fatalf("all-tenant lead reassign_all: %d %v", code, out)
	}
	if tr.agentOf(t, "a1") != "ana" || tr.agentOf(t, "a2") != "ana" || tr.agentOf(t, "b1") != "dana" {
		t.Fatalf("after reassign_all: a1 %s, a2 %s, b1 %s", tr.agentOf(t, "a1"), tr.agentOf(t, "a2"), tr.agentOf(t, "b1"))
	}
}
