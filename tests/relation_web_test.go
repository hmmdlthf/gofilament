package tests

import (
	"context"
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

// relListCall is what a relation table asked OnList for.
type relListCall struct {
	search, sort, dir string
	page, perPage     int
}

func newRelListApp(t *testing.T, total int) (*relWebApp, map[string]*relListCall) {
	t.Helper()
	a := &relWebApp{}
	calls := map[string]*relListCall{}
	id := func(r map[string]any) string { return fmt.Sprint(r["id"]) }
	rel := func(slug string) *filament.BaseRelationManager[map[string]any] {
		calls[slug] = &relListCall{}
		return filament.NewRelationManager[map[string]any](slug, slug).RecordID(id).
			Table(func(tb *tables.Table[map[string]any]) *tables.Table[map[string]any] {
				return tb.Columns(tables.TextColumn[map[string]any]("name")).Poll("30s")
			}).
			Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("name")) }).
			OnList(func(_ *filament.Context, _, search, sort, dir string, page, perPage int) ([]map[string]any, int, error) {
				*calls[slug] = relListCall{search, sort, dir, page, perPage}
				var out []map[string]any
				for i := (page-1)*perPage + 1; i <= min(page*perPage, total); i++ {
					out = append(out, map[string]any{"id": fmt.Sprint(i), "name": fmt.Sprint("Row ", i)})
				}
				return out, total, nil
			}).
			OnUpdate(func(*filament.Context, string, string, map[string]any) error { return nil }).
			OnDelete(func(*filament.Context, string, string) error { return nil })
	}
	res := filament.NewResource[map[string]any]("items").RecordID(id).
		OnFind(func(*filament.Context, string) (map[string]any, error) { return map[string]any{"id": "1"}, nil })
	res.Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("name")) })
	res.Relations(rel("parts"), rel("notes"))
	a.Engine = golaravel.New()
	if err := filament.NewPanel("rellist").Path("/admin").Resource(res).Register(a.Engine); err != nil {
		t.Fatal(err)
	}
	return a, calls
}

func TestRelationTableSearchSortAndPages(t *testing.T) {
	a, calls := newRelListApp(t, 120)
	body := a.get("/admin/items/1/edit").Body.String()
	if got := *calls["parts"]; got != (relListCall{"", "", "asc", 1, 50}) {
		t.Errorf("first page: %+v", got)
	}
	for _, want := range []string{
		`<form method="GET" action="/admin/items/1/edit" class="filament-toolbar">`,
		`name="rel_parts_search"`,
		`href="/admin/items/1/edit?rel_parts_direction=asc&amp;rel_parts_sort=name"`,
		`href="/admin/items/1/edit?rel_parts_page=2"`,
		`hx-select="[data-embedded-list=&#34;rel_notes_&#34;] .filament-table-wrapper"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if regexp.MustCompile(`(href|action|hx-get)="[^"]*/relations/(parts|notes)["?]`).MatchString(body) {
		t.Error("a link still leads to the relation's address, which has no page")
	}

	// both tables' state, each to its own; links and windows keep it
	const state = "rel_notes_page=3&rel_parts_direction=desc&rel_parts_search=a%26b&rel_parts_sort=name"
	body = a.get("/admin/items/1?" + state).Body.String()
	if got := *calls["parts"]; got != (relListCall{"a&b", "name", "desc", 1, 50}) {
		t.Errorf("parts: %+v", got)
	}
	if got := *calls["notes"]; got != (relListCall{"", "", "asc", 3, 50}) {
		t.Errorf("notes: %+v", got)
	}
	esc := strings.ReplaceAll(state, "&", "&amp;")
	for _, want := range []string{
		`value="a&amp;b"`,
		`<input type="hidden" name="rel_notes_page" value="3" />`,
		`href="/admin/items/1?rel_notes_page=3&amp;rel_parts_direction=desc&amp;rel_parts_page=2&amp;rel_parts_search=a%26b&amp;rel_parts_sort=name"`,
		`data-modal-for="/admin/items/1/relations/parts/1/edit?from=view&amp;` + esc + `"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, u := range []string{"parts/1/edit", "parts/1/delete"} {
		rec := postForm(a, "/admin/items/1/relations/"+u+"?from=view&"+state, formPart{name: "name", value: "x"})
		if loc := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || loc != "/admin/items/1?"+state {
			t.Errorf("%s: %d %s", u, rec.Code, loc)
		}
	}

	// a page that is gone shows the last one; an unknown column is not passed on
	body = a.get("/admin/items/1/edit?rel_parts_page=9&rel_parts_sort=name%3Bdrop").Body.String()
	if got := *calls["parts"]; got != (relListCall{"", "", "asc", 3, 50}) || !strings.Contains(body, "101–120 of 120") {
		t.Errorf("past the end: %+v", got)
	}

	// without OnFind, the form finds a record that is not on the first page
	if rec := a.get("/admin/items/1/relations/parts/110/edit"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `value="Row 110"`) {
		t.Errorf("record on page 3: %d", rec.Code)
	}
	if rec := a.get("/admin/items/1/relations/parts/999/edit"); rec.Code != 404 {
		t.Errorf("unknown record: %d", rec.Code)
	}
}

// Rows of a relation table can be grouped, each table on its own.
func TestRelationTableGroups(t *testing.T) {
	type part struct{ ID, Name, Kind, Secret string }
	var asked relListCall
	rel := func(slug string) *filament.BaseRelationManager[part] {
		return filament.NewRelationManager[part](slug, slug).
			Table(func(tb *tables.Table[part]) *tables.Table[part] {
				tb.Columns(tables.TextColumn[part]("name"), tables.TextColumn[part]("kind"),
					tables.TextColumn[part]("secret").RequiresFeature(func(context.Context) bool { return false })).
					Groups("kind", "secret")
				if slug == "notes" {
					tb.DefaultGroup("kind")
				}
				return tb
			}).
			OnList(func(_ *filament.Context, _, search, sort, dir string, page, perPage int) ([]part, int, error) {
				if slug == "parts" {
					asked = relListCall{search, sort, dir, page, perPage}
				}
				return []part{{ID: "1", Name: "Loose"}, {ID: "2", Name: "Nut", Kind: "Small"}, {ID: "3", Name: "Bolt", Kind: "Small"}}, 120, nil
			})
	}
	res := filament.NewResource[map[string]any]("items").RecordID(func(r map[string]any) string { return fmt.Sprint(r["id"]) }).
		OnFind(func(*filament.Context, string) (map[string]any, error) { return map[string]any{"id": "1"}, nil })
	res.Relations(rel("parts"), rel("notes"))
	a := &relWebApp{Engine: golaravel.New()}
	if err := filament.NewPanel("relgroups").Path("/admin").Resource(res).Register(a.Engine); err != nil {
		t.Fatal(err)
	}
	heading := regexp.MustCompile(`class="filament-group-cell"><span>([^<]*)</span>: <span[^>]*>([^<]*)</span> <span[^>]*>(\(\d+\))`)
	groups := func(body, table string) string {
		_, body, _ = strings.Cut(body, `data-embedded-list="rel_`+table+`_"`)
		body, _, _ = strings.Cut(body, "</table>")
		var out []string
		for _, m := range heading.FindAllStringSubmatch(body, -1) {
			out = append(out, strings.Join(m[1:], " "))
		}
		return strings.Join(out, ", ")
	}

	body := a.get("/admin/items/1").Body.String()
	if got := groups(body, "parts"); got != "" {
		t.Errorf("grouped without being asked: %s", got)
	}
	const both = "Kind (none) (1), Kind Small (2)"
	if got := groups(body, "notes"); got != both {
		t.Errorf("the default group: %s", got)
	}
	if !strings.Contains(body, `<select name="rel_parts_group"`) || strings.Contains(body, `value="secret"`) {
		t.Error("the choice is missing, or offers a column that is not shown")
	}

	body = a.get("/admin/items/1?rel_notes_group=none&rel_parts_group=kind&rel_parts_search=x").Body.String()
	if got := groups(body, "parts"); got != both {
		t.Errorf("grouped: %s", got)
	}
	if got := groups(body, "notes"); got != "" {
		t.Errorf("the other table is grouped still: %s", got)
	}
	if asked != (relListCall{"x", "kind", "asc", 1, 50}) {
		t.Errorf("asked for %+v", asked)
	}
	for _, want := range []string{
		`<option value="kind" selected>`,
		`<input type="hidden" name="rel_notes_group" value="none" />`, // the search of the first keeps the second
		`href="/admin/items/1?rel_notes_group=none&amp;rel_parts_direction=asc&amp;rel_parts_group=kind&amp;rel_parts_page=2&amp;rel_parts_search=x&amp;rel_parts_sort=kind"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if strings.Contains(body, `name="rel_parts_sort"`) {
		t.Error("the group's sort would stay when the group is taken off")
	}
	a.get("/admin/items/1?rel_parts_group=secret")
	if asked.sort != "" {
		t.Error("grouped by a column that is not shown")
	}
}
