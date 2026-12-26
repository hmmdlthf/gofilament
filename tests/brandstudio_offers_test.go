package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/brandkit"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/storage"

	"github.com/golaravel/gofilament/pkg/brandstudio"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

// Banners and billboards have a size in centimetres, and an offer whose
// conditions change asks for a new download.
func TestBrandStudioLargeAndOffers(t *testing.T) {
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewGray(image.Rect(0, 0, 60, 40))); err != nil {
		t.Fatal(err)
	}
	storage.RegisterDisk("studio-offers", storage.NewMemoryDriver(""))
	offer := brandkit.Item{Name: "All pots", Price: "20% off", Photo: photo.Bytes(), Code: "POT20", Terms: "Until 31 December"}
	studio, err := brandstudio.New(brandstudio.Config{
		Store:   studioStore(t),
		Account: func(*filament.Context) string { return "clay" },
		Business: func(context.Context, string) (brandkit.Business, error) {
			return brandkit.Business{Name: "Clay & Co"}, nil
		},
		Items: brandstudio.Items{Disk: "studio-offers", Texts: true,
			Find:   func(context.Context, string, string) (brandkit.Item, error) { return offer, nil },
			Search: func(context.Context, string, string, int) []forms.Option { return nil }},
		Key: []byte("secret"), FilesURL: "/brand-files",
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	filament.NewPanel("admin").Path("/admin").Resources(studio.Marketing()).Register(app)
	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/admin/api/resources/marketing"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	made := func(body map[string]any) string {
		t.Helper()
		body["item"], body["made"] = "offer:1", "here"
		code, out := call("POST", "", body)
		if code >= 300 {
			t.Fatalf("%v: %d %v", body, code, out)
		}
		return out["id"].(string)
	}
	row := func(id string) map[string]any {
		t.Helper()
		_, out := call("GET", "", nil)
		for _, r := range out["data"].([]any) {
			if r.(map[string]any)["id"] == id {
				return r.(map[string]any)
			}
		}
		t.Fatal("no row")
		return nil
	}
	page := func(id, more string) string {
		t.Helper()
		_, out := call("GET", "", nil)
		raw, _ := json.Marshal(out)
		for _, part := range strings.Split(strings.ReplaceAll(string(raw), `\u0026`, "&"), `"/brand-files?`)[1:] {
			if q := part[:strings.Index(part, `"`)]; strings.Contains(q, "s="+id) {
				rec := httptest.NewRecorder()
				studio.ServeHTTP(rec, httptest.NewRequest("GET", "/brand-files?"+q+more, nil))
				return rec.Body.String()
			}
		}
		t.Fatal("no link")
		return ""
	}

	banner := made(map[string]any{"size": "banner", "width": "300", "height": 100})
	if r := row(banner); r["kind_label"] != "Banner, 300 × 100 cm" || r["width"] != 300.0 {
		t.Errorf("%v %v", r["kind_label"], r["width"])
	}
	board := made(map[string]any{"size": "billboard", "headline": "Every pot in the shop costs a lot less this week"})
	if r := row(board); r["kind_label"] != "Billboard, 610 × 305 cm" {
		t.Errorf("%v", r["kind_label"])
	}
	if text := page(board, ""); !strings.Contains(text, "one tenth of the size") || strings.Contains(text, "To print yourself") {
		t.Errorf("the billboard's files: %s", text)
	}
	for _, f := range []string{"print", "png"} {
		if body := page(board, "&f="+f); !strings.HasPrefix(body, "%PDF-") && !strings.HasPrefix(body, "\x89PNG") {
			t.Errorf("%s: %.80s", f, body)
		}
	}
	_, out := call("GET", "/"+board, nil)
	if raw, _ := json.Marshal(out); !strings.Contains(string(raw), "at most 7 words") || !strings.Contains(string(raw), "photo is too small") {
		t.Errorf("no tips: %.300s %.600s", raw, raw[max(0, len(raw)-600):])
	}
	for field, v := range map[string]any{"width": "wide", "height": 1} {
		if code, out := call("POST", "", map[string]any{"item": "1", "made": "here", "size": "banner", field: v}); code != 422 || out["errors"].(map[string]any)[field] == nil {
			t.Errorf("%s %v: %d %v", field, v, code, out)
		}
	}

	page(banner, "&f=print")
	if n := row(banner)["notice"]; n != "" {
		t.Errorf("after the download: %v", n)
	}
	offer.Terms = "Until 15 January"
	if n := row(banner)["notice"]; n != "The offer has changed. Download it again" {
		t.Errorf("new terms: %v", n)
	}
	offer.Price = "30% off"
	if n := row(banner)["notice"]; n != "Price is now 30% off. Download it again" {
		t.Errorf("new discount: %v", n)
	}
	before := row(banner)["preview"]
	offer.Text = "For every room of the house"
	if row(banner)["preview"] == before {
		t.Error("the offer's own text isn't in the picture")
	}
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/api/resources/marketing/form", nil))
	if !strings.Contains(rec.Body.String(), "Left empty, the usual one of the product") {
		t.Error("the form doesn't say where an empty text comes from")
	}
}
