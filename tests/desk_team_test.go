package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/desk"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/support"
)

var deskPoolC = desk.Pool{Kind: desk.PoolConversation, Panel: "admin", TenantID: "t3"}

type teamRig struct {
	hook   *convHook
	app    *golaravel.Engine
	d      *desk.Desk
	store  *desk.MemoryStore
	ctx    context.Context
	ticket map[string]string // ticket ID -> its assignment ID
}

// newTeamRig attaches a desk to a web panel. ana and bo work pool A; dana
// works pools A, B and C; cy works pool C. lee leads pools A and B, mo
// leads pool C. Everyone is away. Tickets: a1, a2 (pool A), b1 (pool B),
// c1 (pool C) are held by dana; a3 (pool A) is held by ana; c2 (pool C)
// is held by cy.
func newTeamRig(t *testing.T) *teamRig {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	pools := map[string]desk.Pool{"a1": deskPoolA, "a2": deskPoolA, "a3": deskPoolA, "b1": deskPoolB, "c1": deskPoolC, "c2": deskPoolC}
	holder := map[string]string{"a1": "dana", "a2": "dana", "b1": "dana", "c1": "dana", "a3": "ana", "c2": "cy"}
	sstore := support.NewMemorySupportStore()
	for _, id := range []string{"a1", "a2", "a3", "b1", "c1", "c2"} {
		tk := &support.Ticket{ID: id, TenantID: pools[id].TenantID, Subject: "Ticket " + id, Language: "en",
			Status: support.StatusEscalated, Mode: support.ModeLive, TargetPanel: "admin"}
		if err := sstore.CreateTicket(ctx, tk); err != nil {
			t.Fatal(err)
		}
	}

	store := desk.NewMemoryStore()
	hook := &convHook{
		pools: map[string][]desk.Pool{
			"ana": {deskPoolA}, "bo": {deskPoolA}, "dana": {deskPoolA, deskPoolB, deskPoolC}, "cy": {deskPoolC},
		},
		leads: map[string][]desk.Pool{"lee": {deskPoolA, deskPoolB}, "mo": {deskPoolC}},
		names: map[string]string{"ana": "Ana", "bo": "Bo", "cy": "Cy", "dana": "Dana"},
	}
	d, err := desk.New(desk.Config{Store: store, Hook: hook, Support: support.NewService(sstore)})
	if err != nil {
		t.Fatal(err)
	}
	r := &teamRig{hook: hook, d: d, store: store, ctx: ctx, ticket: map[string]string{}}
	for _, a := range []*desk.Agent{
		{UserID: "ana", Name: "Ana", Languages: []string{"si"}},
		{UserID: "bo", Name: "Bo"},
		{UserID: "cy", Name: "Cy"},
		{UserID: "dana", Name: "Dana", Cap: 8, Languages: []string{"en", "ta"}},
	} {
		if err := store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a1", "a2", "a3", "b1", "c1", "c2"} {
		a, err := d.Arrive(ctx, desk.WorkTicket, id, desk.StepChat, pools[id], "en")
		if err != nil {
			t.Fatal(err)
		}
		r.ticket[id] = a.ID
		if err := d.Take(ctx, holder[id], a.ID); err != nil {
			t.Fatal(err)
		}
	}

	user := func(id string) auth.Authenticatable { return &filament.PanelUser{ID: id, Login: id} }
	p := filament.NewPanel("admin").Path("/admin").Login().
		AuthValidator(func(_ *filament.Context, email, password string) (auth.Authenticatable, string, error) {
			id, ok := strings.CutSuffix(email, "@desk.test")
			if !ok || password != "secret" {
				return nil, "", errors.New("bad credentials")
			}
			return user(id), "tok-" + id, nil
		}).
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if id, ok := strings.CutPrefix(token, "tok-"); ok && id != "" {
				return user(id), nil
			}
			return nil, errors.New("bad token")
		})
	desk.Attach(ctx, p, d)
	r.app = golaravel.New()
	if err := p.Register(r.app); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *teamRig) login(t *testing.T, userID string) *webClient {
	t.Helper()
	w := newWebClient(t, r.app)
	token := w.csrfFrom(w.do("GET", "/admin/login", nil).Body.String())
	rec := w.do("POST", "/admin/login", url.Values{"_token": {token}, "email": {userID + "@desk.test"}, "password": {"secret"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login %s: %d", userID, rec.Code)
	}
	return w
}

func (r *teamRig) agentOf(t *testing.T, ticketID string) string {
	t.Helper()
	a, err := r.store.Assignment(r.ctx, r.ticket[ticketID])
	if err != nil {
		t.Fatal(err)
	}
	return a.AgentID
}

// teamIDs lists the record IDs of an API list of desk-team.
func (r *teamRig) teamIDs(t *testing.T, userID string) []string {
	t.Helper()
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-team", "tok-"+userID, nil)
	if code != http.StatusOK {
		t.Fatalf("API team for %s: %d %v", userID, code, out)
	}
	var ids []string
	for _, row := range out["data"].([]any) {
		ids = append(ids, fmt.Sprint(row.(map[string]any)["Agent"].(map[string]any)["UserID"]))
	}
	return ids
}

func TestTeamListsOnlyLeadPools(t *testing.T) {
	r := newTeamRig(t)

	lee := r.login(t, "lee")
	rec := lee.do("GET", "/admin/desk-team", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("lee's team: %d\n%s", rec.Code, rec.Body.String())
	}
	page := rec.Body.String()
	for _, want := range []string{
		"Ana", "Bo", "Dana", "Away",
		"4/8",                    // dana holds a1, a2, b1 and c1: her load counts every pool
		"1 open, no cap",         // ana holds a3
		"සිංහල (Sinhala)",        // ana's language
		"admin (t1), admin (t2)", // dana's pools, the lead's only
		`href="/admin/desk-team/dana/actions/edit_status"`,
		`href="/admin/desk-team/dana/actions/reassign_all"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("lee's team should show %q", want)
		}
	}
	for _, not := range []string{"Cy", "admin (t3)", "New Team member"} {
		if strings.Contains(page, not) {
			t.Errorf("lee's team should not show %q", not)
		}
	}
	if got := r.teamIDs(t, "lee"); !slices.Equal(got, []string{"ana", "bo", "dana"}) {
		t.Errorf("API team for lee = %v", got)
	}
	if got := r.teamIDs(t, "mo"); !slices.Equal(got, []string{"cy", "dana"}) {
		t.Errorf("API team for mo = %v", got)
	}

	// Leads see the screen; members who lead nothing don't.
	if dash := lee.do("GET", "/admin", nil).Body.String(); !strings.Contains(dash, `href="/admin/desk-team"`) {
		t.Errorf("lee should see Team in the navigation:\n%s", dash)
	}
	ana := r.login(t, "ana")
	if dash := ana.do("GET", "/admin", nil).Body.String(); strings.Contains(dash, "/admin/desk-team") {
		t.Errorf("ana leads nothing and should not see Team:\n%s", dash)
	}
	if rec := ana.do("GET", "/admin/desk-team", nil); rec.Code != http.StatusForbidden {
		t.Errorf("ana listing Team: %d, want 403", rec.Code)
	}
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-team", "tok-ana", nil); code != http.StatusForbidden {
		t.Errorf("ana listing Team by API: %d, want 403", code)
	}
}

func TestTeamEditStatus(t *testing.T) {
	r := newTeamRig(t)
	lee := r.login(t, "lee")
	path := "/admin/desk-team/ana/actions/edit_status"
	page := lee.do("GET", path, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("edit_status page: %d\n%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	// The form opens with ana's status, not lee's.
	if !strings.Contains(body, `value="si" checked`) || strings.Contains(body, `value="en" checked`) {
		t.Errorf("edit_status should show ana's languages:\n%s", body)
	}
	for code := range support.SupportedLanguages {
		if !strings.Contains(body, fmt.Sprintf(`name="languages[]" value="%s"`, code)) {
			t.Errorf("edit_status should offer language %s", code)
		}
	}
	rec := lee.do("POST", path, url.Values{
		"_token": {lee.csrfFrom(body)}, "languages[]": {"en", "ta"}, "cap": {"5"},
	})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/desk-team" {
		t.Fatalf("save ana's status: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	a, err := r.store.Agent(r.ctx, "ana")
	if err != nil || a.Available || a.Cap != 5 || !slices.Equal(a.Languages, []string{"en", "ta"}) {
		t.Fatalf("ana's status = %+v, %v", a, err)
	}
	if l, _ := r.store.Agent(r.ctx, "lee"); l != nil {
		t.Errorf("lee's own status should be untouched: %+v", l)
	}

	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-team/ana/actions/edit_status", "tok-lee", map[string]any{"available": true, "languages": []string{}, "cap": "-1"}); code != http.StatusUnprocessableEntity {
		t.Errorf("negative cap: %d, want 422", code)
	}
	if code, out := relDo(t, r.app, "POST", "/admin/api/resources/desk-team/bo/actions/edit_status", "tok-lee", map[string]any{"available": true, "languages": []string{"si"}, "cap": 3}); code != http.StatusOK {
		t.Fatalf("API edit_status: %d %v", code, out)
	}
	if b, _ := r.store.Agent(r.ctx, "bo"); !b.Available || b.Cap != 3 || !slices.Equal(b.Languages, []string{"si"}) {
		t.Errorf("bo after API edit_status: %+v", b)
	}
	// A lead of another pool can't set it.
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-team/bo/actions/edit_status", "tok-mo", map[string]any{"cap": 0}); code != http.StatusNotFound {
		t.Errorf("mo editing bo: %d, want 404", code)
	}
}

func TestReassignAll(t *testing.T) {
	r := newTeamRig(t)

	// The colleague choices are the members of the lead's pools dana is
	// in (A and B), but dana.
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-team/dana/actions/reassign_all/form", "tok-lee", nil)
	if code != http.StatusOK {
		t.Fatalf("reassign_all form: %d %v", code, out)
	}
	schema := fmt.Sprint(out["schema"])
	for _, want := range []string{"Ana — away — 1 open, no cap", "Bo — away — 0 open, no cap"} {
		if !strings.Contains(schema, want) {
			t.Errorf("reassign_all options should show %q:\n%s", want, schema)
		}
	}
	if strings.Contains(schema, "Dana —") || strings.Contains(schema, "Cy —") {
		t.Errorf("options should leave out dana and other pools:\n%s", schema)
	}

	// bo is in pool A only: a1 and a2 move, b1 can't, c1 (pool C, not
	// lee's) is left alone.
	lee := r.login(t, "lee")
	path := "/admin/desk-team/dana/actions/reassign_all"
	token := lee.csrfFrom(lee.do("GET", path, nil).Body.String())
	rec := lee.do("POST", path, url.Values{"_token": {token}, "to": {"bo"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/desk-team" {
		t.Fatalf("reassign_all: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	for ticket, want := range map[string]string{"a1": "bo", "a2": "bo", "b1": "dana", "c1": "dana", "a3": "ana"} {
		if got := r.agentOf(t, ticket); got != want {
			t.Errorf("%s agent = %q, want %q", ticket, got, want)
		}
	}
	if list := lee.do("GET", "/admin/desk-team", nil).Body.String(); !strings.Contains(list, "Moved 2 of 3; 1 couldn&#39;t move.") || !strings.Contains(list, "filament-alert-info") {
		t.Errorf("lee should see what couldn't move:\n%s", list)
	}
	logs, err := r.store.Logs(r.ctx, r.ticket["a1"])
	if err != nil || len(logs) == 0 {
		t.Fatalf("logs of a1: %v %v", logs, err)
	}
	if l := logs[len(logs)-1]; l.Action != desk.ActionReassigned || l.From != "dana" || l.To != "bo" || l.By != "lee" {
		t.Errorf("a1's last log = %+v", l)
	}

	// Moving dana's work to dana herself is refused.
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-team/dana/actions/reassign_all", "tok-lee", map[string]any{"to": "dana"}); code != http.StatusUnprocessableEntity {
		t.Errorf("reassigning dana's work to dana: %d, want 422", code)
	}
	code, out = relDo(t, r.app, "POST", "/admin/api/resources/desk-team/bo/actions/reassign_all", "tok-lee", map[string]any{"to": "ana"})
	if code != http.StatusOK {
		t.Fatalf("API reassign_all: %d %v", code, out)
	}
	if r.agentOf(t, "a1") != "ana" || r.agentOf(t, "a2") != "ana" {
		t.Errorf("bo's work should have moved to ana")
	}
	// ana is not in pool B either: b1, all dana has left in lee's pools,
	// can't move.
	code, out = relDo(t, r.app, "POST", "/admin/api/resources/desk-team/dana/actions/reassign_all", "tok-lee", map[string]any{"to": "ana"})
	if code != http.StatusOK || out["message"] != "Moved 0 of 1; 1 couldn't move." {
		t.Errorf("API partial reassign_all: %d %v, want 200 and what couldn't move", code, out)
	}
	// mo leads pool C: dana's c1 moves to cy, the rest is not mo's.
	if code, out := relDo(t, r.app, "POST", "/admin/api/resources/desk-team/dana/actions/reassign_all", "tok-mo", map[string]any{"to": "cy"}); code != http.StatusOK {
		t.Fatalf("mo's reassign_all: %d %v", code, out)
	}
	if r.agentOf(t, "c1") != "cy" || r.agentOf(t, "b1") != "dana" {
		t.Errorf("only c1 should move to cy")
	}
	// bo holds nothing now: there is nothing to move, and lee is told so.
	code, out = relDo(t, r.app, "POST", "/admin/api/resources/desk-team/bo/actions/reassign_all", "tok-lee", map[string]any{"to": "ana"})
	if code != http.StatusOK || out["message"] != "Nothing to move." {
		t.Errorf("API reassign_all of nothing: %d %v", code, out)
	}
	// All moved: the action's own success message.
	code, out = relDo(t, r.app, "POST", "/admin/api/resources/desk-team/ana/actions/reassign_all", "tok-lee", map[string]any{"to": "bo"})
	if code != http.StatusOK || out["message"] != "Moved all open work" {
		t.Errorf("API reassign_all of everything: %d %v", code, out)
	}
}

// TestOtherPoolIsNotFound: a desk record of a pool the user has no part in
// answers not found, the same as an unknown ID.
func TestOtherPoolIsNotFound(t *testing.T) {
	r := newTeamRig(t)
	lee := r.login(t, "lee")

	// cy works pool C only, which lee doesn't lead.
	for _, id := range []string{"cy", "nobody-at-all"} {
		for _, path := range []string{"/admin/desk-team/" + id, "/admin/desk-team/" + id + "/actions/edit_status", "/admin/desk-team/" + id + "/actions/reassign_all"} {
			if rec := lee.do("GET", path, nil); rec.Code != http.StatusNotFound {
				t.Errorf("lee opening %s: %d, want 404", path, rec.Code)
			}
		}
		if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-team/"+id, "tok-lee", nil); code != http.StatusNotFound {
			t.Errorf("lee opening desk-team %s by API: %d, want 404", id, code)
		}
		if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-team/"+id+"/actions/reassign_all", "tok-lee", map[string]any{"to": "dana"}); code != http.StatusNotFound {
			t.Errorf("lee moving %s's work by API: %d, want 404", id, code)
		}
	}
	if r.agentOf(t, "c2") != "cy" {
		t.Errorf("cy's work should not have moved")
	}
	// Members of the lead's pool are found.
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-team/dana", "tok-lee", nil); code != http.StatusOK {
		t.Errorf("lee opening dana by API: %d, want 200", code)
	}

	// My work rows of another pool: c2 (pool C) for ana, who works pool A.
	ana := r.login(t, "ana")
	for _, id := range []string{r.ticket["c2"], "asg-nope"} {
		if rec := ana.do("GET", "/admin/desk-work/"+id, nil); rec.Code != http.StatusNotFound {
			t.Errorf("ana opening desk-work %s: %d, want 404", id, rec.Code)
		}
		if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-work/"+id, "tok-ana", nil); code != http.StatusNotFound {
			t.Errorf("ana opening desk-work %s by API: %d, want 404", id, code)
		}
	}
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-work/"+r.ticket["a3"], "tok-ana", nil); code != http.StatusOK {
		t.Errorf("ana opening her own a3 by API: %d, want 200", code)
	}
}

func TestTeamClientRows(t *testing.T) {
	r := newTeamRig(t)
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-team", "tok-lee", nil)
	if code != http.StatusOK {
		t.Fatalf("list: %d %v", code, out)
	}
	clientRowsReadable(t, out, "name")
	clientRowsReadable(t, out, "load")
}
