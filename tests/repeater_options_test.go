package tests

import (
	"context"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

// Server-searched selects in the rows of a repeater send the labels of the
// saved values, by "<field>:<value>", and are searched by the field's name.
func TestRepeaterRemoteSelect(t *testing.T) {
	type bill struct {
		ID    int              `json:"id"`
		Lines []map[string]any `json:"lines"`
	}
	names := map[string]string{"40": "Tee", "41": "Cap"}
	res := filament.NewResource[*bill]("bills")
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Repeater("lines").Grid(2).Schema(
			forms.Select("item_id").SearchUsing(
				func(context.Context, string, int) []forms.Option { return []forms.Option{{Value: "41", Label: "Cap"}} },
				func(_ context.Context, v string) string { return names[v] }),
			forms.TextInput("qty"),
		))
	})
	res.OnFind(func(*filament.Context, string) (*bill, error) {
		return &bill{ID: 7, Lines: []map[string]any{{"item_id": 40, "qty": 1}, {"item_id": "41"}, {"item_id": nil}}}, nil
	})
	app := golaravel.New()
	p := filament.NewPanel("admin").Path("/admin").Engine(filament.EngineFlutter)
	p.Resource(res)
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}

	code, form := doJSON(t, app, "GET", "/admin/api/resources/bills/form?id=7", "")
	labels, _ := form["option_labels"].(map[string]any)
	if code != 200 || len(labels) != 2 || labels["item_id:40"] != "Tee" || labels["item_id:41"] != "Cap" {
		t.Errorf("labels: %d %v", code, form["option_labels"])
	}
	code, out := doJSON(t, app, "GET", "/admin/api/resources/bills/form/options?field=item_id&q=c", "")
	if opts, _ := out["options"].([]any); code != 200 || len(opts) != 1 {
		t.Errorf("search: %d %v", code, out)
	}
}
