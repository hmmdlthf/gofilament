package filament

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hmmdlthf/golaravel"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"

	"github.com/golaravel/gofilament/pkg/assets"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

type pageRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Rule   string `json:"rule"`
	Size   string `json:"size"`
	Typed  string `json:"-"`
}

// One of the rows is called "Save" and says "Active", as people may type.
func pagesInArabic(t *testing.T) func(method, path, lang string) *httptest.ResponseRecorder {
	t.Helper()
	p := NewPanel("shop").Path("/shop").Locales("en", "ar").Words(fstest.MapFS{"lang/ar.json": {Data: []byte(`{
		"Clients":"العملاء","Client":"عميل","Title of it":"اسمه","Save":"حفظ","Active":"نشط","Twice a week":"مرتين في الأسبوع",
		"Large":"كبير","How people know them":"كما يعرفه الناس","Lines":"البنود","Note":"ملاحظة","Really remove this client?":"هل تريد إزالة العميل؟"
	}`)}}, "lang").WordKeys("clients.rule")
	row := pageRow{"1", "Save", "Active", "Twice a week", "l", "Large"}
	p.Resources(NewResource[pageRow]("clients").ModelName("Client").PluralModelName("Clients").
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(
				forms.TextInput("name").Label("Title of it").HelperText("How people know them"),
				forms.Repeater("lines").Label("Lines").Schema(forms.TextInput("note").Label("Note")),
			)
		}).
		Table(func(tb *tables.Table[pageRow]) *tables.Table[pageRow] {
			return tb.Columns(
				tables.TextColumn[pageRow]("name").Label("Title of it"),
				tables.TextColumn[pageRow]("status"),
				tables.TextColumn[pageRow]("rule"),
				tables.TextColumn[pageRow]("branch").Value(func(r pageRow) any { return r.Typed }),
				tables.BadgeColumn[pageRow]("size").Labels(map[string]string{"l": "Large"}),
			).Actions(tables.DeleteAction[pageRow]().RequiresConfirmation().ModalDescription("Really remove this client?"))
		}).
		Infolist(func(il *infolists.Infolist) *infolists.Infolist {
			return il.Schema(infolists.TextEntry("name").Label("Title of it"), infolists.TextEntry("status"))
		}).
		OnList(func(*Context, string, string, string, int, int, map[string]string) ([]pageRow, int, error) {
			return []pageRow{row}, 1, nil
		}).
		OnFind(func(*Context, string) (pageRow, error) { return row, nil }))
	r := golaravel.New()
	p.Mount(r.Router)
	r.GET("/shop/kept", func(c *gcontext.Context) error {
		return c.HTML(http.StatusOK, `<!DOCTYPE html><html lang="en" translate="no"><body><p>Save</p></body></html>`)
	})
	r.GET("/shop/why", func(c *gcontext.Context) error {
		return c.JSON(http.StatusConflict, map[string]any{"error": "Active", "title": "Active"})
	})
	r.GET("/elsewhere", func(c *gcontext.Context) error { return c.HTML(http.StatusOK, `<p>Save</p>`) })
	return func(method, path, lang string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Accept-Language", lang)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
}

func has(t *testing.T, what, page string, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if !strings.Contains(page, s) {
			t.Errorf("%s: no %s", what, s)
		}
	}
	if t.Failed() {
		t.Log(page)
	}
}

func hasNot(t *testing.T, what, page string, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if strings.Contains(page, s) {
			t.Errorf("%s: still has %s", what, s)
		}
	}
}

func TestPagesAreTranslated(t *testing.T) {
	get := pagesInArabic(t)

	list := get("GET", "/shop/clients", "ar").Body.String()
	has(t, "list", list, `lang="ar" dir="rtl"`, "<title>العملاء - ", `data-label="اسمه"`, ">Save</span>", ">نشط</span>", "مرتين في الأسبوع", "كبير",
		`data-text="هل تريد إزالة العميل؟"`)
	hasNot(t, "list", list, "Title of it", "Twice a week", "Really remove")
	if strings.Count(list, ">Large<") != 1 { // the computed column's, not the badge's
		t.Errorf("a computed column's text was translated, or a badge's was not")
	}

	form := get("GET", "/shop/clients/1/edit", "ar").Body.String()
	has(t, "form", form, "اسمه", "كما يعرفه الناس", `value="Save"`, "<template", "</template>")
	hasNot(t, "form", form, "Title of it", "How people know them", "gf-template", ">Note<")

	view := get("GET", "/shop/clients/1", "ar").Body.String()
	has(t, "view", view, "اسمه", ">Save</div>", ">نشط</div>")

	en := get("GET", "/shop/clients", "en").Body.String()
	has(t, "English", en, `lang="en"`, "Title of it", ">Large<", `name="filament-words" content="{}"`)
	if regexp.MustCompile(`translate="no"`).MatchString(en) {
		t.Error("the English page was gone through")
	}
}

// A number after a "#" is no reason to take a row of links for one phrase.
func TestLinksAreTranslatedOneByOne(t *testing.T) {
	p := NewPanel("shop").Path("/shop").Locales("en", "ar")
	got := string(p.translatePage(p.pageWords(), "ar", "", []byte(`<div><a href="/a">Date</a><a href="/b">Form #</a><a href="/c">Status</a></div>`)))
	if want := `<div><a href="/a">التاريخ</a><a href="/b">Form #</a><a href="/c">الحالة</a></div>`; got != want {
		t.Errorf("got %s", got)
	}
}

func TestPagesThatStay(t *testing.T) {
	get := pagesInArabic(t)
	if got := get("GET", "/shop/kept", "ar").Body.String(); !strings.Contains(got, `<html lang="en" translate="no"><body><p>Save</p>`) {
		t.Errorf("a page with translate=no: %s", got)
	}
	if got := get("GET", "/elsewhere", "ar").Body.String(); got != `<p>Save</p>` {
		t.Errorf("a page outside the panel: %s", got)
	}
	var why map[string]string
	_ = json.Unmarshal(get("GET", "/shop/why", "ar").Body.Bytes(), &why)
	if why["error"] != "نشط" || why["title"] != "Active" {
		t.Errorf("an answer to the script: %v", why)
	}
	if js := get("GET", "/shop/assets/filament.js", "ar"); js.Code != http.StatusOK || !strings.Contains(js.Body.String(), "word('Saved')") && !strings.Contains(js.Body.String(), "phrase('Saved')") {
		t.Errorf("the script: %d", js.Code)
	}
}

// The browser script gets its words with the page, all of them in Arabic.
func TestScriptWords(t *testing.T) {
	page := pagesInArabic(t)("GET", "/shop/clients", "ar").Body.String()
	m := regexp.MustCompile(`name="filament-words" content="([^"]*)"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no words for the script")
	}
	var words map[string]string
	if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &words); err != nil {
		t.Fatal(err)
	}
	list := assets.ScriptWords()
	if len(list) < 70 {
		t.Errorf("found %d texts in the script", len(list))
	}
	for _, w := range list {
		if words[w] == "" {
			t.Errorf("no Arabic for %q", w)
		}
	}
}
