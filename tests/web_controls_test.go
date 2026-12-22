package tests

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/storage"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

// newWebFormApp is a web panel whose "posts" resource takes files in a tab
// and in repeater rows. saved holds the record as last saved.
func newWebFormApp(t *testing.T) (app *golaravel.Engine, dir string, saved *map[string]any) {
	t.Helper()
	dir = t.TempDir()
	drv, err := storage.NewLocalDriver(dir, "/files")
	if err != nil {
		t.Fatal(err)
	}
	disk := "web-" + strings.ReplaceAll(t.Name(), "/", "-")
	storage.RegisterDisk(disk, drv)
	record := map[string]any{"id": "1", "name": "Old"}
	saved = &record
	res := filament.NewResource[map[string]any]("posts")
	res.RecordID(func(r map[string]any) string { return fmt.Sprint(r["id"]) })
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.TextInput("name").Required(),
			forms.Tabs(forms.Tab("Files").Schema(
				forms.ImageUpload("cover").Disk(disk).Directory("covers").MaxSize(1),
				forms.FileUpload("docs").Multiple().Disk(disk).Directory("docs"),
			)),
			forms.Repeater("rows").Schema(forms.TextInput("title"), forms.ImageUpload("pic").Disk(disk).Directory("pics")),
			forms.KeyValue("meta"),
		)
	})
	save := func(data map[string]any) error {
		next := map[string]any{"id": "1"}
		for k, v := range record {
			next[k] = v
		}
		for k, v := range data {
			next[k] = v
		}
		record = next
		return nil
	}
	res.OnCreate(func(_ *filament.Context, data map[string]any) error { return save(data) })
	res.OnUpdate(func(_ *filament.Context, _ string, data map[string]any) error { return save(data) })
	res.OnFind(func(*filament.Context, string) (map[string]any, error) { return record, nil })
	p := filament.NewPanel("webforms").Path("/admin").Resource(res)
	app = golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app, dir, saved
}

type formPart struct{ name, file, value string }

// postForm sends a form as a browser does: the fields, then the files.
func postForm(app http.Handler, path string, parts ...formPart) *httptest.ResponseRecorder {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, p := range parts {
		if p.file == "" {
			_ = w.WriteField(p.name, p.value)
			continue
		}
		fw, _ := w.CreateFormFile(p.name, p.file)
		_, _ = fw.Write([]byte(p.value))
	}
	_ = w.Close()
	req := httptest.NewRequest("POST", path, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

func TestWebFormStoresUploads(t *testing.T) {
	app, dir, saved := newWebFormApp(t)
	png := string(pngBytes)
	exists := func(key any) bool {
		_, err := os.Stat(filepath.Join(dir, fmt.Sprint(key)))
		return fmt.Sprint(key) != "" && err == nil
	}

	rec := postForm(app, "/admin/posts/create",
		formPart{name: "name", value: "First"},
		formPart{name: "cover_existing"}, formPart{name: "cover", file: "a.png", value: png},
		formPart{name: "docs_existing[]"},
		formPart{name: "docs[]", file: "1.txt", value: "one"}, formPart{name: "docs[]", file: "2.txt", value: "two"},
		formPart{name: "rows[3][title]", value: "Row"}, formPart{name: "rows[3][pic]", file: "r.png", value: png},
		formPart{name: "meta", value: `{"a":"1"}`},
	)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	first := *saved
	docs, _ := first["docs"].([]string)
	if len(docs) != 2 || !exists(docs[0]) || !exists(docs[1]) {
		t.Fatalf("both files are stored: %#v", first["docs"])
	}
	if !strings.HasPrefix(fmt.Sprint(first["cover"]), "covers/") || !exists(first["cover"]) {
		t.Fatalf("the cover is stored, not only its name: %#v", first["cover"])
	}
	row, _ := first["rows"].([]any)[0].(map[string]any)
	if row["title"] != "Row" || !exists(row["pic"]) {
		t.Fatalf("a file in a row is stored: %#v", first["rows"])
	}
	if m, _ := first["meta"].(map[string]any); m["a"] != "1" {
		t.Fatalf("key/value pairs: %#v", first["meta"])
	}

	// Replace the cover, keep one of the two documents, keep the row's file.
	rec = postForm(app, "/admin/posts/1/edit",
		formPart{name: "name", value: "Second"},
		formPart{name: "cover_existing", value: fmt.Sprint(first["cover"])}, formPart{name: "cover", file: "b.png", value: png},
		formPart{name: "docs_existing[]"}, formPart{name: "docs_existing[]", value: fmt.Sprint(docs[1])},
		formPart{name: "rows[0][title]", value: "Row"}, formPart{name: "rows[0][pic_existing]", value: fmt.Sprint(row["pic"])},
	)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body)
	}
	second := *saved
	if second["cover"] == first["cover"] || !exists(second["cover"]) || exists(first["cover"]) {
		t.Fatalf("the new cover replaces the old: %v, %v", first["cover"], second["cover"])
	}
	if kept, _ := second["docs"].([]string); len(kept) != 1 || kept[0] != docs[1] || exists(docs[0]) || !exists(docs[1]) {
		t.Fatalf("one document is kept: %#v", second["docs"])
	}
	if r, _ := second["rows"].([]any)[0].(map[string]any); r["pic"] != row["pic"] || !exists(row["pic"]) {
		t.Fatalf("the row's file is kept: %#v", second["rows"])
	}

	// Remove the cover.
	postForm(app, "/admin/posts/1/edit", formPart{name: "name", value: "Third"}, formPart{name: "cover_existing"})
	if third := *saved; fmt.Sprint(third["cover"]) != "" || exists(second["cover"]) {
		t.Fatalf("a removed cover is gone: %#v", third["cover"])
	}

	// A file the record does not hold can't be claimed as an existing one.
	if err := os.WriteFile(filepath.Join(dir, "other.png"), pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	postForm(app, "/admin/posts/1/edit", formPart{name: "name", value: "Fourth"}, formPart{name: "cover_existing", value: "other.png"})
	if fmt.Sprint((*saved)["cover"]) == "other.png" {
		t.Fatal("a posted key of another file was accepted")
	}
}

func TestWebFormKeepsEntriesWhenAFileIsRefused(t *testing.T) {
	app, _, saved := newWebFormApp(t)
	rec := postForm(app, "/admin/posts/create",
		formPart{name: "name", value: "Typed text"},
		formPart{name: "docs[]", file: "ok.txt", value: "fine"},
		formPart{name: "cover", file: "big.png", value: string(pngBytes) + strings.Repeat("x", 2048)})
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || (*saved)["name"] != "Old" {
		t.Fatalf("a file over MaxSize is refused: %d, %v", rec.Code, *saved)
	}
	for _, want := range []string{`role="alert"`, `value="Typed text"`, `>ok.txt<`, `name="docs_existing[]" value="tmp:`, `type="submit" form="filament-form"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the page after a refused file has no %s", want)
		}
	}
	// Saving again uses the file sent the first time.
	tmp := regexp.MustCompile(`name="docs_existing\[\]" value="(tmp:[^"]+)"`).FindStringSubmatch(body)
	if tmp == nil {
		t.Fatal("no waiting file")
	}
	postForm(app, "/admin/posts/create", formPart{name: "name", value: "Again"}, formPart{name: "docs_existing[]", value: tmp[1]})
	if docs, _ := (*saved)["docs"].([]string); len(docs) != 1 || !strings.HasPrefix(fmt.Sprint(docs[0]), "docs/") {
		t.Fatalf("the waiting file is saved: %#v", (*saved)["docs"])
	}
}

// Form controls run on filament.js alone: no markup may need Alpine, and no
// stored value may reach a script.
func TestFormControlsNeedNoAlpineAndEscapeValues(t *testing.T) {
	evil := `'"></textarea></template><script>x</script><img src=x onerror=x>`
	form := forms.New().Schema(forms.Wizard(
		forms.WizardStep("One & two").Schema(
			forms.TagsInput("tags").Suggestions(evil).MaxTags(9), forms.ColorPicker("color"), forms.RichEditor("body"),
			forms.MarkdownEditor("notes").Previewable(true), forms.KeyValue("meta")),
		forms.WizardStep("Three").Schema(
			forms.Tabs(forms.Tab("T").Schema(forms.FileUpload("file"), forms.ImageUpload("face").Avatar())),
			forms.Repeater("rows").Collapsible().Reorderable().Schema(forms.RichEditor("memo"), forms.ImageUpload("pic").Multiple()),
			forms.Builder("blocks").Blocks(forms.Block("hero").Schema(forms.TextInput("title")))),
	)).Fill(map[string]any{
		"tags": []any{evil, "b"}, "color": evil, "body": evil, "notes": evil, "meta": map[string]any{evil: evil}, "file": evil, "face": evil,
		"rows":   []any{map[string]any{"memo": evil, "pic": []any{evil}}},
		"blocks": []any{map[string]any{"type": "hero", "title": evil}},
	})
	html := form.Render(context.Background())
	if m := regexp.MustCompile(`\s(x-[a-z]+|@[a-z]+|:[a-z]+)[a-z.:-]*="`).FindString(html); m != "" {
		t.Errorf("markup that needs Alpine: %s", m)
	}
	for _, bad := range []string{"<script>x", "<img src=x"} {
		if strings.Contains(html, bad) {
			t.Errorf("a stored value is not escaped: %s", bad)
		}
	}
	if n := strings.Count(html, `data-tag="`); n != 2 {
		t.Errorf("tags loaded from JSON ([]any) show: %d", n)
	}
}

func TestStepsAndTabsOpenAtTheFirstError(t *testing.T) {
	fields := func(kind string) forms.Component {
		if kind == "tabs" {
			return forms.Tabs(forms.Tab("A").Schema(forms.TextInput("a")), forms.Tab("B").Schema(forms.Repeater("rows").Schema(forms.TextInput("b"))))
		}
		return forms.Wizard(forms.WizardStep("A").Schema(forms.TextInput("a")), forms.WizardStep("B").Schema(forms.Repeater("rows").Schema(forms.TextInput("b"))))
	}
	for _, kind := range []string{"tabs", "wizard"} {
		open := func(f *forms.Form) string {
			m := regexp.MustCompile(`data-steps="` + kind + `" data-step="(\d)"`).FindStringSubmatch(f.Render(context.Background()))
			if m == nil {
				return "none"
			}
			return m[1]
		}
		if got := open(forms.New().Schema(fields(kind))); got != "1" {
			t.Errorf("%s start at %s", kind, got)
		}
		if got := open(forms.New().Schema(fields(kind)).AddError("rows.0.b", "Wrong")); got != "2" {
			t.Errorf("%s with an error in a row of the second open at %s", kind, got)
		}
	}
}
