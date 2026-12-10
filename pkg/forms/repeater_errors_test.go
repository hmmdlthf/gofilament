package forms

import (
	"context"
	"strings"
	"testing"
)

// A row's server errors ("items.0.name") reach the row's own fields, the
// row is outlined in red, and a required list is marked with *.
func TestRepeaterRowErrors(t *testing.T) {
	r := Repeater("items").Label("Items").MinItems(1).Schema(TextInput("name").Label("Name").Required(), TextInput("qty").Label("Qty"))
	state := map[string]any{"items": []any{map[string]any{"name": ""}, map[string]any{"name": "ok"}}}
	out := r.Render(context.Background(), state, map[string]string{
		"items":        "Add at least one item.",
		"items.0.name": "The Name field is required.",
	})
	if !strings.Contains(out, "The Name field is required.") {
		t.Fatalf("row error not shown:\n%s", out)
	}
	if strings.Count(out, rowErrorBox) != 1 {
		t.Fatalf("want exactly the first row outlined, got %d", strings.Count(out, rowErrorBox))
	}
	if !strings.Contains(out, `Items <span style="color:#ef4444;">*</span>`) {
		t.Fatalf("required list not marked:\n%.400s", out)
	}
	if !strings.Contains(out, "Add at least one item.") {
		t.Fatal("list error not shown")
	}
	if !strings.Contains(out, `Name <span style="color:#ef4444;">*</span>`) {
		t.Fatal("required column not marked")
	}
}

func TestBuilderRowErrors(t *testing.T) {
	r := Builder("content").Blocks(Block("heading").Schema(TextInput("text").Label("Text").Required()))
	state := map[string]any{"content": []any{map[string]any{BuilderTypeKey: "heading"}}}
	out := r.Render(context.Background(), state, map[string]string{"content.0.text": "The Text field is required."})
	if !strings.Contains(out, "The Text field is required.") || !strings.Contains(out, rowErrorBox) {
		t.Fatalf("builder row error not shown:\n%s", out)
	}
}
