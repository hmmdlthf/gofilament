package tests

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/appupdate"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func TestAppUpdateCheck(t *testing.T) {
	app := golaravel.New()
	rules := appupdate.New().SetMobile("windows", appupdate.AppRule{
		LatestVersion: "2.1.0", MinimumVersion: "2.0.0", UpdateURL: "https://example.com/app.exe",
	})
	if err := filament.NewPanel("admin").Path("/admin").Version("2.1.0").BuildID("b2").AppUpdate(rules).Register(app); err != nil {
		t.Fatal(err)
	}
	check := func(query string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/api/version?"+query, nil))
		var res map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		return res
	}
	for _, c := range []struct {
		query            string
		available, force bool
	}{
		{"build_id=b1&version=2.0.0", true, false}, // no platform: a browser
		{"platform=web&build_id=b2", false, false},
		{"platform=windows&version=1.9.0", true, true},
		{"platform=windows&version=2.0.0", true, false},
		{"platform=windows&version=2.1.0", false, false},
		{"platform=linux&version=1.0.0", false, false}, // no rule
	} {
		res := check(c.query)
		if res["update_available"] != c.available || res["force_update"] != c.force || res["force_reload"] != c.force {
			t.Errorf("%s: %v", c.query, res)
		}
	}
	if res := check("platform=windows&version=1.0.0"); res["update_url"] != "https://example.com/app.exe" {
		t.Errorf("no download address: %v", res)
	}
	if res := check("build_id=b1"); res["version"] != "2.1.0" || res["build_id"] != "b2" || res["check_interval_seconds"] != 300.0 {
		t.Errorf("web answer: %v", res)
	}
}

func TestRequireReloadOnUpdateOnlyForOldBuilds(t *testing.T) {
	app := golaravel.New()
	if err := filament.NewPanel("admin").Path("/admin").BuildID("b2").RequireReloadOnUpdate(true).Register(app); err != nil {
		t.Fatal(err)
	}
	for build, force := range map[string]bool{"b1": true, "b2": false} {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/api/version?build_id="+build, nil))
		var res map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		if res["force_update"] != force {
			t.Errorf("%s: %v", build, res)
		}
	}
}
