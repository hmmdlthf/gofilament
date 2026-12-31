// Command boost is a tiny panel for trying boosted navigation by hand and
// with examples/boost/check.mjs: a few pages, a form that posts, a download
// link, a link to a standalone page and a page with an inline script.
//
//	go run ./examples/boost            # http://localhost:8099/app  (admin@example.com / secret)
//	PORT=8099 node examples/boost/check.mjs
//	TABS=1 go run ./examples/boost     # the same with Panel.BrowserTabs
//	PORT=8099 node examples/boost/tabs.mjs   # and split.mjs
package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func main() {
	app := golaravel.New()
	pages := []filament.PageInterface{
		filament.NewPage("one", "Page one").Content(func(ctx *filament.Context) (string, error) {
			return `<p id="body">Body one</p>
<p><a id="to-two" href="/app/two">Go to two</a> · <a id="to-two-hash" href="/app/two#later">two, later</a> ·
<a id="blank" href="/app/two" target="_blank">two in a new tab</a> ·
<a id="optout" href="/app/two" data-no-boost>two, no boost</a> ·
<a id="download" href="/app/files/report.csv" download>Download</a> ·
<a id="export" href="/app/two?export=csv">Export</a> ·
<a id="standalone" href="/hello">Standalone page</a> ·
<a id="signout" href="/app/logout">Sign out</a></p>
<input id="draft" placeholder="typing here survives nothing">`, nil
		}),
		filament.NewPage("two", "Page two").Content(func(ctx *filament.Context) (string, error) {
			return `<p id="body">Body two</p><div style="height:2000px"></div><h2 id="later">Later</h2>
<script>
  window.__twoRuns = (window.__twoRuns || 0) + 1;
  const twice = 1; // a re-run must not fail with "already declared"
  document.getElementById('body').dataset.ran = window.__twoRuns;
</script>`, nil
		}),
	}
	form := filament.NewPage("form", "A form")
	form.Content(func(ctx *filament.Context) (string, error) {
		return `<form id="f" method="post" action="/app/form/save">` + ctx.Panel().CSRFField(ctx) +
			`<input name="title" id="title"><button id="save">Save</button>
<button id="export-btn" name="export" value="csv" formaction="/app/form/save">Export</button></form>
<form id="search" method="get" action="/app/two"><input name="q" value="x"><button id="go">Search</button></form>
<form method="get" action="/app/two"><select id="auto" name="auto" onchange="this.form.submit()"><option value="">-</option><option value="1">one</option></select></form>`, nil
	})
	form.Post("/save", func(ctx *filament.Context) error {
		if ctx.FormValue("export") != "" {
			ctx.SetHeader("Content-Disposition", `attachment; filename="x.csv"`)
			return ctx.String(http.StatusOK, "a,b\n")
		}
		return form.Render(ctx, "", `<p id="saved">Saved `+ctx.FormValue("title")+`</p>`)
	})
	files := filament.NewPage("files", "Files").HiddenFromNavigation()
	files.Get("/report.csv", func(ctx *filament.Context) error {
		ctx.SetHeader("Content-Type", "text/csv")
		ctx.SetHeader("Content-Disposition", `attachment; filename="report.csv"`)
		return ctx.String(http.StatusOK, "a,b\n1,2\n")
	})
	pages = append(pages, form, files)

	p := filament.NewPanel("app").Path("/app").BrandName("Boost").Login().
		AuthValidator(func(ctx *filament.Context, u, pw string) (auth.Authenticatable, string, error) {
			if u == "admin@example.com" && pw == "secret" {
				return &filament.PanelUser{ID: "1", Login: u}, "tok", nil
			}
			return nil, "", errors.New("bad credentials")
		}).Pages(pages...)
	if os.Getenv("NOBOOST") != "" {
		p.DisableBoost()
	}
	if os.Getenv("TABS") != "" {
		p.BrowserTabs(filament.BrowserTabs{Max: 6})
	}
	if err := p.Register(app); err != nil {
		log.Fatal(err)
	}
	app.GET("/hello", func(c *gcontext.Context) error {
		return c.HTML(http.StatusOK, `<!doctype html><title>Standalone</title><h1 id="standalone-h">Standalone</h1><a href="/app/one">back</a>`)
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "8099"
	}
	fmt.Println("http://localhost:" + port + "/app")
	log.Fatal(http.ListenAndServe(":"+port, app))
}
