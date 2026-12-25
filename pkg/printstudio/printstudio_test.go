package printstudio

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/printdesign"
)

type drawer map[string]printdesign.Design

func (s drawer) Design(_ *filament.Context, doc string) (printdesign.Design, bool, error) {
	d, ok := s[doc]
	return d, ok, nil
}
func (s drawer) Save(_ *filament.Context, doc string, d printdesign.Design) error {
	s[doc] = d
	return nil
}
func (s drawer) Forget(_ *filament.Context, doc string) error { delete(s, doc); return nil }

func receipt() Document {
	return Document{
		Document: printdesign.Document{Key: "receipt", Label: "Receipt", Sizes: []string{"Normal", "Large"},
			Areas:   []printdesign.Area{{Key: "top", Label: "Top", Own: true}},
			Fields:  []printdesign.Field{{Key: "name", Label: "Name", Area: "top"}, {Key: "tax", Label: "Tax number", Area: "top", Off: true}},
			Presets: []printdesign.Preset{{Key: "tax", Label: "With tax", Design: printdesign.Design{Areas: map[string][]printdesign.Block{"top": {{ID: "tax"}}}}}}},
		Views: []printdesign.Choice{{Value: "80", Label: "80 mm"}, {Value: "58", Label: "58 mm"}},
		Preview: func(_ *filament.Context, d printdesign.Design, view string) (Preview, error) {
			return Preview{HTML: view + " " + d.Areas["top"][0].ID, Width: 300}, nil
		},
	}
}

func serve(t *testing.T, cfg Config) func(method, path, body string) (int, map[string]any) {
	t.Helper()
	cfg.ID, cfg.Label = "studio", "Print studio"
	app := golaravel.New()
	p := filament.NewPanel("admin").Path("/admin").Engine(filament.EngineFlutter)
	p.Page(New(cfg))
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return func(method, path, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(method, "/admin/api/print-studio/studio"+path, strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
}

func TestDesignAPrintedDocument(t *testing.T) {
	store := drawer{}
	do := serve(t, Config{Store: store, Documents: []Document{receipt()}})

	code, out := do("GET", "", "")
	doc := out["documents"].([]any)[0].(map[string]any)
	if code != 200 || out["can_save"] != true || doc["saved"] != false || doc["key"] != "receipt" {
		t.Fatalf("state: %d %v", code, out)
	}
	preset := doc["presets"].([]any)[0].(map[string]any)["design"].(map[string]any)["areas"].(map[string]any)["top"].([]any)
	if len(preset) != 2 {
		t.Fatalf("a preset lists every field: %v", preset)
	}
	if code, out = do("POST", "/documents/receipt/preview", `{"design":{"areas":{"top":[{"id":"tax"}]}},"view":"58"}`); code != 200 || out["html"] != "58 tax" {
		t.Fatalf("preview: %d %v", code, out)
	}
	if len(store) != 0 {
		t.Fatal("a preview must save nothing")
	}
	if code, out = do("POST", "/documents/receipt/preview", `{"design":{"areas":{"top":[{"id":"name"}]}},"view":"x"}`); code != 200 || !strings.HasPrefix(out["html"].(string), "80 ") {
		t.Fatalf("an unknown view falls back to the first: %d %v", code, out)
	}
	if code, out = do("PUT", "/documents/receipt", `{"design":{"areas":{"top":[{"id":"nope"}]}}}`); code != 422 || out["error"] != `There is no detail "nope" on this document.` {
		t.Fatalf("bad design: %d %v", code, out)
	}
	if code, out = do("PUT", "/documents/receipt", `{"design":{"areas":{"top":[{"id":"tax"}]}}}`); code != 200 || out["document"].(map[string]any)["saved"] != true {
		t.Fatalf("save: %d %v", code, out)
	}
	if len(store["receipt"].Areas["top"]) != 2 {
		t.Fatalf("saved: %+v", store)
	}
	if code, out = do("DELETE", "/documents/receipt", ""); code != 200 || out["document"].(map[string]any)["saved"] != false || len(store) != 0 {
		t.Fatalf("forget: %d %v", code, out)
	}
	if code, _ = do("PUT", "/documents/other", `{}`); code != 404 {
		t.Fatalf("unknown document: %d", code)
	}
}

func TestWhoMaySave(t *testing.T) {
	store, values := drawer{}, map[string]string{}
	hidden := receipt()
	hidden.Key = "hidden"
	hidden.Visible = func(*filament.Context) bool { return false }
	do := serve(t, Config{Store: store, Documents: []Document{receipt(), hidden}, CanSave: func(*filament.Context) bool { return false },
		Details: &Details{Fields: []Detail{{Key: "tin", Label: "Tax number", Max: 5}},
			Load:    func(*filament.Context) (map[string]string, error) { return values, nil },
			Save:    func(_ *filament.Context, v map[string]string) error { values = v; return nil },
			CanSave: func(*filament.Context) bool { return true }}})
	for _, m := range []string{"PUT", "DELETE"} {
		if code, _ := do(m, "/documents/receipt", `{"design":{}}`); code != 403 {
			t.Errorf("%s without permission: %d", m, code)
		}
	}
	if code, _ := do("POST", "/documents/hidden/preview", `{"design":{}}`); code != 403 {
		t.Errorf("hidden document: %d", code)
	}
	if _, out := do("GET", "", ""); len(out["documents"].([]any)) != 1 {
		t.Errorf("hidden document is listed: %v", out)
	}
	if code, out := do("PUT", "/details", `{"values":{"tin":"123456"}}`); code != 422 || out["error"] != "Tax number is too long." {
		t.Errorf("long detail: %d %v", code, out)
	}
	if code, _ := do("PUT", "/details", `{"values":{"tin":"123","other":"x"}}`); code != 200 || len(values) != 1 || values["tin"] != "123" {
		t.Errorf("details: %d %v", code, values)
	}
}

func TestFitChangesTheWords(t *testing.T) {
	d := receipt()
	d.Fit = func(_ *filament.Context, doc printdesign.Document) printdesign.Document {
		doc.Label = "Beleg"
		return doc
	}
	_, out := serve(t, Config{Store: drawer{}, Documents: []Document{d}})("GET", "", "")
	if got := out["documents"].([]any)[0].(map[string]any)["label"]; got != "Beleg" {
		t.Fatalf("label %v", got)
	}
}
