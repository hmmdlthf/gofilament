package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/golaravel/gofilament/pkg/desk"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/requests"
	"github.com/hmmdlthf/golaravel/pkg/support"
)

var (
	deskPoolA     = desk.Pool{Kind: desk.PoolConversation, Panel: "admin", TenantID: "t1"}
	deskPoolB     = desk.Pool{Kind: desk.PoolConversation, Panel: "admin", TenantID: "t2"}
	deskFinance   = desk.Pool{Kind: desk.PoolStage, Stage: "finance", TenantID: "t1"}
	deskApprovers = map[string]*requests.Approver{"fin": {ID: "fin", Name: "Fin", Stage: "finance", TenantID: "t1"}}
)

// deskHook: ana and bo work pool A, cy works pool B, fin approves at the
// finance stage, nobody works anywhere.
type deskHook struct {
	mu    sync.Mutex
	pools map[string][]desk.Pool
	leads map[string][]desk.Pool
}

func (h *deskHook) Me(ctx *filament.Context) desk.Membership {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ctx == nil || ctx.User() == nil {
		return desk.Membership{}
	}
	id := ctx.User().GetAuthIdentifier()
	return desk.Membership{Pools: slices.Clone(h.pools[id]), Leads: slices.Clone(h.leads[id])}
}

func (h *deskHook) Members(_ context.Context, p desk.Pool) ([]desk.Member, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []desk.Member
	for id, ps := range h.pools {
		if slices.ContainsFunc(ps, func(q desk.Pool) bool { return poolCovers(q, p) }) {
			out = append(out, desk.Member{UserID: id, Name: id})
		}
	}
	for id, a := range deskApprovers {
		if p.Kind == desk.PoolStage && p.Stage == a.Stage && p.TenantID == a.TenantID {
			out = append(out, desk.Member{UserID: id, Name: a.Name})
		}
	}
	return out, nil
}

// poolCovers reports whether a user of pool mine works pool work: the same
// pool, or the same panel or stage with mine for all tenants ("").
func poolCovers(mine, work desk.Pool) bool {
	same := mine.Kind == work.Kind && mine.Panel == work.Panel && mine.Stage == work.Stage
	return same && (mine.TenantID == "" || mine.TenantID == work.TenantID)
}

type deskRig struct {
	hook    *deskHook
	app     *golaravel.Engine
	d       *desk.Desk
	store   *desk.MemoryStore
	ctx     context.Context
	tickets *support.MemorySupportStore
	ticket  map[string]string // ticket ID -> its assignment ID
	item    string            // assignment ID of REQ-1
}

// newDeskRig attaches a desk to a web panel with three handed-off tickets
// (tk1, tk2 in pool A; tk3 in pool B) and one item waiting at finance,
// all waiting: nobody is available yet.
func newDeskRig(t *testing.T) *deskRig {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	sstore := support.NewMemorySupportStore()
	tickets := []*support.Ticket{
		{ID: "tk1", TenantID: "t1", Subject: "Printer on fire", UserName: "Mia", Language: "si"},
		{ID: "tk2", TenantID: "t1", Subject: "Invoice is wrong", UserName: "Noah", Language: "en"},
		{ID: "tk3", TenantID: "t2", Subject: "Other tenant problem", UserName: "Oli", Language: "en"},
	}
	for _, tk := range tickets {
		tk.Status, tk.Mode, tk.TargetPanel = support.StatusEscalated, support.ModeLive, "admin"
		if err := sstore.CreateTicket(ctx, tk); err != nil {
			t.Fatal(err)
		}
	}

	store := desk.NewMemoryStore()
	hook := &deskHook{pools: map[string][]desk.Pool{"ana": {deskPoolA}, "bo": {deskPoolA}, "cy": {deskPoolB}}}
	d, err := desk.New(desk.Config{
		Store:   store,
		Hook:    hook,
		Support: support.NewService(sstore),
		Approver: func(ctx *filament.Context) *requests.Approver {
			if ctx == nil || ctx.User() == nil {
				return nil
			}
			return deskApprovers[ctx.User().GetAuthIdentifier()]
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	r := &deskRig{hook: hook, d: d, store: store, ctx: ctx, tickets: sstore, ticket: map[string]string{}}
	for _, id := range []string{"ana", "bo", "cy", "fin"} {
		if err := store.SaveAgent(ctx, &desk.Agent{UserID: id, Name: id}); err != nil { // unavailable
			t.Fatal(err)
		}
	}
	for _, tk := range tickets {
		pool := deskPoolA
		if tk.TenantID == "t2" {
			pool = deskPoolB
		}
		a, err := d.Arrive(ctx, desk.WorkTicket, tk.ID, desk.StepChat, pool, tk.Language)
		if err != nil {
			t.Fatal(err)
		}
		r.ticket[tk.ID] = a.ID
	}
	a, err := d.Arrive(ctx, desk.WorkItem, "REQ-1", desk.StepApprove, deskFinance, "")
	if err != nil {
		t.Fatal(err)
	}
	r.item = a.ID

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
	// desk.Attach without its Run: a sweep in the background would race the
	// tests, which call Reconcile when they want one.
	desk.Screens(p, d)
	d.Attach()
	r.app = golaravel.New()
	if err := p.Register(r.app); err != nil {
		t.Fatal(err)
	}
	return r
}

// login signs userID in on the web panel.
func (r *deskRig) login(t *testing.T, userID string) *webClient {
	t.Helper()
	w := newWebClient(t, r.app)
	token := w.csrfFrom(w.do("GET", "/admin/login", nil).Body.String())
	rec := w.do("POST", "/admin/login", url.Values{"_token": {token}, "email": {userID + "@desk.test"}, "password": {"secret"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login %s: %d", userID, rec.Code)
	}
	return w
}

func (r *deskRig) take(t *testing.T, userID, ticketID string) {
	t.Helper()
	if err := r.d.Take(r.ctx, userID, r.ticket[ticketID]); err != nil {
		t.Fatalf("%s takes %s: %v", userID, ticketID, err)
	}
}

func (r *deskRig) agentOf(t *testing.T, assignmentID string) string {
	t.Helper()
	a, err := r.store.Assignment(r.ctx, assignmentID)
	if err != nil {
		t.Fatal(err)
	}
	return a.AgentID
}

// apiTitles lists the titles of an API list of desk-work.
func (r *deskRig) apiTitles(t *testing.T, userID, query string) []string {
	t.Helper()
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-work"+query, "tok-"+userID, nil)
	if code != http.StatusOK {
		t.Fatalf("API list for %s%s: %d %v", userID, query, code, out)
	}
	var titles []string
	for _, row := range out["data"].([]any) {
		titles = append(titles, fmt.Sprint(row.(map[string]any)["Title"]))
	}
	return titles
}

func TestMyWorkTabs(t *testing.T) {
	r := newDeskRig(t)
	r.take(t, "ana", "tk1")

	ana := r.login(t, "ana")
	mine := ana.do("GET", "/admin/desk-work", nil)
	if mine.Code != http.StatusOK {
		t.Fatalf("Mine: %d\n%s", mine.Code, mine.Body.String())
	}
	page := mine.Body.String()
	for _, want := range []string{"Printer on fire", "Conversation", "Answer", "සිංහල (Sinhala)", "assigned ", `href="/admin/support-tickets/tk1"`, `href="/admin/desk-work/actions/status"`} {
		if !strings.Contains(page, want) {
			t.Errorf("Mine should show %q", want)
		}
	}
	for _, not := range []string{"Invoice is wrong", "Other tenant problem", "REQ-1", "/actions/take", "New Work"} {
		if strings.Contains(page, not) {
			t.Errorf("Mine should not show %q", not)
		}
	}

	waiting := ana.do("GET", "/admin/desk-work?tab=waiting", nil).Body.String()
	takeLink := fmt.Sprintf(`href="/admin/desk-work/%s/actions/take"`, r.ticket["tk2"])
	if !strings.Contains(waiting, "Invoice is wrong") || !strings.Contains(waiting, takeLink) || !strings.Contains(waiting, "waiting since ") {
		t.Errorf("Waiting should list tk2 with Take:\n%s", waiting)
	}
	for _, not := range []string{"Printer on fire", "Other tenant problem", "REQ-1"} {
		if strings.Contains(waiting, not) {
			t.Errorf("Waiting should not show %q", not)
		}
	}

	if !strings.Contains(waiting, `href="/admin/desk-work?tab=mine" class="filament-resource-tab" data-guide="list.desk-work.tab.mine">Mine</a>`) ||
		!strings.Contains(waiting, `class="filament-resource-tab active" aria-current="page" data-guide="list.desk-work.tab.waiting">Waiting</a>`) {
		t.Errorf("Waiting should show the tab bar with Waiting active:\n%s", waiting)
	}

	// The API serves the same tabs: the client sends a tab's Query as
	// filters (filter_tab=waiting).
	if got := r.apiTitles(t, "ana", ""); !slices.Equal(got, []string{"Printer on fire"}) {
		t.Errorf("API Mine for ana = %v", got)
	}
	if got := r.apiTitles(t, "ana", "?filter_tab=waiting"); !slices.Equal(got, []string{"Invoice is wrong"}) {
		t.Errorf("API Waiting for ana = %v", got)
	}
	if got := r.apiTitles(t, "cy", "?filter_tab=waiting"); !slices.Equal(got, []string{"Other tenant problem"}) {
		t.Errorf("API Waiting for cy = %v", got)
	}
	// An approver's waiting work is their stage's.
	if got := r.apiTitles(t, "fin", "?filter_tab=waiting"); !slices.Equal(got, []string{"Request REQ-1"}) {
		t.Errorf("API Waiting for fin = %v", got)
	}
	if got := r.apiTitles(t, "fin", ""); len(got) != 0 {
		t.Errorf("API Mine for fin = %v, want nothing", got)
	}
	_, schema := relDo(t, r.app, "GET", "/admin/api/schema", "tok-ana", nil)
	var tabs string
	for _, res := range schema["resources"].([]any) {
		if m := res.(map[string]any); m["slug"] == "desk-work" {
			tabs = fmt.Sprint(m["tabs"])
		}
	}
	if !strings.Contains(tabs, "key:mine") || !strings.Contains(tabs, "key:waiting") {
		t.Errorf("schema tabs: %s", tabs)
	}

	// Another pool's work is not found, like an unknown ID.
	for _, id := range []string{r.ticket["tk3"], r.item, "asg-nope"} {
		if rec := ana.do("GET", "/admin/desk-work/"+id+"/actions/take", nil); rec.Code != http.StatusNotFound {
			t.Errorf("ana opening %s: %d, want 404", id, rec.Code)
		}
	}
}

func TestTakeFromWaiting(t *testing.T) {
	r := newDeskRig(t)
	ana := r.login(t, "ana")
	path := "/admin/desk-work/" + r.ticket["tk2"] + "/actions/take"
	token := ana.csrfFrom(ana.do("GET", path, nil).Body.String())
	rec := ana.do("POST", path, url.Values{"_token": {token}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/desk-work" {
		t.Fatalf("take: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if got := r.agentOf(t, r.ticket["tk2"]); got != "ana" {
		t.Fatalf("tk2 agent = %q, want ana", got)
	}
	if mine := ana.do("GET", "/admin/desk-work", nil).Body.String(); !strings.Contains(mine, "Invoice is wrong") {
		t.Errorf("Mine should now show tk2:\n%s", mine)
	}

	// The client API takes too.
	if code, out := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.ticket["tk1"]+"/actions/take", "tok-bo", nil); code != http.StatusOK {
		t.Fatalf("API take: %d %v", code, out)
	}
	if got := r.agentOf(t, r.ticket["tk1"]); got != "bo" {
		t.Fatalf("tk1 agent = %q, want bo", got)
	}
}

func TestTakeRaceShowsNotice(t *testing.T) {
	r := newDeskRig(t)
	ana, bo := r.login(t, "ana"), r.login(t, "bo")
	path := "/admin/desk-work/" + r.ticket["tk2"] + "/actions/take"
	anaToken := ana.csrfFrom(ana.do("GET", path, nil).Body.String())
	boToken := bo.csrfFrom(bo.do("GET", path, nil).Body.String())

	if rec := ana.do("POST", path, url.Values{"_token": {anaToken}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("ana take: %d", rec.Code)
	}
	rec := bo.do("POST", path, url.Values{"_token": {boToken}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/desk-work" {
		t.Fatalf("bo's late take should go back to the list: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if list := bo.do("GET", "/admin/desk-work", nil).Body.String(); !strings.Contains(list, "Someone else already took this.") {
		t.Fatalf("bo should see the notice:\n%s", list)
	}
	if got := r.agentOf(t, r.ticket["tk2"]); got != "ana" {
		t.Fatalf("tk2 agent = %q, want ana", got)
	}

	code, out := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.ticket["tk2"]+"/actions/take", "tok-bo", nil)
	if code != http.StatusConflict || out["message"] != "Someone else already took this." {
		t.Fatalf("API late take: %d %v", code, out)
	}
	// Someone outside the pool can't reach it at all.
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.ticket["tk2"]+"/actions/take", "tok-cy", nil); code != http.StatusNotFound {
		t.Fatalf("other pool take: %d, want 404", code)
	}
}

func TestStatusAction(t *testing.T) {
	r := newDeskRig(t)
	ana := r.login(t, "ana")
	page := ana.do("GET", "/admin/desk-work/actions/status", nil)
	if page.Code != http.StatusOK {
		t.Fatalf("status page: %d\n%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	for code := range support.SupportedLanguages {
		if !strings.Contains(body, fmt.Sprintf(`name="languages[]" value="%s"`, code)) {
			t.Errorf("status form should offer language %s", code)
		}
	}
	token := ana.csrfFrom(body)
	rec := ana.do("POST", "/admin/desk-work/actions/status", url.Values{
		"_token": {token}, "available": {"1"}, "languages[]": {"en", "si"}, "cap": {"2"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save status: %d\n%s", rec.Code, rec.Body.String())
	}
	a, err := r.store.Agent(r.ctx, "ana")
	if err != nil || !a.Available || a.Cap != 2 || !slices.Equal(a.Languages, []string{"en", "si"}) {
		t.Fatalf("ana's status = %+v, %v", a, err)
	}
	// Going available fills her up to her cap with pool A's waiting work.
	if r.agentOf(t, r.ticket["tk1"]) != "ana" || r.agentOf(t, r.ticket["tk2"]) != "ana" {
		t.Errorf("available ana should get tk1 and tk2")
	}

	// The form opens with her current status.
	again := ana.do("GET", "/admin/desk-work/actions/status", nil).Body.String()
	if !strings.Contains(again, `value="si" checked`) || strings.Contains(again, `value="de" checked`) || !strings.Contains(again, `value="2"`) {
		t.Errorf("status form should show the saved status:\n%s", again)
	}

	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/actions/status", "tok-ana", map[string]any{"available": false, "languages": []string{}, "cap": "-1"}); code != http.StatusUnprocessableEntity {
		t.Errorf("negative cap: %d, want 422", code)
	}
	if code, out := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/actions/status", "tok-ana", map[string]any{"available": false, "languages": []string{"ta"}, "cap": 0}); code != http.StatusOK {
		t.Fatalf("API status: %d %v", code, out)
	}
	if a, _ := r.store.Agent(r.ctx, "ana"); a.Available || a.Cap != 0 || !slices.Equal(a.Languages, []string{"ta"}) {
		t.Errorf("after API status: %+v", a)
	}
	// Someone with no pool can't set a desk status.
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/actions/status", "tok-nobody", map[string]any{"cap": 0}); code == http.StatusOK {
		t.Errorf("nobody set a status")
	}
}

func TestMyWorkBadge(t *testing.T) {
	r := newDeskRig(t)
	r.take(t, "ana", "tk1")
	r.take(t, "ana", "tk2")
	if dash := r.login(t, "ana").do("GET", "/admin", nil).Body.String(); !strings.Contains(dash, `<span>My work</span><span class="nav-badge">2</span>`) {
		t.Errorf("ana's badge should be 2:\n%s", dash)
	}
	if dash := r.login(t, "bo").do("GET", "/admin", nil).Body.String(); !strings.Contains(dash, `<span>My work</span></a>`) {
		t.Errorf("bo holds nothing: no badge:\n%s", dash)
	}
}

func TestMyWorkPolls(t *testing.T) {
	r := newDeskRig(t)
	page := r.login(t, "ana").do("GET", "/admin/desk-work?tab=waiting", nil).Body.String()
	if !strings.Contains(page, `hx-trigger="every 15s"`) || !strings.Contains(page, `hx-get="/admin/desk-work?tab=waiting"`) {
		t.Errorf("My work should poll every 15s, keeping the tab:\n%s", page)
	}
	if code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-work", "tok-ana", nil); code != http.StatusOK || out["poll"] != "15s" {
		t.Errorf("API poll: %d %v", code, out["poll"])
	}
}

// TestMyWorkReconciles: listing brings the user's work in step first, so
// a conversation resolved elsewhere leaves Mine.
func TestMyWorkReconciles(t *testing.T) {
	r := newDeskRig(t)
	r.take(t, "ana", "tk1")
	r.take(t, "ana", "tk2")
	if err := r.tickets.UpdateTicketStatus(r.ctx, "tk1", support.StatusResolved); err != nil {
		t.Fatal(err)
	}
	if got := r.apiTitles(t, "ana", ""); !slices.Equal(got, []string{"Invoice is wrong"}) {
		t.Fatalf("Mine after tk1 was resolved elsewhere = %v", got)
	}
	if a, _ := r.store.Assignment(r.ctx, r.ticket["tk1"]); a.Open {
		t.Errorf("tk1's assignment should be closed")
	}
}

func TestNoPoolNoDesk(t *testing.T) {
	r := newDeskRig(t)
	dash := r.login(t, "nobody").do("GET", "/admin", nil).Body.String()
	if strings.Contains(dash, `<div class="nav-group-title">Desk</div>`) || strings.Contains(dash, "/admin/desk-work") {
		t.Errorf("nobody should not see the Desk group:\n%s", dash)
	}
	if rec := r.login(t, "nobody").do("GET", "/admin/desk-work", nil); rec.Code != http.StatusForbidden {
		t.Errorf("nobody listing My work: %d, want 403", rec.Code)
	}
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-work", "tok-nobody", nil); code != http.StatusForbidden {
		t.Errorf("nobody listing My work by API: %d, want 403", code)
	}
	if dash := r.login(t, "fin").do("GET", "/admin", nil).Body.String(); !strings.Contains(dash, `<div class="nav-group-title">Desk</div>`) {
		t.Errorf("an approver should see the Desk group:\n%s", dash)
	}
}

// TestMyWorkPollIsCheap: listing My work (every 15 s poll included) checks
// only the user's own open work; trying waiting work again and reopening
// conversations is left to the sweep. (TestMyWorkReconciles: the check
// still closes the user's resolved conversations.)
func TestMyWorkPollIsCheap(t *testing.T) {
	r := newDeskRig(t)
	r.take(t, "ana", "tk1")
	// ana is available now, saved straight to the store: a full Reconcile
	// would hand her tk2 from the waiting work.
	if err := r.store.SaveAgent(r.ctx, &desk.Agent{UserID: "ana", Name: "ana", Available: true, Languages: []string{"en", "si"}}); err != nil {
		t.Fatal(err)
	}

	page := r.login(t, "ana").doPoll("/admin/desk-work")
	if !strings.Contains(page, "Printer on fire") || strings.Contains(page, "Invoice is wrong") {
		t.Errorf("the poll should list tk1 only:\n%s", page)
	}
	if got := r.agentOf(t, r.ticket["tk2"]); got != "" {
		t.Errorf("a poll ran the waiting-work retry: tk2 went to %q", got)
	}
	if got := r.apiTitles(t, "ana", ""); !slices.Equal(got, []string{"Printer on fire"}) {
		t.Errorf("Mine = %v", got)
	}
	if got := r.agentOf(t, r.ticket["tk2"]); got != "" {
		t.Errorf("listing ran the waiting-work retry: tk2 went to %q", got)
	}

	// The sweep does it.
	if err := r.d.Reconcile(r.ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := r.agentOf(t, r.ticket["tk2"]); got != "ana" {
		t.Errorf("after the sweep tk2 agent = %q, want ana", got)
	}
}

// TestMyWorkHandOverAndReassign: queue work, like conversations, can be
// handed to a colleague by its holder and moved by a lead of its pool,
// from My work.
func TestMyWorkHandOverAndReassign(t *testing.T) {
	r := newDeskRig(t)
	r.hook.mu.Lock()
	r.hook.pools["fin2"] = []desk.Pool{deskFinance}
	r.hook.leads = map[string][]desk.Pool{"lee": {deskFinance}}
	r.hook.mu.Unlock()
	if err := r.store.SaveAgent(r.ctx, &desk.Agent{UserID: "fin2", Name: "Fin Two"}); err != nil {
		t.Fatal(err)
	}
	if err := r.d.Take(r.ctx, "fin", r.item); err != nil {
		t.Fatal(err)
	}

	fin := r.login(t, "fin")
	mine := fin.do("GET", "/admin/desk-work", nil).Body.String()
	if !strings.Contains(mine, `href="/admin/desk-work/`+r.item+`/actions/hand_over"`) {
		t.Fatalf("Mine should offer Hand over on REQ-1:\n%s", mine)
	}
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-work/"+r.item+"/actions/hand_over/form", "tok-fin", nil)
	if schema := fmt.Sprint(out["schema"]); code != http.StatusOK || !strings.Contains(schema, "fin2 — away") || strings.Contains(schema, "Fin —") {
		t.Fatalf("hand_over form: %d %s", code, schema)
	}

	// Not a member of the item's pool: refused.
	if code, out := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.item+"/actions/hand_over", "tok-fin", map[string]any{"to": "ana"}); code != http.StatusUnprocessableEntity || out["errors"] == nil {
		t.Fatalf("hand over to another pool: %d %v", code, out)
	}
	// Through the web form.
	path := "/admin/desk-work/" + r.item + "/actions/hand_over"
	page := fin.do("GET", path, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("hand_over page: %d\n%s", page.Code, page.Body.String())
	}
	rec := fin.do("POST", path, url.Values{"_token": {fin.csrfFrom(page.Body.String())}, "to": {"fin2"}, "note": {"On leave"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("hand over: %d\n%s", rec.Code, rec.Body.String())
	}
	if got := r.agentOf(t, r.item); got != "fin2" {
		t.Fatalf("REQ-1 agent = %q, want fin2", got)
	}
	logs, _ := r.store.Logs(r.ctx, r.item)
	if l := logs[len(logs)-1]; l.Action != desk.ActionHandedOver || l.From != "fin" || l.To != "fin2" || l.Note != "On leave" {
		t.Errorf("last log = %+v", l)
	}
	// fin no longer holds it: no hand over for them.
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.item+"/actions/hand_over", "tok-fin", map[string]any{"to": "fin"}); code == http.StatusOK {
		t.Errorf("a former holder handed it over")
	}
	// Someone with no part in the pool can't reach it at all.
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.item+"/actions/reassign", "tok-ana", map[string]any{"to": "fin"}); code != http.StatusNotFound {
		t.Errorf("ana reassigning REQ-1: %d, want 404", code)
	}

	// A lead of the pool moves it back, without being in the pool.
	if code, out := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.item+"/actions/reassign", "tok-lee", map[string]any{"to": "fin", "note": "fin is back"}); code != http.StatusOK {
		t.Fatalf("lead reassign: %d %v", code, out)
	}
	if got := r.agentOf(t, r.item); got != "fin" {
		t.Fatalf("REQ-1 agent = %q, want fin", got)
	}
	logs, _ = r.store.Logs(r.ctx, r.item)
	if l := logs[len(logs)-1]; l.Action != desk.ActionReassigned || l.By != "lee" || l.To != "fin" {
		t.Errorf("last log = %+v", l)
	}
	// A member who doesn't lead can't reassign.
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.item+"/actions/reassign", "tok-fin2", map[string]any{"to": "fin2"}); code == http.StatusOK {
		t.Errorf("a member without lead rights reassigned")
	}
}

// TestTakeOnlyForPoolMembers: a lead who doesn't work the pool can open its
// waiting work but isn't offered Take, whose confirm page would only end in
// "not found"; a member of the pool gets the page.
func TestTakeOnlyForPoolMembers(t *testing.T) {
	r := newDeskRig(t)
	r.hook.mu.Lock()
	r.hook.leads = map[string][]desk.Pool{"lee": {deskFinance}}
	r.hook.mu.Unlock()
	path := "/admin/desk-work/" + r.item + "/actions/take"

	lee := r.login(t, "lee")
	if code := lee.do("GET", "/admin/desk-work/"+r.item, nil).Code; code != http.StatusOK {
		t.Fatalf("lead's view of REQ-1: %d", code)
	}
	if code := lee.do("GET", path, nil).Code; code == http.StatusOK {
		t.Errorf("a lead outside the pool gets Take's confirm page")
	}
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/desk-work/"+r.item+"/actions/take", "tok-lee", nil); code == http.StatusOK {
		t.Errorf("a lead outside the pool took REQ-1")
	}
	if got := r.agentOf(t, r.item); got != "" {
		t.Fatalf("REQ-1 agent = %q, want nobody", got)
	}

	if code := r.login(t, "fin").do("GET", path, nil).Code; code != http.StatusOK {
		t.Errorf("a pool member should get Take's confirm page: %d", code)
	}
}

// clientRowsReadable checks that each row of a client-API list carries its
// row_meta id under "id" and has text for column col, in the row or in
// row_meta display, as the Flutter client reads them.
func clientRowsReadable(t *testing.T, out map[string]any, col string) {
	t.Helper()
	rows, _ := out["data"].([]any)
	if len(rows) == 0 {
		t.Fatalf("no rows: %v", out)
	}
	meta, _ := out["row_meta"].(map[string]any)
	for _, raw := range rows {
		row := raw.(map[string]any)
		id, _ := row["id"].(string)
		m, ok := meta[id].(map[string]any)
		if id == "" || !ok {
			t.Errorf("row has no id matching row_meta (id %q): %v", id, row)
			continue
		}
		text := ""
		if d, ok := m["display"].(map[string]any); ok && d[col] != nil {
			text = fmt.Sprint(d[col])
		} else if row[col] != nil {
			text = fmt.Sprint(row[col])
		}
		if strings.TrimSpace(text) == "" {
			t.Errorf("row %s has no %s for the client: %v", id, col, row)
		}
	}
}

func TestMyWorkClientRows(t *testing.T) {
	r := newDeskRig(t)
	r.take(t, "ana", "tk1")
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-work", "tok-ana", nil)
	if code != http.StatusOK {
		t.Fatalf("list: %d %v", code, out)
	}
	clientRowsReadable(t, out, "title")
	clientRowsReadable(t, out, "kind")
}
