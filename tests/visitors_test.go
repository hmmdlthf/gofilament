package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/visits"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/visitors"
)

// newVisitorsApp records a public page at /visits and shows it to boss at
// /admin.
func newVisitorsApp(t *testing.T) (*golaravel.Engine, *visits.Recorder) {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "visits.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	store, err := visits.NewSQLStore(db, database.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	form := visits.Step{Key: "form", Name: "Started the form", Any: []visits.Match{{Kind: visits.Start, Name: "*"}}}
	rec, err := visits.New(visits.Config{Store: store, Insecure: true, Funnels: []visits.Funnel{
		{Key: "all", Name: "Everyone", Steps: []visits.Step{{Key: "came", Name: "Came", Any: []visits.Match{{Kind: visits.Page, Name: "/join"}}}, form,
			{Key: "sent", Name: "Sent it", Any: []visits.Match{{Kind: visits.Goal, Name: "applied"}}}}},
		{Key: "forms", Name: "Form", Steps: []visits.Step{form}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	s, err := visitors.New(visitors.Config{Recorder: rec,
		CanSee: func(ctx *filament.Context) bool { return ctx.User() != nil && ctx.User().GetAuthIdentifier() == "boss" },
		Name: func(kind, name string) string {
			return map[string]string{"page /join": "the join page", "goal applied": "Sent the application", "field phone": "Phone"}[kind+" "+name]
		}})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	rec.Routes(app.Router)
	p := filament.NewPanel("admin").Path("/admin").Login().
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "" {
				return nil, errors.New("bad token")
			}
			return &filament.PanelUser{ID: token, Login: token}, nil
		})
	s.Screens(p)
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app, rec
}

func TestVisitorsScreens(t *testing.T) {
	app, rec := newVisitorsApp(t)
	visit := func(cookie, query, events string) string {
		t.Helper()
		req := httptest.NewRequest("POST", "/visits", strings.NewReader(fmt.Sprintf(`{"p":"/join","q":%q,"e":[%s]}`, query, events)))
		req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone) Mobile")
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "visit", Value: cookie})
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		if len(w.Result().Cookies()) == 0 {
			t.Fatalf("not recorded: %d", w.Code)
		}
		return w.Result().Cookies()[0].Value
	}
	a := visit("", "utm_source=facebook&utm_medium=ad&utm_campaign=students", `{"k":"page","a":3000}`)
	visit(a, "", `{"k":"start","n":"agent","a":2000},{"k":"field","n":"agent","v":"name","a":1500},{"k":"field","n":"agent","v":"phone","a":1000},{"k":"leave","s":75}`)
	b := visit("", "", `{"k":"page"}`)
	req := httptest.NewRequest("POST", "/join", nil)
	req.AddCookie(&http.Cookie{Name: "visit", Value: b})
	if err := rec.Goal(context.Background(), req, "applied", visits.Who{Kind: "partner", ID: "1", Name: "Kandy Tech"}); err != nil {
		t.Fatal(err)
	}

	get := func(path string, want ...string) string {
		t.Helper()
		code, out := relDo(t, app, "GET", "/admin/api/resources/"+path, "boss", nil)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", path, code, out)
		}
		body := fmt.Sprint(out)
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Fatalf("%s: no %q in %s", path, w, body)
			}
		}
		return body
	}
	get("visit-steps", "reached:2 share:100% step:1. Came stopped:0", "lost:50% reached:2 share:100% step:2. Started the form stopped:1", "lost:Finished reached:1 share:50%")
	get("visit-steps?filter_funnel=forms", "total:1")
	get("visit-steps?filter_period=7", "reached:2")
	get("visit-sources", "source:Facebook (ad)", "campaign:students", "source:Direct or unknown", "sent:1")
	get("visit-pages", "page:the join page", "people:2", "time:37 sec")
	if s := get("visit-visitors?filter_step=form", "total:1", "source:Facebook (ad)"); strings.Contains(s, "Kandy") {
		t.Fatalf("stopped at the form: %s", s)
	}
	get("visit-visitors?search=kandy", "total:1", "Kandy Tech", "step:Sent it")
	get("visit-visitors/"+a, "Opened the join page", "Filled in", "name, Phone", "for 1 min 15 sec")
	get("visit-visitors/"+b, "Sent the application")

	for _, slug := range []string{"visit-steps", "visit-sources", "visit-pages", "visit-visitors", "visit-visitors/" + a} {
		if code, _ := relDo(t, app, "GET", "/admin/api/resources/"+slug, "clerk", nil); code == http.StatusOK {
			t.Errorf("%s as clerk: %d", slug, code)
		}
	}
	if code, out := relDo(t, app, "DELETE", "/admin/api/resources/visit-visitors/"+a, "clerk", nil); code < 400 {
		t.Fatalf("clerk deleted: %d %v", code, out)
	}
	if code, out := relDo(t, app, "DELETE", "/admin/api/resources/visit-visitors/"+a, "boss", nil); code >= 300 {
		t.Fatalf("delete: %d %v", code, out)
	}
	get("visit-visitors", "total:1")
}
