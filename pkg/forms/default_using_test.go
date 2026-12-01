package forms

import (
	"context"
	"strings"
	"testing"
)

type defaultKey struct{}

func TestDefaultUsingIsResolvedPerRequest(t *testing.T) {
	comps := []Component{
		Grid(2).Schema(
			TextInput("code").Default("X").DefaultUsing(func(ctx context.Context) any {
				return ctx.Value(defaultKey{})
			}),
			TextInput("name").Default("plain"),
		),
	}
	ctx := context.WithValue(context.Background(), defaultKey{}, "1001")
	nodes := Describe(ctx, comps)
	got := nodes[0].Children
	if got[0].Default != "1001" {
		t.Fatalf("DefaultUsing not applied: %v", got[0].Default)
	}
	if got[1].Default != "plain" {
		t.Fatalf("static default changed: %v", got[1].Default)
	}
	if again := Describe(context.WithValue(context.Background(), defaultKey{}, "1002"), comps); again[0].Children[0].Default != "1002" {
		t.Fatalf("default not per request: %v", again[0].Children[0].Default)
	}
}

// Every field type chains DefaultUsing, and both the API description and
// the web form use the per-request default.
func TestDefaultUsingOnEveryField(t *testing.T) {
	v := func(x any) func(context.Context) any { return func(context.Context) any { return x } }
	comps := []Component{
		Select("status").Options(map[string]string{"open": "Open", "done": "Done"}).Required().DefaultUsing(v("done")),
		TextInput("qty").Numeric().DefaultUsing(v(7)),
		DatePicker("due").Label("Due").DefaultUsing(v("2026-12-31")),
		DateTimePicker("at").DefaultUsing(v("2026-12-31T09:30")),
		Toggle("active").Label("Active").DefaultUsing(v(true)),
		Textarea("notes").DefaultUsing(v("Hello")),
		Radio("size").Options(map[string]string{"s": "S", "m": "M"}).DefaultUsing(v("m")),
		Hidden("source").DefaultUsing(v("web")),
		TimePicker("opens").DefaultUsing(v("08:00")),
		ColorPicker("tint").DefaultUsing(v("#123456")),
		TagsInput("tags").DefaultUsing(v([]string{"a", "b"})),
		CheckboxList("days").Options(map[string]string{"mon": "Mon", "tue": "Tue"}).DefaultUsing(v([]string{"tue"})),
		Custom("map", "MapPicker").DefaultUsing(v("x")),
	}
	want := map[string]any{"status": "done", "qty": 7, "due": "2026-12-31", "at": "2026-12-31T09:30", "active": true, "notes": "Hello",
		"size": "m", "source": "web", "opens": "08:00", "tint": "#123456", "map": "x"}
	for _, n := range Describe(context.Background(), comps) {
		if w, ok := want[n.Name]; ok && n.Default != w {
			t.Errorf("%s: default %v, want %v", n.Name, n.Default, w)
		}
	}
	html := New().Schema(comps...).Render(context.Background())
	for _, frag := range []string{`<option value="done" selected`, `value="7"`, `value="2026-12-31"`, `value="2026-12-31T09:30"`, "checked",
		">Hello</textarea>", `value="web"`, `value="08:00"`, `#123456`, `"a"`} {
		if !strings.Contains(html, frag) {
			t.Errorf("web form lacks %q", frag)
		}
	}
	// a value in the state wins
	if out := New().Schema(Textarea("notes").DefaultUsing(v("Hello"))).Fill(map[string]any{"notes": "Mine"}).Render(context.Background()); strings.Contains(out, "Hello") {
		t.Error("default replaced a value")
	}
}
