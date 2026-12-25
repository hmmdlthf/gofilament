package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/colors"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/panelthemes"
	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/paneltheme"
	_ "github.com/mattn/go-sqlite3"
)

func themeStore(t *testing.T) *panelthemes.Themes {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store, err := panelthemes.NewSQLStore(db, database.SQLite, "app_")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	return panelthemes.New(store)
}

func TestPanelThemesResolve(t *testing.T) {
	ctx, th := context.Background(), themeStore(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	look := func(want, by string) {
		t.Helper()
		l, err := th.Resolve(ctx, "shop", "reseller", "distributor")
		if err != nil || l.Key != want || l.By != by {
			t.Fatalf("got %q by %q (%v), want %q by %q", l.Key, l.By, err, want, by)
		}
	}
	look("", "")
	must(th.Use(ctx, "distributor", "ocean"))
	look("ocean", "distributor")
	must(th.UseFor(ctx, "distributor", panelthemes.Everyone, "forest"))
	look("forest", "distributor")
	must(th.UseFor(ctx, "distributor", "reseller", "sand"))
	look("sand", "distributor")
	must(th.Use(ctx, "reseller", "plum"))
	look("plum", "reseller")
	must(th.UseFor(ctx, "reseller", panelthemes.Everyone, "rose"))
	look("rose", "reseller")
	must(th.UseFor(ctx, "reseller", "shop", panelthemes.Standard))
	look(panelthemes.Standard, "reseller")
	must(th.Use(ctx, "shop", "teal"))
	look("teal", "shop")
	if l, err := th.ResolveAbove(ctx, "shop", "reseller", "distributor"); err != nil || l.By != "reseller" || l.Key != panelthemes.Standard {
		t.Fatalf("without its own choice: %+v %v", l, err)
	}
	must(th.Use(ctx, "shop", panelthemes.Standard)) // gives up its own
	look(panelthemes.Standard, "reseller")
	must(th.UseFor(ctx, "reseller", "shop", ""))
	look("rose", "reseller")

	// a saved theme is its owner's only, stays while it is used and is kept readable
	mine, err := th.Save(ctx, panelthemes.Saved{Owner: "reseller", Name: "  Pale  one ", Theme: paneltheme.Theme{Primary: "#fde047"}})
	must(err)
	if mine.Name != "Pale one" || mine.Theme.Primary == "#FDE047" {
		t.Fatalf("saved %+v", mine)
	}
	if err := th.Use(ctx, "shop", mine.ID); !errors.Is(err, panelthemes.ErrNotFound) {
		t.Fatalf("a theme of somebody else: %v", err)
	}
	must(th.UseFor(ctx, "reseller", "shop", mine.ID))
	look(mine.ID, "reseller")
	if err := th.Delete(ctx, "shop", mine.ID); !errors.Is(err, panelthemes.ErrNotFound) {
		t.Fatalf("deleted by somebody else: %v", err)
	}
	if err := th.Delete(ctx, "reseller", mine.ID); !errors.Is(err, panelthemes.ErrInUse) {
		t.Fatalf("deleted while used: %v", err)
	}
	must(th.UseFor(ctx, "reseller", "shop", ""))
	must(th.Delete(ctx, "reseller", mine.ID))
	for i := range panelthemes.MaxSaved + 1 {
		_, err := th.Save(ctx, panelthemes.Saved{Owner: "many", Name: "x"})
		if (i == panelthemes.MaxSaved) != errors.Is(err, panelthemes.ErrTooMany) {
			t.Fatalf("theme %d: %v", i, err)
		}
	}
}

func TestPanelThemesScreens(t *testing.T) {
	th, changes, manage := themeStore(t), 0, true
	below := map[string]string{"s1": "Leaf & Cup", "s2": "Book Nook"}
	screens, err := panelthemes.NewScreens(panelthemes.Config{
		Themes:    th,
		Account:   func(ctx *filament.Context) string { return ctx.Header("X-Account") },
		CanManage: func(*filament.Context) bool { return manage },
		Brand: func(*filament.Context) paneltheme.Brief {
			return paneltheme.Brief{Business: "Acme", Primary: "#0F766E"}
		},
		Write: func(_ *filament.Context, account string, b paneltheme.Brief) (paneltheme.Idea, error) {
			if b.Wishes == "" {
				return paneltheme.Idea{}, paneltheme.ErrNoBrief
			}
			if account != "acme" || b.Business != "Acme" {
				t.Errorf("brief of %s: %+v", account, b)
			}
			return paneltheme.Idea{Name: "Calm", Theme: paneltheme.Theme{Primary: "#166534", Radius: paneltheme.Int(12)}}, nil
		},
		Customers: &panelthemes.Customers{
			List: func(_ *filament.Context, _ string, _, _ int) ([]panelthemes.Customer, int, error) {
				return []panelthemes.Customer{{ID: "s2", Name: below["s2"]}, {ID: "s1", Name: below["s1"]}}, 2, nil
			},
			Find: func(_ *filament.Context, id string) (panelthemes.Customer, error) {
				if below[id] == "" {
					return panelthemes.Customer{}, filament.ErrRecordNotFound
				}
				return panelthemes.Customer{ID: id, Name: below[id]}, nil
			},
		},
		Changed: func() { changes++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	panel := filament.NewPanel("admin").Path("/admin")
	panel.BrandUsing(func(ctx *filament.Context) *filament.Brand {
		look, err := th.Resolve(ctx.GoContext(), ctx.Header("X-Account"), ctx.Header("X-Above"))
		if err != nil {
			t.Error(err)
		}
		b := filament.Brand{Name: "Acme"}.WithTheme(look.Theme)
		return &b
	})
	panel.Resources(screens.Themes(), screens.CustomerThemes()).Register(app)

	call := func(method, path string, body any, headers ...string) (int, map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/admin/api"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Account", "acme")
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	ok := func(method, path string, body any, headers ...string) map[string]any {
		t.Helper()
		code, out := call(method, path, body, headers...)
		if code >= 300 {
			t.Fatalf("%s %s: %d %v", method, path, code, out)
		}
		return out
	}
	const themes, customers = "/resources/panel-themes", "/resources/customer-themes"
	brand := func(headers ...string) map[string]any {
		t.Helper()
		return ok("GET", "/schema", nil, headers...)["brand"].(map[string]any)
	}

	rows := ok("GET", themes, nil)["data"].([]any)
	first := rows[0].(map[string]any)
	if len(rows) != len(paneltheme.Presets())+1 || first["id"] != "standard" || first["status"] != "In use" {
		t.Fatalf("%d themes, first %v", len(rows), first["id"])
	}
	if p, _ := first["preview"].(string); !strings.HasPrefix(p, "data:image/png;base64,") {
		t.Fatalf("preview %.40q", p)
	}

	// use a ready-made one; its values reach the clients
	if out := ok("POST", themes+"/ocean/actions/use", map[string]any{}); out["message"] != "Your panel now uses Ocean" {
		t.Fatalf("%v", out)
	}
	b := brand()
	if b["name"] != "Acme" || b["sidebar_color"] != "#0B3550" || b["font_files"].(map[string]any)["Inter"] == nil || changes != 1 {
		t.Fatalf("%d changes, brand %v", changes, b)
	}
	schema := ok("GET", "/schema", nil)
	gray := schema["theme"].(map[string]any)["colors"].(map[string]any)["gray"].(map[string]any)
	if gray["500"] != colors.NeutralFrom("#64748B")[500] {
		t.Fatalf("greys %v", gray)
	}
	if raw, _ := json.Marshal(schema); !strings.Contains(string(raw), `"refreshes_panel":true`) {
		t.Fatal("clients are not told to refresh the panel")
	}

	// the AI fills in the form and saves nothing
	const write = themes + "/form/field-action?field=wishes&action=write"
	if code, out := call("POST", write, map[string]any{}); code != 422 || out["error"] != "Say how it should look first" {
		t.Fatalf("%d %v", code, out)
	}
	set := ok("POST", write, map[string]any{"wishes": "calm green"})["set"].(map[string]any)
	if set["name"] != "Calm" || set["primary"] != "#166534" || set["radius"] != "12" || set["sidebar"] != "" {
		t.Fatalf("%v", set)
	}

	// create, use, change
	set["use_now"] = true
	id, _ := ok("POST", themes, set)["id"].(string)
	if b := brand(); b["primary_color"] != "#166534" || b["radius"] != 12.0 {
		t.Fatalf("brand after create %v", b)
	}
	if code, out := call("PUT", themes+"/"+id, map[string]any{"name": "Calm", "primary": "green"}); code < 400 || out["errors"].(map[string]any)["primary"] == nil {
		t.Fatalf("a colour that is none: %d %v", code, out)
	}
	ok("PUT", themes+"/"+id, map[string]any{"name": "Calmer", "primary": "#1D4ED8", "radius": ""})
	if b := brand(); b["primary_color"] != "#1D4ED8" || b["radius"] != nil {
		t.Fatalf("brand after change %v", b)
	}
	if code, _ := call("DELETE", themes+"/"+id, nil); code != 409 {
		t.Fatalf("deleted while used: %d", code)
	}
	if code, _ := call("PUT", themes+"/ocean", map[string]any{"name": "Mine"}); code != 403 {
		t.Fatalf("changed a ready-made theme: %d", code)
	}
	if code, _ := call("GET", themes+"/"+id, nil, "X-Account", "other"); code != 404 {
		t.Fatalf("read a theme of somebody else: %d", code)
	}

	// for customers
	ok("POST", themes+"/forest/actions/use_for_customers", map[string]any{})
	if b := brand("X-Account", "s1", "X-Above", "acme"); b["sidebar_color"] != "#173A27" {
		t.Fatalf("customer's brand %v", b)
	}
	ok("POST", customers+"/s1/actions/choose", map[string]any{"theme": "rose"})
	if b := brand("X-Account", "s1", "X-Above", "acme"); b["sidebar_color"] != "#FBE7F0" {
		t.Fatalf("customer's own brand %v", b)
	}
	list := ok("GET", customers, nil)["data"].([]any)
	if a, b := list[0].(map[string]any)["theme"], list[1].(map[string]any)["theme"]; a != "Same as all (Forest)" || b != "Rose" {
		t.Fatalf("%v, %v", a, b)
	}
	if code, _ := call("POST", customers+"/stranger/actions/choose", map[string]any{"theme": "rose"}); code != 404 {
		t.Fatalf("chose for a stranger: %d", code)
	}
	if code, _ := call("POST", customers+"/s1/actions/choose", map[string]any{"theme": "nope"}); code < 400 {
		t.Fatalf("a theme that does not exist: %d", code)
	}
	ok("POST", themes+"/forest/actions/customers_follow", map[string]any{})
	if b := brand("X-Account", "s2", "X-Above", "acme"); b["primary_color"] != "#1D4ED8" {
		t.Fatalf("customers follow: %v", b)
	}

	// without the right to change
	manage = false
	for _, path := range []string{themes + "/rose/actions/use", themes + "/rose/actions/copy", customers + "/s1/actions/choose"} {
		if code, _ := call("POST", path, map[string]any{"theme": "rose"}); code < 400 {
			t.Fatalf("%s: %d", path, code)
		}
	}
	if code, _ := call("POST", themes, map[string]any{"name": "x"}); code != 403 {
		t.Fatalf("created: %d", code)
	}
	if code, _ := call("POST", write, map[string]any{"wishes": "x"}); code < 400 {
		t.Fatalf("the AI ran: %d", code)
	}
}
