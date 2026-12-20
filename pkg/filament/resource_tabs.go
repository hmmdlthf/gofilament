package filament

import (
	"fmt"
	"html"
	"net/url"
	"strings"
)

// resourceTabs is the tabs a resource's list shows: its own Tabs, or, when
// tabs are on for it or its panel and it has none, the default All /
// Active / Inactive set. nil when tabs are off.
func resourceTabs(p *Panel, res interface {
	GetTabs() []*ResourceTab
	IsTabsEnabled() bool
}) []*ResourceTab {
	enabled := res.IsTabsEnabled() || (p != nil && p.IsTabsEnabled())
	if !enabled {
		return nil
	}
	if tabs := res.GetTabs(); len(tabs) > 0 {
		return tabs
	}
	return []*ResourceTab{
		{Key: "all", Label: "All"},
		{Key: "active", Label: "Active", Query: map[string]string{"status": "active"}},
		{Key: "inactive", Label: "Inactive", Query: map[string]string{"status": "inactive"}},
	}
}

// activeTab is the tab named by the "tab" query parameter, or the first
// tab when none (or an unknown one) is named.
func activeTab(tabs []*ResourceTab, key string) *ResourceTab {
	if len(tabs) == 0 {
		return nil
	}
	for _, t := range tabs {
		if t.Key == key {
			return t
		}
	}
	return tabs[0]
}

// applyTabQuery sets the active tab's Query entries as filters, the way
// the client sends them to the API list (each one as filter_<key>), so a
// resource's OnList sees the same filters on the web and through the API.
// A tab's entry wins over a filter of the same name, as in the client.
func applyTabQuery(tab *ResourceTab, filters map[string]string) {
	if tab == nil {
		return
	}
	for k, v := range tab.Query {
		filters[k] = v
	}
}

// renderTabBar is the web list's tab bar: one link per tab that sets
// ?tab=<key>, keeps the rest of the current query (search, sort,
// filters...) and goes back to page 1.
// guidePrefix ("list.<slug>") marks each tab link <prefix>.tab.<key>.
func renderTabBar(basePath string, query url.Values, tabs []*ResourceTab, active *ResourceTab, guidePrefix string) string {
	if len(tabs) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(`<nav class="filament-resource-tabs" aria-label="Tabs">`)
	for _, t := range tabs {
		q := url.Values{}
		for k, vs := range query {
			q[k] = append([]string(nil), vs...)
		}
		q.Set("tab", t.Key)
		q.Del("page")
		class, current := "filament-resource-tab", ""
		if t == active {
			class += " active"
			current = ` aria-current="page"`
		}
		badge := ""
		if t.Badge != "" {
			badge = fmt.Sprintf(` <span class="filament-resource-tab-badge">%s</span>`, html.EscapeString(t.Badge))
		}
		mark := ""
		if guidePrefix != "" {
			mark = guideAttr(guidePrefix + ".tab." + t.Key)
		}
		fmt.Fprintf(&sb, `<a href="%s" class="%s"%s%s>%s%s</a>`,
			html.EscapeString(basePath+"?"+q.Encode()), class, current, mark, html.EscapeString(t.Label), badge)
	}
	sb.WriteString(`</nav>`)
	return sb.String()
}
