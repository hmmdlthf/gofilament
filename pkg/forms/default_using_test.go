package forms

import (
	"context"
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
