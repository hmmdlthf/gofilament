package filament

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func TestFlutterPageCarriesTheRequestsBrand(t *testing.T) {
	build := fstest.MapFS{"index.html": {Data: []byte(`<html><head><base href="/"><title>Platform app</title><meta name="robots" content="noindex"></head><body></body></html>`)}}
	page := func(p *Panel, host string) string {
		app := golaravel.New()
		if err := p.Register(app); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/app/", nil))
		return w.Body.String()
	}
	panel := func() *Panel {
		return NewPanel("app").Path("/app").BrandName("Platform").Engine(EngineFlutter).FlutterFS(build)
	}

	branded := panel().BrandUsing(func(ctx *Context) *Brand {
		if ctx.Request.Host != "shop.test" {
			return nil
		}
		return &Brand{Name: "Tom's <Bakery>", Tagline: "Fresh bread", IconURL: "/icon.png", PrimaryColor: "#E11D48FF", ShareImageURL: "https://shop.test/share.jpg"}
	})
	shop := page(branded, "shop.test")
	for _, want := range []string{
		"<title>Tom&#39;s &lt;Bakery&gt;</title>", `<meta property="og:title" content="Tom&#39;s`,
		`<meta name="description" content="Fresh bread">`, `<link rel="icon" href="/icon.png">`,
		`<meta property="og:image" content="https://shop.test/share.jpg">`, `<meta name="robots" content="noindex">`,
		`<img src="/icon.png" class="gfl-logo"`, "#E11D48",
	} {
		if !strings.Contains(shop, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(shop, "Platform") || strings.Contains(shop, "<Bakery>") || strings.Contains(shop, "#E11D48FF") {
		t.Errorf("wrong brand:\n%s", shop)
	}
	if other := page(panel(), "app.test"); !strings.Contains(other, "<title>Platform app</title>") {
		t.Errorf("a panel with one brand keeps the build's title:\n%s", other)
	}
}
