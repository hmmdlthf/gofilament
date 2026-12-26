package filament

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func TestPanelOffline(t *testing.T) {
	build := fstest.MapFS{
		"index.html":   {Data: []byte(`<html><head></head><body></body></html>`)},
		"main.dart.js": {Data: []byte("main")},
	}
	for _, on := range []bool{true, false} {
		app := golaravel.New()
		NewPanel("app").Path("/app").Engine(EngineFlutter).FlutterFS(build).Offline(on).Register(app)
		get := func(path string) string {
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			return w.Body.String()
		}
		if got := strings.Contains(get("/app/"), "offline-worker.js"); got != on {
			t.Errorf("offline %v: the page registers the worker: %v", on, got)
		}
		if got := strings.Contains(get("/app/api/boot"), `"offline":true`); got != on {
			t.Errorf("offline %v: the app is told: %v", on, got)
		}
	}
}
