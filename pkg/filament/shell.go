package filament

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/golaravel/gofilament/pkg/globalsearch"
	"github.com/golaravel/gofilament/pkg/icons"
	"github.com/golaravel/gofilament/pkg/notifications"
)

// The web panel's frame: sidebar, top bar and page, drawn like the Flutter
// admin's (flutter/gofilament_admin/lib/src/shell.dart).

// pageHeadingRe finds a page's own heading: the first row of the content,
// written by Page, the resource screens and the built-in pages.
var pageHeadingRe = regexp.MustCompile(`(?s)<div class="filament-header">(\s*<div>\s*<h1 class="filament-title">(.*?)</h1>)`)

// liftPageHeading moves the page's title to the top bar. The heading stays in
// the page for screen readers and search engines (the stylesheet hides it),
// and the row keeps its description and buttons. A page without the usual
// heading keeps what it has, and the bar shows fallback (HTML).
func liftPageHeading(content, fallback string) (title, out string) {
	m := pageHeadingRe.FindStringSubmatchIndex(content)
	if m == nil {
		return fallback, content
	}
	return content[m[4]:m[5]], content[:m[0]] + `<div class="filament-header" data-title-in-bar>` + content[m[2]:]
}

// renderShell answers with a page in the panel's layout. titleHTML is
// escaped by the caller.
func (p *Panel) renderShell(ctx *Context, status int, titleHTML, content string) error {
	barTitle, content := liftPageHeading(content, titleHTML)
	page := fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s" dir="%s">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>%s - %s</title>
  <link rel="stylesheet" href="%s/assets/filament.css">
  <script src="%s/assets/filament.js"></script>
%s
</head>
<body class="filament-body">
  <div class="filament-shell">
    %s%s
    <div class="filament-main">
      %s
      <main class="filament-content %s">
        %s
      </main>
    </div>
  </div>
  %s
</body>
</html>`,
		ctx.Locale(), ctx.Direction(),
		html.EscapeString(p.pageWord(ctx, html.UnescapeString(titleHTML))), p.brandHTML(ctx),
		p.path, p.path,
		p.RenderHeadHTML(ctx),
		p.renderSidebarHTML(ctx), p.tabIconsHTML(),
		p.renderTopbarHTML(ctx, barTitle),
		p.maxContentWidth,
		p.takeNoticeHTML(ctx)+content,
		p.RenderBodyEndHTML(ctx),
	)
	return ctx.HTML(status, page)
}

// brandInitials is what the brand mark shows without a logo: the first
// letters of the first two words, or of the only word.
func brandInitials(name string) string {
	words := strings.Fields(name)
	take := func(w string, n int) string {
		r := []rune(w)
		return string(r[:min(n, len(r))])
	}
	switch len(words) {
	case 0:
		return "A"
	case 1:
		return strings.ToUpper(take(words[0], 2))
	}
	return strings.ToUpper(take(words[0], 1) + take(words[1], 1))
}

// brandMarkHTML is the brand's icon or logo, else its initials on the brand
// colour.
func (p *Panel) brandMarkHTML(ctx *Context) string {
	b := p.BrandFor(ctx)
	light := firstSet(b.IconURL, b.LogoURL)
	if light == "" {
		return fmt.Sprintf(`<span class="filament-brand-mark" aria-hidden="true">%s</span>`, html.EscapeString(brandInitials(b.Name)))
	}
	img := func(src, class string) string {
		return fmt.Sprintf(`<img class="filament-brand-logo%s" src="%s" alt="">`, class, html.EscapeString(src))
	}
	if b.LogoDarkURL == "" || b.LogoDarkURL == light {
		return img(light, "")
	}
	return img(light, " filament-only-light") + img(b.LogoDarkURL, " filament-only-dark")
}

func (p *Panel) renderSidebarHTML(ctx *Context) string {
	var sb strings.Builder
	var modes []string
	for _, m := range p.SidebarModes() {
		modes = append(modes, string(m))
	}
	fmt.Fprintf(&sb, `<aside class="filament-sidebar" id="filament-sidebar" data-modes="%s" data-default="%s">`,
		strings.Join(modes, " "), p.SidebarStartMode())
	// before anything is painted: the mode this device last chose
	sb.WriteString(`<script>if(window.Filament&&Filament.sidebar.init)Filament.sidebar.init()</script>`)
	fmt.Fprintf(&sb, `<div class="filament-sidebar-brand">
		<span class="filament-brand">%s<span class="filament-brand-name" data-record="">%s</span></span>
		<button type="button" class="filament-sidebar-close-btn" onclick="Filament.sidebar.close()" aria-label="Close Sidebar">%s</button>
	</div>`, p.brandMarkHTML(ctx), p.brandHTML(ctx), icons.SVG("close"))
	sb.WriteString(`<nav class="filament-sidebar-nav">`)

	if hook := p.renderHook(PanelsRenderHookSidebarNavStart, ctx); hook != "" {
		sb.WriteString(hook)
	}

	for _, g := range p.BuildNavigation(ctx) {
		if g.Collapsible {
			icon := g.Icon
			if icon == "" {
				icon = "folder"
			}
			openNavSection(&sb, "nav-group", g.Name, g.Name, icon, g.Items)
		} else if g.Name != "" {
			fmt.Fprintf(&sb, `<div class="nav-group-title">%s</div>`, html.EscapeString(g.Name))
		}
		for i := 0; i < len(g.Items); {
			folder := g.Items[i].Folder
			end := i + 1
			for folder != "" && end < len(g.Items) && g.Items[end].Folder == folder {
				end++
			}
			if folder != "" {
				openNavSection(&sb, "nav-folder", g.Name+"/"+folder, folder, "folder", g.Items[i:end])
			}
			for _, item := range g.Items[i:end] {
				writeNavLink(&sb, item)
			}
			if folder != "" {
				sb.WriteString(`</div></details>`)
			}
			i = end
		}
		if g.Collapsible {
			sb.WriteString(`</div></details>`)
		}
	}
	// what this device left open, before anything is painted
	sb.WriteString(`<script>if(window.Filament&&Filament.sidebar.restoreGroups)Filament.sidebar.restoreGroups()</script>`)

	if hook := p.renderHook(PanelsRenderHookSidebarNavEnd, ctx); hook != "" {
		sb.WriteString(hook)
	}

	sb.WriteString(`</nav></aside>`)
	return sb.String()
}

// renderTopbarHTML renders the bar over the page. titleHTML (escaped) is the
// page's title; "" leaves it out.
func (p *Panel) renderTopbarHTML(ctx *Context, titleHTML string) string {
	var sb strings.Builder
	sb.WriteString(`<header class="filament-topbar">`)

	if hook := p.renderHook(PanelsRenderHookTopbarStart, ctx); hook != "" {
		sb.WriteString(hook)
	}

	sb.WriteString(`<div class="filament-topbar-start">`)
	class := "filament-icon-btn filament-mobile-menu-btn"
	if len(p.SidebarModes()) < 2 {
		class += " filament-menu-phone-only"
	}
	fmt.Fprintf(&sb, `<button type="button" class="%s" onclick="Filament.sidebar.toggle()" title="Toggle Navigation Menu" aria-label="Toggle Navigation" aria-controls="filament-sidebar">%s%s</button>`,
		class, icons.SVG("menu_open", "gf-menu-open"), icons.SVG("menu", "gf-menu-closed"))
	// from tablets up the tabs take the title's place
	sb.WriteString(p.renderBrowserTabsHTML(ctx))
	if titleHTML != "" {
		// the page's own h1 says it to screen readers
		fmt.Fprintf(&sb, `<div class="filament-topbar-title" aria-hidden="true">%s</div>`, titleHTML)
	}
	sb.WriteString(`</div><div class="filament-topbar-end">`)

	if p.tenantConfig != nil && p.tenantConfig.Enabled {
		sb.WriteString(p.renderTenantSwitcherHTML(ctx))
	}
	sb.WriteString(p.renderTabCountHTML())
	sb.WriteString(p.renderMeterHTML(ctx))
	if p.hasNotifications {
		user := "all"
		if ctx.User() != nil {
			user = ctx.User().GetAuthIdentifier()
		}
		unreadCount, _ := notifications.DefaultStore().CountUnread(user)
		badgeDisplay := "display: none;"
		if unreadCount > 0 {
			badgeDisplay = "display: inline-flex;"
		}
		fmt.Fprintf(&sb, `
<button type="button" class="filament-icon-btn" onclick="Filament.openNotificationDrawer()" title="Notifications" aria-label="Notifications">
  %s
  <span id="notif-unread-badge" class="badge-count" style="%s">%d</span>
</button>`, icons.SVG("notifications"), badgeDisplay, unreadCount)
	}
	if p.hasGlobalSearch {
		sb.WriteString(globalsearch.RenderTriggerHTML(p.brandHTML(ctx), p.path, p.GetGlobalSearchKeyBinding()))
	}
	if !p.themeLocked(ctx) {
		fmt.Fprintf(&sb, `<button type="button" class="filament-icon-btn" onclick="Filament.theme.toggle()" title="Toggle Dark/Light Mode" aria-label="Toggle Dark/Light Mode">%s%s</button>`,
			icons.SVG("dark_mode", "filament-only-light"), icons.SVG("light_mode", "filament-only-dark"))
	}
	if len(p.locales) > 1 {
		sb.WriteString(p.renderLocaleSwitcherHTML(ctx))
	}
	sb.WriteString(p.renderUserMenuHTML(ctx))
	sb.WriteString(`</div>`)

	if hook := p.renderHook(PanelsRenderHookTopbarEnd, ctx); hook != "" {
		sb.WriteString(hook)
	}
	sb.WriteString(`</header>`)

	// "signed in as" while impersonating or acting for someone
	if banners := p.impersonationBannerHTML(ctx) + p.delegationBannerHTML(ctx); banners != "" {
		sb.WriteString(`<div class="filament-banners">` + banners + `</div>`)
	}
	if p.hasNotifications {
		sb.WriteString(p.renderNotificationsDrawerHTML(ctx))
	}
	return sb.String()
}

func firstLetter(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return "A"
}

// renderAuthPage answers with a page for people who are not signed in: the
// panel's LoginPage layout, or a card in the middle of the page (always for a
// wide form).
func (p *Panel) renderAuthPage(ctx *Context, status int, pageTitle, heading, subtitle, body string, wide bool) error {
	if !wide && p.loginPage.Layout.valid() {
		return p.renderLoginLayout(ctx, status, pageTitle, heading, subtitle, body)
	}
	return p.renderAuthCard(ctx, status, pageTitle, heading, subtitle, body, wide)
}

// renderAuthCard answers with a card in the middle of a page of its own:
// signing in, two-factor, a new password.
func (p *Panel) renderAuthCard(ctx *Context, status int, pageTitle, heading, subtitle, body string, wide bool) error {
	esc := html.EscapeString
	card, brand := "filament-card filament-auth-card", p.BrandFor(ctx)
	if wide {
		card += " filament-auth-wide"
	}
	tagline := ""
	if brand.Tagline != "" {
		tagline = fmt.Sprintf(`<p class="filament-auth-tagline">%s</p>`, esc(brand.Tagline))
	}
	sub := ""
	if subtitle != "-" {
		sub = fmt.Sprintf(`<p class="filament-auth-sub">%s</p>`, esc(subtitle))
	}
	return p.renderAuthDocument(ctx, status, pageTitle, "", fmt.Sprintf(`<body class="filament-auth">
  <main class="%s">
    <div class="filament-auth-brand">%s<div><p class="filament-brand-name" data-record="">%s</p>%s</div></div>
    <h1 class="filament-auth-title login-title">%s</h1>
    %s
    %s
  </main>`, card, p.brandMarkHTML(ctx), p.brandHTML(ctx), tagline, esc(heading), sub, body))
}

// renderAuthDocument is the document around an auth page: head, then body
// from its opening tag to before the closing scripts.
func (p *Panel) renderAuthDocument(ctx *Context, status int, pageTitle, headEnd, body string) error {
	return ctx.HTML(status, fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s" dir="%s">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>%s - %s</title>
  <link rel="stylesheet" href="%s/assets/filament.css">
  <script src="%s/assets/filament.js"></script>
%s%s
</head>
%s
  %s
</body>
</html>`, ctx.Locale(), ctx.Direction(), html.EscapeString(p.pageWord(ctx, pageTitle)), p.brandHTML(ctx), p.path, p.path, p.RenderHeadHTML(ctx),
		headEnd, body, p.RenderBodyEndHTML(ctx)))
}

// openNavSection starts a group or folder that opens and closes; it is open
// when it holds the current screen. key names it in the browser's storage.
func openNavSection(sb *strings.Builder, class, key, label, icon string, items []*NavigationItem) {
	open := ""
	for _, item := range items {
		if item.Active {
			open = " open data-current"
		}
	}
	badge := ""
	if text := navBadgeSum(items); text != "" {
		badge = `<span class="nav-badge">` + html.EscapeString(text) + `</span>`
	}
	fmt.Fprintf(sb, `<details class="%s" data-nav-section="%s"%s><summary class="nav-link">%s<span>%s</span>%s%s</summary><div>`,
		class, html.EscapeString(key), open, icons.SVG(icon), html.EscapeString(label), badge,
		`<i class="nav-chevron" aria-hidden="true">`+icons.SVG("expand_more")+`</i>`)
}

// navBadgeSum is the badge of a closed group: the sum of its items' badges,
// or a dot when they are not all numbers.
func navBadgeSum(items []*NavigationItem) string {
	sum, any := 0, false
	for _, item := range items {
		if item.Badge == "" {
			continue
		}
		n, err := strconv.Atoi(item.Badge)
		if err != nil {
			return "•"
		}
		any = true
		sum += n
	}
	if !any {
		return ""
	}
	return strconv.Itoa(sum)
}

func writeNavLink(sb *strings.Builder, item *NavigationItem) {
	activeClass := ""
	if item.Active {
		activeClass = "active"
	}
	badgeHTML := ""
	if item.Badge != "" {
		badgeHTML = fmt.Sprintf(`<span class="nav-badge">%s</span>`, item.Badge)
	}
	fmt.Fprintf(sb, `<a href="%s" class="nav-link %s"%s>%s<span>%s</span>%s</a>`,
		item.URL, activeClass, guideAttr(item.GuideKey), icons.SVG(item.Icon), item.Label, badgeHTML)
}
