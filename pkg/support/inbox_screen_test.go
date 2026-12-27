package support_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/support"
)

// Each partner has its own customers' conversations, answers them, and passes
// on what it can't solve; the assistant's and other partners' stay hidden.
func TestInbox(t *testing.T) {
	ctx := context.Background()
	store := support.NewMemorySupportStore()
	svc := support.NewService(store)
	svc.SetDefaultPanel("ops")
	svc.SetParent(func(_ context.Context, t *support.Ticket) string {
		if t.TenantID == "direct" {
			return ""
		}
		return "partner:" + t.TenantID[:1]
	})
	gone, hidden := false, ""
	b, err := support.NewInbox(support.InboxConfig{Service: svc, PassTo: "ops", PassName: "Acme",
		Target:   func(ctx *filament.Context) string { return "partner:" + ctx.User().GetAuthIdentifier() },
		Allow:    func(_ context.Context, _ string, t *support.Ticket) bool { return !gone || t.TenantID != "1-a" },
		Sees:     func(_ *filament.Context, t *support.Ticket) bool { return hidden == "" || t.TenantID != hidden },
		Customer: func(_ context.Context, id string) string { return "Shop " + id }})
	if err != nil {
		t.Fatal(err)
	}
	p := filament.NewPanel("partner").Path("/p").TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
		return &filament.PanelUser{ID: token, Login: token, Name: "Agent " + token}, nil
	})
	p.Resource(b.Resource)
	p.Widgets(b.Widget())
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	do := func(user, method, path string, body map[string]any) (int, string) {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "http://example.com/p/api/resources/"+support.InboxSlug+path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+user)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	want := func(user, method, path string, body map[string]any, ok bool, words ...string) {
		t.Helper()
		code, out := do(user, method, path, body)
		if (code == 200) != ok {
			t.Fatalf("%s %s as %s: %d %s", method, path, user, code, out)
		}
		for _, w := range words {
			if no, found := strings.CutPrefix(w, "!"); found && strings.Contains(out, no) || !found && !strings.Contains(out, w) {
				t.Errorf("%s %s as %s: %q in %s", method, path, user, w, out)
			}
		}
	}
	for id, tenant := range map[string]string{"T1": "1-a", "T2": "2-b", "T3": "direct", "T4": "1-c"} {
		if err := store.CreateTicket(ctx, &support.Ticket{ID: id, TenantID: tenant, UserKey: "u", UserName: "Nimal", Subject: "About " + id}); err != nil {
			t.Fatal(err)
		}
		if id != "T4" { // still with the assistant
			if err := svc.EscalateToLive(ctx, id, "asked"); err != nil {
				t.Fatal(err)
			}
		}
	}
	want("1", "GET", "?filter_state=open", nil, true, "Shop 1-a", support.QuestionWaiting, "!Shop 1-c", "!Shop 2-b", "!direct")
	for _, id := range []string{"T2", "T3", "T4"} {
		want("1", "GET", "/"+id, nil, false)
		want("1", "POST", "/"+id+"/actions/reply", map[string]any{"message": "Hi"}, false)
		want("1", "POST", "/"+id+"/actions/pass", nil, false)
		want("1", "POST", "/"+id+"/actions/solved", nil, false)
	}
	want("1", "POST", "/T1/actions/reply", map[string]any{"message": " "}, false)
	want("1", "POST", "/T1/actions/reply", map[string]any{"message": "Is the cable in?"}, true)
	want("1", "GET", "/T1", nil, true, "Is the cable in?", "Agent 1", support.QuestionAnswered)

	want("1", "POST", "/T1/actions/pass", map[string]any{"note": "Tried the cable"}, true)
	want("1", "GET", "/T1", nil, false)
	tk, _ := store.GetTicket(ctx, "T1")
	if tk.TargetPanel != "ops" || tk.EscalatedReason != "Agent 1: Tried the cable" || strings.Contains(tk.Messages[len(tk.Messages)-1].Content, "Tried") {
		t.Errorf("passed on: %+v", tk)
	}

	want("2", "POST", "/T2/actions/solved", nil, true)
	want("2", "GET", "?filter_state=open", nil, true, "!Shop 2-b")
	want("2", "GET", "?filter_state=solved", nil, true, "Shop 2-b")

	// a customer who left takes its questions along
	if err := svc.EscalateToLive(ctx, "T4", "asked"); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateTicket(ctx, &support.Ticket{ID: "T5", TenantID: "1-a", UserKey: "u"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.EscalateToLive(ctx, "T5", "asked"); err != nil {
		t.Fatal(err)
	}
	gone = true
	want("1", "GET", "", nil, true, "Shop 1-c", "!Shop 1-a")
	want("1", "GET", "/T5", nil, false)

	// and one the signed-in user may not see is gone for them
	hidden = "1-c"
	want("1", "GET", "", nil, true, "!Shop 1-c")
	want("1", "GET", "/T4", nil, false)
	want("1", "POST", "/T4/actions/reply", map[string]any{"message": "Hi"}, false)
}
