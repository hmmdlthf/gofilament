package tests

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/support"
	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func newSupportApp(t *testing.T) http.Handler {
	t.Helper()
	p := filament.NewPanel("desk").Path("/desk").Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			switch token {
			case "alice", "bob", "staff":
				return &filament.PanelUser{ID: token, Login: token}, nil
			}
			return nil, fmt.Errorf("bad token")
		}).
		SupportStaff(func(ctx *filament.Context) bool {
			return ctx.User() != nil && ctx.User().GetAuthIdentifier() == "staff"
		})
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

// heardSpeech is a speech processor that always hears the same sentence.
type heardSpeech string

func (h heardSpeech) ProcessVoice(_ context.Context, _ []byte, _ string, hintLang string) (string, string, string, error) {
	return string(h), "", hintLang, nil
}

// useSupportAI gives the panel's chat routes a provider and a speech
// processor for one test. The routes use the process-wide default service,
// which other tests in this package share, so the test gets a service of its
// own (on the same default store the routes read from) and the previous one
// is put back afterwards.
func useSupportAI(t *testing.T, replies ...*ai.Response) *ai.Fake {
	t.Helper()
	prev := support.GetDefaultService()
	fake := ai.NewFake(replies...)
	svc := support.NewService(support.GetDefaultStore())
	support.SetDefaultService(svc)
	t.Cleanup(func() { support.SetDefaultService(prev) })
	// Configured the way an application does it: through the resource options.
	support.NewSupportResource(
		support.WithProvider(fake),
		support.WithSpeechProcessor(heardSpeech("please add a dark mode")),
	)
	return fake
}

func supportCall(t *testing.T, app http.Handler, method, path, token string, body any) (int, map[string]any, http.Header) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, "http://example.com/desk/api"+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Header()
}

func ticketOf(m map[string]any) map[string]any { t, _ := m["ticket"].(map[string]any); return t }

func TestSupportTicketsBelongToTheirOwner(t *testing.T) {
	app := newSupportApp(t)

	// The identity fields of the body are ignored; the ID is server-made.
	code, out, _ := supportCall(t, app, "POST", "/support/message", "bob", map[string]any{
		"content": "hello", "user_id": "alice", "user_email": "alice@example.com", "tenant_id": "acme",
	})
	bobs := ticketOf(out)
	if code != 200 || bobs["user_key"] != "desk:bob" || bobs["tenant_id"] != nil && bobs["tenant_id"] != "" {
		t.Fatalf("a ticket must not take the claimed identity: %d %v", code, bobs)
	}
	if id, _ := bobs["id"].(string); len(id) != len("TKT-")+32 {
		t.Fatalf("ticket IDs must carry 128 bits of randomness: %q", id)
	}

	// Clients cannot open a ticket under an ID of their choosing.
	if code, _, _ := supportCall(t, app, "POST", "/support/message", "bob", map[string]any{"content": "x", "ticket_id": "TKT-deadbeef"}); code != 404 {
		t.Fatalf("made-up ticket ID: %d", code)
	}

	_, out, _ = supportCall(t, app, "POST", "/support/message", "alice", map[string]any{"content": "my invoice is wrong"})
	aliceID := ticketOf(out)["id"].(string)

	for _, tc := range []struct {
		who  string
		want int
	}{{"bob", 404}, {"", 401}, {"alice", 200}, {"staff", 200}} {
		code, out, _ := supportCall(t, app, "POST", "/support/message", tc.who, map[string]any{"content": "ping", "ticket_id": aliceID})
		if code != tc.want {
			t.Errorf("%q posting to alice's ticket: %d, want %d", tc.who, code, tc.want)
		}
		if tc.want != 200 && ticketOf(out) != nil {
			t.Errorf("%q received alice's ticket", tc.who)
		}
	}

	// Escalation: only visible tickets; super admin only by staff.
	if code, _, _ := supportCall(t, app, "POST", "/support/escalate", "bob", map[string]any{"ticket_id": aliceID}); code != 404 {
		t.Errorf("bob escalating alice's ticket: %d", code)
	}
	if code, _, _ := supportCall(t, app, "POST", "/support/escalate", "alice", map[string]any{"ticket_id": aliceID, "target": "super_admin"}); code != 403 {
		t.Errorf("customer escalating to super admin: %d", code)
	}
	if code, _, _ := supportCall(t, app, "POST", "/support/escalate", "alice", map[string]any{"ticket_id": aliceID}); code != 200 {
		t.Errorf("owner escalating to live support: %d", code)
	}

	// Listing: customers see only their own tickets.
	_, out, _ = supportCall(t, app, "GET", "/support/tickets", "bob", nil)
	for _, it := range out["tickets"].([]any) {
		if it.(map[string]any)["user_key"] != "desk:bob" {
			t.Errorf("bob sees someone else's ticket: %v", it)
		}
	}
	_, out, _ = supportCall(t, app, "GET", "/support/tickets", "alice", nil)
	for _, it := range out["tickets"].([]any) {
		if it.(map[string]any)["user_key"] != "desk:alice" {
			t.Errorf("alice sees someone else's ticket: %v", it)
		}
	}
}

func TestSupportVoiceAudioIsPrivateAndServedAsAudio(t *testing.T) {
	app := newSupportApp(t)
	useSupportAI(t, &ai.Response{Text: "Noted for the product team."})
	html := base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>"))
	code, out, _ := supportCall(t, app, "POST", "/support/voice-feature", "alice", map[string]any{
		"audio_base64": html, "mime_type": "text/html", "ticket_id": "TKT-chosen-by-client",
	})
	if code != 200 {
		t.Fatalf("voice request: %d %v", code, out)
	}
	if reply, _ := out["ai_reply"].(map[string]any); reply["content"] != "Noted for the product team." {
		t.Fatalf("voice reply must come from the provider: %v", out["ai_reply"])
	}
	id := ticketOf(out)["id"].(string)
	if id == "TKT-chosen-by-client" || !strings.HasPrefix(id, "TKT-") {
		t.Fatalf("voice ticket ID must be server-made: %q", id)
	}
	if code, _, _ := supportCall(t, app, "GET", "/support/audio/"+id, "bob", nil); code != 404 {
		t.Fatalf("another user fetched the recording: %d", code)
	}
	code, _, hdr := supportCall(t, app, "GET", "/support/audio/"+id, "alice", nil)
	if code != 200 || hdr.Get("Content-Type") == "text/html" || hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("owner audio: %d type=%q", code, hdr.Get("Content-Type"))
	}
}

func TestSupportVoiceWithoutASpeechProcessorIsRefused(t *testing.T) {
	app := newSupportApp(t)
	prev := support.GetDefaultService()
	support.SetDefaultService(support.NewService(support.GetDefaultStore()))
	t.Cleanup(func() { support.SetDefaultService(prev) })

	audio := base64.StdEncoding.EncodeToString([]byte{1, 2, 3})
	code, out, _ := supportCall(t, app, "POST", "/support/voice-feature", "alice", map[string]any{
		"audio_base64": audio, "mime_type": "audio/webm",
	})
	msg, _ := out["error"].(string)
	if code != 500 || !strings.Contains(msg, "voice is not set up") {
		t.Fatalf("voice with no speech processor: %d %v", code, out)
	}
}

func TestSupportMessageIsAnsweredByTheProvider(t *testing.T) {
	app := newSupportApp(t)
	fake := useSupportAI(t, &ai.Response{Text: "Open Billing, then Invoices."})

	code, out, _ := supportCall(t, app, "POST", "/support/message", "alice", map[string]any{"content": "where are my invoices?"})
	if code != 200 {
		t.Fatalf("message: %d %v", code, out)
	}
	reply, _ := out["ai_message"].(map[string]any)
	if reply["sender_type"] != "ai" || reply["content"] != "Open Billing, then Invoices." {
		t.Fatalf("reply must come from the provider: %v", out["ai_message"])
	}
	if out["auto_escalated"] != false || ticketOf(out)["mode"] != "ai" {
		t.Fatalf("an answered ticket must stay with the AI: %v", out)
	}
	if n := len(fake.Requests()); n != 1 {
		t.Fatalf("expected 1 provider call, got %d", n)
	}
}
