package tests

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

// An app that never says who its support staff is, as most don't.
func newPlainSupportApp(t *testing.T, id string) http.Handler {
	t.Helper()
	p := filament.NewPanel(id).Path("/desk").Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		CanAccess(func(ctx *filament.Context) bool {
			return ctx.User() != nil && ctx.User().GetAuthIdentifier() != "former"
		}).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			switch token {
			case "alice", "bob", "former":
				return &filament.PanelUser{ID: token, Login: token}, nil
			}
			return nil, fmt.Errorf("bad token")
		})
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestSupportNeedsASignedInUserWithAccess(t *testing.T) {
	app := newPlainSupportApp(t, "plain")
	fake := useSupportAI(t, &ai.Response{Text: "hi"}, &ai.Response{Text: "hi"})
	for _, who := range []string{"", "stranger", "former"} {
		for _, r := range []struct{ method, path string }{
			{"POST", "/support/message"}, {"POST", "/support/voice-feature"}, {"POST", "/support/escalate"},
			{"GET", "/support/tickets"}, {"GET", "/support/audio/TKT-1"}, {"GET", "/support/knowledge"},
		} {
			body := any(map[string]any{"content": "hello", "audio_base64": "AQID", "mime_type": "audio/webm", "ticket_id": ""})
			if r.method == "GET" {
				body = nil
			}
			if code, out, _ := supportCall(t, app, r.method, r.path, who, body); code != http.StatusUnauthorized && code != http.StatusForbidden {
				t.Errorf("%q: %s %s = %d %v", who, r.method, r.path, code, out)
			}
		}
	}
	if n := len(fake.Requests()); n != 0 {
		t.Errorf("people without access used the AI %d times", n)
	}
}

func TestPanelUsersAreNotSupportStaffByDefault(t *testing.T) {
	app := newPlainSupportApp(t, "plain")
	useSupportAI(t, &ai.Response{Text: "hi"})
	_, out, _ := supportCall(t, app, "POST", "/support/message", "alice", map[string]any{"content": "a private question"})
	id, _ := ticketOf(out)["id"].(string)
	if id == "" {
		t.Fatalf("no ticket: %v", out)
	}
	if _, out, _ := supportCall(t, app, "GET", "/support/tickets", "bob", nil); len(out["tickets"].([]any)) != 0 {
		t.Errorf("bob lists alice's conversation: %v", out)
	}
	if code, _, _ := supportCall(t, app, "POST", "/support/message", "bob", map[string]any{"content": "x", "ticket_id": id}); code != http.StatusNotFound {
		t.Errorf("bob writes in alice's conversation: %d", code)
	}
	if _, out, _ := supportCall(t, app, "GET", "/support/tickets", "alice", nil); len(out["tickets"].([]any)) == 0 {
		t.Error("alice no longer sees her own conversation")
	}
	// another panel's "alice" is somebody else
	other := newPlainSupportApp(t, "plain-shop")
	if _, out, _ := supportCall(t, other, "GET", "/support/tickets", "alice", nil); len(out["tickets"].([]any)) != 0 {
		t.Errorf("the other panel's alice lists them: %v", out)
	}
}
