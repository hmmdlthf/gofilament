package filament

import (
	"fmt"
	"html"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The Flutter client reads these Brand tokens (page, card and text colours,
// radius, button shape, density, heading font, forced theme mode); the web
// panel applies them too, so one brand looks alike on both.

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)

// fontWeights are the weights of Brand.FontFiles, in order.
var fontWeights = []int{400, 600, 700}

func okColor(v string) bool { return hexColor.MatchString(strings.TrimSpace(v)) }

// brandStyleCSS is the CSS of the brand's style tokens. Selectors start with
// html:root so they win over the stylesheet whichever comes first.
func brandStyleCSS(b Brand) string {
	var sb strings.Builder
	rule := func(sel string, decls ...string) {
		var ds []string
		for _, d := range decls {
			if d != "" {
				ds = append(ds, d)
			}
		}
		if len(ds) > 0 {
			fmt.Fprintf(&sb, "  %s { %s }\n", sel, strings.Join(ds, " "))
		}
	}
	color := func(prop, v string) string {
		if okColor(v) {
			return fmt.Sprintf("%s: %s;", prop, strings.TrimSpace(v))
		}
		return ""
	}

	families := slices.Sorted(maps.Keys(b.FontFiles))
	for _, family := range families {
		for i, file := range b.FontFiles[family] {
			if i < len(fontWeights) && file != "" {
				fmt.Fprintf(&sb, "  @font-face { font-family: '%s'; src: url('%s') format('truetype'); font-weight: %d; font-display: swap; }\n",
					cssSafe(family), cssSafe(file), fontWeights[i])
			}
		}
	}
	if b.HeadingFontURL != "" && b.HeadingFont != "" {
		fmt.Fprintf(&sb, "  @font-face { font-family: '%s'; src: url('%s'); font-display: swap; }\n", cssSafe(b.HeadingFont), cssSafe(b.HeadingFontURL))
	}
	if b.HeadingFont != "" {
		rule("html:root h1, html:root h2, html:root h3, html:root .filament-title, html:root .login-title",
			fmt.Sprintf("font-family: '%s', var(--font-sans);", cssSafe(b.HeadingFont)))
	}
	rule("html:root body", color("background-color", b.BackgroundColor), color("color", b.TextColor))
	// the open tab is part of the page (Panel.BrowserTabs)
	rule("html:root body", color("--gf-ground", b.BackgroundColor), color("--gf-ground-text", b.TextColor))
	rule("html:root .filament-card, html:root .filament-table-wrapper", color("background-color", b.SurfaceColor))
	rule("html:root.dark body", color("background-color", b.DarkBackgroundColor), color("color", b.DarkTextColor))
	rule("html:root.dark body", color("--gf-ground", b.DarkBackgroundColor), color("--gf-ground-text", b.DarkTextColor))
	rule("html:root.dark .filament-card, html:root.dark .filament-table-wrapper", color("background-color", b.DarkSurfaceColor))
	// a bar with its own colour gets text, lines and hovers mixed from the
	// colour of its text, so any pair works
	bar := func(sel, bg, text string) {
		if !okColor(bg) || !okColor(text) {
			return
		}
		bg, text = strings.TrimSpace(bg), strings.TrimSpace(text)
		mix := func(name string, percent int) string {
			return fmt.Sprintf("%s: color-mix(in srgb, %s %d%%, %s);", name, text, percent, bg)
		}
		rule(sel, "--gf-surface: "+bg+";", "--gf-text: "+text+";", "--gf-primary: "+text+";",
			mix("--gf-muted", 74), mix("--gf-line", 14), mix("--gf-hover", 8), mix("--gf-active", 16),
			"background-color: "+bg+";", "color: "+text+";")
	}
	bar("html:root:not(.dark) .filament-sidebar", b.SidebarColor, b.SidebarTextColor)
	bar("html:root.dark .filament-sidebar", b.DarkSidebarColor, b.DarkSidebarTextColor)
	bar("html:root:not(.dark) .filament-topbar", b.TopbarColor, b.TopbarTextColor)
	if b.Radius != nil && *b.Radius >= 0 && *b.Radius <= 32 {
		rule("html:root .filament-card, html:root .filament-table-wrapper, html:root .form-control", fmt.Sprintf("border-radius: %dpx;", *b.Radius))
	}
	switch b.ButtonShape {
	case "pill":
		rule("html:root .btn", "border-radius: 999px;")
	case "square":
		rule("html:root .btn", "border-radius: 0;")
	case "rounded":
		if b.Radius != nil && *b.Radius >= 0 && *b.Radius <= 32 {
			rule("html:root .btn", fmt.Sprintf("border-radius: %dpx;", *b.Radius))
		}
	}
	if b.Density == "compact" {
		rule("html:root .filament-table th, html:root .filament-table td", "padding-top: 0.25rem; padding-bottom: 0.25rem;")
	}
	return sb.String()
}

// brandModeScript forces the brand's theme mode before the page paints.
func brandModeScript(b Brand) string {
	if b.ThemeMode != "light" && b.ThemeMode != "dark" {
		return ""
	}
	return fmt.Sprintf(`<script>try{localStorage.setItem('filament_theme','%s')}catch(e){}</script>`, html.EscapeString(b.ThemeMode))
}
