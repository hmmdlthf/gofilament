package tests

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	screen "github.com/golaravel/gofilament/pkg/access"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/hmmdlthf/golaravel/pkg/access"
	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func TestAccessRequests(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	store, err := access.NewStore(db, database.SQLite, "feature_access")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var heard []string
	res, err := screen.Screen(screen.Config{Store: store, Features: map[string]string{"pictures": "AI pictures"}, Note: "Needs a key.",
		Names: func(context.Context, []string) (map[string]string, error) {
			return map[string]string{"t1": "Corner Shop", "t2": "Tea House"}, nil
		},
		Accounts: func(context.Context) []forms.Option {
			return []forms.Option{{Value: "t1", Label: "Corner Shop"}, {Value: "t2", Label: "Tea House"}}
		},
		CanManage: func(ctx *filament.Context) bool { return ctx.Header("X-Role") == "staff" },
		UserName:  func(*filament.Context) string { return "sam" },
		Decided:   func(_ context.Context, r access.Request) { heard = append(heard, r.Account+" "+string(r.State)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	filament.NewPanel("ops").Path("/ops").Resources(res).Register(app)
	call := func(role, method, path, body string) (int, string) {
		req := httptest.NewRequest(method, "/ops/api/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Role", role)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	for _, f := range []string{"pictures", "something-old"} {
		if _, err := store.Ask(ctx, "t1", f, "ann@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	_, list := call("staff", "GET", "resources/access-requests", "")
	for _, want := range []string{"Corner Shop", "AI pictures", "ann@example.com", "Waiting"} {
		if !strings.Contains(list, want) {
			t.Errorf("the list has no %q: %s", want, list)
		}
	}
	if strings.Contains(list, "something-old") {
		t.Error("a feature that is gone is listed")
	}
	if _, body := call("shop", "GET", "resources/access-requests", ""); strings.Contains(body, "Corner Shop") {
		t.Error("a customer sees the requests")
	}
	const act = "resources/access-requests/pictures:t1/actions/"
	if code, _ := call("shop", "POST", act+"allow", "{}"); code < 400 || store.Allows(ctx, "t1", "pictures") {
		t.Fatalf("a customer allowed itself: %d", code)
	}
	if code, body := call("staff", "POST", act+"allow", "{}"); code != http.StatusOK || !store.Allows(ctx, "t1", "pictures") {
		t.Fatalf("allow: %d %s", code, body)
	}
	if code, body := call("staff", "POST", act+"take-back", "{}"); code != http.StatusOK || store.Allows(ctx, "t1", "pictures") {
		t.Fatalf("take back: %d %s", code, body)
	}
	// and without a request
	if code, body := call("staff", "POST", "resources/access-requests", `{"account":"t2","feature":"pictures"}`); code >= 300 || !store.Allows(ctx, "t2", "pictures") {
		t.Fatalf("give: %d %s", code, body)
	}
	if code, _ := call("staff", "POST", "resources/access-requests", `{"account":"t9","feature":"pictures"}`); code < 400 {
		t.Error("access for nobody")
	}
	if got := strings.Join(heard, ","); got != "t1 granted,t1 refused,t2 granted" {
		t.Errorf("heard %s", got)
	}
	if r, _ := store.Get(ctx, "t2", "pictures"); r.DecidedBy != "sam" {
		t.Errorf("%+v", r)
	}
}
