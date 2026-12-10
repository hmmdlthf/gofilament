package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/golaravel/golaravel/pkg/imaging"
	"github.com/golaravel/golaravel/pkg/storage"
	gltest "github.com/golaravel/golaravel/pkg/testing"
)

func stageBanner(t *testing.T, app http.Handler, f gltest.FakeFile) (value, url string, status int) {
	t.Helper()
	res := gltest.New(t, app).Request("POST", "/admin/api/resources/media/uploads?field=banner").
		WithToken("good").WithUpload("file", f).Send()
	var out map[string]any
	_ = json.Unmarshal(res.Body(), &out)
	return fmt.Sprint(out["value"]), fmt.Sprint(out["url"]), res.StatusCode()
}

func TestImageSizesAreMadeOnUploadAndKeptWithTheImage(t *testing.T) {
	app, store, media, _ := newMediaApp(t)

	// a JPEG named .png: stored as .jpg, with its sizes, previewed small
	photo := gltest.FakeImage("holiday.jpg", 1000, 600)
	photo.Name = "holiday.png"
	val, preview, status := stageBanner(t, app, photo)
	if status != http.StatusCreated || !strings.Contains(val, ".jpg/") {
		t.Fatalf("staged: %d %q", status, val)
	}
	if !strings.Contains(preview, "@small.webp") {
		t.Fatalf("preview is the small size: %s", preview)
	}
	// 160, 480, 960 (1600 is wider than the photo) + the original
	media.AssertCount("tmp-uploads/media/banner", 4)

	code, out := relDo(t, app, "POST", "/admin/api/resources/media", "good", map[string]any{"title": "A", "banner": val})
	if code >= 300 {
		t.Fatalf("create: %d %v", code, out)
	}
	it := store.items["1"]
	if !strings.HasPrefix(it.Banner, "u/banners/") || !strings.HasSuffix(it.Banner, ".jpg") {
		t.Fatalf("banner: %q", it.Banner)
	}
	for _, s := range []string{"thumb", "small", "medium"} {
		media.AssertExists(storage.ImageSizePath(it.Banner, s))
	}
	media.AssertMissing(storage.ImageSizePath(it.Banner, "large")).AssertDirectoryEmpty("tmp-uploads")

	// the record's file info has a thumbnail
	_, rec := relDo(t, app, "GET", "/admin/api/resources/media/1", "good", nil)
	info := rec["files"].(map[string]any)["banner"].([]any)[0].(map[string]any)
	if !strings.HasSuffix(fmt.Sprint(info["thumb"]), "@small.webp") || !strings.HasSuffix(fmt.Sprint(info["url"]), ".jpg") {
		t.Fatalf("file info: %v", info)
	}

	// replacing the image deletes the old one and all its sizes
	old := it.Banner
	val2, _, _ := stageBanner(t, app, gltest.FakeImage("b.png", 600, 600))
	if code, out := relDo(t, app, "PUT", "/admin/api/resources/media/1", "good", map[string]any{"banner": val2}); code >= 300 {
		t.Fatalf("update: %d %v", code, out)
	}
	media.AssertMissing(old).AssertMissing(storage.ImageSizePath(old, "thumb")).AssertMissing(storage.ImageSizePath(old, "medium"))
	media.AssertExists(storage.ImageSizePath(store.items["1"].Banner, "small"))
	media.AssertCount("u/banners", 3) // the new png, thumb and small

	// a pasted link is kept as it is, and the stored image goes
	cur := store.items["1"].Banner
	link := "https://cdn.example.com/banner.jpg"
	if code, out := relDo(t, app, "PUT", "/admin/api/resources/media/1", "good", map[string]any{"banner": link}); code >= 300 {
		t.Fatalf("link: %d %v", code, out)
	}
	if store.items["1"].Banner != link {
		t.Fatalf("link stored: %q", store.items["1"].Banner)
	}
	media.AssertMissing(cur).AssertCount("u/banners", 0)
	for _, bad := range []string{"javascript:alert(1)", "ftp://x/y.png", "https://x.test/a b.png", "banners/forged.png"} {
		if code, _ := relDo(t, app, "PUT", "/admin/api/resources/media/1", "good", map[string]any{"banner": bad}); code != 422 {
			t.Fatalf("%q: want 422, got %d", bad, code)
		}
	}
	// fields without AllowURL still refuse links
	if code, _ := relDo(t, app, "PUT", "/admin/api/resources/media/1", "good", map[string]any{"photo": link}); code != 422 {
		t.Fatalf("link in a field without AllowURL: %d", code)
	}
}

func TestImageSizesRefuseFilesThatAreNotImages(t *testing.T) {
	app, _, media, _ := newMediaApp(t)
	fake := gltest.FakeFile{Name: "evil.png", Content: []byte("\x89PNG\r\n\x1a\nnot really"), ContentType: "image/png"}
	if _, _, status := stageBanner(t, app, fake); status != http.StatusUnprocessableEntity {
		t.Fatalf("broken png: %d", status)
	}
	// an SVG (allowed by ImageUpload's types) is kept, without sizes
	svg := gltest.FakeFile{Name: "logo.svg", Content: []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`), ContentType: "image/svg+xml"}
	val, _, status := stageBanner(t, app, svg)
	if status != http.StatusCreated || !strings.Contains(val, ".svg/") {
		t.Fatalf("svg: %d %q", status, val)
	}
	media.AssertCount("tmp-uploads/media/banner", 1)
}

func TestTransparentImagesKeepTransparencyInTheirSizes(t *testing.T) {
	app, _, media, _ := newMediaApp(t)
	img := image.NewNRGBA(image.Rect(0, 0, 400, 400))
	img.Set(200, 200, color.NRGBA{255, 0, 0, 255})
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	stageBanner(t, app, gltest.FakeFile{Name: "logo.png", Content: b.Bytes(), ContentType: "image/png"})
	for _, f := range media.Files("tmp-uploads/media/banner") {
		if strings.HasSuffix(f, "@thumb.webp") {
			data, _ := media.Get(f)
			got, err := imaging.DecodeBytes(data, imaging.Limits{})
			if err != nil || got.Opaque {
				t.Fatalf("thumb: %v opaque=%v", err, got != nil && got.Opaque)
			}
			return
		}
	}
	t.Fatal("no thumb made")
}

// Deleting a record for good deletes its files and their sizes; a failed
// delete, a soft delete and pasted links keep theirs.
func TestDeletingARecordDeletesItsFiles(t *testing.T) {
	app, store, media, _ := newMediaApp(t)
	create := func(title string) string {
		val, _, status := stageBanner(t, app, gltest.FakeImage(title+".jpg", 900, 600))
		if status != http.StatusCreated {
			t.Fatalf("stage: %d", status)
		}
		code, out := relDo(t, app, "POST", "/admin/api/resources/media", "good", map[string]any{"title": title, "banner": val})
		if code >= 300 {
			t.Fatalf("create: %d %v", code, out)
		}
		for id, it := range store.items {
			if it.Title == title {
				return id
			}
		}
		t.Fatal("not created")
		return ""
	}
	a, b, c := create("a"), create("b"), create("c")
	bannerA, bannerB, bannerC := store.items[a].Banner, store.items[b].Banner, store.items[c].Banner

	// a failed delete keeps the files
	store.failNext = true
	if code, _ := relDo(t, app, "DELETE", "/admin/api/resources/media/"+a, "good", nil); code < 400 {
		t.Fatalf("failing delete: %d", code)
	}
	media.AssertExists(bannerA).AssertExists(storage.ImageSizePath(bannerA, "thumb"))

	if code, out := relDo(t, app, "DELETE", "/admin/api/resources/media/"+a, "good", nil); code >= 300 {
		t.Fatalf("delete: %d %v", code, out)
	}
	media.AssertMissing(bannerA).AssertMissing(storage.ImageSizePath(bannerA, "thumb")).AssertMissing(storage.ImageSizePath(bannerA, "medium"))
	media.AssertExists(bannerB)

	// a soft delete keeps them
	store.res.SoftDeletes()
	if code, _ := relDo(t, app, "DELETE", "/admin/api/resources/media/"+b, "good", nil); code >= 300 {
		t.Fatalf("soft delete: %d", code)
	}
	media.AssertExists(bannerB).AssertExists(storage.ImageSizePath(bannerB, "small"))
	store.res.SoftDeletes(false)

	// bulk delete; a pasted link is left alone
	store.items[b] = &mediaItem{ID: b, Title: "b", Banner: "https://cdn.example.test/b.jpg"}
	if code, out := relDo(t, app, "POST", "/admin/api/resources/media/bulk", "good", map[string]any{"bulk_action": "delete_bulk", "ids": []string{b, c}}); code >= 300 {
		t.Fatalf("bulk delete: %d %v", code, out)
	}
	media.AssertMissing(bannerC).AssertMissing(storage.ImageSizePath(bannerC, "small"))
	media.AssertExists(bannerB) // b's upload was no longer on the record: images:prune's job
}
