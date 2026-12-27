package filament

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hmmdlthf/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"

	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

func TestWordsTranslateTheAPI(t *testing.T) {
	p := NewPanel("shop").Path("/shop").Locales("en", "ar").Words(fstest.MapFS{
		"lang/ar.json": {Data: []byte(`{"Customers":"العملاء","Only {n} left":"بقي {n} فقط","Active":"نشط"}`)},
	}, "lang").WordKeys("steps.name")
	r := golaravel.New()
	p.installMiddleware(r.Router)
	r.GET("/shop/api/x", func(c *gcontext.Context) error {
		return c.JSON(http.StatusTeapot, map[string]any{
			"label": "Customers", "error": "Only 3 left",
			"steps": []map[string]string{{"name": "Active"}},
			"data":  []map[string]string{{"name": "Active", "label": "Customers", "status": "Active"}},
			"state": map[string]string{"label": "Customers"},
		})
	})
	r.GET("/shop/api/file", func(c *gcontext.Context) error {
		c.SetHeader("Content-Type", "text/csv")
		_, err := c.Response.Write([]byte(`{"label":"Customers"}`))
		return err
	})
	r.GET("/other/api/x", func(c *gcontext.Context) error { return c.JSON(200, map[string]string{"label": "Customers"}) })

	get := func(path, lang string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Accept-Language", lang)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	ar := get("/shop/api/x", "ar-SA,ar;q=0.9")
	want := `{"data":[{"label":"Customers","name":"Active","status":"Active"}],"error":"بقي 3 فقط","label":"العملاء","state":{"label":"Customers"},"steps":[{"name":"نشط"}]}`
	if got := strings.TrimSpace(ar.Body.String()); got != want || ar.Code != http.StatusTeapot {
		t.Errorf("ar: %d\ngot  %s\nwant %s", ar.Code, got, want)
	}
	if got := get("/shop/api/x", "en").Body.String(); strings.Contains(got, "العملاء") {
		t.Error("English was translated")
	}
	if got := get("/shop/api/file", "ar").Body.String(); got != `{"label":"Customers"}` {
		t.Errorf("a file was translated: %s", got)
	}
	if got := get("/other/api/x", "ar").Body.String(); strings.Contains(got, "العملاء") {
		t.Error("another panel was translated")
	}
	if got := p.Word("ar", "Only 5 left"); got != "بقي 5 فقط" {
		t.Errorf("Word: %q", got)
	}
}

func TestOnLocaleOnlyForThePersonThemselves(t *testing.T) {
	var kept []string
	p := NewPanel("shop").Path("/shop").Locales("en", "ar").OnLocale(func(_ *Context, locale string) error {
		kept = append(kept, locale)
		return errors.New("a failure only goes to the log")
	})
	c := gcontext.NewContext()
	c.Reset(httptest.NewRecorder(), httptest.NewRequest("POST", "/shop/api/locale/switch", nil))
	ctx := &Context{Context: c}
	p.tellLocale(ctx, "ar") // nobody is signed in
	ctx.Set(auth.ContextUserKey, namedHelpUser{login: "ann"})
	p.tellLocale(ctx, "ar")
	ctx.Set(ctxDelegation, &Delegation{})
	p.tellLocale(ctx, "en") // somebody helping them, with an access link
	if len(kept) != 1 || kept[0] != "ar" {
		t.Errorf("kept %v, want [ar]", kept)
	}
}

type wordRow struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	State  string `json:"state"`
	Rule   string `json:"rule"`
	Name   string `json:"name"`
}

// Wording columns are shown translated, but the row keeps its values, so an
// edit form can't save a translation.
func TestColumnWordsLeaveTheRow(t *testing.T) {
	p := NewPanel("shop").Path("/shop").Locales("en", "ar").Words(fstest.MapFS{
		"lang/ar.json": {Data: []byte(`{"Active":"نشط","Paid":"مدفوع","{num}% off":"خصم {num}%"}`)},
	}, "lang").WordKeys("rows.rule")
	res := NewResource[wordRow]("rows").Table(func(tb *tables.Table[wordRow]) *tables.Table[wordRow] {
		return tb.Columns(
			tables.TextColumn[wordRow]("status"),
			tables.BadgeColumn[wordRow]("state").Labels(map[string]string{"Paid": "Paid in full"}),
			tables.TextColumn[wordRow]("rule").Value(func(wordRow) any { return "10% off" }),
			tables.TextColumn[wordRow]("name"),
		)
	})
	meta := func(lang string) map[string]string {
		c := gcontext.NewContext()
		req := httptest.NewRequest("GET", "/shop/api/resources/rows", nil)
		req.Header.Set("Accept-Language", lang)
		c.Reset(httptest.NewRecorder(), req)
		ctx := NewContext(c, p)
		p.resolveLocale(ctx)
		d, _ := res.RowMeta(ctx, []wordRow{{"1", "Active", "Paid", "ten", "Active"}})["1"]["display"].(map[string]string)
		return d
	}
	ar := meta("ar")
	if len(ar) != 2 || ar["status"] != "نشط" || ar["rule"] != "خصم 10%" {
		t.Errorf("ar: %v", ar)
	}
	if en := meta("en"); len(en) != 1 || en["rule"] != "10% off" {
		t.Errorf("en: %v", en)
	}
}

// A record's view is only read: its badges and wording are translated there,
// and what people typed stays.
func TestViewWords(t *testing.T) {
	p := NewPanel("shop").Path("/shop").Locales("en", "ar").Words(fstest.MapFS{
		"lang/ar.json": {Data: []byte(`{"Active":"نشط","Paid":"مدفوع"}`)},
	}, "lang")
	res := NewResource[wordRow]("rows").Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("Row").Schema(infolists.TextEntry("status"), infolists.BadgeEntry("state"), infolists.TextEntry("name")))
	})
	view := func(lang string) string {
		c := gcontext.NewContext()
		req := httptest.NewRequest("GET", "/shop/api/resources/rows/1", nil)
		req.Header.Set("Accept-Language", lang)
		c.Reset(httptest.NewRecorder(), req)
		ctx := NewContext(c, p)
		p.resolveLocale(ctx)
		b, _ := json.Marshal(res.RecordInfolist(ctx, wordRow{"1", "Active", "Paid", "ten", "Active"}, nil))
		return string(b)
	}
	if ar := view("ar"); !strings.Contains(ar, `"value":"نشط"`) || !strings.Contains(ar, `"value":"مدفوع"`) || strings.Count(ar, `"value":"Active"`) != 1 {
		t.Errorf("ar: %s", ar)
	}
	if en := view("en"); strings.Count(en, `"value":"Active"`) != 2 {
		t.Errorf("en: %s", en)
	}
}
