package forms

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

func TestValidGuideKey(t *testing.T) {
	for key, want := range map[string]bool{
		"form.tickets.subject":  true,
		"":                      false,
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
		"form.t.items[0][x]":    false,
		"form.t.a b":            false,
	} {
		if got := ValidGuideKey(key); got != want {
			t.Errorf("ValidGuideKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func guideTestForm() *Form {
	return New().Schema(
		Section("Details").Schema(
			TextInput("subject"),
			TextInput("secret").Password(),
			Select("status").Options(map[string]string{"open": "Open"}),
			Textarea("body"),
		),
	)
}

// tagWith returns the first HTML tag that contains attr.
func tagWith(out, attr string) string {
	i := strings.Index(out, attr)
	if i < 0 {
		return ""
	}
	start := strings.LastIndex(out[:i], "<")
	end := strings.Index(out[i:], ">")
	return out[start : i+end+1]
}

func TestRenderChildMarksFields(t *testing.T) {
	out := guideTestForm().Render(WithGuidePrefix(context.Background(), "form.tickets"))
	for key, tag := range map[string]string{
		"form.tickets.subject": "<input",
		"form.tickets.status":  "<select",
		"form.tickets.body":    "<textarea",
		"form.tickets.secret":  "<input",
	} {
		got := tagWith(out, `data-guide="`+key+`"`)
		if !strings.HasPrefix(got, tag) {
			t.Errorf("mark %s on %q, want a %s tag", key, got, tag)
		}
	}
	if got := tagWith(out, `data-guide="form.tickets.secret"`); !strings.Contains(got, "data-guide-private") {
		t.Errorf("password tag %q lacks data-guide-private", got)
	}
	if got := tagWith(out, `data-guide="form.tickets.subject"`); strings.Contains(got, "data-guide-private") {
		t.Errorf("subject tag %q is private", got)
	}
}

func TestRenderChildNoPrefixNoMarks(t *testing.T) {
	if out := guideTestForm().Render(context.Background()); strings.Contains(out, "data-guide") {
		t.Error("form without a guide prefix has data-guide marks")
	}
}

var guideAttrs = regexp.MustCompile(` data-guide(-private)?(="[^"]*")?`)

func TestRenderChildSkipsInvalidKeys(t *testing.T) {
	f := func() *Form { return New().Schema(Repeater("items").Schema(TextInput("name"))) }
	plain := f().Render(context.Background())
	marked := f().Render(WithGuidePrefix(context.Background(), "form.tickets"))
	if strings.Contains(marked, `data-guide="form.tickets.items[`) {
		t.Error("a repeater row field got an invalid key")
	}
	if guideAttrs.ReplaceAllString(marked, "") != plain {
		t.Error("marking changed the form beyond its data-guide attributes")
	}
}

func TestMarkFieldSkipsHiddenAndKeepsOthers(t *testing.T) {
	in := `<input type="hidden" name="ok" value="0"><input type="checkbox" name="ok" value="1"><input name="okay">`
	got := MarkField(in, "ok", "form.t.ok", false)
	want := `<input type="hidden" name="ok" value="0"><input data-guide="form.t.ok" type="checkbox" name="ok" value="1"><input name="okay">`
	if got != want {
		t.Errorf("markField = %s\nwant %s", got, want)
	}
	if got := MarkField(`<select name="tags[]"></select>`, "tags", "form.t.tags", false); got != `<select data-guide="form.t.tags" name="tags[]"></select>` {
		t.Errorf("array field: %s", got)
	}
	if got := MarkField(`<div>none</div>`, "x", "form.t.x", false); got != `<div>none</div>` {
		t.Errorf("no field: %s", got)
	}
}

func TestRadioMarkedOnItsWrapper(t *testing.T) {
	f := New().Schema(Radio("priority").Label("Priority").Options(map[string]string{"low": "Low", "high": "High"}))
	out := f.Render(WithGuidePrefix(context.Background(), "form.tickets"))
	tag := tagWith(out, `data-guide="form.tickets.priority"`)
	if !strings.HasPrefix(tag, "<div") || !strings.Contains(tag, `data-guide-kind="radio"`) || !strings.Contains(tag, `data-guide-label="Priority"`) {
		t.Errorf("radio mark on %q, want the wrapper div with kind radio and label Priority", tag)
	}
	if strings.Count(out, "data-guide=") != 1 {
		t.Errorf("radio group has %d marks, want 1", strings.Count(out, "data-guide="))
	}
}

func TestCheckboxListUnmarked(t *testing.T) {
	f := New().Schema(CheckboxList("tags").Options(map[string]string{"a": "A", "b": "B"}))
	if out := f.Render(WithGuidePrefix(context.Background(), "form.tickets")); strings.Contains(out, "data-guide") {
		t.Error("a checkbox list got a mark; guide.js has no kind for it")
	}
}
