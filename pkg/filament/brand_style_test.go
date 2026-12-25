package filament

import (
	"strings"
	"testing"

	"github.com/hmmdlthf/golaravel/pkg/paneltheme"
)

func TestBrandStyleCSS(t *testing.T) {
	r := 14
	css := brandStyleCSS(Brand{
		BackgroundColor: "#F5F5F0", SurfaceColor: "#ffffff", TextColor: "#1c1c1c",
		DarkBackgroundColor: "#101010", DarkSurfaceColor: "#1a1a1a", DarkTextColor: "#eeeeee",
		Radius: &r, ButtonShape: "pill", Density: "compact",
		HeadingFont: "Playfair Display", HeadingFontURL: "/fonts/pf.ttf",
	})
	for _, want := range []string{
		"html:root body { background-color: #F5F5F0; color: #1c1c1c; }",
		"html:root.dark body { background-color: #101010; color: #eeeeee; }",
		"html:root.dark .filament-card, html:root.dark .filament-table-wrapper { background-color: #1a1a1a; }",
		"border-radius: 14px;", "html:root .btn { border-radius: 999px; }",
		"padding-top: 0.25rem", "@font-face { font-family: 'Playfair Display'; src: url('/fonts/pf.ttf')",
		"html:root h1,",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("missing %q in\n%s", want, css)
		}
	}
}

func TestBrandStyleIgnoresBadValues(t *testing.T) {
	big := 99
	css := brandStyleCSS(Brand{BackgroundColor: "red; } body { display:none", TextColor: "url(x)", Radius: &big, ButtonShape: "rounded"})
	if css != "" {
		t.Errorf("only valid hex colours and a 0-32 radius apply, got:\n%s", css)
	}
	if got := brandModeScript(Brand{ThemeMode: "</script>"}); got != "" {
		t.Errorf("mode script = %q", got)
	}
	if got := brandModeScript(Brand{ThemeMode: "dark"}); !strings.Contains(got, "'dark'") {
		t.Errorf("mode script = %q", got)
	}
}

func TestBrandWithTheme(t *testing.T) {
	preset, _ := paneltheme.Find("ocean")
	b := Brand{Name: "Acme", LogoURL: "/l.png", PrimaryColor: "#ff0000", HeadingFontURL: "/old.ttf"}.WithTheme(preset.Theme)
	if b.Name != "Acme" || b.LogoURL != "/l.png" || b.PrimaryColor != preset.Theme.Primary || len(b.FontFiles["Inter"]) != 3 {
		t.Fatalf("%+v", b)
	}
	if same := (Brand{Name: "Acme", PrimaryColor: "#ff0000"}).WithTheme(paneltheme.Theme{}); same.PrimaryColor != "#ff0000" || same.FontFiles != nil {
		t.Fatalf("an empty theme changed the brand: %+v", same)
	}
	css := brandStyleCSS(b)
	for _, want := range []string{
		"html:root:not(.dark) .filament-sidebar { --gf-surface: #0B3550; --gf-text: #E6F2F9;",
		"html:root.dark .filament-sidebar { --gf-surface: #05131E;",
		"font-family: 'Inter'; src: url('https://fonts.gstatic.com/", "font-weight: 600;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("missing %q in\n%s", want, css)
		}
	}
	if strings.Contains(css, ".filament-topbar") {
		t.Error("the theme has no top bar colour")
	}
}
