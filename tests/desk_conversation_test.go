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
	"sync/atomic"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/desk"
	"github.com/golaravel/gofilament/pkg/filament"
	fsupport "github.com/golaravel/gofilament/pkg/support"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/guide"
	"github.com/golaravel/golaravel/pkg/support"
)

// convHook: ana, bo and dana work pool A, cy works pool B, lee leads
// pool A without working it.
type convHook struct {
	mu           sync.Mutex
	pools, leads map[string][]desk.Pool
	names        map[string]string
}

func (h *convHook) Me(ctx *filament.Context) desk.Membership {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ctx == nil || ctx.User() == nil {
		return desk.Membership{}
	}
	id := ctx.User().GetAuthIdentifier()
	return desk.Membership{Pools: slices.Clone(h.pools[id]), Leads: slices.Clone(h.leads[id])}
}

func (h *convHook) Members(_ context.Context, p desk.Pool) ([]desk.Member, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []desk.Member
	for _, id := range []string{"ana", "bo", "cy", "dana"} {
		if slices.ContainsFunc(h.pools[id], func(q desk.Pool) bool { return poolCovers(q, p) || poolCovers(p, q) }) {
			out = append(out, desk.Member{UserID: id, Name: h.names[id]})
		}
	}
	return out, nil
}

type convRig struct {
	hook   *convHook
	app    *golaravel.Engine
	d      *desk.Desk
	store  *desk.MemoryStore
	walks  *guide.MemoryStore
	ctx    context.Context
	ticket map[string]string // ticket ID -> its assignment ID
	sstore *support.MemorySupportStore
}

// newConvRig puts the support resource, extended by a desk, on a web
// panel. tk1, tk2 and tk5 are handed off to pool A, tk3 to pool B; tk4
// never reached the desk. ana holds tk1, dana (available, cap 8) holds
// tk5, tk2 waits. withGuide gives the desk a guide store; configure may
// change the desk's Config before the desk is made.
func newConvRig(t *testing.T, withGuide bool, configure ...func(*desk.Config)) *convRig {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	sstore := support.NewMemorySupportStore()
	tickets := []*support.Ticket{
		{ID: "tk1", TenantID: "t1", Subject: "Printer on fire", UserName: "Mia", Language: "en"},
		{ID: "tk2", TenantID: "t1", Subject: "Invoice is wrong", UserName: "Noah", Language: "en"},
		{ID: "tk3", TenantID: "t2", Subject: "Other tenant problem", UserName: "Oli", Language: "en"},
		{ID: "tk4", TenantID: "t1", Subject: "Still with the AI", UserName: "Pia", Language: "en"},
		{ID: "tk5", TenantID: "t1", Subject: "Dana's work", UserName: "Quin", Language: "en"},
	}
	for _, tk := range tickets {
		tk.Status, tk.Mode, tk.TargetPanel = support.StatusEscalated, support.ModeLive, "admin"
		if tk.ID == "tk4" {
			tk.Status, tk.Mode, tk.TargetPanel = support.StatusOpen, support.ModeAI, ""
		}
		if err := sstore.CreateTicket(ctx, tk); err != nil {
			t.Fatal(err)
		}
	}

	store := desk.NewMemoryStore()
	hook := &convHook{
		pools: map[string][]desk.Pool{"ana": {deskPoolA}, "bo": {deskPoolA}, "dana": {deskPoolA}, "cy": {deskPoolB}},
		leads: map[string][]desk.Pool{"lee": {deskPoolA}},
		names: map[string]string{"ana": "Ana", "bo": "Bo", "cy": "Cy", "dana": "Dana"},
	}
	cfg := desk.Config{Store: store, Hook: hook, Support: support.NewService(sstore)}
	r := &convRig{hook: hook, store: store, ctx: ctx, ticket: map[string]string{}, sstore: sstore}
	if withGuide {
		r.walks = guide.NewMemoryStore()
		cfg.Guide = r.walks
	}
	for _, c := range configure {
		c(&cfg)
	}
	d, err := desk.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r.d = d

	// Everyone away while the work arrives, so it all waits.
	for _, a := range []*desk.Agent{
		{UserID: "ana", Name: "Ana"},
		{UserID: "bo", Name: "Bo"},
		{UserID: "cy", Name: "Cy"},
		{UserID: "dana", Name: "Dana", Cap: 8},
	} {
		if err := store.SaveAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for _, tk := range tickets {
		if tk.ID == "tk4" {
			continue
		}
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
	for ticketID, agent := range map[string]string{"tk1": "ana", "tk5": "dana"} {
		if err := d.Take(ctx, agent, r.ticket[ticketID]); err != nil {
			t.Fatal(err)
		}
	}
	// Dana is available from now on, holding tk5. Saved straight to the
	// store, so nothing hands her tk2.
	if err := store.SaveAgent(ctx, &desk.Agent{UserID: "dana", Name: "Dana", Available: true, Cap: 8}); err != nil {
		t.Fatal(err)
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
	p.Resources(fsupport.NewSupportResource(fsupport.WithStore(sstore), fsupport.WithService(cfg.Support), fsupport.WithExtension(d.Extension())))
	r.app = golaravel.New()
	if err := p.Register(r.app); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *convRig) login(t *testing.T, userID string) *webClient {
	t.Helper()
	w := newWebClient(t, r.app)
	token := w.csrfFrom(w.do("GET", "/admin/login", nil).Body.String())
	rec := w.do("POST", "/admin/login", url.Values{"_token": {token}, "email": {userID + "@desk.test"}, "password": {"secret"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login %s: %d", userID, rec.Code)
	}
	return w
}

func (r *convRig) agentOf(t *testing.T, ticketID string) string {
	t.Helper()
	a, err := r.store.Assignment(r.ctx, r.ticket[ticketID])
	if err != nil {
		t.Fatal(err)
	}
	return a.AgentID
}

func (r *convRig) lastLog(t *testing.T, ticketID string) *desk.LogEntry {
	t.Helper()
	logs, err := r.store.Logs(r.ctx, r.ticket[ticketID])
	if err != nil || len(logs) == 0 {
		t.Fatalf("logs of %s: %v %v", ticketID, logs, err)
	}
	return logs[len(logs)-1]
}

// view returns the ticket's view page as userID sees it.
func (r *convRig) view(t *testing.T, w *webClient, ticketID string) string {
	t.Helper()
	rec := w.do("GET", "/admin/support-tickets/"+ticketID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("view %s: %d\n%s", ticketID, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// runAction submits a row action's web form as w.
func runAction(t *testing.T, w *webClient, ticketID, action string, form url.Values) *http.Response {
	t.Helper()
	path := "/admin/support-tickets/" + ticketID + "/actions/" + action
	page := w.do("GET", path, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("%s page for %s: %d\n%s", action, ticketID, page.Code, page.Body.String())
	}
	form.Set("_token", w.csrfFrom(page.Body.String()))
	return w.do("POST", path, form).Result()
}

// entryValue is the text shown under an infolist entry's label.
func entryValue(page, label string) (string, bool) {
	_, rest, ok := strings.Cut(page, ">"+label+"</div>")
	if !ok {
		return "", false
	}
	_, rest, _ = strings.Cut(rest, ">")
	v, _, _ := strings.Cut(rest, "</div>")
	return strings.TrimSpace(v), true
}

func TestAssignedToShown(t *testing.T) {
	r := newConvRig(t, false)
	w := r.login(t, "ana")

	page := r.view(t, w, "tk1")
	if v, ok := entryValue(page, "Assigned to"); !ok || v != "Ana" {
		t.Errorf("tk1 Assigned to = %q (shown %v), want Ana", v, ok)
	}
	for _, want := range []string{"Assignment history", "Taken by Ana", "Arrived in admin"} {
		if !strings.Contains(page, want) {
			t.Errorf("tk1 view should show %q", want)
		}
	}
	if strings.Contains(page, ">Walks</div>") {
		t.Errorf("without a guide store there is no Walks section")
	}

	if v, ok := entryValue(r.view(t, w, "tk2"), "Assigned to"); !ok || v != "Waiting" {
		t.Errorf("tk2 Assigned to = %q (shown %v), want Waiting", v, ok)
	}

	// No desk involvement: no entry, no history.
	page = r.view(t, w, "tk4")
	if _, ok := entryValue(page, "Assigned to"); ok {
		t.Errorf("tk4 never reached the desk; Assigned to should be hidden")
	}
	if strings.Contains(page, "Assignment history") {
		t.Errorf("tk4 should show no assignment history")
	}

	// Work that ended: history stays, Assigned to goes.
	if err := r.d.Close(r.ctx, desk.WorkTicket, "tk5", "resolved"); err != nil {
		t.Fatal(err)
	}
	page = r.view(t, w, "tk5")
	if _, ok := entryValue(page, "Assigned to"); ok {
		t.Errorf("tk5 is closed; Assigned to should be hidden")
	}
	if !strings.Contains(page, "Closed") {
		t.Errorf("tk5 history should show the close:\n%s", page)
	}
}

func TestHandOverByAssignee(t *testing.T) {
	r := newConvRig(t, false)

	// The form lists the pool's other members with availability and load.
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/support-tickets/tk1/actions/hand_over/form", "tok-ana", nil)
	if code != http.StatusOK {
		t.Fatalf("hand_over form: %d %v", code, out)
	}
	schema := fmt.Sprint(out["schema"])
	for _, want := range []string{"Bo — away — 0 open, no cap", "Dana — available — 1/8"} {
		if !strings.Contains(schema, want) {
			t.Errorf("hand_over options should show %q:\n%s", want, schema)
		}
	}
	if strings.Contains(schema, "Ana —") || strings.Contains(schema, "Cy —") {
		t.Errorf("options should leave out the assignee and other pools:\n%s", schema)
	}

	ana := r.login(t, "ana")
	res := runAction(t, ana, "tk1", "hand_over", url.Values{"to": {"bo"}, "note": {"Going home"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("hand over: %d", res.StatusCode)
	}
	if got := r.agentOf(t, "tk1"); got != "bo" {
		t.Fatalf("tk1 agent = %q, want bo", got)
	}
	if l := r.lastLog(t, "tk1"); l.Action != desk.ActionHandedOver || l.From != "ana" || l.To != "bo" || l.By != "ana" || l.Note != "Going home" {
		t.Errorf("last log = %+v", l)
	}
	page := r.view(t, ana, "tk1")
	if v, _ := entryValue(page, "Assigned to"); v != "Bo" {
		t.Errorf("Assigned to = %q, want Bo", v)
	}
	if !strings.Contains(page, "Handed over from Ana to Bo") || !strings.Contains(page, "Going home") {
		t.Errorf("history should show the hand-over and its note:\n%s", page)
	}

	// Someone outside the pool is not among the choices.
	code, out = relDo(t, r.app, "POST", "/admin/api/resources/support-tickets/tk1/actions/hand_over", "tok-bo", map[string]any{"to": "cy"})
	if code != http.StatusUnprocessableEntity || out["errors"] == nil {
		t.Fatalf("hand over to another pool: %d %v", code, out)
	}
	if got := r.agentOf(t, "tk1"); got != "bo" {
		t.Fatalf("tk1 agent = %q, want bo", got)
	}
}

func TestHandOverByOtherRefused(t *testing.T) {
	r := newConvRig(t, false)
	// bo works the pool, lee leads it, cy is elsewhere: none holds tk1.
	for _, who := range []string{"bo", "lee", "cy"} {
		code, out := relDo(t, r.app, "POST", "/admin/api/resources/support-tickets/tk1/actions/hand_over", "tok-"+who, map[string]any{"to": "dana"})
		if code != http.StatusUnprocessableEntity {
			t.Errorf("%s handing over tk1: %d %v, want 422", who, code, out)
		}
		if rec := r.login(t, who).do("GET", "/admin/support-tickets/tk1/actions/hand_over", nil); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s opening hand_over: %d, want 422", who, rec.Code)
		}
	}
	// Waiting work has nobody to hand it over.
	if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/support-tickets/tk2/actions/hand_over", "tok-ana", map[string]any{"to": "dana"}); code != http.StatusUnprocessableEntity {
		t.Errorf("handing over waiting tk2: %d, want 422", code)
	}
	if got := r.agentOf(t, "tk1"); got != "ana" {
		t.Fatalf("tk1 agent = %q, want ana", got)
	}
}

func TestReassignByLead(t *testing.T) {
	r := newConvRig(t, false)
	lee := r.login(t, "lee")
	res := runAction(t, lee, "tk1", "reassign", url.Values{"to": {"dana"}, "note": {"Dana knows printers"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("reassign: %d", res.StatusCode)
	}
	if got := r.agentOf(t, "tk1"); got != "dana" {
		t.Fatalf("tk1 agent = %q, want dana", got)
	}
	if l := r.lastLog(t, "tk1"); l.Action != desk.ActionReassigned || l.From != "ana" || l.To != "dana" || l.By != "lee" {
		t.Errorf("last log = %+v", l)
	}

	// Waiting work too.
	if code, out := relDo(t, r.app, "POST", "/admin/api/resources/support-tickets/tk2/actions/reassign", "tok-lee", map[string]any{"to": "bo"}); code != http.StatusOK {
		t.Fatalf("reassign waiting tk2: %d %v", code, out)
	}
	if got := r.agentOf(t, "tk2"); got != "bo" {
		t.Fatalf("tk2 agent = %q, want bo", got)
	}

	// Members who don't lead, and a lead of another pool's work, can't.
	for who, ticket := range map[string]string{"dana": "tk1", "bo": "tk2", "lee": "tk3"} {
		if code, _ := relDo(t, r.app, "POST", "/admin/api/resources/support-tickets/"+ticket+"/actions/reassign", "tok-"+who, map[string]any{"to": "ana"}); code != http.StatusUnprocessableEntity {
			t.Errorf("%s reassigning %s: %d, want 422", who, ticket, code)
		}
	}
	if got := r.agentOf(t, "tk1"); got != "dana" {
		t.Fatalf("tk1 agent = %q, want dana", got)
	}
}

// movedStore reads every assignment as moved on once moved is set: held
// by "dana" and, when closed is set too, closed. It stands in for a
// colleague acting between the action's check and its run.
type movedStore struct {
	*desk.MemoryStore
	moved, closed atomic.Bool
}

func (s *movedStore) Assignment(ctx context.Context, id string) (*desk.Assignment, error) {
	a, err := s.MemoryStore.Assignment(ctx, id)
	if err == nil && s.moved.Load() {
		a.AgentID = "dana"
		a.Open = !s.closed.Load()
	}
	return a, err
}

func TestMoveRaceShowsNotice(t *testing.T) {
	moved := &movedStore{}
	r := newConvRig(t, false, func(c *desk.Config) {
		moved.MemoryStore = c.Store.(*desk.MemoryStore)
		c.Store = moved
	})
	ana := r.login(t, "ana")
	path := "/admin/support-tickets/tk1/actions/hand_over"
	token := ana.csrfFrom(ana.do("GET", path, nil).Body.String())
	moved.moved.Store(true)
	rec := ana.do("POST", path, url.Values{"_token": {token}, "to": {"bo"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/support-tickets" {
		t.Fatalf("late hand over should go back to the list: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if list := ana.do("GET", "/admin/support-tickets", nil).Body.String(); !strings.Contains(list, "Someone else already changed this.") {
		t.Errorf("ana should see the notice:\n%s", list)
	}

	moved.closed.Store(true)
	code, out := relDo(t, r.app, "POST", "/admin/api/resources/support-tickets/tk1/actions/reassign", "tok-lee", map[string]any{"to": "bo"})
	if code != http.StatusConflict || out["message"] != "Someone else already changed this." {
		t.Fatalf("late reassign: %d %v", code, out)
	}
	moved.moved.Store(false)
	if got := r.agentOf(t, "tk1"); got != "ana" {
		t.Fatalf("tk1 agent = %q, want ana", got)
	}
}

// startWalk stores a walk with its actions and tells the desk about it
// when record is set.
func (r *convRig) startWalk(t *testing.T, w *guide.Walk, record bool, actions ...*guide.Action) {
	t.Helper()
	if err := r.walks.Start(r.ctx, w); err != nil {
		t.Fatal(err)
	}
	for i, a := range actions {
		a.ID, a.WalkID = fmt.Sprintf("%s-a%d", w.ID, i), w.ID
		a.At = w.CreatedAt.Add(time.Duration(i+1) * time.Second)
	}
	if len(actions) > 0 {
		if err := r.walks.AddActions(r.ctx, actions...); err != nil {
			t.Fatal(err)
		}
	}
	if record {
		r.d.GuideEvent(guide.WalkStartedEvent{Walk: w})
	}
}

// endWalk sets the stored walk's state.
func (r *convRig) endWalk(t *testing.T, id, state string) {
	t.Helper()
	w, err := r.walks.Walk(r.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	w.State = state
	rev := w.Rev
	w.Rev++
	if err := r.walks.Update(r.ctx, w, rev); err != nil {
		t.Fatal(err)
	}
}

func TestWalksTimeline(t *testing.T) {
	r := newConvRig(t, true)
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	r.startWalk(t, &guide.Walk{ID: "w1", TicketID: "tk1", Screen: "invoices/create", Mode: guide.ModeGuide, State: guide.StateActive, CreatedAt: at}, true,
		&guide.Action{Kind: guide.ActionStep, Do: guide.DoFill, Control: "amount", By: guide.ActorUser, Detail: "done"},
		&guide.Action{Kind: guide.ActionMode, Detail: guide.ModeDo, By: guide.ActorUser},
		&guide.Action{Kind: guide.ActionPress, Control: "save", By: guide.ActorAI},
		&guide.Action{Kind: guide.ActionEnd, Detail: guide.StateDone, By: guide.ActorAI},
	)
	r.endWalk(t, "w1", guide.StateDone)
	r.startWalk(t, &guide.Walk{ID: "w2", TicketID: "tk1", Screen: "team/invite", Mode: guide.ModeDo, State: guide.StateActive, CreatedAt: at.Add(time.Hour)}, true,
		&guide.Action{Kind: guide.ActionMismatch, Control: "email", By: guide.ActorAI, Detail: "missing"},
	)
	// Another ticket's walk never shows here.
	r.startWalk(t, &guide.Walk{ID: "w3", TicketID: "tk2", Screen: "secret/screen", Mode: guide.ModeGuide, State: guide.StateActive, CreatedAt: at}, true)

	page := r.view(t, r.login(t, "ana"), "tk1")
	_, walks, ok := strings.Cut(page, ">Walks</div>")
	if !ok {
		t.Fatalf("tk1 view should have a Walks section:\n%s", page)
	}
	walks, _, _ = strings.Cut(walks, "</ol>")
	for _, want := range []string{
		"invoices/create — guide",
		"User: fill amount (done)\nSwitched to do-it\nAI: pressed save\nEnded: done",
		"team/invite — do-it",
		"Page did not match at email (missing)\nIn progress",
	} {
		if !strings.Contains(walks, want) {
			t.Errorf("Walks should show %q:\n%s", want, walks)
		}
	}
	// Newest first.
	if strings.Index(walks, "team/invite") > strings.Index(walks, "invoices/create") {
		t.Errorf("the newer walk should come first:\n%s", walks)
	}
	if strings.Contains(walks, "secret/screen") {
		t.Errorf("another ticket's walk leaked in:\n%s", walks)
	}
}

func TestLatestWalkWithoutRecords(t *testing.T) {
	r := newConvRig(t, true)
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	// Walks run before the desk was attached: none recorded.
	r.startWalk(t, &guide.Walk{ID: "old", TicketID: "tk1", Screen: "orders/list", Mode: guide.ModeGuide, State: guide.StateActive, CreatedAt: at}, false)
	r.endWalk(t, "old", guide.StateStopped)
	r.startWalk(t, &guide.Walk{ID: "new", TicketID: "tk1", Screen: "orders/edit", Mode: guide.ModeDo, State: guide.StateActive, CreatedAt: at.Add(time.Minute)}, false,
		&guide.Action{Kind: guide.ActionStep, Do: guide.DoChoose, Control: "status", By: guide.ActorAI},
	)
	r.endWalk(t, "new", guide.StateStuck)

	w := r.login(t, "ana")
	page := r.view(t, w, "tk1")
	for _, want := range []string{"orders/edit — do-it", "AI: choose status\nEnded: stuck"} {
		if !strings.Contains(page, want) {
			t.Errorf("Walks should show the latest walk, %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "orders/list") {
		t.Errorf("only the latest walk shows without records")
	}

	// A ticket with no walks at all shows the section empty.
	page = r.view(t, w, "tk2")
	_, walks, ok := strings.Cut(page, ">Walks</div>")
	if !ok || !strings.Contains(walks[:min(len(walks), 200)], "Nothing yet") {
		t.Errorf("tk2 Walks should be empty:\n%s", page)
	}
}

// deskWebPanel is a web panel at /admin that signs in "<id>@desk.test"
// with password "secret".
func deskWebPanel() *filament.Panel {
	user := func(id string) auth.Authenticatable { return &filament.PanelUser{ID: id, Login: id} }
	return filament.NewPanel("admin").Path("/admin").Login().
		AuthValidator(func(_ *filament.Context, email, password string) (auth.Authenticatable, string, error) {
			id, ok := strings.CutSuffix(email, "@desk.test")
			if !ok || password != "secret" {
				return nil, "", errors.New("bad credentials")
			}
			return user(id), "tok-" + id, nil
		})
}

func deskLogin(t *testing.T, app *golaravel.Engine, userID string) *webClient {
	t.Helper()
	w := newWebClient(t, app)
	token := w.csrfFrom(w.do("GET", "/admin/login", nil).Body.String())
	rec := w.do("POST", "/admin/login", url.Values{"_token": {token}, "email": {userID + "@desk.test"}, "password": {"secret"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login %s: %d", userID, rec.Code)
	}
	return w
}

// TestSupportScreenEscalateReachesDesk: the support screen's own "Escalate
// to Live" button runs on the service given with WithService, so the desk
// attached to that service puts the conversation in the pool of that
// service's default panel at once (waiting: nobody there speaks English).
func TestSupportScreenEscalateReachesDesk(t *testing.T) {
	r := newConvRig(t, false, func(c *desk.Config) { c.Support.SetDefaultPanel("admin") })
	r.d.Attach()
	if res := runAction(t, r.login(t, "lee"), "tk4", "escalate_live", url.Values{}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("escalate_live: %d", res.StatusCode)
	}
	a, err := r.store.OpenFor(r.ctx, desk.WorkTicket, "tk4")
	if err != nil {
		t.Fatalf("tk4 was not assigned: %v", err)
	}
	if a.Pool != deskPoolA || a.AgentID != "" {
		t.Fatalf("tk4's assignment = %+v, want waiting in pool A", a)
	}
}

// TestSupportScreenDefaultsToTheDefaultService: without WithService the
// support screen's buttons use the default service when it keeps the
// screen's store, and a service of their own otherwise.
func TestSupportScreenDefaultsToTheDefaultService(t *testing.T) {
	prev := support.GetDefaultService()
	t.Cleanup(func() { support.SetDefaultService(prev) })
	ctx := context.Background()

	for _, tc := range []struct {
		name      string
		sameStore bool
	}{{"default service's store", true}, {"another store", false}} {
		t.Run(tc.name, func(t *testing.T) {
			sstore := support.NewMemorySupportStore()
			tk := &support.Ticket{ID: "tk-ai", TenantID: "t1", Subject: "Help", Mode: support.ModeAI, Status: support.StatusOpen}
			if err := sstore.CreateTicket(ctx, tk); err != nil {
				t.Fatal(err)
			}
			defStore := sstore
			if !tc.sameStore {
				defStore = support.NewMemorySupportStore()
			}
			svc := support.NewService(defStore)
			svc.SetDefaultPanel("admin")
			support.SetDefaultService(svc)
			var heard []string
			svc.OnEvent(func(e any) {
				if ev, ok := e.(*support.TicketEscalatedEvent); ok {
					heard = append(heard, ev.Ticket.ID+"→"+ev.TargetPanel)
				}
			})

			p := deskWebPanel()
			p.Resources(fsupport.NewSupportResource(fsupport.WithStore(sstore)))
			app := golaravel.New()
			if err := p.Register(app); err != nil {
				t.Fatal(err)
			}
			if res := runAction(t, deskLogin(t, app, "ana"), "tk-ai", "escalate_live", url.Values{}); res.StatusCode != http.StatusSeeOther {
				t.Fatalf("escalate_live: %d", res.StatusCode)
			}
			got, err := sstore.GetTicket(ctx, "tk-ai")
			if err != nil || got.Mode != support.ModeLive {
				t.Fatalf("ticket after escalate = %+v, %v", got, err)
			}
			want := []string(nil)
			if tc.sameStore {
				want = []string{"tk-ai→admin"}
			}
			if !slices.Equal(heard, want) {
				t.Fatalf("default service heard %v, want %v", heard, want)
			}
		})
	}
}
