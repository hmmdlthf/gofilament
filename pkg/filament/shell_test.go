package filament

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/golaravel/pkg/golaravel"
)

func TestLiftPageHeading(t *testing.T) {
	title, out := liftPageHeading(`<div class="filament-header">
  <div>
    <h1 class="filament-title">Fees &amp; dues</h1>
    <p class="filament-description">Who owes.</p>
  </div></div><h1 class="filament-title">Second</h1>`, "Fallback")
	if title != "Fees &amp; dues" {
		t.Errorf("title = %q", title)
	}
	if !strings.Contains(out, `data-title-in-bar`) || !strings.Contains(out, `Fees &amp; dues</h1>`) || !strings.Contains(out, "Who owes.") {
		t.Errorf("the page must keep its heading and description, got %s", out)
	}

	if title, out := liftPageHeading("<p>plain</p>", "Fallback"); title != "Fallback" || out != "<p>plain</p>" {
		t.Errorf("a page without a heading must be left alone, got %q %q", title, out)
	}
}

func TestSidebarShowsIconsAndModes(t *testing.T) {
	p := NewPanel("shell").Path("/shell").BrandName("North Campus")
	p.SidebarCollapseModes(SidebarIcons).SidebarDefaultMode(SidebarIcons)
	p.Pages(NewPage("cashier", "Cashier check").Icon("point_of_sale").Content(func(ctx *Context) (string, error) { return "<p>hi</p>", nil }))
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/shell/cashier", nil))
	body := w.Body.String()
	for _, want := range []string{`data-modes="expanded icons"`, `data-default="icons"`, `<svg class="gf-icon`, `<span>Cashier check</span>`, `filament-topbar-title`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
}
