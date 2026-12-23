package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/hmmdlthf/golaravel/pkg/customdomain"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func TestDomainSetup(t *testing.T) {
	c := customdomain.Config{Target: "app.example.com"}
	il := infolists.New().Schema(infolists.DomainSetup(func(rec any) (string, []customdomain.Record) {
		if rec.(string) == "" {
			return "", nil
		}
		return rec.(string), c.Records(t.Context(), rec.(string), "tok<1>")
	}).Then("Come back and choose Check."))

	got := infolists.APIEntries(stubAC(), il, "shop.example.lk")
	if len(got) != 1 || got[0]["type"] != "section" || got[0]["heading"] != "Connect shop.example.lk" {
		t.Fatalf("section: %v", got)
	}
	steps := got[0]["description"].(string)
	for _, want := range []string{"manage example.lk:", "add the 2 records", "Come back and choose Check."} {
		if !strings.Contains(steps, want) {
			t.Errorf("steps lack %q: %s", want, steps)
		}
	}
	items := got[0]["entries"].([]map[string]any)[0]["items"].([][]map[string]any)
	if len(items) != 2 {
		t.Fatalf("records: %v", items)
	}
	for i, want := range [][2]string{{"_golaravel-verify.shop", "tok<1>"}, {"shop", "app.example.com"}} {
		host, value := byName(items[i], "Host"), byName(items[i], "Value")
		if host["value"] != want[0] || value["value"] != want[1] || host["copyable"] != true || value["copyable"] != true {
			t.Errorf("record %d: %v %v", i, host, value)
		}
	}

	page := il.SetRecord("shop.example.lk").Render()
	if !strings.Contains(page, "_golaravel-verify.shop") || !strings.Contains(page, "tok&lt;1&gt;") || strings.Contains(page, "tok<1>") {
		t.Errorf("web page: %s", page)
	}

	// connected: nothing to set up
	if got := infolists.APIEntries(stubAC(), il, ""); len(got) != 0 {
		t.Errorf("shown without records: %v", got)
	}
	if page := il.SetRecord("").Render(); strings.Contains(page, "Connect") {
		t.Errorf("web page without records: %s", page)
	}
}

// ViewAfterCreate sends the browser, and tells the Flutter client to go, to
// the new record's view page.
func TestViewAfterCreate(t *testing.T) {
	res := filament.NewResource[*actDoc]("docs").ViewAfterCreate()
	res.Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("number")) })
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		if data["number"] != "no id" {
			filament.SetCreatedID(ctx, "a/7")
		}
		return nil
	})
	app := golaravel.New()
	if err := filament.NewPanel("admin").Path("/admin").Resource(res).Register(app); err != nil {
		t.Fatal(err)
	}
	w := newWebClient(t, app)
	for number, want := range map[string]string{"D-7": "/admin/docs/a%2F7", "no id": "/admin/docs"} {
		rec := w.do("POST", "/admin/docs/create", url.Values{"number": {number}})
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
			t.Errorf("%s: %d %q", number, rec.Code, rec.Header().Get("Location"))
		}
	}
}
