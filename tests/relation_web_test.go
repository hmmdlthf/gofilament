package tests

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/storage"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

type relWebApp struct {
	*golaravel.Engine
	dir     string
	parts   map[string]map[string]any
	mayEdit bool
}

// newRelWebApp is a web panel with parents 1 whose "parts" have a file and
// a password, and whose "notes" are read-only.
func newRelWebApp(t *testing.T) *relWebApp {
	t.Helper()
	a := &relWebApp{dir: t.TempDir(), mayEdit: true, parts: map[string]map[string]any{
		"5": {"id": "5", "name": "Bolt", "secret": "hash-5"}, "6": {"id": "6", "name": "Nut"},
	}}
	drv, err := storage.NewLocalDriver(a.dir, "/files")
	if err != nil {
		t.Fatal(err)
	}
	disk := "relweb-" + t.Name()
	storage.RegisterDisk(disk, drv)
	id := func(r map[string]any) string { return fmt.Sprint(r["id"]) }
	cols := func(tb *tables.Table[map[string]any]) *tables.Table[map[string]any] {
		return tb.Columns(tables.TextColumn[map[string]any]("name"))
	}
	parts := filament.NewRelationManager[map[string]any]("parts", "Parts").RecordID(id).Table(cols).
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(forms.TextInput("name").Required().Live(), forms.TextInput("secret").Password(),
				forms.ImageUpload("pic").Disk(disk).Directory("pics").MaxSize(1))
		}).
		OnList(func(*filament.Context, string, string, string, string, int, int) ([]map[string]any, int, error) {
			var out []map[string]any
			for _, k := range []string{"5", "6", "7"} {
				if a.parts[k] != nil {
					out = append(out, a.parts[k])
				}
			}
			return out, len(out), nil
		}).
		OnFind(func(_ *filament.Context, _, child string) (map[string]any, error) {
			if a.parts[child] == nil {
				return nil, errors.New("no")
			}
			return a.parts[child], nil
		}).
		OnCreate(func(_ *filament.Context, _ string, data map[string]any) error {
			data["id"] = "7"
			a.parts["7"] = data
			return nil
		}).
		OnUpdate(func(_ *filament.Context, _, child string, data map[string]any) error {
			for k, v := range data {
				a.parts[child][k] = v
			}
			return nil
		}).
		Versioned(func(r map[string]any) string { return "v" + fmt.Sprint(r["name"]) }).
		OnDelete(func(_ *filament.Context, _, child string) error { delete(a.parts, child); return nil })
	notes := filament.NewRelationManager[map[string]any]("notes", "Notes").RecordID(id).Table(cols).
		OnList(func(*filament.Context, string, string, string, string, int, int) ([]map[string]any, int, error) {
			return []map[string]any{{"id": "9", "name": "Note"}}, 1, nil
		})
	res := filament.NewResource[map[string]any]("items").RecordID(id).
		OnFind(func(*filament.Context, string) (map[string]any, error) { return map[string]any{"id": "1"}, nil }).
		CanEdit(func(*filament.Context, map[string]any) bool { return a.mayEdit })
	res.Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("name")) })
	res.Relations(parts, notes)
	a.Engine = golaravel.New()
	if err := filament.NewPanel("relweb").Path("/admin").Resource(res).Register(a.Engine); err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *relWebApp) get(path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

func TestRelationWindowsHaveTheirOwnForms(t *testing.T) {
	a := newRelWebApp(t)
	body := a.get("/admin/items/1/edit").Body.String()

	// Every Save button names a form that exists once, and every Edit and
	// New link has a dialog.
	seen := map[string]int{}
	for _, m := range regexp.MustCompile(`\sid="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		seen[m[1]]++
	}
	for id, n := range seen {
		if n > 1 {
			t.Errorf("id %q is on the page %d times", id, n)
		}
	}
	buttons := regexp.MustCompile(`type="submit" form="([^"]+)"`).FindAllStringSubmatch(body, -1)
	if len(buttons) != 4 { // the record, New, two Edits
		t.Errorf("%d Save buttons", len(buttons))
	}
	for _, m := range buttons {
		if !strings.Contains(body, `<form id="`+m[1]+`"`) {
			t.Errorf("a Save button names the missing form %q", m[1])
		}
	}
	for _, u := range []string{"parts/create", "parts/5/edit", "parts/6/edit"} {
		for _, attr := range []string{"href", "data-modal-for"} {
			if want := attr + `="/admin/items/1/relations/` + u + `"`; !strings.Contains(body, want) {
				t.Errorf("no %s", want)
			}
		}
	}
	if strings.Contains(body, "hash-5") {
		t.Error("a stored password is in the page")
	}
	if a.parts["5"]["secret"] != "hash-5" {
		t.Error("showing the page changed the record")
	}
	if strings.Contains(body, "relations/notes/") && regexp.MustCompile(`href="[^"]*relations/notes/(create|9/)`).MatchString(body) {
		t.Error("a read-only relation offers New, Edit or Delete")
	}
	if rec := a.get("/admin/items/1/relations/parts/5/edit"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `value="Bolt"`) {
		t.Errorf("the form as a page: %d", rec.Code)
	}
	if rec := a.get("/admin/items/1/relations/parts/99/edit"); rec.Code != 404 {
		t.Errorf("an unknown record: %d", rec.Code)
	}
}

func TestRelationWindowSaves(t *testing.T) {
	a := newRelWebApp(t)
	const base = "/admin/items/1/relations/parts/"
	png := string(pngBytes)

	rec := postForm(a, base+"create", formPart{name: "name", value: "Screw"}, formPart{name: "pic", file: "a.png", value: png})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/items/1/edit" {
		t.Fatalf("create: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	key := fmt.Sprint(a.parts["7"]["pic"])
	if _, err := os.Stat(filepath.Join(a.dir, key)); err != nil || !strings.HasPrefix(key, "pics/") {
		t.Fatalf("the picture is stored: %q %v", key, err)
	}

	// refused: nothing saved, the entries and the Save button are there
	rec = postForm(a, base+"7/edit", formPart{name: "name", value: ""}, formPart{name: "pic_existing", value: key})
	if body := rec.Body.String(); rec.Code != 422 || a.parts["7"]["name"] != "Screw" ||
		!strings.Contains(body, `role="alert"`) || !strings.Contains(body, `form="form_rel_parts_edit_7"`) || !strings.Contains(body, key) {
		t.Fatalf("refused edit: %d", rec.Code)
	}

	// from the view page: back to it, picture kept
	rec = postForm(a, base+"7/edit?from=view", formPart{name: "name", value: "Screw 2"}, formPart{name: "pic_existing", value: key})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/items/1" || a.parts["7"]["name"] != "Screw 2" || a.parts["7"]["pic"] != key {
		t.Fatalf("edit: %d %s %v", rec.Code, rec.Header().Get("Location"), a.parts["7"])
	}

	// a Live field redraws the form without saving
	req := httptest.NewRequest("POST", base+"7/edit", strings.NewReader("name=Typing"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Filament-Live", "true")
	live := httptest.NewRecorder()
	a.ServeHTTP(live, req)
	if live.Code != 200 || a.parts["7"]["name"] != "Screw 2" || !strings.Contains(live.Body.String(), `<form id="form_rel_parts_edit_7"`) || !strings.Contains(live.Body.String(), `value="Typing"`) {
		t.Fatalf("live: %d %v", live.Code, a.parts["7"]["name"])
	}
}

func TestRelationWindowsFollowTheParentsRights(t *testing.T) {
	a := newRelWebApp(t)
	a.mayEdit = false
	body := a.get("/admin/items/1").Body.String()
	if !strings.Contains(body, "2 related records") || strings.Contains(body, `data-modal-for="/`) || regexp.MustCompile(`relations/parts/[^"]*(create|edit|delete)`).MatchString(body) {
		t.Error("someone who may only see the record gets New, Edit or Delete on its related records")
	}
	for _, u := range []string{"create", "5/edit", "5/delete"} {
		if rec := postForm(a, "/admin/items/1/relations/parts/"+u, formPart{name: "name", value: "X"}); rec.Code != http.StatusForbidden {
			t.Errorf("POST %s: %d", u, rec.Code)
		}
	}
	if len(a.parts) != 2 || a.parts["5"]["name"] != "Bolt" {
		t.Errorf("records changed: %v", a.parts)
	}
}

func TestRelationWindowEditConflict(t *testing.T) {
	a := newRelWebApp(t)
	const edit = "/admin/items/1/relations/parts/5/edit"
	if body := a.get(edit).Body.String(); !strings.Contains(body, `value="vBolt"`) {
		t.Fatal("the form does not carry the record's version")
	}
	a.parts["5"]["name"] = "Changed" // by someone else, meanwhile

	rec := postForm(a, edit, formPart{name: "name", value: "Mine"}, formPart{name: "_version", value: "vBolt"})
	body := rec.Body.String()
	if rec.Code != http.StatusConflict || a.parts["5"]["name"] != "Changed" {
		t.Fatalf("a stale save: %d, %v", rec.Code, a.parts["5"]["name"])
	}
	if !strings.Contains(body, ">Overwrite</button>") || !strings.Contains(body, `value="Mine"`) || !strings.Contains(body, `value="vChanged"`) {
		t.Fatal("the page should keep the entry, take the new version and offer Overwrite")
	}
	rec = postForm(a, edit, formPart{name: "name", value: "Mine"}, formPart{name: "_version", value: "vChanged"})
	if rec.Code != http.StatusSeeOther || a.parts["5"]["name"] != "Mine" {
		t.Fatalf("overwrite: %d, %v", rec.Code, a.parts["5"]["name"])
	}
}
