package filament

import (
	"cmp"
	"fmt"
	"html"

	"github.com/golaravel/gofilament/pkg/icons"
)

// BrowserTabs sets up Panel.BrowserTabs. The zero value is ready to use.
type BrowserTabs struct {
	// Max is how many tabs stay open (20 when 0). Opening one more closes the
	// tab that was not looked at for the longest time. Pinned tabs and, on the
	// web, tabs with a form that is not saved yet are never closed for it.
	Max int
	// NoSplit leaves out the split view, which shows two tabs side by side.
	NoSplit bool
}

// BrowserTabs keeps the pages people open in tabs, as a browser does. It is
// off unless a panel asks for it, and works on both engines:
//
//	p.BrowserTabs()
//	p.BrowserTabs(filament.BrowserTabs{Max: 12, NoSplit: true})
//
// Desktops and tablets have the tabs in the top bar, in place of the page's
// title: the menu button, the tabs, then the bar's other buttons. Phones have a
// button with the number of tabs, which opens all of them as cards. A screen
// chosen in the menu goes to its tab, or opens one; links inside a page stay
// in the page's tab. The storefront layout has no tabs.
//
// Where there is room for two pages, two tabs can be shown side by side: with
// the split button after the tabs, the menu of a tab, or by dragging a tab
// onto the page.
//
// These are not the status tabs over a list: see Panel.Tabs.
func (p *Panel) BrowserTabs(cfg ...BrowserTabs) *Panel {
	c := BrowserTabs{}
	if len(cfg) > 0 {
		c = cfg[0]
	}
	if c.Max <= 0 {
		c.Max = 20
	}
	p.browserTabs = &c
	return p
}

// HasBrowserTabs reports whether the panel keeps open pages in tabs.
func (p *Panel) HasBrowserTabs() bool { return p.browserTabs != nil }

// browserTabsDTO is the schema's browser_tabs, null when the panel has none.
func (p *Panel) browserTabsDTO() any {
	if p.browserTabs == nil {
		return nil
	}
	return map[string]any{"max": p.browserTabs.Max, "split": !p.browserTabs.NoSplit}
}

// renderBrowserTabsHTML is the row filament.js draws the tabs in. The tabs
// are the browser's: data-key keeps those of one user and tenant apart from
// the next one's on the same computer.
func (p *Panel) renderBrowserTabsHTML(ctx *Context) string {
	if p.browserTabs == nil {
		return ""
	}
	user := ""
	if u := ctx.User(); u != nil {
		user = u.GetAuthIdentifier()
	}
	return fmt.Sprintf(`<nav class="filament-tabs" id="filament-tabs" aria-label="Open tabs" data-home="%s" data-key="%s" data-max="%d" data-split="%t"></nav>`+
		// before anything is painted, as the sidebar does
		`<script>if(window.Filament&&Filament.tabs)Filament.tabs.init()</script>`,
		html.EscapeString(cmp.Or(p.path, "/")), html.EscapeString(p.path+"|"+user+"|"+ctx.Tenant()), p.browserTabs.Max, !p.browserTabs.NoSplit)
}

// renderTabCountHTML is the button phones have in place of the row of tabs.
func (p *Panel) renderTabCountHTML() string {
	if p.browserTabs == nil {
		return ""
	}
	return `<button type="button" class="filament-icon-btn filament-tabs-count" onclick="Filament.tabs.overview()" title="Open tabs" aria-label="Open tabs"><span>1</span></button>`
}

// tabIconsHTML holds the icons filament.js puts on tabs, for it to copy.
func (p *Panel) tabIconsHTML() string {
	if p.browserTabs == nil {
		return ""
	}
	return `<template id="filament-tab-icons">` + icons.SVG("close", "gf-ti-close") + icons.SVG("add", "gf-ti-add") + icons.SVG("description", "gf-ti-page") + icons.SVG("split", "gf-ti-split") + `</template>`
}
