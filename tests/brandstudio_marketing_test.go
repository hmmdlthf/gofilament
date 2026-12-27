package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/brandstudio"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/hmmdlthf/golaravel/pkg/ai/describe"
	"github.com/hmmdlthf/golaravel/pkg/ai/images"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/storage"
)

func TestBrandStudioMarketing(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 60, 40))
	var photo bytes.Buffer
	if err := png.Encode(&photo, img); err != nil {
		t.Fatal(err)
	}
	disk := storage.NewMemoryDriver("")
	storage.RegisterDisk("studio-marketing", disk)
	price := "Rs. 1,250"
	var asked []brandstudio.Suggestion
	var pictures []images.Request
	var refuse error
	studio, err := brandstudio.New(brandstudio.Config{
		Store:   studioStore(t),
		Account: func(ctx *filament.Context) string { return ctx.Header("X-Account") },
		Business: func(context.Context, string) (brandkit.Business, error) {
			return brandkit.Business{Name: "Clay & Co", Phone: "077 123"}, nil
		},
		Marketing: brandstudio.Access{CanManage: func(ctx *filament.Context) bool { return ctx.Header("X-Role") != "viewer" }},
		Items: brandstudio.Items{
			Disk: "studio-marketing",
			Find: func(_ context.Context, account, id string) (brandkit.Item, error) {
				switch {
				case account != "clay" || price == "" || id == "404":
					return brandkit.Item{}, brandstudio.ErrNoItem
				case id == "2":
					return brandkit.Item{Name: "No photo", Price: "Rs. 5"}, nil
				}
				return brandkit.Item{Name: "Clay pot", Price: price, Photo: photo.Bytes(), Link: "https://clay.example/pot"}, nil
			},
			Search: func(_ context.Context, account, q string, _ int) []forms.Option {
				return []forms.Option{{Value: "1", Label: "Clay pot " + q + " of " + account}}
			},
			Label: func(_ context.Context, _, id string) string { return "Pot " + id },
			Suggest: func(_ *filament.Context, account string, ask brandstudio.Suggestion) (describe.Advert, error) {
				asked = append(asked, ask)
				return describe.Advert{Headline: "Made by hand", Text: "In Kandy."}, nil
			},
			Picture: func(_ *filament.Context, account string, r images.Request) ([]byte, error) {
				pictures = append(pictures, r)
				return photo.Bytes(), refuse
			},
			CanPicture:  func(ctx *filament.Context) bool { return ctx.Header("X-Role") != "no-ai" },
			PictureNote: func(*filament.Context) string { return "This uses about 71 credits." },
			PictureLock: func(ctx *filament.Context) *forms.ActionLock {
				if ctx.Header("X-Role") == "locked" {
					return &forms.ActionLock{Hint: "Ask for it"}
				}
				return nil
			},
			CanSuggest: func(ctx *filament.Context) bool { return ctx.Header("X-Role") != "no-ai" },
			Languages:  []forms.Option{{Value: "English", Label: "English"}, {Value: "Sinhala", Label: "සිංහල"}},
		},
		Key: []byte("secret"), FilesURL: "/brand-files",
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	filament.NewPanel("admin").Path("/admin").Resources(studio.Marketing()).Register(app)
	send := func(method, path, mime string, body []byte, headers ...string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, "/admin/api/resources/marketing"+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", mime)
		req.Header.Set("X-Account", "clay")
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	call := func(method, path string, body any, headers ...string) (int, map[string]any) {
		t.Helper()
		if m, isMap := body.(map[string]any); isMap && method == "POST" && path == "" { // as the form starts
			for k, v := range map[string]string{"size": "a5", "made": "here"} {
				if m[k] == nil {
					m[k] = v
				}
			}
		}
		raw, _ := json.Marshal(body)
		return send(method, path, "application/json", raw, headers...)
	}
	ok := func(method, path string, body any) map[string]any {
		t.Helper()
		code, out := call(method, path, body)
		if code >= 300 {
			t.Fatalf("%s %s: %d %v", method, path, code, out)
		}
		return out
	}
	rows := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, r := range ok("GET", "", nil)["data"].([]any) {
			out[r.(map[string]any)["id"].(string)] = r.(map[string]any)
		}
		return out
	}
	upload := func(field, name, mime string, data []byte) string {
		t.Helper()
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, _ := w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="file"; filename="` + name + `"`}, "Content-Type": {mime}})
		_, _ = part.Write(data)
		_ = w.Close()
		code, out := send("POST", "/uploads?field="+field, w.FormDataContentType(), body.Bytes())
		raw, _ := json.Marshal(out)
		_, v, found := strings.Cut(string(raw), `"tmp:`)
		if code >= 300 || !found {
			t.Fatalf("upload %d %s", code, raw)
		}
		return "tmp:" + v[:strings.Index(v, `"`)]
	}

	// a link from the product opens the form with the product chosen
	link, _ := url.Parse(filament.CreateLink("/admin/", brandstudio.SlugMarketing, map[string]string{"item": "1", "size": "story", "upload": "x", "nope": "y"}))
	if link.Path != "/admin/marketing/create" {
		t.Errorf("link %s", link)
	}
	form := ok("GET", "/form?"+link.RawQuery, nil)
	if raw, _ := json.Marshal([]any{form["state"], form["option_labels"]}); string(raw) != `[{"item":"1","size":"story"},{"item":"Pot 1"}]` {
		t.Errorf("prefilled %s", raw)
	}

	if raw, _ := json.Marshal(ok("GET", "/form/options?field=item&q=bl", nil)); !strings.Contains(string(raw), `"Clay pot bl of clay"`) {
		t.Errorf("the search doesn't know the account: %s", raw)
	}

	// the cards show the picture, the name, the kind and the notice
	rec, req := httptest.NewRecorder(), httptest.NewRequest("GET", "/admin/api/schema", nil)
	req.Header.Set("X-Account", "clay")
	app.ServeHTTP(rec, req)
	var schema struct {
		Resources []struct {
			Slug    string
			Columns []struct{ Name string }
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &schema); err != nil {
		t.Fatal(err)
	}
	cols := ""
	for _, r := range schema.Resources {
		for _, c := range r.Columns {
			if r.Slug == brandstudio.SlugMarketing {
				cols += c.Name + " "
			}
		}
	}
	if cols != "preview title kind_label notice " {
		t.Errorf("the cards show %q", cols)
	}

	// a design needs a product with a picture
	for field, body := range map[string]map[string]any{
		"item": {}, "picture": {"item": "2"}, "upload": {"item": "1", "made": "upload"}, "headline": {"item": "1", "headline": "🎂"},
	} {
		if code, out := call("POST", "", body); code < 400 || out["errors"] == nil || out["errors"].(map[string]any)[field] == nil {
			t.Errorf("%s: %d %v", field, code, out)
		}
	}
	id := ok("POST", "", map[string]any{"item": "1", "size": "a5", "headline": "Handmade"})["id"].(string)
	post := ok("POST", "", map[string]any{"item": "1", "size": "square", "title": "For Facebook"})["id"].(string)
	row := rows()[id]
	if row["title"] != "Clay pot, Leaflet, A5" || row["kind_label"] != "Leaflet, A5" || row["notice"] != "" || !strings.HasPrefix(row["preview"].(string), "data:image/jpeg") {
		t.Errorf("%.400v", row)
	}
	// another picture in place of the product's
	other := ok("POST", "", map[string]any{"item": "2", "picture": upload("picture", "a.png", "image/png", photo.Bytes())})["id"].(string)
	if p := rows()[other]["picture"].(string); !strings.HasPrefix(p, "brand-studio/clay/") || !disk.Exists(p) {
		t.Errorf("picture kept at %q", p)
	}

	files := func(id string) string {
		t.Helper()
		raw, _ := json.Marshal(ok("GET", "", nil))
		for _, part := range strings.Split(strings.ReplaceAll(string(raw), `\u0026`, "&"), `"/brand-files?`)[1:] {
			if q := part[:strings.Index(part, `"`)]; strings.Contains(q, "s="+id) {
				return "/brand-files?" + q
			}
		}
		t.Fatalf("no link for %s", id)
		return ""
	}
	get := func(url string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		studio.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		return rec
	}
	for f, start := range map[string]string{"print": "%PDF-", "pdf": "%PDF-", "png": "\x89PNG"} {
		if rec := get(files(id) + "&f=" + f); rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), start) {
			t.Errorf("%s: %d", f, rec.Code)
		}
	}
	if rec := get(files(post) + "&f=png"); rec.Code != 200 {
		t.Errorf("post: %d", rec.Code)
	} else if c, err := png.DecodeConfig(rec.Body); err != nil || c.Width != 1080 || c.Height != 1080 {
		t.Errorf("post: %v %v", c, err)
	}

	// a finished design made elsewhere is kept as it is
	pdf := []byte("%PDF-1.4\nmine")
	mine := ok("POST", "", map[string]any{"item": "1", "made": "upload", "upload": upload("upload", "mine.pdf", "application/pdf", pdf)})["id"].(string)
	stored := rows()[mine]["upload"].(string)
	if rec := get(files(mine) + "&f=file"); !bytes.Equal(rec.Body.Bytes(), pdf) || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("finished design: %d %v", rec.Code, rec.Header())
	}
	if code, _ := call("PUT", "/"+mine, map[string]any{"made": "upload", "upload": "brand-studio/other/secret.pdf"}); code < 400 {
		t.Error("a design took a file that wasn't uploaded to it")
	}

	// a new price is noticed on what was downloaded or uploaded
	before, drawn := rows()[id]["updated_at"], rows()[id]["preview"]
	price = "Rs. 1,400"
	all := rows()
	if all[id]["preview"] == drawn {
		t.Error("the picture still shows the old price")
	}
	if all[id]["notice"] != "Price is now Rs. 1,400. Download it again" || all[mine]["notice"] != "Price is now Rs. 1,400" || all[other]["notice"] != "" {
		t.Errorf("notices %v, %v, %v", all[id]["notice"], all[mine]["notice"], all[other]["notice"])
	}
	get(files(id) + "&f=pdf")
	if r := rows()[id]; r["notice"] != "" || r["updated_at"] != before {
		t.Errorf("after the download %v, changed %v", r["notice"], r["updated_at"])
	}
	// drawn here after all: the uploaded file goes
	ok("PUT", "/"+mine, map[string]any{"made": "here"})
	if disk.Exists(stored) || rows()[mine]["made"] != "here" {
		t.Error("the uploaded design stayed")
	}

	// buttons: words and prompts
	press := func(field, action string, state map[string]any, headers ...string) (int, string) {
		code, out := call("POST", "/form/field-action?field="+field+"&action="+action, state, headers...)
		raw, _ := json.Marshal(out)
		return code, string(raw)
	}
	if code, out := press("headline", "suggest", map[string]any{"item": "1", "headline": "Old", "language": "Sinhala"}); code != 200 || !strings.Contains(out, "Made by hand") {
		t.Errorf("suggest %d %s", code, out)
	}
	if len(asked) != 1 || asked[0].Item != "1" || asked[0].Language != "Sinhala" || len(asked[0].Unlike) != 1 {
		t.Errorf("asked %+v", asked)
	}
	if code, out := press("headline", "suggest", map[string]any{}); code < 400 || !strings.Contains(out, "Choose a product first") {
		t.Errorf("without a product: %d %s", code, out)
	}
	if code, _ := press("headline", "suggest", map[string]any{"item": "1"}, "X-Role", "no-ai"); code < 400 {
		t.Error("suggested without AI")
	}
	if code, out := press("upload", "prompt", map[string]any{"item": "1", "size": "square", "headline": "Hello", "picture": "brand-studio/other/x.png"}); code != 200 || !strings.Contains(out, "Headline: Hello") || !strings.Contains(out, "1,400") {
		t.Errorf("design prompt %d %s", code, out)
	}
	if code, out := press("picture", "prompt", map[string]any{"item": "2"}); code != 200 || !strings.Contains(out, "Plain studio") {
		t.Errorf("picture prompt %d %s", code, out)
	}

	// a picture made with AI goes into the form like an uploaded one
	if _, form := call("GET", "/form", nil); !strings.Contains(fmt.Sprint(form), "This uses about 71 credits.") {
		t.Error("the form doesn't say what a picture costs")
	}
	if _, form := call("GET", "/form", nil, "X-Role", "no-ai"); strings.Contains(fmt.Sprint(form), "Make with AI") || strings.Contains(fmt.Sprint(form), "Anything special") {
		t.Error("offered AI pictures to an account without them")
	}
	if _, form := call("GET", "/form", nil, "X-Role", "locked"); !strings.Contains(fmt.Sprint(form), "Ask for it") || strings.Contains(fmt.Sprint(form), "Anything special") {
		t.Error("the locked button is missing, or has its choices")
	}
	made := func(state map[string]any, headers ...string) (int, map[string]any) {
		return call("POST", "/form/field-action?field=picture&action=make", state, headers...)
	}
	code, out := made(map[string]any{"item": "1", "size": "story", "scene": "in-use", "wish": "on a mat"})
	if code != 200 {
		t.Fatalf("make a picture: %d %v", code, out)
	}
	if r := pictures[0]; len(r.Photos) != 1 || r.Height != 1800 || !strings.Contains(r.Prompt, "on a mat") || !strings.Contains(r.Prompt, "Clay pot") || !strings.Contains(r.Prompt, "real place") {
		t.Errorf("asked for %+v", r)
	}
	value := out["set"].(map[string]any)["picture"].(string)
	if f := out["files"].(map[string]any)["picture"].(map[string]any); f["value"] != value || f["name"] != "ai-picture.jpg" || f["url"] == "" {
		t.Errorf("file %v", f)
	}
	kept := ok("POST", "", map[string]any{"item": "1", "picture": value})["id"].(string)
	if ref := rows()[kept]["picture"].(string); !strings.HasPrefix(ref, "brand-studio/clay/") || !disk.Exists(ref) {
		t.Errorf("kept as %q", ref)
	}
	if code, out := made(map[string]any{"item": "2"}); code != 200 || len(pictures[1].Photos) != 0 || !strings.Contains(out["message"].(string), "made one up") {
		t.Errorf("without a photo: %d %v", code, out)
	}
	if code, _ := made(map[string]any{"item": "1"}, "X-Role", "no-ai"); code < 400 || len(pictures) != 2 {
		t.Error("made a picture for an account without them")
	}
	if code, _ := made(map[string]any{"item": "1"}, "X-Role", "locked"); code != 403 || len(pictures) != 2 {
		t.Error("made a picture with a locked button")
	}
	if code, _ := made(map[string]any{"item": "1"}, "X-Role", "viewer"); code < 400 || len(pictures) != 2 {
		t.Error("made a picture for a viewer")
	}
	refuse = errors.New("the AI would not make it")
	if code, out := made(map[string]any{"item": "1"}); code < 400 || out["error"] != refuse.Error() {
		t.Errorf("refused: %d %v", code, out)
	}

	// others
	if code, _ := call("GET", "/"+id, nil, "X-Account", "other"); code != 404 {
		t.Errorf("another account read it: %d", code)
	}
	if code, _ := call("POST", "", map[string]any{"item": "1"}, "X-Role", "viewer"); code != 403 {
		t.Errorf("a viewer made one: %d", code)
	}
	if code, _ := press("picture", "prompt", map[string]any{"item": "1"}, "X-Role", "viewer"); code < 400 {
		t.Error("a viewer pressed a button")
	}

	// the product is gone
	price = ""
	if r := rows()[id]; r["notice"] != "No longer available" || r["preview"] != "" {
		t.Errorf("%.300v", r)
	}
	if rec := get(files(id)); rec.Code != 404 || !strings.Contains(rec.Body.String(), "no longer exists") {
		t.Errorf("gone: %d", rec.Code)
	}
	picture := rows()[other]["picture"].(string)
	ok("DELETE", "/"+other, nil)
	if disk.Exists(picture) {
		t.Error("the picture stayed after its design")
	}
}
