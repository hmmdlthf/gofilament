package support_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/support"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

// The list shows a short voice summary; only the view page plays the
// recording, so the list page never carries the audio itself.
func TestSupportResource_VoicePlayerOnlyOnTheViewPage(t *testing.T) {
	store := support.NewMemorySupportStore()
	if err := store.CreateTicket(context.Background(), &support.Ticket{
		ID: "TKT-VOICE-1", Subject: "Dark mode", Language: "en",
		Voice: &support.VoiceRecording{MimeType: "audio/webm", DurationSeconds: 3.2, AudioBase64: "GkXfo0AAAA"},
	}); err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	if err := filament.NewPanel("admin").Path("/admin").
		Resource(support.NewSupportResource(support.WithStore(store), support.WithScope(support.ScopeSuperAdmin))).
		Register(app); err != nil {
		t.Fatal(err)
	}
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest("GET", "http://example.com"+path, nil))
		return rec.Code, rec.Body.String()
	}

	code, list := get("/admin/support-tickets")
	if code != http.StatusOK || !strings.Contains(list, "Voice (3.2s) • Transcribed") {
		t.Fatalf("list should show the voice summary: %d\n%s", code, list)
	}
	if strings.Contains(list, "<audio") || strings.Contains(list, "data:audio") {
		t.Errorf("the list page must not carry the recording:\n%s", list)
	}

	code, view := get("/admin/support-tickets/TKT-VOICE-1")
	if code != http.StatusOK || !strings.Contains(view, `<audio controls preload="none"`) ||
		!strings.Contains(view, `src="data:audio/webm;base64,GkXfo0AAAA"`) {
		t.Fatalf("view page should play the recording: %d\n%s", code, view)
	}
}
