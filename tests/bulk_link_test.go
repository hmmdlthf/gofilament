package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

// A bulk action with URL opens one page about every selected record.
func TestBulkLink(t *testing.T) {
	view, feature := true, true
	res := filament.NewResource[*bulkTask]("tasks").PluralModelName("Tasks")
	res.Table(func(tb *tables.Table[*bulkTask]) *tables.Table[*bulkTask] {
		return tb.Columns(tables.TextColumn[*bulkTask]("title")).BulkActions(
			tables.BulkAction("print").Label("Print").Icon("printer").
				RequiresFeature(func(ctx context.Context) bool {
					// the gate can ask who is signed in
					return feature && filament.FromContext(ctx).User() != nil
				}).
				URL(func(_ context.Context, ids []string) (string, error) {
					if len(ids) > 2 {
						return "", &filament.ActionConflictError{Message: "Too many"}
					}
					return "/print?ids=" + strings.Join(ids, ","), nil
				}))
	})
	res.RecordID(func(x *bulkTask) string { return "1" })
	res.OnList(func(*filament.Context, string, string, string, int, int, map[string]string) ([]*bulkTask, int, error) {
		return []*bulkTask{{1, "A", "open"}}, 1, nil
	})
	res.CanViewAny(func(*filament.Context) bool { return view })
	res.CanDeleteAny(func(*filament.Context) bool { return false }) // opening a page is not deleting
	p := filament.NewPanel("admin").Path("/admin").
		TokenValidator(func(*filament.Context, string) (auth.Authenticatable, error) {
			return &filament.PanelUser{ID: "1", Login: "a"}, nil
		}).Resource(res)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	post := func(body string) (int, map[string]any) {
		rec := bulkReq(app, "POST", "/admin/api/resources/tasks/bulk", "application/json", body)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	if code, out := post(`{"bulk_action":"print","ids":["1","2"]}`); code != 200 || out["url"] != "/print?ids=1,2" {
		t.Fatalf("link: %d %v", code, out)
	}
	if code, _ := post(`{"bulk_action":"print","ids":[]}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("nothing selected: %d", code)
	}
	if code, out := post(`{"bulk_action":"print","ids":["1","2","3"]}`); code != http.StatusConflict || out["error"] == nil {
		t.Fatalf("the function's error: %d %v", code, out)
	}
	if rec := bulkReq(app, "GET", "/admin/api/schema", "", ""); !strings.Contains(rec.Body.String(), `"name":"print","label":"Print","icon":"printer","color":"secondary","link":true`) {
		t.Fatalf("schema: %s", rec.Body.String())
	}
	view = false
	if code, _ := post(`{"bulk_action":"print","ids":["1"]}`); code != http.StatusForbidden {
		t.Fatalf("without the right to see the list: %d", code)
	}
	view, feature = true, false
	if code, _ := post(`{"bulk_action":"print","ids":["1"]}`); code != http.StatusNotFound {
		t.Fatalf("feature off: %d", code)
	}
}
