package tests

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	fsupport "github.com/golaravel/gofilament/pkg/support"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/support"
)

// infolistOf returns a Find answer's infolist entries by name.
func infolistOf(t *testing.T, out map[string]any) map[string]map[string]any {
	t.Helper()
	list, ok := out["infolist"].([]any)
	if !ok {
		t.Fatalf("no infolist in %v", out)
	}
	byName := map[string]map[string]any{}
	for _, e := range list {
		m := e.(map[string]any)
		byName[fmt.Sprint(m["name"])] = m
	}
	return byName
}

// bearerGet is a GET with a bearer token, returning the raw recorder.
func bearerGet(app http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "http://example.com"+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

func TestDeskTicketInfolistAPI(t *testing.T) {
	r := newConvRig(t, false)

	code, out := relDo(t, r.app, "GET", "/admin/api/resources/support-tickets/tk1", "tok-ana", nil)
	if code != http.StatusOK {
		t.Fatalf("tk1: %d %v", code, out)
	}
	entries := infolistOf(t, out)
	as := entries["desk_assigned_to"]
	if as == nil || as["type"] != "assignee" || as["agent"] != "Ana" {
		t.Errorf("tk1 assignee = %v", as)
	}
	hist := entries["desk_assignment_history"]
	if hist == nil || hist["type"] != "timeline" {
		t.Fatalf("tk1 history = %v", hist)
	}
	items := hist["items"].([]any)
	if len(items) < 2 {
		t.Fatalf("history items = %v", items)
	}
	first := items[0].(map[string]any)
	last := items[len(items)-1].(map[string]any)
	if first["title"] != "Taken by Ana" || first["color"] != "primary" || last["title"] != "Arrived in admin" || last["color"] != "gray" {
		t.Errorf("history not newest first with the web colors: %v", items)
	}

	// A live ticket waiting in a pool.
	code, out = relDo(t, r.app, "GET", "/admin/api/resources/support-tickets/tk2", "tok-ana", nil)
	if code != http.StatusOK {
		t.Fatalf("tk2: %d %v", code, out)
	}
	as = infolistOf(t, out)["desk_assigned_to"]
	if as == nil || as["waiting"] != true || as["agent"] != nil {
		t.Errorf("tk2 assignee = %v", as)
	}

	// Never reached the desk: no assignee, no history entry.
	code, out = relDo(t, r.app, "GET", "/admin/api/resources/support-tickets/tk4", "tok-ana", nil)
	if code != http.StatusOK {
		t.Fatalf("tk4: %d %v", code, out)
	}
	entries = infolistOf(t, out)
	if _, ok := entries["desk_assigned_to"]; ok {
		t.Errorf("tk4 should hide the assignee")
	}
	if h, ok := entries["desk_assignment_history"]; ok {
		if items, _ := h["items"].([]any); items == nil {
			t.Errorf("history must send items [] not null: %v", h)
		}
	}
}

// A ticket the user may not open answers 404 with no infolist: the desk
// entries never run for it. Here only cy may open tickets of tenant t2.
func TestDeskTicketInfolistHiddenFromOthers(t *testing.T) {
	r := newConvRig(t, false)
	p := filament.NewPanel("admin").Path("/admin").
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if id, ok := strings.CutPrefix(token, "tok-"); ok && id != "" {
				return &filament.PanelUser{ID: id, Login: id}, nil
			}
			return nil, errors.New("bad token")
		})
	svc := support.NewService(r.sstore)
	p.Resources(fsupport.NewSupportResource(fsupport.WithStore(r.sstore), fsupport.WithService(svc),
		fsupport.WithExtension(func(res *filament.BaseResource[*support.Ticket]) {
			r.d.Extension()(res)
			res.CanView(func(ctx *filament.Context, tk *support.Ticket) bool {
				return tk.TenantID != "t2" || ctx.User().GetAuthIdentifier() == "cy"
			})
		})))
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	const path = "/admin/api/resources/support-tickets/tk3"
	code, out := relDo(t, app, "GET", path, "tok-ana", nil)
	if code != http.StatusNotFound {
		t.Errorf("ana opened tk3: %d %v", code, out)
	}
	if _, leaked := out["infolist"]; leaked {
		t.Errorf("infolist leaked: %v", out)
	}
	code, out = relDo(t, app, "GET", path, "tok-cy", nil)
	if code != http.StatusOK {
		t.Fatalf("cy: %d %v", code, out)
	}
	if as := infolistOf(t, out)["desk_assigned_to"]; as == nil || as["waiting"] != true {
		t.Errorf("cy sees %v", as)
	}
}

func TestDeskSourcesAPI(t *testing.T) {
	r := newApprRig(t, false)
	audio := []byte("RIFF-voice")
	withRec := r.ingest(t, "Dark mode", "dark please", &support.VoiceRecording{ID: "REC-1", MimeType: "audio/webm", AudioData: audio})
	plain := r.ingest(t, "Export to CSV", "csv please", nil)

	code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-approvals/"+withRec, "tok-own", nil)
	if code != http.StatusOK {
		t.Fatalf("find: %d %v", code, out)
	}
	src := infolistOf(t, out)["sources"]
	if src == nil || src["type"] != "sources" || src["label"] != "Requesters" {
		t.Fatalf("sources = %v", src)
	}
	item := src["items"].([]any)[0].(map[string]any)
	if item["words"] != "dark please" {
		t.Errorf("item = %v", item)
	}
	u, _ := item["audio_url"].(string)
	if !strings.HasSuffix(u, "/audio/sources?index=0") {
		t.Fatalf("audio_url = %q", u)
	}
	rec := bearerGet(r.app, u, "tok-own")
	if rec.Code != http.StatusOK || rec.Body.String() != string(audio) || rec.Header().Get("Content-Type") != "audio/webm" {
		t.Errorf("audio: %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}

	code, out = relDo(t, r.app, "GET", "/admin/api/resources/desk-approvals/"+plain, "tok-own", nil)
	if code != http.StatusOK {
		t.Fatalf("find plain: %d %v", code, out)
	}
	item = infolistOf(t, out)["sources"]["items"].([]any)[0].(map[string]any)
	if _, ok := item["audio_url"]; ok {
		t.Errorf("a source without a recording has audio_url: %v", item)
	}
	if item["words"] != "csv please" {
		t.Errorf("item = %v", item)
	}
}

func TestDeskAudioOtherStageNotFound(t *testing.T) {
	r := newApprRig(t, false)
	id := r.ingest(t, "Dark mode", "dark please", &support.VoiceRecording{ID: "REC-1", MimeType: "audio/webm", AudioData: []byte("RIFF-voice")})
	path := "/admin/api/resources/desk-approvals/" + id + "/audio/sources?index=0"
	if rec := bearerGet(r.app, path, "tok-own"); rec.Code != http.StatusOK {
		t.Fatalf("own: %d", rec.Code)
	}
	// far approves at another tenant's owner stage, sup at a later stage.
	for _, user := range []string{"far", "sup", "nobody"} {
		rec := bearerGet(r.app, path, "tok-"+user)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "RIFF") {
			t.Errorf("%s: %d %q", user, rec.Code, rec.Body.String())
		}
		if code, out := relDo(t, r.app, "GET", "/admin/api/resources/desk-approvals/"+id, "tok-"+user, nil); code != http.StatusNotFound {
			t.Errorf("%s find: %d %v", user, code, out)
		}
	}
}
