package tests

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

type callClip struct{ Clip string }

type callRec struct {
	ID     string
	Voice  string
	Link   string
	HTML   string
	Broken string
	Col    string
	Clips  []callClip
	Hidden bool
}

func dataURI(mime string, body string) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString([]byte(body))
}

func newAudioAPIApp(t *testing.T) *golaravel.Engine {
	t.Helper()
	records := map[string]*callRec{
		"1": {
			ID: "1", Voice: dataURI("audio/webm", "voice-bytes"), Link: "https://cdn.example.com/a.mp3",
			HTML: dataURI("text/html", "<script>1</script>"), Broken: "data:audio/webm;base64,!!!notbase64",
			Col:   dataURI("audio/ogg", "column-bytes"),
			Clips: []callClip{{Clip: dataURI("audio/webm", "clip-zero")}, {Clip: dataURI("audio/webm", "clip-one")}},
		},
		"a b": {ID: "a b", Voice: dataURI("audio/webm", "spaced")},
		"2":   {ID: "2", Hidden: true, Voice: dataURI("audio/webm", "secret"), Link: "https://cdn.example.com/secret.mp3"},
	}
	res := filament.NewResource[*callRec]("calls")
	res.ModelName("Call").PluralModelName("Calls")
	res.RecordID(func(r *callRec) string { return r.ID })
	res.OnFind(func(ctx *filament.Context, id string) (*callRec, error) {
		if r, ok := records[id]; ok {
			return r, nil
		}
		return nil, fmt.Errorf("not found")
	})
	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*callRec, int, error) {
		return []*callRec{records["1"], records["a b"]}, 2, nil
	})
	res.CanView(func(ctx *filament.Context, r *callRec) bool { return !r.Hidden })
	res.Table(func(tb *tables.Table[*callRec]) *tables.Table[*callRec] {
		return tb.Columns(
			tables.TextColumn[*callRec]("ID"),
			tables.AudioColumn[*callRec]("col rec").Source(func(r *callRec) (string, string) { return r.Col, "audio/ogg" }),
		)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(
			infolists.AudioEntry("voice msg").Source(func(r any) (string, string) { return r.(*callRec).Voice, "audio/webm" }),
			infolists.AudioEntry("link").Source(func(r any) (string, string) { return r.(*callRec).Link, "" }),
			infolists.AudioEntry("html").Source(func(r any) (string, string) { return r.(*callRec).HTML, "" }),
			infolists.AudioEntry("broken").Source(func(r any) (string, string) { return r.(*callRec).Broken, "audio/webm" }),
			infolists.AudioEntry("empty").Source(func(r any) (string, string) { return "", "" }),
			infolists.AudioEntry("other").Source(func(r any) (string, string) { return "file:///etc/passwd", "audio/webm" }),
			infolists.RepeatableEntry("Clips").Schema(infolists.AudioEntry("Clip")),
		)
	})
	p := filament.NewPanel("admin").Path("/admin").
		Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &filament.PanelUser{ID: "1", Login: "admin", Name: "Admin"}, nil
			}
			return nil, fmt.Errorf("bad token")
		}).
		Resource(res)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func audioGet(t *testing.T, app http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://example.com"+path, nil)
	req.Header.Set("Authorization", "Bearer good")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

const audioBase = "/admin/api/resources/calls/"

func TestAudioServesDataURI(t *testing.T) {
	app := newAudioAPIApp(t)
	rec := audioGet(t, app, audioBase+"1/audio/"+url.PathEscape("voice msg"))
	if rec.Code != 200 || rec.Body.String() != "voice-bytes" {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	h := rec.Header()
	if h.Get("Content-Type") != "audio/webm" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "sandbox" {
		t.Errorf("headers: %v", h)
	}
	// a recording is the user's data: no shared or on-disk cache keeps it
	if h.Get("Cache-Control") != "private, no-store" {
		t.Errorf("Cache-Control: %q", h.Get("Cache-Control"))
	}
}

func TestAudioRedirectsURL(t *testing.T) {
	rec := audioGet(t, newAudioAPIApp(t), audioBase+"1/audio/link")
	if rec.Code != 302 || rec.Header().Get("Location") != "https://cdn.example.com/a.mp3" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

func TestAudioIndex(t *testing.T) {
	app := newAudioAPIApp(t)
	for path, want := range map[string]string{
		audioBase + "1/audio/Clips?index=1": "clip-one",
		audioBase + "1/audio/Clips?index=0": "clip-zero",
	} {
		if rec := audioGet(t, app, path); rec.Code != 200 || rec.Body.String() != want {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body.String())
		}
	}
	for _, q := range []string{"", "?index=2", "?index=-1", "?index=abc"} {
		if rec := audioGet(t, app, audioBase+"1/audio/Clips"+q); rec.Code != 404 {
			t.Errorf("repeatable %q: %d", q, rec.Code)
		}
	}
	// a single entry ignores a bad index
	if rec := audioGet(t, app, audioBase+"1/audio/link?index=abc"); rec.Code != 302 {
		t.Errorf("single entry with bad index: %d", rec.Code)
	}
}

func TestAudioNotFound(t *testing.T) {
	app := newAudioAPIApp(t)
	for name, path := range map[string]string{
		"unknown id":    audioBase + "99/audio/link",
		"unknown name":  audioBase + "1/audio/nope",
		"empty source":  audioBase + "1/audio/empty",
		"hidden record": audioBase + "2/audio/" + url.PathEscape("voice msg"),
		"bad base64":    audioBase + "1/audio/broken",
		"other scheme":  audioBase + "1/audio/other",
	} {
		if rec := audioGet(t, app, path); rec.Code != 404 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "http://example.com"+audioBase+"1/audio/link", nil)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code == 200 || rec.Code == 302 {
		t.Errorf("unauthenticated: %d", rec.Code)
	}
}

func TestAudioNeverServesHTML(t *testing.T) {
	rec := audioGet(t, newAudioAPIApp(t), audioBase+"1/audio/html")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

func TestAudioColumn(t *testing.T) {
	rec := audioGet(t, newAudioAPIApp(t), audioBase+"1/audio/"+url.PathEscape("col rec"))
	if rec.Code != 200 || rec.Body.String() != "column-bytes" || rec.Header().Get("Content-Type") != "audio/ogg" {
		t.Fatalf("%d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
}

// The links the API hands out must be served by the endpoint, escaping and
// all: take them from a real Find answer and from a list's row_meta.
func TestAudioLinksFromFindAndRowMetaAreServed(t *testing.T) {
	app := newAudioAPIApp(t)
	code, out := clientGet(t, app, "example.com", audioBase+"a%20b", "good")
	if code != 200 {
		t.Fatalf("find: %d %v", code, out)
	}
	var urls []string
	for _, e := range out["infolist"].([]any) {
		if u, _ := e.(map[string]any)["url"].(string); u != "" {
			urls = append(urls, u)
		}
	}
	if len(urls) == 0 {
		t.Fatalf("no audio urls in %v", out["infolist"])
	}
	served := 0
	for _, u := range urls {
		if !strings.Contains(u, "/a%20b/audio/") {
			t.Errorf("id not escaped: %s", u)
		}
		if rec := audioGet(t, app, u); rec.Code == 200 && rec.Body.String() == "spaced" {
			served++
		}
	}
	if served != 1 {
		t.Errorf("served %d of %v", served, urls)
	}

	_, list := clientGet(t, app, "example.com", strings.TrimSuffix(audioBase, "/"), "good")
	meta := list["row_meta"].(map[string]any)["1"].(map[string]any)["audio"].(map[string]any)
	colURL := meta["col rec"].(map[string]any)["url"].(string)
	if !strings.Contains(colURL, "col%20rec") {
		t.Errorf("name not escaped: %s", colURL)
	}
	if rec := audioGet(t, app, colURL); rec.Code != 200 || rec.Body.String() != "column-bytes" {
		t.Errorf("row_meta link: %d %q", rec.Code, rec.Body.String())
	}
}

func audioPreflight(t *testing.T, app http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodOptions, "http://example.com"+path, nil)
	req.Header.Set("Origin", "http://example.com")
	req.Header.Set("Access-Control-Request-Method", "GET")
	req.Header.Set("Access-Control-Request-Headers", "x-filament-poll")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

// A cross-origin Flutter web build sends X-Filament-Poll on list polls and
// fetches recordings from the audio route: both preflights must pass.
func TestAudioAndPollPreflight(t *testing.T) {
	app := newAudioAPIApp(t)
	list := audioPreflight(t, app, strings.TrimSuffix(audioBase, "/"))
	if list.Code != http.StatusNoContent || list.Header().Get("Access-Control-Allow-Origin") != "http://example.com" {
		t.Fatalf("list preflight: %d %v", list.Code, list.Header())
	}
	allowed := strings.ToLower(list.Header().Get("Access-Control-Allow-Headers"))
	if !strings.Contains(allowed, "x-filament-poll") {
		t.Errorf("X-Filament-Poll not allowed: %q", allowed)
	}
	audio := audioPreflight(t, app, audioBase+"1/audio/"+url.PathEscape("voice msg"))
	if audio.Code != list.Code || audio.Header().Get("Access-Control-Allow-Origin") != "http://example.com" ||
		audio.Header().Get("Access-Control-Allow-Headers") != list.Header().Get("Access-Control-Allow-Headers") {
		t.Errorf("audio preflight: %d %v", audio.Code, audio.Header())
	}
}

// link=1: an http(s) source comes back as JSON for the client to play
// directly (a web build cannot follow a redirect without dropping it), after
// the same rights check; a data: source is served as bytes all the same.
func TestAudioLinkAnswersURL(t *testing.T) {
	app := newAudioAPIApp(t)
	rec := audioGet(t, app, audioBase+"1/audio/link?link=1")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("%d %v %q", rec.Code, rec.Header(), rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out["url"] != "https://cdn.example.com/a.mp3" || len(out) != 1 {
		t.Fatalf("body %q (%v)", rec.Body.String(), err)
	}
	if rec.Header().Get("Cache-Control") != "private, no-store" || rec.Header().Get("Location") != "" {
		t.Errorf("headers: %v", rec.Header())
	}
	// index is still honoured beside link, and a bad one ignored by a single entry
	if rec := audioGet(t, app, audioBase+"1/audio/link?index=abc&link=1"); rec.Code != 200 {
		t.Errorf("link with bad index: %d", rec.Code)
	}

	data := audioGet(t, app, audioBase+"1/audio/"+url.PathEscape("voice msg")+"?link=1")
	if data.Code != 200 || data.Body.String() != "voice-bytes" || data.Header().Get("Content-Type") != "audio/webm" {
		t.Errorf("data source with link=1: %d %q %v", data.Code, data.Body.String(), data.Header())
	}
	clip := audioGet(t, app, audioBase+"1/audio/Clips?index=1&link=1")
	if clip.Code != 200 || clip.Body.String() != "clip-one" {
		t.Errorf("repeatable with link=1: %d %q", clip.Code, clip.Body.String())
	}
	for name, path := range map[string]string{
		"hidden record": audioBase + "2/audio/" + url.PathEscape("voice msg") + "?link=1",
		"hidden link":   audioBase + "2/audio/link?link=1",
		"other scheme":  audioBase + "1/audio/other?link=1",
		"unknown id":    audioBase + "99/audio/link?link=1",
	} {
		if rec := audioGet(t, app, path); rec.Code != 404 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	// without link=1 nothing changes: the web panel still gets a redirect
	if rec := audioGet(t, app, audioBase+"1/audio/link?link=0"); rec.Code != 302 {
		t.Errorf("link=0: %d", rec.Code)
	}
}
