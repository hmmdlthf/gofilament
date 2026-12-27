package forms

import (
	"context"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// posted is what a browser sends for a form's checkboxes: the ticked ones,
// and every hidden input.
func posted(page string) url.Values {
	out := url.Values{}
	for _, tag := range regexp.MustCompile(`<input [^>]*>`).FindAllString(page, -1) {
		attr := func(name string) string {
			if m := regexp.MustCompile(`\s` + name + `="([^"]*)"`).FindStringSubmatch(tag); m != nil {
				return m[1]
			}
			return ""
		}
		if attr("type") == "hidden" || strings.Contains(tag, " checked ") {
			out.Add(attr("name"), attr("value"))
		}
	}
	return out
}

func TestUntickedSwitchesAreSent(t *testing.T) {
	ctx := context.Background()
	schema := []Component{
		Toggle("active").Default(true), Toggle("vip"), Toggle("locked").Disabled(),
		CheckboxList("roles").Options(map[string]string{"a": "A", "b": "B"}),
		Repeater("lines").Schema(Toggle("taxed"), CheckboxList("tags").Options(map[string]string{"x": "X"})),
	}
	page := New().Schema(schema...).Fill(map[string]any{
		"active": false, "vip": true, "locked": true, "roles": []any{},
		"lines": []any{map[string]any{"taxed": false, "tags": []any{}}, map[string]any{"taxed": true, "tags": []any{"x"}}},
	}).Render(ctx)
	page = regexp.MustCompile(`(?s)<template.*?</template>`).ReplaceAllString(page, "") // not on the form yet
	got, err := Validate(ctx, schema, ParseFormData(posted(page)), false)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"active": false, "vip": "1", "roles": []string{},
		"lines": []any{map[string]any{"taxed": false, "tags": []string{}}, map[string]any{"taxed": "1", "tags": []string{"x"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

// A field that was not on the page is not changed, and a posted name can't
// reach past the form's own marker.
func TestOnlySwitchesOnTheFormAreOff(t *testing.T) {
	hidden := Toggle("beta").RequiresFeature(func(context.Context) bool { return false })
	page := New().Schema(Toggle("active"), hidden).Render(context.Background())
	got := ParseFormData(posted(page))
	if !reflect.DeepEqual(got, map[string]any{"active": false}) {
		t.Errorf("got %#v", got)
	}
	if got := ParseFormData(url.Values{"name": {"x"}}); !reflect.DeepEqual(got, map[string]any{"name": "x"}) {
		t.Errorf("without a marker: %#v", got)
	}
}

// A switch that has to be on, such as "I agree", is still asked for.
func TestRequiredSwitchOnNewRecords(t *testing.T) {
	schema := []Component{Toggle("agree").Required()}
	data := ParseFormData(posted(New().Schema(schema...).Render(context.Background())))
	if _, err := Validate(context.Background(), schema, data, true); err == nil {
		t.Error("an unticked required switch was accepted")
	}
}

func TestVisibleWhenSwitchPostedByTheWebForm(t *testing.T) {
	schema := []Component{Toggle("gift"), TextInput("note").VisibleWhen("gift", "true"), TextInput("why").VisibleWhen("gift", "false")}
	on, _ := Validate(context.Background(), schema, map[string]any{"gift": "1", "note": "Hi"}, false)
	if on["note"] != "Hi" {
		t.Errorf("ticked: the field it shows was dropped: %v", on)
	}
	off, _ := Validate(context.Background(), schema, map[string]any{"gift": false, "why": "No"}, false)
	if off["why"] != "No" {
		t.Errorf("unticked: %v", off)
	}
}

func TestCheckboxListTicksSavedValues(t *testing.T) {
	type role string
	for name, saved := range map[string]any{
		"text": []string{"a", "b"}, "JSON": []any{"a", "b"}, "own type": []role{"a", "b"},
	} {
		out := CheckboxList("r").Options(map[string]string{"a": "A", "b": "B", "c": "C"}).Render(context.Background(), map[string]any{"r": saved}, nil)
		if n := strings.Count(out, " checked "); n != 2 {
			t.Errorf("%s: %d ticked, want 2:\n%s", name, n, out)
		}
	}
	out := CheckboxList("r").Options(map[string]string{"1": "A", "2": "B"}).Render(context.Background(), map[string]any{"r": []any{float64(2)}}, nil)
	if !strings.Contains(out, `value="2" checked`) || strings.Contains(out, `value="1" checked`) {
		t.Errorf("numbers:\n%s", out)
	}
}

func TestHintsAndErrorsOnEveryField(t *testing.T) {
	opts := map[string]string{"a": "A"}
	for name, f := range map[string]Component{
		"date": Hint(DatePicker("f"), "A <hint>"), "datetime": Hint(DateTimePicker("f"), "A <hint>"),
		"time": Hint(TimePicker("f"), "A <hint>"), "select": Hint(Select("f").Options(opts), "A <hint>"),
		"radio": Hint(Radio("f").Options(opts), "A <hint>"), "checkboxes": Hint(CheckboxList("f").Options(opts), "A <hint>"),
		"key value": Hint(KeyValue("f"), "A <hint>"), "code": Hint(CodeEditor("f"), "A <hint>"),
	} {
		out := f.Render(context.Background(), nil, map[string]string{"f": "Is <wrong>"})
		if !strings.Contains(out, "A &lt;hint&gt;") {
			t.Errorf("%s shows no hint:\n%s", name, out)
		}
		if !strings.Contains(out, "Is &lt;wrong&gt;") {
			t.Errorf("%s shows no error:\n%s", name, out)
		}
		if plain := f.Render(context.Background(), nil, nil); strings.Contains(plain, "#ef4444") {
			t.Errorf("%s shows an error without one", name)
		}
	}
	if out := Toggle("f").Render(context.Background(), nil, map[string]string{"f": "Is required."}); !strings.Contains(out, "Is required.") {
		t.Errorf("toggle shows no error:\n%s", out)
	}
}
