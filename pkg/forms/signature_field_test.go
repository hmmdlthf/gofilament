package forms

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func drawing(ink bool) string {
	img := image.NewNRGBA(image.Rect(0, 0, 200, 80))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	if ink {
		for x := 20; x < 180; x++ {
			for y := 40; y < 43; y++ {
				img.Set(x, y, color.Black)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestSignature(t *testing.T) {
	schema := []Component{Signature("signature").Label("Your signature").Required()}
	for name, c := range map[string]struct {
		value any
		ok    bool
	}{
		"missing": {"", false}, "empty box": {drawing(false), false}, "not a picture": {"data:text/html,x", false}, "drawn": {drawing(true), true},
	} {
		_, err := Validate(context.Background(), schema, map[string]any{"signature": c.value}, true)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	ink, err := SignatureInk(drawing(true))
	if err != nil || len(ink) == 0 {
		t.Fatal(err)
	}
	if ink, err := SignatureInk(nil); ink != nil || err != nil {
		t.Fatal(ink, err)
	}
	if h := Signature("s").Render(context.Background(), map[string]any{"s": drawing(true)}, nil); !strings.Contains(h, "<img") {
		t.Fatal(h)
	}
}
