package forms

import (
	"context"
	"strings"
	"testing"
)

func TestOptionImages(t *testing.T) {
	labels := map[string]string{"wood": "On wood", "plain": "Plain"}
	images := map[string]string{"wood": "https://shop.test/wood.webp", "gone": "https://shop.test/gone.webp"}
	for _, c := range []Component{
		Radio("look").Options(labels).OptionImages(images),
		CheckboxList("looks").Options(labels).OptionImages(images),
	} {
		nodes := Describe(context.Background(), []Component{c})
		if len(nodes) != 1 || len(nodes[0].Options) != 2 {
			t.Fatalf("%+v", nodes)
		}
		for _, o := range nodes[0].Options {
			if o.Image != images[o.Value] {
				t.Errorf("%s %s: image %q", nodes[0].Type, o.Value, o.Image)
			}
		}
	}
}

func TestRadioOptionsUsing(t *testing.T) {
	ctx := context.Background()
	field := Radio("look").OptionsUsing(func(context.Context) []Option {
		return []Option{{Value: "z", Label: "First", Image: "https://shop.test/z.webp"}, {Value: "a", Label: "Second"}}
	})
	n := Describe(ctx, []Component{field})[0]
	if len(n.Options) != 2 || n.Options[0].Value != "z" || n.Options[0].Image == "" || !n.DynamicOptions {
		t.Fatalf("%+v", n)
	}
	if html := field.Render(ctx, map[string]any{"look": "a"}, nil); !strings.Contains(html, "Second") || !strings.Contains(html, `value="a" checked`) {
		t.Error(html)
	}
	if _, err := Validate(ctx, []Component{field}, map[string]any{"look": "z"}, true); err != nil {
		t.Error(err)
	}
	if _, err := Validate(ctx, []Component{field}, map[string]any{"look": "gone"}, true); err == nil {
		t.Error("a value that is no option passed")
	}
}
