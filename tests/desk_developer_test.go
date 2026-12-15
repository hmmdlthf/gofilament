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
	"time"

	"github.com/golaravel/golaravel/pkg/requests"

	"github.com/golaravel/gofilament/pkg/desk"
)

// devAct runs a desk-developer row action through the client API as userID.
func (r *apprRig) devAct(t *testing.T, userID, id, action string, body map[string]any) (int, map[string]any) {
	t.Helper()
	return relDo(t, r.app, "POST", "/admin/api/resources/desk-developer/"+id+"/actions/"+action, "tok-"+userID, body)
}

// devList lists the record IDs (item or failed send) of an API list of
// desk-developer.
func (r *apprRig) devList(t *testing.T, userID, query string) []string {
	t.Helper()
	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-developer"+query, "tok-"+userID, nil)
	if code != http.StatusOK {
		t.Fatalf("API list for %s%s: %d %v", userID, query, code, out)
	}
	var ids []string
	for _, row := range out["data"].([]any) {
		m := row.(map[string]any)
		if j, _ := m["Job"].(map[string]any); j != nil {
			ids = append(ids, fmt.Sprint(j["ID"]))
			continue
		}
		ids = append(ids, fmt.Sprint(m["Item"].(map[string]any)["ID"]))
	}
	return ids
}

// devWork is the item's open developer-stage assignment, or nil.
func (r *apprRig) devWork(t *testing.T, id string) *desk.Assignment {
	t.Helper()
	a := r.open(t, id)
	if a == nil || a.Step != desk.StepDeveloper {
		return nil
	}
	return a
}

func TestDeveloperActions(t *testing.T) {
	r := newApprRig(t, false)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	other := r.ingest(t, "Export to CSV", "csv please", nil)
	r.toDeveloper(t, id)
	if a := r.devWork(t, id); a == nil || a.AgentID != "dev" {
		t.Fatalf("developer work = %+v", r.open(t, id))
	}

	// With the developer is the default tab; an item still at a stage isn't there.
	if got := r.devList(t, "dev", ""); !slices.Equal(got, []string{id}) {
		t.Fatalf("With the developer = %v, want [%s]", got, id)
	}
	// My work's link opens the item.
	w := r.login(t, "dev")
	if page := w.do("GET", "/admin/desk-developer/"+id, nil); page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Dark mode") {
		t.Fatalf("view: %d\n%s", page.Code, page.Body.String())
	}
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-developer/"+other, "tok-dev", nil); code != http.StatusNotFound {
		t.Errorf("dev opened an item still at a stage: %d", code)
	}
	page := w.do("GET", "/admin/desk-developer", nil).Body.String()
	for _, tab := range []string{"tab=with_developer", "tab=accepted", "tab=quoted", "tab=done", "tab=rejected", "tab=failed", "Failed sends"} {
		if !strings.Contains(page, tab) {
			t.Errorf("web list has no %s tab", tab)
		}
	}

	// Accept, through the web form.
	path := "/admin/desk-developer/" + id + "/actions/accept"
	token := w.csrfFrom(w.do("GET", path, nil).Body.String())
	if rec := w.do("POST", path, url.Values{"_token": {token}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("accept: %d\n%s", rec.Code, rec.Body.String())
	}
	if st := r.item(t, id).State; st != requests.StateAccepted {
		t.Fatalf("state after accept = %s", st)
	}
	if got := r.devList(t, "dev", "?filter_tab=accepted"); !slices.Equal(got, []string{id}) {
		t.Errorf("Accepted = %v, want [%s]", got, id)
	}
	if a := r.devWork(t, id); a == nil || a.AgentID != "dev" {
		t.Errorf("developer work after accept = %+v", r.open(t, id))
	}
	// Accepting twice: the notice, not an error.
	if code, out := r.devAct(t, "dev", id, "accept", nil); code != http.StatusConflict || out["message"] != "Someone else already decided this." {
		t.Errorf("accept twice: %d %v", code, out)
	}

	// Done ends the developer work.
	if code, out := r.devAct(t, "dev", id, "done", nil); code != http.StatusOK {
		t.Fatalf("done: %d %v", code, out)
	}
	if st := r.item(t, id).State; st != requests.StateDone {
		t.Fatalf("state after done = %s", st)
	}
	if got := r.devList(t, "dev", "?filter_tab=done"); !slices.Equal(got, []string{id}) {
		t.Errorf("Done = %v, want [%s]", got, id)
	}
	if a := r.open(t, id); a != nil {
		t.Errorf("work still open after done: %+v", a)
	}

	// Reopen brings it back to the developer.
	if code, out := r.devAct(t, "dev", id, "reopen", nil); code != http.StatusOK {
		t.Fatalf("reopen: %d %v", code, out)
	}
	if st := r.item(t, id).State; st != requests.StateWithDeveloper {
		t.Fatalf("state after reopen = %s", st)
	}
	if a := r.devWork(t, id); a == nil || a.AgentID != "dev" {
		t.Errorf("developer work after reopen = %+v", r.open(t, id))
	}

	// Reject needs a reason.
	code, out := r.devAct(t, "dev", id, "reject", map[string]any{"reason": " "})
	if errs, _ := out["errors"].(map[string]any); code != http.StatusUnprocessableEntity || errs["reason"] == nil {
		t.Fatalf("reject without reason: %d %v", code, out)
	}
	if code, out := r.devAct(t, "dev", id, "reject", map[string]any{"reason": "Not for this app"}); code != http.StatusOK {
		t.Fatalf("reject: %d %v", code, out)
	}
	if it := r.item(t, id); it.State != requests.StateRejected || it.RejectReason != "Not for this app" {
		t.Fatalf("item after reject = %s %q", it.State, it.RejectReason)
	}
	if got := r.devList(t, "dev", "?filter_tab=rejected"); !slices.Equal(got, []string{id}) {
		t.Errorf("Rejected = %v, want [%s]", got, id)
	}
	if a := r.open(t, id); a != nil {
		t.Errorf("work still open after reject: %+v", a)
	}

	// Not the developer: no screen, no item, no action.
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-developer", "tok-sup", nil); code == http.StatusOK {
		t.Errorf("sup listed the developer screen")
	}
	if code, out := r.devAct(t, "sup", id, "reopen", nil); code == http.StatusOK {
		t.Errorf("sup reopened: %d %v", code, out)
	}
	if st := r.item(t, id).State; st != requests.StateRejected {
		t.Fatalf("state after sup's reopen = %s", st)
	}
}

// stubTracker is a tracker that is never reached: with any tracker set the
// tracker decides the developer step.
type stubTracker struct{}

var errStubTracker = errors.New("stub tracker")

func (stubTracker) Find(context.Context, string, time.Time) (*requests.Issue, error) {
	return nil, errStubTracker
}
func (stubTracker) Create(context.Context, requests.NewIssue) (*requests.Issue, error) {
	return nil, errStubTracker
}
func (stubTracker) Get(context.Context, int) (*requests.Issue, error) { return nil, errStubTracker }
func (stubTracker) Update(context.Context, int, string) error         { return errStubTracker }
func (stubTracker) AddLabel(context.Context, int, string) error       { return errStubTracker }
func (stubTracker) Comment(context.Context, int, string) error        { return errStubTracker }
func (stubTracker) Close(context.Context, int, string) error          { return errStubTracker }

func TestDeveloperHiddenWithTracker(t *testing.T) {
	r := newApprRig(t, false, func(c *requests.Config) { c.Tracker = stubTracker{} })
	if code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-developer", "tok-dev", nil); code == http.StatusOK {
		t.Fatalf("dev listed the developer screen with a tracker: %v", out)
	}
	if page := r.login(t, "dev").do("GET", "/admin/desk-developer", nil); page.Code == http.StatusOK {
		t.Errorf("web developer screen with a tracker: %d", page.Code)
	}
	// Without a tracker it is there.
	plain := newApprRig(t, false)
	if code, out := relDo(t, plain.app, "GET", "/admin/api/resources/desk-developer", "tok-dev", nil); code != http.StatusOK {
		t.Fatalf("dev without a tracker: %d %v", code, out)
	}
}

// park puts a job for item id in the queue's outbox and fails it for good.
func (r *apprRig) park(t *testing.T, jobID, itemID string) {
	t.Helper()
	now := time.Now()
	if err := r.qs.Tx(r.ctx, func(tx requests.Tx) error {
		return tx.Enqueue(r.ctx, &requests.Job{ID: jobID, ItemID: itemID, Kind: requests.JobNotify, Payload: "{}", RunAt: now.Add(-time.Minute)})
	}); err != nil {
		t.Fatal(err)
	}
	j, err := r.qs.ClaimJob(r.ctx, "test", time.Minute, now)
	if err != nil || j == nil || j.ID != jobID {
		t.Fatalf("claim %s: %+v, %v", jobID, j, err)
	}
	if err := r.qs.FailJob(r.ctx, jobID, "test", "ticket store down", now, true); err != nil {
		t.Fatal(err)
	}
}

func TestRetryFailedSend(t *testing.T) {
	r := newApprRig(t, false)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	r.toDeveloper(t, id)
	r.park(t, "JOB-failed-1", id)

	if got := r.devList(t, "dev", "?filter_tab=failed"); !slices.Equal(got, []string{"JOB-failed-1"}) {
		t.Fatalf("Failed sends = %v", got)
	}
	page := r.login(t, "dev").do("GET", "/admin/desk-developer?tab=failed", nil).Body.String()
	for _, want := range []string{"Dark mode", "ticket store down"} {
		if !strings.Contains(page, want) {
			t.Errorf("Failed sends tab should show %q:\n%s", want, page)
		}
	}

	// Only the developer may retry.
	if code, out := r.devAct(t, "sup", "JOB-failed-1", "retry", nil); code == http.StatusOK {
		t.Fatalf("sup retried: %d %v", code, out)
	}
	if code, out := r.devAct(t, "dev", "JOB-failed-1", "retry", nil); code != http.StatusOK {
		t.Fatalf("retry: %d %v", code, out)
	}
	if parked, err := r.qs.ParkedJobs(r.ctx); err != nil || len(parked) != 0 {
		t.Fatalf("parked after retry = %v, %v", parked, err)
	}
	if got := r.devList(t, "dev", "?filter_tab=failed"); len(got) != 0 {
		t.Errorf("Failed sends after retry = %v", got)
	}
	// Back in the queue: the worker runs it again.
	j, err := r.qs.ClaimJob(r.ctx, "test", time.Minute, time.Now().Add(time.Second))
	if err != nil || j == nil || j.ID != "JOB-failed-1" || j.Tries != 0 {
		t.Fatalf("retried job = %+v, %v", j, err)
	}
	// It is no longer a failed send.
	if code, out := r.devAct(t, "dev", "JOB-failed-1", "retry", nil); code != http.StatusNotFound {
		t.Errorf("retry of a job not parked: %d %v", code, out)
	}
}

func TestBoundariesEdit(t *testing.T) {
	r := newApprRig(t, false)
	if err := r.q.SetBoundaries(r.ctx, apprUsers["dev"], &requests.Boundaries{Allowed: []string{"Reports"}, Notes: "Be kind"}); err != nil {
		t.Fatal(err)
	}

	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-boundaries", "tok-dev", nil)
	if code != http.StatusOK {
		t.Fatalf("list: %d %v", code, out)
	}
	rows, _ := out["data"].([]any)
	if len(rows) != 1 {
		t.Fatalf("boundaries rows = %v", out["data"])
	}
	if row := rows[0].(map[string]any); row["Level"] != requests.StageDeveloper || row["Allowed"] != "Reports" || row["Notes"] != "Be kind" {
		t.Fatalf("boundaries row = %v", row)
	}

	// The edit page shows what is saved.
	w := r.login(t, "dev")
	edit := w.do("GET", "/admin/desk-boundaries/developer/edit", nil)
	if edit.Code != http.StatusOK || !strings.Contains(edit.Body.String(), "Reports") || !strings.Contains(edit.Body.String(), "Be kind") {
		t.Fatalf("edit page: %d\n%s", edit.Code, edit.Body.String())
	}
	if !strings.Contains(edit.Body.String(), "What the app turns away, one rule per line.") {
		t.Errorf("edit page should show the fields' hints")
	}

	code, out = relDo(t, r.app, "PUT", "/admin/api/resources/desk-boundaries/developer", "tok-dev", map[string]any{
		"allowed": "Reports\n  Exports  \n\n", "refused": "Games\nCrypto", "notes": " Ask first ",
	})
	if code != http.StatusOK {
		t.Fatalf("update: %d %v", code, out)
	}
	b, err := r.qs.Boundaries(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.Allowed, []string{"Reports", "Exports"}) || !slices.Equal(b.Refused, []string{"Games", "Crypto"}) || b.Notes != "Ask first" {
		t.Fatalf("saved boundaries = %+v", b)
	}

	// The web edit form saves too.
	rec := w.do("POST", "/admin/desk-boundaries/developer/edit", url.Values{"allowed": {"Dashboards"}, "refused": {""}, "notes": {""}})
	if rec.Code != http.StatusSeeOther && rec.Code != http.StatusFound {
		t.Fatalf("web update: %d\n%s", rec.Code, rec.Body.String())
	}
	if b, _ := r.qs.Boundaries(r.ctx); !slices.Equal(b.Allowed, []string{"Dashboards"}) || len(b.Refused) != 0 {
		t.Fatalf("boundaries after the web edit = %+v", b)
	}
}

func TestRefusalsList(t *testing.T) {
	r := newApprRig(t, false)
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if err := r.qs.Tx(r.ctx, func(tx requests.Tx) error {
		for i := 1; i <= 5; i++ {
			if err := tx.InsertRefusal(r.ctx, &requests.Refusal{
				IntakeID: fmt.Sprintf("IN-r%d", i), TicketID: fmt.Sprintf("T-r%d", i), TenantID: "t1",
				Summary: fmt.Sprintf("Refused %d", i), Reason: "Games are out", CreatedAt: base.Add(time.Duration(i) * time.Hour),
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	list := func(query string) ([]string, float64) {
		t.Helper()
		code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-refusals"+query, "tok-dev", nil)
		if code != http.StatusOK {
			t.Fatalf("list%s: %d %v", query, code, out)
		}
		var got []string
		for _, row := range out["data"].([]any) {
			got = append(got, fmt.Sprint(row.(map[string]any)["Summary"]))
		}
		total, _ := out["total"].(float64)
		return got, total
	}
	// Newest first, two a page; each page is read from the store with
	// its limit and offset.
	got, total := list("?per_page=2&page=1")
	if !slices.Equal(got, []string{"Refused 5", "Refused 4"}) || total <= 2 {
		t.Errorf("page 1 = %v (total %v)", got, total)
	}
	got, total = list("?per_page=2&page=2")
	if !slices.Equal(got, []string{"Refused 3", "Refused 2"}) || total <= 4 {
		t.Errorf("page 2 = %v (total %v)", got, total)
	}
	got, total = list("?per_page=2&page=3")
	if !slices.Equal(got, []string{"Refused 1"}) || total != 5 {
		t.Errorf("page 3 = %v (total %v)", got, total)
	}

	page := r.login(t, "dev").do("GET", "/admin/desk-refusals", nil).Body.String()
	for _, want := range []string{"Refused 5", "Games are out"} {
		if !strings.Contains(page, want) {
			t.Errorf("web refusals should show %q", want)
		}
	}
}

func TestBoundariesRefusedForOthers(t *testing.T) {
	r := newApprRig(t, false)
	if err := r.q.SetBoundaries(r.ctx, apprUsers["dev"], &requests.Boundaries{Allowed: []string{"Reports"}}); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"sup", "own", "nobody"} {
		for _, path := range []string{"/admin/api/resources/desk-boundaries", "/admin/api/resources/desk-refusals"} {
			if code, out := relDo(t, r.app, "GET", path, "tok-"+user, nil); code == http.StatusOK {
				t.Errorf("%s listed %s: %v", user, path, out)
			}
		}
		if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-boundaries/developer", "tok-"+user, nil); code == http.StatusOK {
			t.Errorf("%s opened the boundaries", user)
		}
		if code, out := relDo(t, r.app, "PUT", "/admin/api/resources/desk-boundaries/developer", "tok-"+user, map[string]any{"allowed": "Anything"}); code == http.StatusOK {
			t.Errorf("%s saved the boundaries: %v", user, out)
		}
	}
	if b, _ := r.qs.Boundaries(r.ctx); !slices.Equal(b.Allowed, []string{"Reports"}) {
		t.Fatalf("boundaries changed by others: %+v", b)
	}
	// An unknown record is not found, for the developer too.
	if code, _ := relDo(t, r.app, "GET", "/admin/api/resources/desk-boundaries/owner", "tok-dev", nil); code != http.StatusNotFound {
		t.Errorf("dev opened boundaries record owner: %d", code)
	}
}

// TestDeveloperQuotes: with pricing on and no tracker, the developer
// quotes from their own screen (their Approvals tabs are always empty).
func TestDeveloperQuotes(t *testing.T) {
	r := newApprRig(t, true)
	id := r.ingest(t, "Dark mode", "dark please", nil)
	r.toDeveloper(t, id)

	w := r.login(t, "dev")
	link := `href="/admin/desk-developer/` + id + `/actions/quote"`
	if list := w.do("GET", "/admin/desk-developer", nil).Body.String(); !strings.Contains(list, link) {
		t.Fatalf("the developer list should offer Quote (%s):\n%s", link, list)
	}
	path := "/admin/desk-developer/" + id + "/actions/quote"
	page := w.do("GET", path, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("quote page: %d\n%s", page.Code, page.Body.String())
	}
	rec := w.do("POST", path, url.Values{"_token": {w.csrfFrom(page.Body.String())}, "amount": {"50"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("quote: %d\n%s", rec.Code, rec.Body.String())
	}
	if it := r.item(t, id); it.State != requests.StateQuoted || it.Quote == nil || *it.Quote != 5000 {
		t.Fatalf("item after quote = %s %v", it.State, it.Quote)
	}
	if a := r.open(t, id); a == nil || a.Step != desk.StepPrice {
		t.Fatalf("after the quote the price work should wait at a stage: %+v", a)
	}

	// Pricing off: no Quote on the developer screen.
	off := newApprRig(t, false)
	other := off.ingest(t, "Dark mode", "dark please", nil)
	off.toDeveloper(t, other)
	if list := off.login(t, "dev").do("GET", "/admin/desk-developer", nil).Body.String(); strings.Contains(list, "/actions/quote") {
		t.Errorf("Quote shown with pricing off")
	}
}
