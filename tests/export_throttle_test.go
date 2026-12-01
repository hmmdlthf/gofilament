package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

func exportThrottleApp(t *testing.T, panelID string, configure func(p *filament.Panel)) *golaravel.Engine {
	t.Helper()
	res := filament.NewResource[*actDoc]("docs")
	res.RecordID(func(d *actDoc) string { return fmt.Sprint(d.ID) })
	res.Table(func(tb *tables.Table[*actDoc]) *tables.Table[*actDoc] {
		return tb.Columns(tables.TextColumn[*actDoc]("number"))
	})
	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*actDoc, int, error) {
		return []*actDoc{{ID: 1, Number: "PUR-1"}}, 1, nil
	})
	p := filament.NewPanel(panelID).Path("/" + panelID).Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			return &filament.PanelUser{ID: token, Login: token}, nil
		}).Resource(res)
	if configure != nil {
		configure(p)
	}
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func exportAs(app http.Handler, panel, user string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/"+panel+"/api/resources/docs/export?format=csv", nil)
	req.Header.Set("Authorization", "Bearer "+user)
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

func TestExportThrottlePerUser(t *testing.T) {
	panel := fmt.Sprintf("exp%d", time.Now().UnixNano())
	app := exportThrottleApp(t, panel, func(p *filament.Panel) { p.ExportThrottle(3, time.Minute, 2) })
	for i := 0; i < 3; i++ {
		if rec := exportAs(app, panel, "ann"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "PUR-1") {
			t.Fatalf("export %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec := exportAs(app, panel, "ann")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "Too many exports") {
		t.Fatalf("4th export: %d %q %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
	// another user has their own allowance
	if rec := exportAs(app, panel, "bob"); rec.Code != 200 {
		t.Fatalf("bob: %d", rec.Code)
	}
}

func TestExportThrottleDefaultsAndOff(t *testing.T) {
	panel := fmt.Sprintf("exd%d", time.Now().UnixNano())
	app := exportThrottleApp(t, panel, nil)
	n := 0
	for ; n < 20; n++ {
		if exportAs(app, panel, "ann").Code == http.StatusTooManyRequests {
			break
		}
	}
	if n != 10 {
		t.Fatalf("default limit: throttled after %d exports, want 10", n)
	}
	off := fmt.Sprintf("exo%d", time.Now().UnixNano())
	app = exportThrottleApp(t, off, func(p *filament.Panel) { p.ExportThrottle(0, 0, 0) })
	for i := 0; i < 25; i++ {
		if rec := exportAs(app, off, "ann"); rec.Code != 200 {
			t.Fatalf("unlimited export %d: %d", i, rec.Code)
		}
	}
}
