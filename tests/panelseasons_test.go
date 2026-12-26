package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/panelthemes"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func seasonStore(t *testing.T) *panelthemes.Seasons {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := panelthemes.NewSeasons(db, database.SQLite, "app_")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func onDay(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d.Add(20 * time.Hour)
}

func TestSeasonDays(t *testing.T) {
	ctx, s := context.Background(), seasonStore(t)
	for _, c := range []struct{ season, from, until, today, wantFrom, wantUntil string }{
		{"christmas", "", "", "2026-10-05", "2026-12-01", "2026-12-28"},
		{"christmas", "", "", "2026-12-20", "2026-12-20", "2026-12-28"}, // begun already
		{"christmas", "2026-11-20", "", "2026-10-05", "2026-11-20", "2026-12-28"},
		{"christmas", "", "2026-10-31", "2026-10-05", "2026-10-05", "2026-10-31"}, // over before the usual start
		{"new_year", "", "", "2026-12-20", "2026-12-29", "2027-01-05"},
		{"vesak", "", "2027-05-22", "2027-05-10", "2027-05-10", "2027-05-22"},
		{"vesak", "", "", "2027-05-10", "", ""},
		{"christmas", "2026-12-24", "2026-12-20", "2026-10-05", "", ""},
		{"christmas", "2026-10-01", "2026-10-04", "2026-10-05", "", ""},
		{"christmas", "2026-10-05", "2027-10-05", "2026-10-05", "", ""},
		{"christmas", "soon", "", "2026-10-05", "", ""},
		{"christmas", "2026-12-1", "", "2026-10-05", "", ""},
		{"monsoon", "", "", "2026-10-05", "", ""},
	} {
		d, err := s.Put(ctx, "op", "shop", c.season, c.from, c.until, onDay(c.today))
		if c.wantFrom == "" {
			var shown interface{ StatusCode() int }
			if !errors.As(err, &shown) {
				t.Errorf("%+v: got %s to %s, %v", c, d.From, d.Until, err)
			}
		} else if err != nil || d.From != c.wantFrom || d.Until != c.wantUntil {
			t.Errorf("%+v: got %s to %s, %v", c, d.From, d.Until, err)
		}
	}
}

// The nearest account above with a look for the day wins, and a look ends by
// itself.
func TestSeasonShowing(t *testing.T) {
	ctx, s := context.Background(), seasonStore(t)
	put := func(owner, season, from, until string) {
		t.Helper()
		if _, err := s.Put(ctx, owner, "shop", season, from, until, onDay("2026-10-01")); err != nil {
			t.Fatal(err)
		}
	}
	showing := func(day, want, by string) {
		t.Helper()
		d, ok, err := s.Showing(ctx, "shop", onDay(day), "reseller", "op")
		if err != nil || ok != (want != "") || d.Key != want || d.By != by {
			t.Fatalf("%s: %q by %q (%v), want %q by %q", day, d.Key, d.By, err, want, by)
		}
	}
	put("op", "christmas", "", "")
	put("reseller", "new_year", "2026-12-20", "2027-01-02")
	put("stranger", "vesak", "2026-10-01", "2026-12-31")
	showing("2026-11-30", "", "")
	showing("2026-12-01", "christmas", "op")
	showing("2026-12-20", "new_year", "reseller")
	showing("2027-01-02", "new_year", "reseller")
	showing("2027-01-03", "", "")
	if err := s.Remove(ctx, "reseller", "shop"); err != nil {
		t.Fatal(err)
	}
	showing("2026-12-20", "christmas", "op")
}

func TestSeasonScreenAndPanel(t *testing.T) {
	s, now := seasonStore(t), onDay("2026-12-10")
	names := map[string]string{"s1": "Leaf & Cup", "s2": "Book Nook"}
	above := func(context.Context, string) []string { return []string{"near", "op"} }
	screen, err := panelthemes.SeasonScreen(panelthemes.SeasonConfig{
		Seasons:   s,
		Owner:     func(ctx *filament.Context) string { return ctx.Header("X-Account") },
		Above:     above,
		Now:       func(context.Context, string) time.Time { return now },
		CanManage: func(ctx *filament.Context) bool { return ctx.Header("X-Guest") == "" },
		Accounts: &panelthemes.Customers{
			List: func(*filament.Context, string, int, int) ([]panelthemes.Customer, int, error) {
				return []panelthemes.Customer{{ID: "s1", Name: names["s1"]}, {ID: "s2", Name: names["s2"]}}, 2, nil
			},
			Find: func(_ *filament.Context, id string) (panelthemes.Customer, error) {
				if names[id] == "" {
					return panelthemes.Customer{}, panelthemes.ErrNotFound
				}
				return panelthemes.Customer{ID: id, Name: names[id]}, nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	filament.NewPanel("admin").Path("/admin").
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			return &filament.PanelUser{ID: token, Login: "ann"}, nil
		}).
		SeasonalLook(s.WornBy(panelthemes.Wearer{
			Account:    func(ctx *filament.Context) string { return ctx.Header("X-Account") },
			Above:      above,
			Now:        func(*filament.Context) time.Time { return now },
			CanTurnOff: func(ctx *filament.Context) bool { return ctx.Header("X-Guest") == "" },
		})).
		Resources(screen).Register(app)

	call := func(method, path, account string, body any, headers ...string) (int, map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/admin/api"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Account", account)
		req.Header.Set("Authorization", "Bearer 1")
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	const looks = "/resources/seasonal-looks"
	season := func(account string) map[string]any {
		t.Helper()
		code, out := call("GET", "/season", account, nil)
		if code != 200 {
			t.Fatalf("season: %d %v", code, out)
		}
		m, _ := out["season"].(map[string]any)
		return m
	}
	status := func(account, id string) any {
		t.Helper()
		_, out := call("GET", looks, account, nil)
		for _, r := range out["data"].([]any) {
			if r := r.(map[string]any); r["id"] == id {
				return r["status"]
			}
		}
		t.Fatalf("no %s in %v", id, out)
		return nil
	}

	if season("s1") != nil {
		t.Fatal("a look nobody chose")
	}
	code, out := call("POST", looks+"/s1/actions/decorate", "op", map[string]any{"season": "christmas"})
	if code != 200 || out["message"] != "Leaf & Cup has the Christmas look from 10 December 2026 to 28 December 2026" {
		t.Fatalf("%d %v", code, out)
	}
	got := season("s1")
	if got["key"] != "christmas" || got["effect"] != "snow" || got["until"] != "2026-12-28" || got["off"] != false || got["can_turn_off"] != true {
		t.Fatalf("%v", got)
	}
	if _, out := call("GET", "/schema", "s1", nil); out["season"].(map[string]any)["key"] != "christmas" {
		t.Fatalf("schema: %v", out["season"])
	}
	if season("s2") != nil {
		t.Fatal("a look for the wrong account")
	}

	// what the account turns off is off for all of it, and can come back
	if code, _ := call("POST", "/season", "s1", map[string]any{"season": "christmas", "off": true}, "X-Guest", "1"); code != 403 {
		t.Fatalf("turned off without the right: %d", code)
	}
	if code, out := call("POST", "/season", "s1", map[string]any{"season": "christmas", "off": true}); code != 200 || out["season"].(map[string]any)["off"] != true {
		t.Fatalf("%d %v", code, out)
	}
	if got := status("op", "s1"); got != panelthemes.SeasonOff {
		t.Fatalf("status %v", got)
	}
	call("POST", "/season", "s1", map[string]any{"season": "christmas", "off": false})
	if code, _ := call("POST", "/season", "s1", map[string]any{"season": "monsoon", "off": true}); code != 404 {
		t.Fatalf("a season that is none: %d", code)
	}

	// somebody nearer decorates too
	if code, out := call("POST", looks+"/s1/actions/decorate", "near", map[string]any{"season": "vesak", "until": "2026-12-12T00:00:00.000"}); code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	if season("s1")["key"] != "vesak" || status("op", "s1") != panelthemes.SeasonOther || status("near", "s1") != panelthemes.SeasonShowing {
		t.Fatal("the nearest account doesn't win")
	}
	now = onDay("2026-12-13")
	if season("s1")["key"] != "christmas" || status("near", "s1") != panelthemes.SeasonEnded {
		t.Fatal("a look that ended still shows")
	}
	if code, _ := call("POST", looks+"/s1/actions/undecorate", "op", map[string]any{}); code != 200 || season("s1") != nil {
		t.Fatalf("take off: %d", code)
	}

	for _, id := range []string{"stranger", "s1"} {
		if code, _ := call("POST", looks+"/"+id+"/actions/decorate", "op", map[string]any{"season": "christmas"}, "X-Guest", id); code < 400 {
			t.Fatalf("decorated %s: %d", id, code)
		}
	}
	if code, _ := call("POST", looks+"/stranger/actions/decorate", "op", map[string]any{"season": "christmas"}); code != 404 {
		t.Fatalf("decorated a stranger: %d", code)
	}
}
