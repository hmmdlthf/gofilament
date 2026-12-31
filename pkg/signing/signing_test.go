package signing

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/signing"

	"github.com/golaravel/gofilament/pkg/forms"
)

type fake struct {
	res *ai.Response
	err error
}

func (f fake) Complete(context.Context, ai.Request) (*ai.Response, error) { return f.res, f.err }

func TestEditor(t *testing.T) {
	ctx := context.Background()
	in := forms.FieldActionInput{State: map[string]any{"title": "Agreement", "body": "1.1 Notice is 30 days, {{partner.name}}.", "ask": "60 days"}}
	e := Editor{AI: fake{res: &ai.Response{ToolCalls: []ai.ToolCall{{ID: "1", Name: "change_text", Args: map[string]any{
		"changes": []any{map[string]any{"find": "30 days, {{partner.name}}", "replace": "60 days"}}, "summary": "Notice is 60 days."}}}}}}
	res, err := forms.RunFieldAction(ctx, e.Field("ask"), "ai", in)
	if err != nil || res.Set["body"] != "1.1 Notice is 60 days." || !strings.Contains(res.Message, "{{partner.name}}") {
		t.Fatalf("%+v %v", res, err)
	}
	res, err = forms.RunFieldAction(ctx, e.Field("ask"), "prompt", in)
	if err != nil || !strings.Contains(res.Copy.Texts[0].Text, "What to change: 60 days") {
		t.Fatalf("%+v %v", res, err)
	}
	var p *Problem
	for _, c := range []struct {
		err    error
		status int
	}{{ai.ErrOverBudget, 402}, {errors.New("secret detail"), 502}} {
		_, err = forms.RunFieldAction(ctx, Editor{AI: fake{err: c.err}}.Field("ask"), "ai", in)
		if !errors.As(err, &p) || p.Status != c.status || strings.Contains(err.Error(), "secret") {
			t.Fatal(err)
		}
	}
	// without AI only the prompt is there
	if _, err = forms.RunFieldAction(ctx, Editor{}.Field("ask"), "ai", in); !errors.Is(err, forms.ErrNoFieldAction) {
		t.Fatal(err)
	}
}

func TestRule(t *testing.T) {
	if Rule("paper") != signing.OnPaper || Rule("x") != signing.Choice || Rule(nil) != signing.Choice {
		t.Fatal("rules")
	}
}
