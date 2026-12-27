package forms

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The web form of a Select with Multiple shows every saved choice and sends
// all of them, also from a repeater's row, and an empty list for none.
func TestSelectMultipleOnTheWeb(t *testing.T) {
	ctx := context.Background()
	opts := map[string]string{"a": "A", "b": "B", "c": "C <x>"}
	schema := []Component{
		Select("tags").Options(opts).Multiple(),
		Select("none").Options(opts).Multiple(),
		Select("locked").Options(opts).Multiple(),
		Select("one").Options(opts),
		Repeater("lines").Schema(Select("sizes").Options(opts).Multiple()),
	}
	schema[2].(*SelectField).Disabled()
	page := New().Schema(schema...).Fill(map[string]any{
		"tags": []any{"a", "c"}, "none": []string{}, "locked": []string{"b"}, "one": "b",
		"lines": []any{map[string]any{"sizes": []any{"b", "c"}}, map[string]any{"sizes": []any{}}},
	}).Render(ctx)
	page = regexp.MustCompile(`(?s)<template.*?</template>`).ReplaceAllString(page, "")
	if strings.Contains(page, "C <x>") || strings.Count(page, "<select") != 1 {
		t.Error("a label is not escaped, or a multiple select is a dropdown")
	}
	if n := strings.Count(page, "disabled"); n != 3 {
		t.Errorf("%d disabled controls", n)
	}
	values := posted(page)
	delete(values, "locked[]") // a browser does not send disabled boxes
	got, err := Validate(ctx, schema, ParseFormData(values), false)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"tags": []string{"a", "c"}, "none": []string{},
		"lines": []any{map[string]any{"sizes": []string{"b", "c"}}, map[string]any{"sizes": []string{}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func TestSelectMultipleDefaultHintAndRequired(t *testing.T) {
	ctx := context.Background()
	f := Select("tags").Options(map[string]string{"a": "A", "b": "B"}).Multiple().Default([]string{"b"}).Required()
	out := Hint(f, "Pick some").Render(ctx, map[string]any{}, map[string]string{"tags": "Wrong"})
	if got := posted(out)["tags[]"]; !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("default: %v", got)
	}
	for _, s := range []string{"Pick some", "Wrong"} {
		if !strings.Contains(out, s) {
			t.Errorf("no %q", s)
		}
	}
	none := posted(f.Render(ctx, map[string]any{"tags": []string{}}, nil))
	if _, err := Validate(ctx, []Component{f}, ParseFormData(none), false); err == nil {
		t.Error("nothing chosen was accepted for a required field")
	}
}

// A select that searches on the server shows what is saved, with its label,
// and the first matches to add.
func TestSelectMultipleSearchUsing(t *testing.T) {
	f := Select("users").Multiple().SearchUsing(
		func(_ context.Context, q string, limit int) []Option {
			return []Option{{Value: "1", Label: "Ann"}, {Value: "2", Label: "Bo"}}
		},
		func(_ context.Context, v string) string { return map[string]string{"2": "Bo", "9": "Zed"}[v] })
	out := f.Render(context.Background(), map[string]any{"users": []any{float64(9), "2", ""}}, nil)
	if got := posted(out)["users[]"]; !reflect.DeepEqual(got, []string{"9", "2"}) {
		t.Errorf("ticked %v", got)
	}
	if strings.Count(out, `type="checkbox"`) != 3 || !strings.Contains(out, "Zed") || !strings.Contains(out, "Ann") {
		t.Error(out)
	}
}
