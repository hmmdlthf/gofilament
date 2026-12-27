package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

type article struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func TestFieldActions(t *testing.T) {
	canCreate, canUpdate, on := true, true, true
	var got forms.FieldActionInput
	articles := filament.NewResource[*article]("articles").RecordID(func(a *article) string { return a.ID })
	articles.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.TextInput("title"),
			forms.Textarea("body").Actions(forms.FieldAction{Name: "write", Label: "Write it", Icon: "sparkles",
				Feature: func(context.Context) bool { return on },
				Run: func(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
					if filament.FromContext(ctx) == nil {
						t.Error("no panel request in the context")
					}
					got = in
					if in.Text("title") == "" {
						return forms.FieldActionResult{}, errors.New("give it a title first")
					}
					return forms.FieldActionResult{Set: map[string]any{"body": "About " + in.Text("title")}}, nil
				}}),
			forms.CheckboxList("styles").OptionsUsing(func(context.Context) []forms.Option {
				return []forms.Option{{Value: "z", Label: "Zebra"}, {Value: "a", Label: "Apple"}}
			}),
		)
	})
	articles.CanCreate(func(*filament.Context) bool { return canCreate })
	articles.CanEdit(func(*filament.Context, *article) bool { return canUpdate })
	articles.OnFind(func(*filament.Context, string) (*article, error) { return &article{ID: "7", Title: "Old"}, nil })
	articles.OnCreate(func(*filament.Context, map[string]any) error { return nil })
	articles.OnUpdate(func(*filament.Context, string, map[string]any) error { return nil })

	app := golaravel.New()
	filament.NewPanel("admin").Path("/admin").Resource(articles).Register(app)

	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/admin/api/resources/articles"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	const run = "/form/field-action?field=body&action=write"

	_, form := call("GET", "/form", nil)
	schema := form["schema"].([]any)
	if a := schema[1].(map[string]any)["actions"].([]any)[0].(map[string]any); a["name"] != "write" || a["label"] != "Write it" {
		t.Fatalf("the form does not describe the action: %v", schema[1])
	}
	if o := schema[2].(map[string]any)["options"].([]any); len(o) != 2 || o[0].(map[string]any)["value"] != "z" {
		t.Fatalf("checkbox options per request, in order: %v", o)
	}

	if code, out := call("POST", run, map[string]any{"title": "Pots"}); code != http.StatusOK || out["set"].(map[string]any)["body"] != "About Pots" {
		t.Fatalf("create form: %d %v", code, out)
	}
	if got.RecordID != "" || got.Field != "body" {
		t.Fatalf("input: %+v", got)
	}
	if code, out := call("POST", run, map[string]any{}); code != http.StatusBadRequest || out["error"] != "give it a title first" {
		t.Fatalf("an error: %d %v", code, out)
	}
	if code, _ := call("POST", run+"&id=7", map[string]any{"title": "Pots"}); code != http.StatusOK || got.RecordID != "7" {
		t.Fatalf("edit form: %d %+v", code, got)
	}
	if code, _ := call("POST", "/form/field-action?field=title&action=write", nil); code != http.StatusNotFound {
		t.Fatalf("a field without the action: %d", code)
	}

	canCreate, canUpdate = false, false
	if code, _ := call("POST", run, map[string]any{"title": "x"}); code != http.StatusForbidden {
		t.Fatalf("without the right to create: %d", code)
	}
	if code, _ := call("POST", run+"&id=7", map[string]any{"title": "x"}); code != http.StatusForbidden {
		t.Fatalf("without the right to edit: %d", code)
	}
	canCreate, on = true, false
	if code, _ := call("POST", run, map[string]any{"title": "x"}); code != http.StatusNotFound {
		t.Fatalf("with the feature off: %d", code)
	}
	if _, form := call("GET", "/form", nil); form["schema"].([]any)[1].(map[string]any)["actions"] != nil {
		t.Fatal("a gated action is described")
	}
}

// A locked button says why and offers what to do about it. It never runs
// what it is there for.
func TestLockedFieldAction(t *testing.T) {
	state, ran := "locked", 0
	articles := filament.NewResource[*article]("articles").RecordID(func(a *article) string { return a.ID })
	articles.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Textarea("body").Actions(forms.FieldAction{Name: "write", Label: "Write it",
			Confirm: func(context.Context) string { return "Costs 5." },
			Lock: func(context.Context) *forms.ActionLock {
				switch state {
				case "locked":
					return &forms.ActionLock{Hint: "Request access", Help: "It costs extra.", Button: "Request access",
						Run: func(context.Context) (string, error) { state = "asked"; return "We'll email you.", nil }}
				case "asked":
					return &forms.ActionLock{Hint: "You asked for this"}
				}
				return nil
			},
			Run: func(context.Context, forms.FieldActionInput) (forms.FieldActionResult, error) {
				ran++
				return forms.FieldActionResult{Message: "Done"}, nil
			}}))
	})
	articles.CanCreate(func(*filament.Context) bool { return true })
	articles.OnCreate(func(*filament.Context, map[string]any) error { return nil })
	app := golaravel.New()
	filament.NewPanel("shop").Path("/shop").Resources(articles).Register(app)
	call := func(method, path string) (int, string) {
		req := httptest.NewRequest(method, "/shop/api/resources/articles/form"+path, bytes.NewReader([]byte("{}")))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	const press = "/field-action?field=body&action=write"
	for i, step := range []struct {
		method, path string
		code         int
		has, hasNot  string
	}{
		{"GET", "", 200, `"lock":{"hint":"Request access","help":"It costs extra.","button":"Request access"}`, "Costs 5."},
		{"POST", press, 403, "It costs extra.", "Done"}, // an older app doesn't know about locks
		{"POST", press + "&unlock=1", 200, `"lock":{"hint":"You asked for this"}`, "Done"},
		{"POST", press + "&unlock=1", 403, "You asked for this", "Done"},
	} {
		code, body := call(step.method, step.path)
		if code != step.code || !bytes.Contains([]byte(body), []byte(step.has)) || bytes.Contains([]byte(body), []byte(step.hasNot)) {
			t.Errorf("step %d: %d %s", i, code, body)
		}
	}
	state = "" // given while the form was open: asking must not start the work
	if code, body := call("POST", press+"&unlock=1"); code != 200 || ran != 0 {
		t.Errorf("%d %s, ran %d", code, body, ran)
	}
	if code, body := call("POST", press); code != 200 || ran != 1 {
		t.Errorf("%d %s, ran %d", code, body, ran)
	}
}
