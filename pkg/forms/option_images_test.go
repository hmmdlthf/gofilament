package forms

import (
	"context"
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
