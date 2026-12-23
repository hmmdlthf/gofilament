package tests

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/storage"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

type liveApp struct {
	*golaravel.Engine
	dir     string
	saves   []string
	mayEdit bool
}

func newLiveApp(t *testing.T) *liveApp {
	t.Helper()
	a := &liveApp{dir: t.TempDir(), mayEdit: true}
	drv, err := storage.NewLocalDriver(a.dir, "/files")
	if err != nil {
		t.Fatal(err)
	}
	disk := "live-" + t.Name()
	storage.RegisterDisk(disk, drv)
	schema := func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.Tabs(forms.Tab("One").Schema(
				forms.TextInput("title").Live().AfterStateUpdated(func(state any, f *forms.Form) {
					title, _ := state.(string)
					f.SetState("slug", strings.ToLower(title))
				}))),
			forms.TextInput("slug"),
			forms.TextInput("kind").Live().AfterStateUpdated(func(state any, f *forms.Form) { f.SetState("size", state) }),
			forms.TextInput("size"),
			forms.ImageUpload("pic").Disk(disk).Directory("pics"),
		)
	}
	id := func(map[string]any) string { return "1" }
	find := map[string]any{"id": "1", "title": "Old"}
	rel := filament.NewRelationManager[map[string]any]("parts", "Parts").RecordID(id).Form(schema).
		OnFind(func(*filament.Context, string, string) (map[string]any, error) { return find, nil }).
		OnCreate(func(*filament.Context, string, map[string]any) error {
			a.saves = append(a.saves, "part create")
			return nil
		}).
		OnUpdate(func(*filament.Context, string, string, map[string]any) error {
			a.saves = append(a.saves, "part update")
			return nil
		})
	res := filament.NewResource[map[string]any]("items").RecordID(id).
		OnFind(func(_ *filament.Context, id string) (map[string]any, error) {
			if id != "1" {
				return nil, errors.New("no")
			}
			return find, nil
		}).
		CanEdit(func(*filament.Context, map[string]any) bool { return a.mayEdit }).
		OnCreate(func(*filament.Context, map[string]any) error { a.saves = append(a.saves, "create"); return nil }).
		OnUpdate(func(*filament.Context, string, map[string]any) error { a.saves = append(a.saves, "update"); return nil })
	res.Form(schema)
	res.Relations(rel)
	a.Engine = golaravel.New()
	if err := filament.NewPanel("live").Path("/admin").Resource(res).Register(a.Engine); err != nil {
		t.Fatal(err)
	}
	return a
}

// post sends the form as the browser script does while the user types.
func (a *liveApp) post(url string, live bool, fields ...[2]string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, f := range fields {
		_ = w.WriteField(f[0], f[1])
	}
	fw, _ := w.CreateFormFile("pic", "a.png")
	_, _ = fw.Write(pngBytes)
	_ = w.Close()
	req := httptest.NewRequest("POST", url, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if live {
		req.Header.Set("X-Filament-Live", "true")
	}
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	return rec
}

func TestLiveFieldsDoNotSave(t *testing.T) {
	a := newLiveApp(t)
	for _, url := range []string{"/admin/items/create", "/admin/items/1/edit", "/admin/items/1/relations/parts/create", "/admin/items/1/relations/parts/1/edit"} {
		rec := httptest.NewRecorder()
		a.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if page := rec.Body.String(); !strings.Contains(page, `action="`+url+`" enctype="multipart/form-data" data-live>`) {
			t.Errorf("%s: the form does not allow live updates", url)
		}

		rec = a.post(url, true, [2]string{"title", "HELLO"}, [2]string{"slug", "mine"}, [2]string{"kind", "XL"}, [2]string{"size", ""},
			[2]string{"_version", "v1"}, [2]string{"_live_field", "title"}, [2]string{"_live_field", "kind"})
		after, before, ok := strings.Cut(rec.Body.String(), "<template data-live-before>")
		if rec.Code != 200 || !ok {
			t.Fatalf("%s: %d", url, rec.Code)
		}
		for _, want := range []string{`value="HELLO"`, `name="slug" value="hello"`, `name="size" value="XL"`, `name="_version" value="v1"`, `action="` + url + `"`} {
			if !strings.Contains(after, want) {
				t.Errorf("%s: the answer lacks %s", url, want)
			}
		}
		if !strings.Contains(before, `name="slug" value="mine"`) || !strings.Contains(before, `name="size" value=""`) {
			t.Errorf("%s: the form without the hooks has their changes", url)
		}
	}
	if len(a.saves) > 0 {
		t.Errorf("typing saved: %v", a.saves)
	}
	if files, _ := os.ReadDir(a.dir); len(files) > 0 {
		t.Errorf("typing stored files: %v", files)
	}

	// Save still saves
	a.post("/admin/items/create", false, [2]string{"title", "T"})
	a.post("/admin/items/1/edit", false, [2]string{"title", "T"})
	if got := strings.Join(a.saves, ","); got != "create,update" {
		t.Errorf("saves: %s", got)
	}

	a.mayEdit = false
	for _, url := range []string{"/admin/items/1/edit", "/admin/items/1/relations/parts/1/edit"} {
		if rec := a.post(url, true, [2]string{"title", "x"}, [2]string{"_live_field", "title"}); rec.Code != 403 {
			t.Errorf("%s without the right to edit: %d", url, rec.Code)
		}
	}
}

// Other forms, such as those of actions, must not send anything while the
// user types: their address runs the action.
func TestOnlyMarkedFormsAreLive(t *testing.T) {
	f := forms.New().Schema(forms.TextInput("a").Live())
	if strings.Contains(f.Render(context.Background()), "data-live>") {
		t.Error("a form is live without LiveUpdates")
	}
	if !strings.Contains(f.LiveUpdates().Render(context.Background()), "data-live>") {
		t.Error("LiveUpdates does not mark the form")
	}
}

// A hook in a repeater or builder row works on its own row, and reaches the
// rest of the form through Parent.
func TestLiveFieldsInRows(t *testing.T) {
	saves := 0
	line := []forms.Component{
		forms.TextInput("qty").Live().AfterStateUpdated(func(state any, f *forms.Form) {
			f.SetState("sum", fmt.Sprint(state, "x", f.GetState("price")))
			f.Parent().SetState("total", fmt.Sprint(len(f.Parent().GetState("lines").([]map[string]any)), " lines"))
		}),
		forms.TextInput("price"), forms.TextInput("sum"),
	}
	res := filament.NewResource[map[string]any]("orders").
		OnCreate(func(*filament.Context, map[string]any) error { saves++; return nil })
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.TextInput("total"), forms.Repeater("lines").Schema(line...),
			forms.Builder("blocks").Blocks(forms.Block("text").Schema(forms.TextInput("qty")), forms.Block("line").Schema(
				forms.TextInput("qty").Live().AfterStateUpdated(func(state any, f *forms.Form) { f.SetState("twin", state) }), forms.TextInput("twin"))))
	})
	e := golaravel.New()
	if err := filament.NewPanel("rows").Path("/admin").Resource(res).Register(e); err != nil {
		t.Fatal(err)
	}
	a := &liveApp{Engine: e}
	page := httptest.NewRecorder()
	e.ServeHTTP(page, httptest.NewRequest("GET", "/admin/orders/create", nil))
	if !strings.Contains(page.Body.String(), `name="lines[__INDEX__][qty]"`) || !strings.Contains(page.Body.String(), `Filament.liveUpdate('filament-form', this.name)`) {
		t.Error("a row's field does not say which row it is in")
	}

	// rows 2 and 11 are left after others were removed
	rec := a.post("/admin/orders/create", true, [2]string{"total", ""},
		[2]string{"lines[2][qty]", "1"}, [2]string{"lines[2][price]", "10"}, [2]string{"lines[2][sum]", "old"},
		[2]string{"lines[11][qty]", "4"}, [2]string{"lines[11][price]", "20"}, [2]string{"lines[11][sum]", ""},
		[2]string{"blocks[0][type]", "text"}, [2]string{"blocks[0][qty]", "7"},
		[2]string{"blocks[1][type]", "line"}, [2]string{"blocks[1][qty]", "8"}, [2]string{"blocks[1][twin]", ""},
		[2]string{"_live_field", "lines[11][qty]"}, [2]string{"_live_field", "blocks[1][qty]"},
		[2]string{"_live_field", "blocks[0][qty]"}, [2]string{"_live_field", "lines[99][qty]"}, [2]string{"_live_field", "gone[0][qty]"})
	after, before, _ := strings.Cut(rec.Body.String(), "<template data-live-before>")
	for _, want := range []string{`name="total" value="2 lines"`, `name="lines[0][sum]" value="old"`, `name="lines[1][sum]" value="4x20"`, `name="blocks[1][twin]" value="8"`} {
		if !strings.Contains(after, want) {
			t.Errorf("the answer lacks %s", want)
		}
	}
	if strings.Contains(before, "4x20") || strings.Contains(before, "2 lines") {
		t.Error("the form without the hooks has their changes")
	}
	if rec.Code != 200 || saves > 0 {
		t.Errorf("%d, %d saves", rec.Code, saves)
	}
}
