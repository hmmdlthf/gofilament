package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/features"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

type gateLine struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func gateRelation(slug, title string) *filament.BaseRelationManager[*gateLine] {
	rm := filament.NewRelationManager[*gateLine](slug, title)
	rm.Table(func(t *tables.Table[*gateLine]) *tables.Table[*gateLine] {
		return t.Columns(tables.TextColumn[*gateLine]("name"))
	})
	rm.Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("name")) })
	rm.RecordID(func(l *gateLine) string { return l.ID })
	rm.OnList(func(ctx *filament.Context, parentID, search, sort, dir string, page, perPage int) ([]*gateLine, int, error) {
		return []*gateLine{{ID: "1", Name: slug + " line"}}, 1, nil
	})
	rm.OnFind(func(ctx *filament.Context, parentID, childID string) (*gateLine, error) {
		return &gateLine{ID: childID, Name: slug + " line"}, nil
	})
	rm.OnCreate(func(ctx *filament.Context, parentID string, data map[string]any) error { return nil })
	rm.OnUpdate(func(ctx *filament.Context, parentID, childID string, data map[string]any) error { return nil })
	rm.OnDelete(func(ctx *filament.Context, parentID, childID string) error { return nil })
	return rm
}

// newGatedTabPanel: invoices with an always-there "lines" tab and a
// "schedule" tab shown only while recurring invoices are on.
func newGatedTabPanel(t *testing.T, f *appFeatures) *golaravel.Engine {
	t.Helper()
	app := golaravel.New()
	on := filament.FeatureEnabled(f.recurring)
	invoices := filament.NewResource[*invoice]("invoices").
		ModelName("Invoice").PluralModelName("Invoices").
		RecordID(func(r *invoice) string { return r.ID }).
		Form(func(form *forms.Form) *forms.Form { return form.Schema(forms.TextInput("number")) }).
		Table(func(tbl *tables.Table[*invoice]) *tables.Table[*invoice] {
			return tbl.Columns(tables.TextColumn[*invoice]("number"))
		}).
		OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*invoice, int, error) {
			return []*invoice{{ID: "1", Number: "INV-1"}}, 1, nil
		}).
		OnFind(func(ctx *filament.Context, id string) (*invoice, error) {
			return &invoice{ID: id, Number: "INV-" + id}, nil
		}).
		OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return nil })
	invoices.Relations(gateRelation("lines", "Lines"), gateRelation("schedule", "Schedule").RequiresFeature(on))
	p := filament.NewPanel("admin").Path("/admin").
		Tenancy(&filament.TenantConfig{
			CanAccessTenant: func(ctx *filament.Context, key string) bool { return key == "acme" || key == "globex" },
		}).
		Features(f.mgr).
		Resources(invoices)
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

// relationNames reads the relationship names of a JSON relations list.
func relationNames(t *testing.T, v any) []string {
	t.Helper()
	var out []string
	list, _ := v.([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		out = append(out, strings.TrimSpace(firstString(m, "relationship", "name", "slug")))
	}
	return out
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func TestFeatureGatedRelationTab(t *testing.T) {
	f := newAppFeatures(t, nil)
	app := newGatedTabPanel(t, f)

	decode := func(t *testing.T, method, path, tenant string) map[string]any {
		t.Helper()
		rec := apiCall(t, app, method, path, tenant, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		out := map[string]any{}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	gated := []struct{ method, path string }{
		{"GET", "/admin/api/resources/invoices/1/relations/schedule"},
		{"POST", "/admin/api/resources/invoices/1/relations/schedule"},
		{"GET", "/admin/api/resources/invoices/1/relations/schedule/1"},
		{"PUT", "/admin/api/resources/invoices/1/relations/schedule/1"},
		{"DELETE", "/admin/api/resources/invoices/1/relations/schedule/1"},
		{"GET", "/admin/api/resources/invoices/1/relations/schedule/form"},
		{"POST", "/admin/invoices/1/relations/schedule/create"},
		{"POST", "/admin/invoices/1/relations/schedule/1/edit"},
		{"POST", "/admin/invoices/1/relations/schedule/1/delete"},
	}

	// off: the tab is nowhere, and every request to it is 404
	for _, tenant := range []string{"acme", ""} {
		for _, g := range gated {
			if rec := apiCall(t, app, g.method, g.path, tenant, map[string]any{"name": "x"}); rec.Code != http.StatusNotFound {
				t.Errorf("tenant %q %s %s: %d, want 404", tenant, g.method, g.path, rec.Code)
			}
		}
	}
	if rec := apiCall(t, app, "GET", "/admin/api/resources/invoices/1/relations/lines", "acme", nil); rec.Code != http.StatusOK {
		t.Fatalf("the open tab: %d %s", rec.Code, rec.Body.String())
	}
	if got := relationNames(t, decode(t, "GET", "/admin/api/resources/invoices/1", "acme")["relations"]); strings.Join(got, ",") != "lines" {
		t.Errorf("record relations while off: %v", got)
	}
	if got := relationNames(t, decode(t, "GET", "/admin/api/resources/invoices/1/relations", "acme")["relations"]); strings.Join(got, ",") != "lines" {
		t.Errorf("relations list while off: %v", got)
	}
	raw, _ := json.Marshal(schemaOf(t, app, "acme"))
	if strings.Contains(string(raw), `"schedule"`) || !strings.Contains(string(raw), `"lines"`) {
		t.Errorf("schema while off: %s", raw)
	}
	if body := tenantClient(t, app, "acme").do("GET", "/admin/invoices/1/edit", nil).Body.String(); strings.Contains(body, "Schedule") {
		t.Error("the web edit page shows the hidden tab")
	}

	// on for acme only
	if err := f.recurring.Set(features.ForTenant(context.Background(), "acme"), true); err != nil {
		t.Fatal(err)
	}
	if rec := apiCall(t, app, "GET", "/admin/api/resources/invoices/1/relations/schedule", "acme", nil); rec.Code != http.StatusOK {
		t.Errorf("acme schedule after enabling: %d %s", rec.Code, rec.Body.String())
	}
	if rec := apiCall(t, app, "GET", "/admin/api/resources/invoices/1/relations/schedule", "globex", nil); rec.Code != http.StatusNotFound {
		t.Errorf("globex schedule: %d", rec.Code)
	}
	if got := relationNames(t, decode(t, "GET", "/admin/api/resources/invoices/1", "acme")["relations"]); strings.Join(got, ",") != "lines,schedule" {
		t.Errorf("record relations while on: %v", got)
	}
	raw, _ = json.Marshal(schemaOf(t, app, "acme"))
	if !strings.Contains(string(raw), `"schedule"`) {
		t.Errorf("schema while on misses the tab: %s", raw)
	}
	if body := tenantClient(t, app, "acme").do("GET", "/admin/invoices/1/edit", nil).Body.String(); !strings.Contains(body, "Schedule") {
		t.Error("the web edit page misses the tab while on")
	}
}
