package tests

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/desk"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/ai"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/requests"
	"github.com/golaravel/golaravel/pkg/support"
)

// The approvals ladder has two stages: the tenant's owner, then the super
// admin. own and own2 approve at the owner stage of t1, sup at the super
// admin stage, dev is the developer, far approves at the owner stage of
// another tenant; nobody has no Approver.
var (
	apprOwner  = requests.Stage{Name: "owner", TenantID: "t1"}
	apprSuper  = requests.Stage{Name: "super_admin"}
	apprOwnerP = desk.Pool{Kind: desk.PoolStage, Stage: "owner", TenantID: "t1"}
	apprSuperP = desk.Pool{Kind: desk.PoolStage, Stage: "super_admin"}
	apprUsers  = map[string]*requests.Approver{
		"own":  {ID: "own", Name: "Owen", Stage: "owner", TenantID: "t1"},
		"own2": {ID: "own2", Name: "Olga", Stage: "owner", TenantID: "t1"},
		"sup":  {ID: "sup", Name: "Sue", Stage: "super_admin"},
		"dev":  {ID: "dev", Name: "Dev", Developer: true},
		"far":  {ID: "far", Name: "Far", Stage: "owner", TenantID: "t2"},
	}
)

// apprHook lists each stage pool's approvers; nobody works a conversation
// pool.
type apprHook struct{}

func (apprHook) Me(*filament.Context) desk.Membership { return desk.Membership{} }

func (apprHook) Members(_ context.Context, p desk.Pool) ([]desk.Member, error) {
	var out []desk.Member
	for _, id := range []string{"own", "own2", "sup", "dev", "far"} {
		a := apprUsers[id]
		switch {
		case p.Kind != desk.PoolStage:
		case a.Developer && p.Stage == requests.StageDeveloper,
			!a.Developer && p.Stage == a.Stage && p.TenantID == a.TenantID:
			out = append(out, desk.Member{UserID: id, Name: a.Name})
		}
	}
	return out, nil
}

type apprRig struct {
	app   *golaravel.Engine
	d     *desk.Desk
	store *desk.MemoryStore
	ctx   context.Context
	chat  *support.MemorySupportStore
	qs    *requests.MemoryStore
	q     *requests.Queue
	n     int
}

// newApprRig attaches a desk with the request queue (memory stores, a fake
// AI provider, the two-stage ladder) to a web panel. own, sup and dev are
// available, so arriving work is assigned to them. tune, when given,
// changes the queue's config before the queue is built.
func newApprRig(t *testing.T, pricing bool, tune ...func(*requests.Config)) *apprRig {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	r := &apprRig{ctx: ctx, chat: support.NewMemorySupportStore(), qs: requests.NewMemoryStore(), store: desk.NewMemoryStore()}
	svc := support.NewService(r.chat)
	svc.SetProvider(ai.NewFake())
	qcfg := requests.Config{
		Store: r.qs, Support: svc,
		Pricing: requests.Pricing{Enabled: pricing},
		Ladder: func(context.Context, *support.Ticket) []requests.Stage {
			return []requests.Stage{apprOwner, apprSuper}
		},
	}
	for _, fn := range tune {
		fn(&qcfg)
	}
	q, err := requests.New(qcfg)
	if err != nil {
		t.Fatal(err)
	}
	r.q = q
	d, err := desk.New(desk.Config{
		Store: r.store, Hook: apprHook{}, Support: svc, Queue: q, QueueStore: r.qs,
		Approver: func(ctx *filament.Context) *requests.Approver {
			if ctx == nil || ctx.User() == nil {
				return nil
			}
			return apprUsers[ctx.User().GetAuthIdentifier()]
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	r.d = d
	for _, id := range []string{"own", "own2", "sup", "dev"} {
		a := &desk.Agent{UserID: id, Name: apprUsers[id].Name, Available: id != "own2"}
		if err := r.store.SaveAgent(ctx, a); err != nil {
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

// ingest records a feature request of tenant t1 and runs the queue's jobs,
// so it waits at the owner stage; it returns the item ID. recording, when
// set, is the voice recording the request came from.
func (r *apprRig) ingest(t *testing.T, summary, original string, recording *support.VoiceRecording) string {
	t.Helper()
	r.n++
	tk := &support.Ticket{
		ID: fmt.Sprintf("T%d", r.n), TenantID: "t1", PanelID: "client", UserKey: fmt.Sprintf("user-%d", r.n),
		UserName: "User", Subject: "help", Category: support.CategorySupport, Mode: support.ModeAI,
		Status: support.StatusOpen, Priority: support.PriorityNormal, Language: "en",
	}
	if err := r.chat.CreateTicket(r.ctx, tk); err != nil {
		t.Fatal(err)
	}
	in := &support.Intake{
		ID: fmt.Sprintf("IN-%d", r.n), TicketID: tk.ID, TenantID: "t1", Kind: support.IntakeFeature,
		Summary: summary, Details: "Details of " + summary, Level: "medium", Original: original,
	}
	if recording != nil {
		if err := r.chat.AddRecording(r.ctx, tk.ID, recording); err != nil {
			t.Fatal(err)
		}
		in.RecordingID = recording.ID
	}
	before := r.itemIDs(t)
	if err := r.q.Ingest(r.ctx, tk, in); err != nil {
		t.Fatal(err)
	}
	r.work(t)
	for _, id := range r.itemIDs(t) {
		if !slices.Contains(before, id) {
			return id
		}
	}
	t.Fatal("no item was queued")
	return ""
}

func (r *apprRig) itemIDs(t *testing.T) []string {
	t.Helper()
	items, err := r.qs.Items(r.ctx, requests.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	return ids
}

func (r *apprRig) work(t *testing.T) {
	t.Helper()
	if _, err := r.q.Work(r.ctx); err != nil {
		t.Fatal(err)
	}
}

func (r *apprRig) item(t *testing.T, id string) *requests.Item {
	t.Helper()
	it, err := r.qs.Item(r.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

// open is the item's open desk assignment, or nil.
func (r *apprRig) open(t *testing.T, id string) *desk.Assignment {
	t.Helper()
	a, err := r.store.OpenFor(r.ctx, desk.WorkItem, id)
	if errors.Is(err, desk.ErrNotFound) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (r *apprRig) login(t *testing.T, userID string) *webClient {
	t.Helper()
	w := newWebClient(t, r.app)
	token := w.csrfFrom(w.do("GET", "/admin/login", nil).Body.String())
	rec := w.do("POST", "/admin/login", url.Values{"_token": {token}, "email": {userID + "@desk.test"}, "password": {"secret"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login %s: %d", userID, rec.Code)
	}
	return w
}

// act runs a row action through the client API as userID.
func (r *apprRig) act(t *testing.T, userID, id, action string, body map[string]any) (int, map[string]any) {
	t.Helper()
	return relDo(t, r.app, "POST", "/admin/api/resources/desk-approvals/"+id+"/actions/"+action, "tok-"+userID, body)
}

// listIDs lists the item IDs of an API list of desk-approvals.
func (r *apprRig) listIDs(t *testing.T, userID, query string) []string {
	t.Helper()
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-approvals"+query, "tok-"+userID, nil)
	if code != http.StatusOK {
		t.Fatalf("API list for %s%s: %d %v", userID, query, code, out)
	}
	var ids []string
	for _, row := range out["data"].([]any) {
		ids = append(ids, fmt.Sprint(row.(map[string]any)["Item"].(map[string]any)["ID"]))
	}
	return ids
}

// toDeveloper approves the item at both stages and runs the jobs.
func (r *apprRig) toDeveloper(t *testing.T, id string) {
	t.Helper()
	for _, a := range []*requests.Approver{apprUsers["own"], apprUsers["sup"]} {
		if err := r.q.Approve(r.ctx, a, id); err != nil {
			t.Fatal(err)
		}
		r.work(t)
	}
}

func TestWaitingAndDecidedTabs(t *testing.T) {
	r := newApprRig(t, false)
	a := r.ingest(t, "Dark mode", "dark please", nil)
	b := r.ingest(t, "Export to CSV", "csv please", nil)
	if code, out := r.act(t, "own", a, "approve", nil); code != http.StatusOK {
		t.Fatalf("approve: %d %v", code, out)
	}

	if got := r.listIDs(t, "own", ""); !slices.Equal(got, []string{b}) {
		t.Errorf("Waiting = %v, want [%s]", got, b)
	}
	if got := r.listIDs(t, "own", "?filter_tab=decided"); !slices.Equal(got, []string{a}) {
		t.Errorf("Decided = %v, want [%s]", got, a)
	}
	// The next stage waits on what the owner approved.
	if got := r.listIDs(t, "sup", ""); !slices.Equal(got, []string{a}) {
		t.Errorf("sup Waiting = %v, want [%s]", got, a)
	}

	// The web list has the tabs; Decided shows the approved item.
	w := r.login(t, "own")
	page := w.do("GET", "/admin/desk-approvals?tab=decided", nil).Body.String()
	if !strings.Contains(page, "Dark mode") || strings.Contains(page, "Export to CSV") {
		t.Errorf("web Decided tab:\n%s", page)
	}
	for _, tab := range []string{"tab=waiting", "tab=decided"} {
		if !strings.Contains(page, tab) {
			t.Errorf("web list has no %s tab", tab)
		}
	}

	// Someone with no Approver doesn't get the screen.
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-approvals", "tok-nobody", nil); code == http.StatusOK {
		t.Errorf("nobody listed approvals")
	}
}

func TestApproveMovesOn(t *testing.T) {
	r := newApprRig(t, false)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	first := r.open(t, id)
	if first == nil || first.Pool != apprOwnerP || first.AgentID != "own" {
		t.Fatalf("owner work = %+v", first)
	}

	w := r.login(t, "own")
	path := "/admin/desk-approvals/" + id + "/actions/approve"
	token := w.csrfFrom(w.do("GET", path, nil).Body.String())
	if rec := w.do("POST", path, url.Values{"_token": {token}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("approve: %d\n%s", rec.Code, rec.Body.String())
	}
	if got, err := r.store.Assignment(r.ctx, first.ID); err != nil || got.Open {
		t.Fatalf("owner work after approval = %+v, %v; want closed", got, err)
	}
	r.work(t)
	next := r.open(t, id)
	if next == nil || next.Pool != apprSuperP || next.AgentID != "sup" || next.Step != desk.StepApprove {
		t.Fatalf("super admin work = %+v", next)
	}
	if st := r.item(t, id).Stage(); st != apprSuper {
		t.Fatalf("item waits at %+v, want %+v", st, apprSuper)
	}

	// The view page shows the assignee and the history.
	page := r.login(t, "sup").do("GET", "/admin/desk-approvals/"+id, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("view: %d\n%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	for _, want := range []string{"Dark mode", "Sue", "Approved at a stage", "dark please"} {
		if !strings.Contains(body, want) {
			t.Errorf("view should show %q:\n%s", want, body)
		}
	}
}

func TestRejectNeedsReason(t *testing.T) {
	r := newApprRig(t, false)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	code, out := r.act(t, "own", id, "reject", map[string]any{"reason": "  "})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("reject without reason: %d %v", code, out)
	}
	if errs, _ := out["errors"].(map[string]any); errs["reason"] == nil {
		t.Fatalf("no reason error: %v", out)
	}
	if st := r.item(t, id).State; st != requests.StatePending {
		t.Fatalf("state = %s, want pending", st)
	}
	if code, out := r.act(t, "own", id, "reject", map[string]any{"reason": "Out of scope"}); code != http.StatusOK {
		t.Fatalf("reject: %d %v", code, out)
	}
	it := r.item(t, id)
	if it.State != requests.StateRejected || it.RejectReason != "Out of scope" {
		t.Fatalf("item = %s %q", it.State, it.RejectReason)
	}
	if a := r.open(t, id); a != nil {
		t.Fatalf("rejected item still assigned: %+v", a)
	}
}

func TestMerge(t *testing.T) {
	r := newApprRig(t, false)
	a := r.ingest(t, "Dark mode", "dark please", nil)
	b := r.ingest(t, "Night theme", "night theme please", nil)

	// The form offers the other item waiting at the stage.
	w := r.login(t, "own")
	page := w.do("GET", "/admin/desk-approvals/"+a+"/actions/merge", nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), b) || !strings.Contains(page.Body.String(), "Night theme") {
		t.Fatalf("merge form: %d\n%s", page.Code, page.Body.String())
	}

	if code, out := r.act(t, "own", a, "merge", map[string]any{"into": b}); code != http.StatusOK {
		t.Fatalf("merge: %d %v", code, out)
	}
	if it := r.item(t, a); it.State != requests.StateMerged || it.MergedInto != b {
		t.Fatalf("merged item = %s into %q", it.State, it.MergedInto)
	}
	if got := r.listIDs(t, "own", ""); !slices.Equal(got, []string{b}) {
		t.Errorf("Waiting after merge = %v, want [%s]", got, b)
	}
	if a := r.open(t, a); a != nil {
		t.Errorf("merged item still assigned: %+v", a)
	}
	// Two askers on the item merged into.
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-approvals/"+b, "tok-own", nil)
	if code != http.StatusOK {
		t.Fatalf("find: %d %v", code, out)
	}
	data, _ := out["data"].(map[string]any)
	if data == nil {
		data = out
	}
	if v, _ := data["View"].(map[string]any); v == nil || v["Count"] != float64(2) {
		t.Errorf("askers of %s = %v", b, data["View"])
	}
}

func TestApproveConflictShowsNotice(t *testing.T) {
	r := newApprRig(t, false)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	own, own2 := r.login(t, "own"), r.login(t, "own2")
	path := "/admin/desk-approvals/" + id + "/actions/approve"
	ownToken := own.csrfFrom(own.do("GET", path, nil).Body.String())
	own2Token := own2.csrfFrom(own2.do("GET", path, nil).Body.String())

	if rec := own.do("POST", path, url.Values{"_token": {ownToken}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("own approve: %d", rec.Code)
	}
	rec := own2.do("POST", path, url.Values{"_token": {own2Token}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/desk-approvals" {
		t.Fatalf("own2's late approve should go back to the list: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if list := own2.do("GET", "/admin/desk-approvals", nil).Body.String(); !strings.Contains(list, "Someone else already decided this.") {
		t.Fatalf("own2 should see the notice:\n%s", list)
	}
	code, out := r.act(t, "own2", id, "approve", nil)
	if code != http.StatusConflict || out["message"] != "Someone else already decided this." {
		t.Fatalf("API late approve: %d %v", code, out)
	}

	// Decided once: one owner row in the history, and the item waits at
	// the next stage, not past it.
	hist, err := r.qs.History(r.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, h := range hist {
		if h.Stage == apprOwner {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("owner decisions = %d, want 1: %+v", n, hist)
	}
	if st := r.item(t, id).Stage(); st != apprSuper {
		t.Fatalf("item waits at %+v, want %+v", st, apprSuper)
	}
}

func TestRecordingPlays(t *testing.T) {
	r := newApprRig(t, false)
	audio := []byte("RIFF-voice")
	id := r.ingest(t, "Dark mode", "ඳුරු මාදිලිය", &support.VoiceRecording{ID: "REC-1", MimeType: "audio/webm", AudioData: audio})
	plain := r.ingest(t, "Export to CSV", "csv please", nil)

	w := r.login(t, "own")
	page := w.do("GET", "/admin/desk-approvals/"+id, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("view: %d\n%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	want := "data:audio/webm;base64," + base64.StdEncoding.EncodeToString(audio)
	if !strings.Contains(body, "<audio") || !strings.Contains(body, want) {
		t.Errorf("view should play the recording %q:\n%s", want, body)
	}
	if !strings.Contains(body, "ඳුරු මාදිලිය") {
		t.Errorf("view should show the original words")
	}
	// No player on the list, nor for a request without a recording.
	if list := w.do("GET", "/admin/desk-approvals", nil).Body.String(); strings.Contains(list, "<audio") {
		t.Errorf("the list should not play recordings")
	}
	if other := w.do("GET", "/admin/desk-approvals/"+plain, nil).Body.String(); strings.Contains(other, "<audio") {
		t.Errorf("a request without a recording shows a player")
	}
}

func TestQuoteAndPassOn(t *testing.T) {
	r := newApprRig(t, true)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	r.toDeveloper(t, id)

	// Only the developer may quote.
	if code, out := r.act(t, "sup", id, "quote", map[string]any{"amount": "50"}); code == http.StatusOK {
		t.Fatalf("sup quoted: %d %v", code, out)
	}
	if code, out := r.act(t, "dev", id, "quote", map[string]any{"amount": "50", "free": false}); code != http.StatusOK {
		t.Fatalf("quote: %d %v", code, out)
	}
	if it := r.item(t, id); it.State != requests.StateQuoted || it.Quote == nil || *it.Quote != 5000 {
		t.Fatalf("item after quote = %s %v", it.State, it.Quote)
	}

	// The price waits at the top stage first.
	if got := r.listIDs(t, "sup", "?filter_tab=price"); !slices.Equal(got, []string{id}) {
		t.Fatalf("sup Price = %v, want [%s]", got, id)
	}
	if a := r.open(t, id); a == nil || a.Step != desk.StepPrice || a.AgentID != "sup" {
		t.Fatalf("price work = %+v", a)
	}
	w := r.login(t, "sup")
	form := w.do("GET", "/admin/desk-approvals/"+id+"/actions/pass_on", nil)
	if form.Code != http.StatusOK || !strings.Contains(form.Body.String(), "Price from above: 50.00") {
		t.Fatalf("pass_on form: %d\n%s", form.Code, form.Body.String())
	}
	if code, out := r.act(t, "sup", id, "pass_on", map[string]any{"price": "60"}); code != http.StatusOK {
		t.Fatalf("pass_on: %d %v", code, out)
	}
	// That pass fires no event; the desk moved the price work anyway.
	if a := r.open(t, id); a == nil || a.Step != desk.StepPrice || a.Pool != apprOwnerP || a.AgentID != "own" {
		t.Fatalf("price work after the pass = %+v", a)
	}
	if got := r.listIDs(t, "sup", "?filter_tab=price"); len(got) != 0 {
		t.Errorf("sup Price after deciding = %v", got)
	}

	// The owner sees the passed price and pays it.
	if got := r.listIDs(t, "own", "?filter_tab=price"); !slices.Equal(got, []string{id}) {
		t.Fatalf("own Price = %v, want [%s]", got, id)
	}
	if form := r.login(t, "own").do("GET", "/admin/desk-approvals/"+id+"/actions/pass_on", nil); !strings.Contains(form.Body.String(), "Price from above: 60.00") {
		t.Fatalf("owner's pass_on form:\n%s", form.Body.String())
	}
	if code, out := r.act(t, "own", id, "pay", nil); code != http.StatusOK {
		t.Fatalf("pay: %d %v", code, out)
	}
	if a := r.open(t, id); a != nil && a.Step == desk.StepPrice {
		t.Fatalf("price work still open after the last stage paid: %+v", a)
	}
	if code, out := r.act(t, "own", id, "pay", nil); code == http.StatusOK {
		t.Fatalf("paid twice: %d %v", code, out)
	}
}

func TestPassOnBelowFloor(t *testing.T) {
	r := newApprRig(t, true)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	r.toDeveloper(t, id)
	if err := r.q.SetQuote(r.ctx, apprUsers["dev"], id, 5000, false); err != nil {
		t.Fatal(err)
	}
	code, out := r.act(t, "sup", id, "pass_on", map[string]any{"price": "40"})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("pass below the floor: %d %v", code, out)
	}
	if errs, _ := out["errors"].(map[string]any); errs["price"] != "Can't be lower than the price from above." {
		t.Fatalf("price error = %v", out)
	}
	if a := r.open(t, id); a == nil || a.Pool != apprSuperP {
		t.Fatalf("price work moved: %+v", a)
	}
	// The web form says so too.
	w := r.login(t, "sup")
	path := "/admin/desk-approvals/" + id + "/actions/pass_on"
	token := w.csrfFrom(w.do("GET", path, nil).Body.String())
	rec := w.do("POST", path, url.Values{"_token": {token}, "price": {"40"}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Can&#39;t be lower than the price from above.") {
		t.Fatalf("web pass below the floor: %d\n%s", rec.Code, rec.Body.String())
	}
}

func TestPricingOffHidesPriceTab(t *testing.T) {
	off := newApprRig(t, false)
	if page := off.login(t, "own").do("GET", "/admin/desk-approvals", nil).Body.String(); strings.Contains(page, "tab=price") {
		t.Errorf("pricing off shows the Price tab")
	}
	on := newApprRig(t, true)
	if page := on.login(t, "own").do("GET", "/admin/desk-approvals", nil).Body.String(); !strings.Contains(page, "tab=price") {
		t.Errorf("pricing on has no Price tab")
	}
	// Pricing off: no quote action for the developer.
	id := off.ingest(t, "Dark mode", "dark please", nil)
	off.toDeveloper(t, id)
	if code, out := off.act(t, "dev", id, "quote", map[string]any{"amount": "50"}); code != http.StatusUnprocessableEntity {
		t.Errorf("quote with pricing off: %d %v", code, out)
	}
}

func TestOtherStageNotFound(t *testing.T) {
	r := newApprRig(t, false)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	for _, path := range []string{"/admin/api/resources/desk-approvals/" + id, "/admin/api/resources/desk-approvals/REQ-unknown"} {
		if code, out := relDo(t, r.app, "GET", path, "tok-far", nil); code != http.StatusNotFound {
			t.Errorf("far GET %s: %d %v", path, code, out)
		}
	}
	// Not yet at the super admin stage either.
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-approvals/"+id, "tok-sup", nil); code != http.StatusNotFound {
		t.Errorf("sup opened an item still at the owner: %d", code)
	}
	if code, out := r.act(t, "far", id, "approve", nil); code != http.StatusNotFound {
		t.Errorf("far approve: %d %v", code, out)
	}
	if rec := r.login(t, "far").do("GET", "/admin/desk-approvals/"+id, nil); rec.Code != http.StatusNotFound {
		t.Errorf("far web view: %d", rec.Code)
	}
	if got := r.listIDs(t, "far", ""); len(got) != 0 {
		t.Errorf("far Waiting = %v", got)
	}
	if st := r.item(t, id).State; st != requests.StatePending {
		t.Fatalf("state = %s, want pending", st)
	}
}

func TestQuoteFree(t *testing.T) {
	r := newApprRig(t, true)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	r.toDeveloper(t, id)

	// Free with an amount: the amount is refused, not dropped.
	code, out := r.act(t, "dev", id, "quote", map[string]any{"amount": "50", "free": true})
	if errs, _ := out["errors"].(map[string]any); code != http.StatusUnprocessableEntity || errs["amount"] != "Leave the amount empty for a free feature." {
		t.Fatalf("free with an amount: %d %v", code, out)
	}
	// Not free and no amount: the amount is asked for.
	code, out = r.act(t, "dev", id, "quote", map[string]any{"amount": "", "free": false})
	if errs, _ := out["errors"].(map[string]any); code != http.StatusUnprocessableEntity || errs["amount"] != "Enter an amount above zero, like 500 or 12.50." {
		t.Fatalf("no amount, not free: %d %v", code, out)
	}
	if st := r.item(t, id).State; st != requests.StateWithDeveloper {
		t.Fatalf("state after refused quotes = %s", st)
	}
	// Free, amount empty: accepted with no quote.
	if code, out := r.act(t, "dev", id, "quote", map[string]any{"free": true}); code != http.StatusOK {
		t.Fatalf("free quote: %d %v", code, out)
	}
	if it := r.item(t, id); it.State != requests.StateAccepted || it.Quote != nil {
		t.Fatalf("item after free quote = %s %v", it.State, it.Quote)
	}
}

func TestDeclinePrice(t *testing.T) {
	r := newApprRig(t, true)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	r.toDeveloper(t, id)
	if err := r.q.SetQuote(r.ctx, apprUsers["dev"], id, 5000, false); err != nil {
		t.Fatal(err)
	}
	if code, out := r.act(t, "sup", id, "decline", nil); code != http.StatusOK {
		t.Fatalf("decline: %d %v", code, out)
	}
	decs, err := r.qs.Decisions(r.ctx, id)
	if err != nil || len(decs) != 1 || decs[0].Choice != "decline" || decs[0].Stage != apprSuper {
		t.Fatalf("decisions = %+v, %v", decs, err)
	}
	if a := r.open(t, id); a != nil && a.Step == desk.StepPrice {
		t.Fatalf("price work still open after the decline: %+v", a)
	}
	if got := r.listIDs(t, "sup", "?filter_tab=price"); len(got) != 0 {
		t.Errorf("sup Price after declining = %v", got)
	}
	// Deciding again is not possible.
	if code, out := r.act(t, "sup", id, "decline", nil); code == http.StatusOK {
		t.Fatalf("declined twice: %d %v", code, out)
	}
}
