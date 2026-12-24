package sorter

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/sorting"
)

type shelf struct {
	items []sorting.Item
	saved Saved
	plans []Plan
}

func (s *shelf) Items(*filament.Context) ([]sorting.Item, error) { return s.items, nil }
func (s *shelf) Known(*filament.Context) (map[string][]string, error) {
	return map[string][]string{"category": {"Tees"}}, nil
}
func (s *shelf) Rules(*filament.Context) (Saved, error)        { return s.saved, nil }
func (s *shelf) SaveRules(_ *filament.Context, in Saved) error { s.saved = in; return nil }
func (s *shelf) Run(_ *filament.Context, p Plan) error         { s.plans = append(s.plans, p); return nil }
func (s *shelf) Runs(*filament.Context) ([]Run, error) {
	var out []Run
	for range s.plans {
		out = append(out, Run{ID: "1", CanUndo: true})
	}
	return out, nil
}
func (s *shelf) Undo(_ *filament.Context, id string) (string, error) {
	if id != "1" {
		return "", UserError("There is no such run.")
	}
	return "2 were changed since.", nil
}

const rules = `"rules":{"options":[{"name":"Size","at_end":true,"values":[{"value":"Small","words":["s"]},{"value":"Medium","words":["m"]}]}],
	"labels":[{"words":["tee"],"set":{"category":"tees"}},{"words":["hat"],"set":{"category":"Hats"}}]}`

func serve(t *testing.T, cfg Config) func(method, path, body string) (int, map[string]any) {
	t.Helper()
	cfg.ID, cfg.Label = "sort", "Sort"
	cfg.Sorting = sorting.Sorter{Fields: []sorting.Field{{Name: "category"}}}
	app := golaravel.New()
	p := filament.NewPanel("admin").Path("/admin").Engine(filament.EngineFlutter)
	p.Page(New(cfg))
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return func(method, path, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(method, "/admin/api/sorters/sort"+path, strings.NewReader(body)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
}

func list(names ...string) (out []sorting.Item) {
	for i, n := range names {
		out = append(out, sorting.Item{ID: string(rune('a' + i)), Name: n})
	}
	return out
}

func TestPreviewRunUndo(t *testing.T) {
	store := &shelf{items: list("Tee S", "Tee M", "Polo S", "Polo M", "Hat", "Mug")}
	do := serve(t, Config{Store: store, Item: "product", Items: "products"})

	code, out := do("GET", "", "")
	if code != 200 || out["can_run"] != true || out["ai"] != nil || len(out["runs"].([]any)) != 0 {
		t.Fatalf("state: %d %v", code, out)
	}
	code, out = do("POST", "/preview", `{"rules":{"options":[{"name":"Size"}]}}`)
	if code != 422 || !strings.Contains(out["problems"].([]any)[0].(string), "no values") {
		t.Errorf("bad rules: %d %v", code, out)
	}
	code, out = do("POST", "/preview", `{`+rules+`}`)
	pv, _ := out["preview"].(map[string]any)
	if code != 200 || len(pv["groups"].([]any)) != 2 || len(pv["unknown"].([]any)) != 1 || len(store.saved.Rules.Options) != 1 {
		t.Fatalf("preview: %d %v", code, out)
	}
	labels, _ := json.Marshal(pv["labels"])
	if want := `[{"count":2,"field":"category","items":["Tee S","Tee M"],"new":false,"value":"tees"},{"count":1,"field":"category","items":["Hat"],"new":true,"value":"Hats"}]`; string(labels) != want {
		t.Errorf("labels: %s", labels)
	}

	mark := pv["mark"].(string)
	store.items = append(store.items, list("Tee L", "Cap S", "Cap M")[1:]...)
	code, out = do("POST", "/run", `{`+rules+`,"mark":"`+mark+`"}`)
	if code != 409 || len(store.plans) != 0 {
		t.Fatalf("ran an old preview: %d %v", code, out)
	}
	mark = out["preview"].(map[string]any)["mark"].(string)
	code, out = do("POST", "/run", `{`+rules+`,"mark":"`+mark+`","skip":[1]}`)
	if code != 200 || len(store.plans) != 1 || len(out["runs"].([]any)) != 1 {
		t.Fatalf("run: %d %v", code, out)
	}
	if p := store.plans[0]; len(p.Groups) != 2 || p.Groups[0].Name != "Tee" || p.Groups[1].Name != "Cap" || p.Counts.Grouped != 4 || len(p.Items) != 3 {
		t.Errorf("plan: %+v", p)
	}
	if code, out = do("POST", "/undo", `{"id":"1"}`); code != 200 || out["note"] != "2 were changed since." {
		t.Errorf("undo: %d %v", code, out)
	}
	if code, out = do("POST", "/undo", `{"id":"5"}`); code != 422 || out["error"] != "There is no such run." {
		t.Errorf("undo of nothing: %d %v", code, out)
	}
}

func TestWhoMay(t *testing.T) {
	locked := &Notice{Text: "Add it first.", Action: "Add", Open: "resources/billing"}
	do := serve(t, Config{Store: &shelf{}, Locked: func(*filament.Context) *Notice { return locked }})
	if code, out := do("GET", "", ""); code != 200 || out["locked"].(map[string]any)["action"] != "Add" || out["rules"] != nil {
		t.Errorf("locked: %d %v", code, out)
	}
	if code, _ := do("POST", "/preview", `{}`); code != http.StatusPaymentRequired {
		t.Errorf("locked preview: %d", code)
	}
	do = serve(t, Config{Store: &shelf{}, CanRun: func(*filament.Context) bool { return false }})
	if code, _ := do("POST", "/preview", `{}`); code != 403 {
		t.Errorf("preview without the right: %d", code)
	}
	do = serve(t, Config{Store: &shelf{}, Visible: func(*filament.Context) bool { return false }})
	if code, _ := do("GET", "", ""); code != 403 {
		t.Errorf("hidden: %d", code)
	}
}

func TestProposal(t *testing.T) {
	store := &shelf{items: list("Tee S", "Tee M"), saved: Saved{Replace: true}}
	var args map[string]any
	_ = json.Unmarshal([]byte(`{"summary":"Sizes.",`+strings.TrimPrefix(rules, `"rules":{`)), &args)
	fake := ai.NewFake(&ai.Response{ToolCalls: []ai.ToolCall{{ID: "1", Name: "save_rules", Args: args}}})
	scope := "shop"
	do := serve(t, Config{Store: store, Scope: func(*filament.Context) string { return scope },
		AI: func(*filament.Context) (AI, error) { return AI{Provider: fake}, nil }})
	wait := func() map[string]any {
		for range 100 {
			if _, out := do("GET", "/propose", ""); out["running"] != true {
				return out
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("never done")
		return nil
	}

	if code, out := do("POST", "/propose", `{"hint":"x"}`); code != 202 {
		t.Fatalf("propose: %d %v", code, out)
	}
	scope = "other shop"
	if _, out := do("GET", "/propose", ""); out["running"] != false || out["rules"] != nil {
		t.Errorf("another shop sees the proposal: %v", out)
	}
	scope = "shop"
	out := wait()
	if out["summary"] != "Sizes." || out["replace"] != true || store.saved.Summary != "Sizes." ||
		len(out["preview"].(map[string]any)["groups"].([]any)) != 1 {
		t.Errorf("proposal: %v", out)
	}
	if _, out := do("GET", "/propose", ""); out["rules"] != nil {
		t.Errorf("fetched twice: %v", out)
	}

	fake.FailNext(ai.ErrOverBudget)
	do("POST", "/propose", `{}`)
	if out := wait(); !strings.Contains(out["error"].(string), "credits") {
		t.Errorf("out of credits: %v", out)
	}
}
