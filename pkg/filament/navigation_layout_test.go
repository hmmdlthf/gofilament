package filament

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func navPanel(t *testing.T, set func(p *Panel)) http.Handler {
	t.Helper()
	p := NewPanel("nav").Path("/nav").BrandName("Shop")
	page := func(slug, label, group string, sort int) *Page {
		return NewPage(slug, label).Group(group).Sort(sort).
			Content(func(ctx *Context) (string, error) { return "<p>" + slug + "</p>", nil })
	}
	p.Pages(page("reviews", "Reviews", "Shop", 1), page("studio", "Studio", "Shop", 9), page("mine", "Mine", "Shop", 5),
		page("zones", "Zones", "Shop", 2), page("rates", "Rates", "Money", 1), page("extra", "Extra", "Zebra", 1), page("more", "More", "Apple", 1))
	set(p)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

type navGroup struct {
	Name, Icon  string
	Collapsible bool
	Items       []struct{ ID, Folder string }
}

func navOf(t *testing.T, app http.Handler) (groups []navGroup, text string) {
	t.Helper()
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/nav/api/schema", nil))
	var out struct{ Navigation []navGroup }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	var sb strings.Builder
	for _, g := range out.Navigation {
		sb.WriteString(g.Name + "[")
		for _, it := range g.Items {
			sb.WriteString(" " + strings.TrimPrefix(it.ID, "page:"))
			if it.Folder != "" {
				sb.WriteString("@" + it.Folder)
			}
		}
		sb.WriteString(" ] ")
	}
	return out.Navigation, strings.TrimSpace(sb.String())
}

func TestNavigationWithoutLayout(t *testing.T) {
	groups, got := navOf(t, navPanel(t, func(p *Panel) { p.NavigationGroups([]string{"Money", "Shop"}) }))
	if want := "[ dashboard ] Money[ rates ] Shop[ reviews zones mine studio ] Apple[ more ] Zebra[ extra ]"; got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if groups[1].Collapsible {
		t.Fatal("groups stay open unless the panel says otherwise")
	}
}

func TestNavigationLayout(t *testing.T) {
	groups, got := navOf(t, navPanel(t, func(p *Panel) {
		p.CollapsibleNavigationGroups().NavigationLayout(
			NavGroup("Shop", NavGroup("Themes", "studio", "mine"), "reviews", NavGroup("Alone", "zones", "not-visible")).Icon("shopping-bag"),
			NavGroup("Empty", "not-visible"),
			NavGroup("Delivery", "rates"),
		)
	}))
	// a folder left with one screen is that screen; what is not named stays
	if want := "[ dashboard ] Shop[ studio@Themes mine@Themes reviews zones ] Delivery[ rates ] Apple[ more ] Zebra[ extra ]"; got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if groups[0].Collapsible || !groups[1].Collapsible || groups[1].Icon != "shopping-bag" {
		t.Fatalf("groups: %+v", groups[:2])
	}
}

func TestSidebarGroupsOpenAndClose(t *testing.T) {
	app := navPanel(t, func(p *Panel) {
		p.CollapsibleNavigationGroups().NavigationLayout(NavGroup("Shop & co", NavGroup("Themes", "studio", "mine"), "reviews"))
	})
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/nav/mine", nil))
	body := w.Body.String()
	for _, want := range []string{
		`data-nav-section="Shop &amp; co" open data-current`, `data-nav-section="Shop &amp; co/Themes" open data-current`,
		`data-nav-section="Apple"><summary`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	if o, c := strings.Count(body, "<details class=\"nav-"), strings.Count(body, "</div></details>"); o != 6 || c < o {
		t.Errorf("%d sections opened, %d closed", o, c)
	}
}

func TestNavBadgeSum(t *testing.T) {
	for want, badges := range map[string][]string{"": {"", ""}, "5": {"2", "", "3"}, "•": {"2", "new"}} {
		var items []*NavigationItem
		for _, b := range badges {
			items = append(items, &NavigationItem{Badge: b})
		}
		if got := navBadgeSum(items); got != want {
			t.Errorf("%v: %q, want %q", badges, got, want)
		}
	}
}
