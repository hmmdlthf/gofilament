package filament

import (
	"strings"
	"testing"
)

func TestHeadHasIconDescriptionAndRobots(t *testing.T) {
	p := NewPanel("app").Path("/app").BrandName("Acme").MetaDescription(`Books & "ledgers"`)
	head := p.RenderHeadHTML(nil)
	for _, want := range []string{
		`<link rel="icon" href="/app/assets/favicon.svg">`,
		`<meta name="description" content="Books &amp; &#34;ledgers&#34;">`,
		`<meta property="og:site_name" content="Acme">`,
		`<meta name="robots" content="noindex, nofollow">`,
	} {
		if !strings.Contains(head, want) {
			t.Errorf("head is missing %s\n%s", want, head)
		}
	}
	if h := p.Favicon("/brand.png").Robots("-").RenderHeadHTML(nil); !strings.Contains(h, `href="/brand.png"`) || strings.Contains(h, "robots") {
		t.Errorf("a set favicon wins and Robots(\"-\") sends no tag:\n%s", h)
	}
}

func TestHeadBoostTagAndOptOut(t *testing.T) {
	p := NewPanel("app").Path("/app")
	if h := p.RenderHeadHTML(nil); !strings.Contains(h, `<meta name="filament-boost" content="/app">`) {
		t.Errorf("boost tag missing:\n%s", h)
	}
	if h := p.DisableBoost().RenderHeadHTML(nil); strings.Contains(h, "filament-boost") {
		t.Errorf("DisableBoost must remove the tag:\n%s", h)
	}
}
