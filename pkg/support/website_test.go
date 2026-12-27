package support_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	gsupport "github.com/hmmdlthf/golaravel/pkg/support"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/support"
)

// Each shop sees its own website's visitors, and a reply takes over from the
// assistant.
func TestWebsiteChats(t *testing.T) {
	ctx := context.Background()
	store := support.NewMemorySupportStore()
	svc := gsupport.NewVisitorService(store)
	res, err := support.NewWebsiteChats(support.WebsiteChatsConfig{Service: svc,
		Site: func(ctx *filament.Context) string {
			return strings.TrimPrefix(ctx.User().GetAuthIdentifier(), "nobody")
		},
		Show: func(ctx *filament.Context) bool {
			return ctx.User() != nil && ctx.User().GetAuthIdentifier() != "hidden"
		}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := support.NewWebsiteChats(support.WebsiteChatsConfig{Service: support.NewService(store), Site: func(*filament.Context) string { return "" }}); err == nil {
		t.Error("a service for signed-in users was taken")
	}
	p := filament.NewPanel("app").Path("/p").TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
		return &filament.PanelUser{ID: token, Login: token, Name: "Agent " + token}, nil
	})
	p.Resource(res)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	want := func(user, method, path string, body map[string]any, ok bool, words ...string) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "http://example.com/p/api/resources/"+support.WebsiteChatsSlug+path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+user)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := rec.Body.String()
		if (rec.Code == 200) != ok {
			t.Fatalf("%s %s as %s: %d %s", method, path, user, rec.Code, out)
		}
		for _, w := range words {
			if no, found := strings.CutPrefix(w, "!"); found && strings.Contains(out, no) || !found && !strings.Contains(out, w) {
				t.Errorf("%s %s as %s: %q in %s", method, path, user, w, out)
			}
		}
	}
	for id, site := range map[string]string{"T1": "tea", "T2": "tea", "T3": "cake"} {
		if err := store.CreateTicket(ctx, &support.Ticket{ID: id, TenantID: site, UserKey: "visitor:x", UserName: "Visitor", Subject: "About " + id, Mode: support.ModeAI, Status: support.StatusOpen}); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.LeaveContact(ctx, "T1", gsupport.VisitorContact{Name: "Nimal", Phone: "0771234567"}); err != nil {
		t.Fatal(err)
	}

	want("tea", "GET", "?filter_state=waiting", nil, true, "Nimal", "0771234567", support.ChatWantsContact, "!About T2", "!About T3")
	want("tea", "GET", "?filter_state=all", nil, true, "About T1", "About T2", support.ChatWithAI, "!About T3")
	want("nobody", "GET", "?filter_state=all", nil, true, "!About")
	want("hidden", "GET", "/T1", nil, false)
	for _, user := range []string{"cake", "nobody", "hidden"} {
		want(user, "GET", "/T1", nil, false)
		want(user, "POST", "/T1/actions/reply", map[string]any{"message": "Hi"}, false)
		want(user, "POST", "/T1/actions/done", nil, false)
	}

	want("tea", "POST", "/T1/actions/reply", map[string]any{"message": " "}, false)
	want("tea", "POST", "/T1/actions/reply", map[string]any{"message": "We called you"}, true)
	want("tea", "GET", "/T1", nil, true, "We called you", support.ChatWithYou)
	if tk, _ := store.GetTicket(ctx, "T1"); tk.Mode != support.ModeLive {
		t.Errorf("the assistant goes on beside a person: %+v", tk)
	}
	want("tea", "GET", "?filter_state=waiting", nil, true, "!About T1")
	want("tea", "POST", "/T1/actions/done", nil, true)
	want("tea", "GET", "/T1", nil, true, support.ChatDone)
}
