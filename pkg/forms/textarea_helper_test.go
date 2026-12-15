package forms

import (
	"context"
	"strings"
	"testing"
)

func TestTextareaRendersHelperText(t *testing.T) {
	out := Textarea("rules").Label("Rules").HelperText("One <rule> per line.").Render(context.Background(), nil, nil)
	if !strings.Contains(out, `<p class="form-helper">One &lt;rule&gt; per line.</p>`) {
		t.Fatalf("textarea should show its helper text, escaped:\n%s", out)
	}
	if plain := Textarea("rules").Render(context.Background(), nil, nil); strings.Contains(plain, "form-helper") {
		t.Fatalf("no helper text, no helper line:\n%s", plain)
	}
}
