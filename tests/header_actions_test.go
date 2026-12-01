package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

// headerActionResource has list header actions: one that runs, one with a
// form, one only some users may run, one that fails.
func headerActionResource(docs map[string]*actDoc, runs *int) *filament.BaseResource[*actDoc] {
	res := filament.NewResource[*actDoc]("docs")
	res.ModelName("Doc").PluralModelName("Docs")
	res.RecordID(func(d *actDoc) string { return fmt.Sprint(d.ID) })
	res.Table(func(tb *tables.Table[*actDoc]) *tables.Table[*actDoc] {
		return tb.Columns(tables.TextColumn[*actDoc]("number")).
			HeaderActions(
				tables.Action[*actDoc]("post-all").Label("Post all").RequiresConfirmation().
					ModalDescription("Post every open document?").SuccessMessage("All posted").
					Handle(func(ctx context.Context, _ *actDoc, _ map[string]any) error {
						*runs++
						for _, d := range docs {
							d.Posted = true
						}
						return nil
					}),
				tables.Action[*actDoc]("discount-all").Label("Discount all").
					Form(func(f *forms.Form) *forms.Form {
						return f.Schema(forms.TextInput("percent").Numeric().Required())
					}).
					Handle(func(ctx context.Context, _ *actDoc, data map[string]any) error {
						var pct float64
						fmt.Sscan(fmt.Sprint(data["percent"]), &pct)
						for _, d := range docs {
							d.Total = d.Total * (100 - pct) / 100
						}
						return nil
					}),
				tables.Action[*actDoc]("purge").Label("Purge").
					Authorize(func(ctx context.Context, _ *actDoc) bool {
						fc := filament.FromContext(ctx)
						return fc != nil && fc.User() != nil && fc.User().GetAuthIdentifier() == "boss"
					}).
					Handle(func(context.Context, *actDoc, map[string]any) error { return nil }),
				tables.Action[*actDoc]("fail").Label("Fail").
					Handle(func(context.Context, *actDoc, map[string]any) error { return errors.New("nothing to do") }),
			)
	})
	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*actDoc, int, error) {
		return []*actDoc{docs["1"], docs["2"]}, 2, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*actDoc, error) {
		if d, ok := docs[id]; ok {
			return d, nil
		}
		return nil, fmt.Errorf("record not found")
	})
	return res
}

func headerDocs() map[string]*actDoc {
	return map[string]*actDoc{"1": {ID: 1, Number: "PUR-1", Total: 100}, "2": {ID: 2, Number: "PUR-2", Total: 50}}
}

func TestHeaderActionsAPI(t *testing.T) {
	docs, runs := headerDocs(), 0
	p := filament.NewPanel("admin").Path("/admin").Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "good" || token == "boss" {
				return &filament.PanelUser{ID: token, Login: token}, nil
			}
			return nil, fmt.Errorf("bad token")
		}).Resource(headerActionResource(docs, &runs))
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	names := func(token string) []string {
		_, schema := relDo(t, app, "GET", "/admin/api/schema", token, nil)
		table := schema["resource_meta"].(map[string]any)["docs"].(map[string]any)["table"].(map[string]any)
		var out []string
		for _, a := range table["header_actions"].([]any) {
			m := a.(map[string]any)
			if m["custom"] == true {
				out = append(out, fmt.Sprint(m["name"]))
			}
		}
		return out
	}
	if got := strings.Join(names("good"), ","); got != "post-all,discount-all,fail" {
		t.Fatalf("header actions for good: %s", got)
	}
	if got := strings.Join(names("boss"), ","); got != "post-all,discount-all,purge,fail" {
		t.Fatalf("header actions for boss: %s", got)
	}

	code, out := relDo(t, app, "POST", "/admin/api/resources/docs/actions/post-all", "good", nil)
	if code != 200 || out["message"] != "All posted" || runs != 1 || !docs["1"].Posted || !docs["2"].Posted {
		t.Fatalf("run: %d %v runs=%d", code, out, runs)
	}
	code, form := relDo(t, app, "GET", "/admin/api/resources/docs/actions/discount-all/form", "good", nil)
	if code != 200 || form["mode"] != "action" || !strings.Contains(fmt.Sprint(form["schema"]), "percent") {
		t.Fatalf("form: %d %v", code, form)
	}
	if code, _ := relDo(t, app, "POST", "/admin/api/resources/docs/actions/discount-all", "good", map[string]any{}); code != 422 {
		t.Fatalf("missing input should be 422, got %d", code)
	}
	if code, out := relDo(t, app, "POST", "/admin/api/resources/docs/actions/discount-all", "good", map[string]any{"percent": "10"}); code != 200 ||
		out["message"] != "Discount all done" || docs["1"].Total != 90 {
		t.Fatalf("discount: %d %v %v", code, out, docs["1"].Total)
	}
	if code, _ := relDo(t, app, "POST", "/admin/api/resources/docs/actions/purge", "good", nil); code != 422 {
		t.Fatalf("unauthorized: %d", code)
	}
	if code, _ := relDo(t, app, "POST", "/admin/api/resources/docs/actions/purge", "boss", nil); code != 200 {
		t.Fatalf("authorized: %d", code)
	}
	if code, out := relDo(t, app, "POST", "/admin/api/resources/docs/actions/fail", "good", nil); code == 200 || !strings.Contains(fmt.Sprint(out), "nothing to do") {
		t.Fatalf("failing action: %d %v", code, out)
	}
	if code, _ := relDo(t, app, "POST", "/admin/api/resources/docs/actions/nope", "good", nil); code != 422 {
		t.Fatalf("unknown: %d", code)
	}
	// row actions and records still resolve under the same path
	if code, _ := relDo(t, app, "GET", "/admin/api/resources/docs/1", "good", nil); code != 200 {
		t.Fatalf("record: %d", code)
	}
}

func TestHeaderActionsWeb(t *testing.T) {
	docs, runs := headerDocs(), 0
	app := golaravel.New()
	if err := filament.NewPanel("admin").Path("/admin").Resource(headerActionResource(docs, &runs)).Register(app); err != nil {
		t.Fatal(err)
	}
	w := newWebClient(t, app)
	list := w.do("GET", "/admin/docs", nil).Body.String()
	if !strings.Contains(list, `href="/admin/docs/actions/post-all"`) || strings.Contains(list, "/actions/purge") {
		t.Fatalf("list header actions:\n%s", list)
	}
	page := w.do("GET", "/admin/docs/actions/post-all", nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Post every open document?") ||
		!strings.Contains(page.Body.String(), `action="/admin/docs/actions/post-all"`) {
		t.Fatalf("confirm page: %d\n%s", page.Code, page.Body.String())
	}
	token := w.csrfFrom(page.Body.String())
	if rec := w.do("POST", "/admin/docs/actions/post-all", url.Values{}); rec.Code != http.StatusForbidden || runs != 0 {
		t.Fatalf("without CSRF: %d runs=%d", rec.Code, runs)
	}
	if rec := w.do("POST", "/admin/docs/actions/post-all", url.Values{"_token": {token}}); rec.Code != http.StatusSeeOther || runs != 1 {
		t.Fatalf("run: %d runs=%d", rec.Code, runs)
	}
	if rec := w.do("POST", "/admin/docs/actions/discount-all", url.Values{"_token": {token}, "percent": {"50"}}); rec.Code != http.StatusSeeOther || docs["2"].Total != 25 {
		t.Fatalf("discount: %d %v", rec.Code, docs["2"].Total)
	}
	if rec := w.do("GET", "/admin/docs/actions/purge", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unauthorized page: %d", rec.Code)
	}
	if rec := w.do("POST", "/admin/docs/actions/fail", url.Values{"_token": {token}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "nothing to do") {
		t.Fatalf("failing action: %d", rec.Code)
	}
}
