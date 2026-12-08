package forms

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func sectionsBuilder() *RepeaterComponent {
	return Builder("sections").Label("Sections").Blocks(
		Block("hero").Label("Hero").Icon("photo").MaxItems(1).Schema(
			TextInput("heading").Required().MaxLength(10),
			ImageUpload("image"),
		),
		Block("faq").Label("FAQ").Schema(
			TextInput("heading"),
			Repeater("items").Schema(TextInput("q").Required(), Textarea("a")),
		),
	)
}

func TestBuilderDescribe(t *testing.T) {
	nodes := Describe(context.Background(), []Component{sectionsBuilder()})
	raw, _ := json.Marshal(nodes)
	s := string(raw)
	for _, want := range []string{`"kind":"repeater"`, `"type":"builder"`, `"blocks":[{"kind":"block","name":"hero","label":"Hero"`, `"icon":"photo"`, `"max_items":1`, `"name":"items"`} {
		if !strings.Contains(s, want) {
			t.Errorf("schema lacks %s:\n%s", want, s)
		}
	}
	// children are the union of the blocks' fields (heading once)
	if n := strings.Count(s[:strings.Index(s, `"blocks"`)], `"name":"heading"`); n != 1 {
		t.Errorf("union children should hold heading once, got %d:\n%s", n, s)
	}
}

func TestBuilderValidate(t *testing.T) {
	comps := []Component{sectionsBuilder()}
	out, err := Validate(context.Background(), comps, map[string]any{"sections": []any{
		map[string]any{"type": "hero", "heading": "Hi", "junk": "x"},
		map[string]any{"type": "legacy", "whatever": 1},
		map[string]any{"type": "faq", "items": []any{map[string]any{"q": "Q1", "a": "A1"}}},
	}}, true)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(out["sections"])
	want := `[{"heading":"Hi","type":"hero"},{"type":"legacy","whatever":1},{"items":[{"a":"A1","q":"Q1"}],"type":"faq"}]`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}

	_, err = Validate(context.Background(), comps, map[string]any{"sections": []any{
		map[string]any{"type": "hero"},
		map[string]any{"type": "hero", "heading": "Again"},
		map[string]any{"type": "faq", "items": []any{map[string]any{"a": "no q"}}},
	}}, true)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want validation error, got %v", err)
	}
	for key, want := range map[string]string{
		"sections.0.heading":   "required",
		"sections.1":           "at most 1 Hero",
		"sections.2.items.0.q": "required",
	} {
		if !strings.Contains(ve.Errors[key], want) {
			t.Errorf("%s: got %q, want %q (all: %v)", key, ve.Errors[key], want, ve.Errors)
		}
	}
}

func TestBuilderSchemaHelpers(t *testing.T) {
	b := sectionsBuilder()
	if len(b.GetSchema()) != 3 { // heading, image, items
		t.Fatalf("union: %d", len(b.GetSchema()))
	}
	if s := b.SchemaFor(map[string]any{"type": "faq"}); len(s) != 2 {
		t.Fatalf("faq schema: %d", len(s))
	}
	if b.SchemaFor(map[string]any{"type": "nope"}) != nil {
		t.Fatal("unknown block has no schema")
	}
	if FindField([]Component{b}, "image") == nil {
		t.Fatal("fields inside blocks are found")
	}
	if !(&Form{schema: []Component{b}}).HasUploads() {
		t.Fatal("an image inside a block makes the form multipart")
	}
}

func TestBuilderRenderHTML(t *testing.T) {
	html := sectionsBuilder().Render(context.Background(), map[string]any{"sections": []any{
		map[string]any{"type": "hero", "heading": "Hello"},
	}}, map[string]string{})
	for _, want := range []string{`data-block="hero"`, `name="sections[0][type]" value="hero"`, `name="sections[0][heading]"`, `<template data-block="faq">`, `<option value="faq">FAQ</option>`} {
		if !strings.Contains(html, want) {
			t.Errorf("html lacks %s", want)
		}
	}
}
