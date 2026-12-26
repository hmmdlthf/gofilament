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
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

// Panel.ScreenAccess: a screen is hidden, read only or as it was, per user.
func TestScreenAccess(t *testing.T) {
	level := filament.ScreenFull
	ownRule := true
	var ran []string
	did := func(name string) func(context.Context, *bulkTask, map[string]any) error {
		return func(context.Context, *bulkTask, map[string]any) error { ran = append(ran, name); return nil }
	}
	find := func(*filament.Context, string) (*bulkTask, error) { return &bulkTask{1, "A", "open"}, nil }
	list := func() []*bulkTask { return []*bulkTask{{1, "A", "open"}} }

	rel := filament.NewRelationManager[*bulkTask]("parts", "Parts").RecordID(func(*bulkTask) string { return "1" }).
		Table(func(tb *tables.Table[*bulkTask]) *tables.Table[*bulkTask] {
			return tb.Columns(tables.TextColumn[*bulkTask]("title")).Actions(
				tables.Action[*bulkTask]("confirm").Handle(did("confirm")),
				tables.Action[*bulkTask]("file").URL(func(*bulkTask) string { return "/file" }).ReadOnly())
		}).
		OnFind(func(*filament.Context, string, string) (*bulkTask, error) { return list()[0], nil }).
		OnList(func(*filament.Context, string, string, string, string, int, int) ([]*bulkTask, int, error) {
			return list(), 1, nil
		}).
		ActionsOnReadOnlyParents()

	res := filament.NewResource[*bulkTask]("tasks").PluralModelName("Tasks").
		RecordID(func(*bulkTask) string { return "1" }).
		CanCreate(func(*filament.Context) bool { return ownRule })
	res.Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("title")) })
	res.Table(func(tb *tables.Table[*bulkTask]) *tables.Table[*bulkTask] {
		return tb.Columns(tables.TextColumn[*bulkTask]("title")).
			Actions(tables.ViewAction[*bulkTask](), tables.EditAction[*bulkTask](),
				tables.Action[*bulkTask]("close").Handle(did("close")),
				tables.Action[*bulkTask]("pay").URL(func(*bulkTask) string { return "/pay" }),
				tables.Action[*bulkTask]("pdf").URL(func(*bulkTask) string { return "/pdf" }).ReadOnly()).
			HeaderActions(tables.ExportAction[*bulkTask](), tables.Action[*bulkTask]("sync").Handle(did("sync"))).
			BulkActions(tables.ExportBulkAction(), tables.DeleteBulkAction())
	})
	res.OnList(func(*filament.Context, string, string, string, int, int, map[string]string) ([]*bulkTask, int, error) {
		return list(), 1, nil
	})
	res.OnFind(find)
	res.OnCreate(func(*filament.Context, map[string]any) error { ran = append(ran, "create"); return nil })
	res.OnUpdate(func(*filament.Context, string, map[string]any) error { ran = append(ran, "update"); return nil })
	res.OnDelete(func(*filament.Context, string) error { ran = append(ran, "delete"); return nil })
	res.OnDeleteBulk(func(*filament.Context, []string) error { ran = append(ran, "bulk"); return nil })
	res.Relations(rel)

	p := filament.NewPanel("admin").Path("/admin").
		TokenValidator(func(*filament.Context, string) (auth.Authenticatable, error) {
			return &filament.PanelUser{ID: "1", Login: "a"}, nil
		}).
		Resource(res).
		Page(filament.FlutterPage("tools", "Tools")).
		ScreenAccess(func(ctx *filament.Context, slug string) filament.ScreenLevel {
			if ctx.User() == nil {
				t.Error("the rule must know who is signed in")
			}
			return level
		})
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	req := func(method, path, body string) (int, string) {
		rec := bulkReq(app, method, "/admin/api"+path, "application/json", body)
		return rec.Code, rec.Body.String()
	}
	const one, parts = "/resources/tasks/1", "/resources/tasks/1/relations/parts"
	writes := [][3]string{
		{"POST", "/resources/tasks", `{"title":"B"}`}, {"PUT", one, `{"title":"B"}`}, {"DELETE", one, ""},
		{"POST", one + "/actions/close", "{}"}, {"POST", "/resources/tasks/actions/sync", "{}"},
		{"POST", "/resources/tasks/bulk", `{"bulk_action":"delete_bulk","ids":["1"]}`},
		{"POST", parts + "/1/actions/confirm", "{}"},
	}
	shown := func() (rowActions []any, schema string) {
		_, body := req("GET", "/resources/tasks", "")
		var out struct {
			Meta map[string]map[string]any `json:"row_meta"`
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil {
			t.Fatal(err)
		}
		rowActions, _ = out.Meta["1"]["actions"].([]any)
		_, schema = req("GET", "/schema", "")
		return rowActions, schema
	}

	// full: as without the rule
	if acts, schema := shown(); len(acts) != 3 || !strings.Contains(schema, `"sync"`) || !strings.Contains(schema, `"tools"`) {
		t.Fatalf("full: %v", acts)
	}
	for _, w := range writes {
		if code, body := req(w[0], w[1], w[2]); code >= 300 {
			t.Errorf("full %s %s: %d %s", w[0], w[1], code, body)
		}
	}
	if len(ran) != len(writes) {
		t.Fatalf("ran %v", ran)
	}
	// it only takes away: the resource's own rule still counts
	ownRule = false
	if code, _ := req("POST", "/resources/tasks", `{"title":"B"}`); code != http.StatusForbidden {
		t.Errorf("own rule: %d", code)
	}
	ownRule = true

	level, ran = filament.ScreenReadOnly, nil
	acts, schema := shown()
	if len(acts) != 1 || acts[0] != "pdf" {
		t.Errorf("read only row actions: %v", acts)
	}
	for _, not := range []string{`"sync"`, `"delete_bulk"`} {
		if strings.Contains(schema, not) {
			t.Errorf("read only schema has %s", not)
		}
	}
	for _, want := range []string{`"export_bulk"`, `"tools"`} {
		if !strings.Contains(schema, want) {
			t.Errorf("read only schema lacks %s", want)
		}
	}
	for _, w := range writes {
		if code, _ := req(w[0], w[1], w[2]); code < 400 {
			t.Errorf("read only %s %s: %d", w[0], w[1], code)
		}
	}
	if code, body := req("GET", parts, ""); code != 200 || !strings.Contains(body, "/file") {
		t.Errorf("read only relation: %d %s", code, body)
	}
	if len(ran) > 0 {
		t.Errorf("read only ran %v", ran)
	}

	level = filament.ScreenHidden
	for _, g := range []string{"/resources/tasks", one, parts} {
		if code, _ := req("GET", g, ""); code < 400 {
			t.Errorf("hidden %s: %d", g, code)
		}
	}
	for _, w := range writes {
		if code, _ := req(w[0], w[1], w[2]); code < 400 {
			t.Errorf("hidden %s %s: %d", w[0], w[1], code)
		}
	}
	if _, body := req("GET", "/schema", ""); strings.Contains(body, `"slug":"tasks"`) || strings.Contains(body, `"tools"`) {
		t.Error("hidden screens are in the schema")
	}
	if len(ran) > 0 {
		t.Errorf("hidden ran %v", ran)
	}
}
