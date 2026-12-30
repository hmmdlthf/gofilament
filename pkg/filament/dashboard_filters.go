package filament

import (
	"fmt"
	"html"
	"strings"
)

// DashboardFilter is a choice above the dashboard that its widgets go by, such
// as a branch or a company. See Panel.DashboardFilters.
type DashboardFilter struct {
	Name    string
	Label   string
	Options []DashboardOption
	// Default is chosen at first. Left empty, it is the first option.
	Default string
}

// DashboardOption is one of the options of a DashboardFilter.
type DashboardOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// DashboardFilters puts choices above the dashboard. fn runs for each request,
// so the options can depend on who is signed in. A filter with fewer than two
// options is not shown. Widgets read what is chosen with DashboardChoice:
//
//	panel.DashboardFilters(func(ctx *filament.Context) []filament.DashboardFilter {
//		return []filament.DashboardFilter{{Name: "branch", Label: "Branch", Options: branchesOf(ctx.User())}}
//	})
//
// The app sends the choice as filter_<name> with its requests for widgets.
func (p *Panel) DashboardFilters(fn func(ctx *Context) []DashboardFilter) *Panel {
	p.dashboardFilters = fn
	return p
}

const dashboardFiltersKey = "gofilament.dashboard_filters"

// dashboardFiltersFor asks the app once for each request, however many widgets
// there are.
func (p *Panel) dashboardFiltersFor(ctx *Context) []DashboardFilter {
	if p == nil || p.dashboardFilters == nil || ctx == nil {
		return nil
	}
	if ctx.Context == nil {
		return p.dashboardFilters(ctx)
	}
	if v, ok := ctx.Get(dashboardFiltersKey); ok {
		if list, ok := v.([]DashboardFilter); ok {
			return list
		}
	}
	list := p.dashboardFilters(ctx)
	ctx.Set(dashboardFiltersKey, list)
	return list
}

// DashboardChoice is what is chosen in one of the panel's DashboardFilters: a
// value of its options, never anything else that a request asks for. It is
// empty when there is no such filter, or when it has no options.
func DashboardChoice(ctx *Context, name string) string {
	if ctx == nil {
		return ""
	}
	for _, f := range ctx.Panel().dashboardFiltersFor(ctx) {
		if f.Name == name {
			return f.chosen(ctx)
		}
	}
	return ""
}

func (f DashboardFilter) chosen(ctx *Context) string {
	asked := ""
	if ctx.Context != nil && ctx.Request != nil {
		asked = ctx.Request.URL.Query().Get("filter_" + f.Name)
	}
	for _, want := range []string{asked, f.Default} {
		for _, o := range f.Options {
			if want != "" && o.Value == want {
				return want
			}
		}
	}
	if len(f.Options) > 0 {
		return f.Options[0].Value
	}
	return ""
}

func (p *Panel) dashboardFiltersDTO(ctx *Context) []map[string]any {
	out := []map[string]any{}
	for _, f := range p.dashboardFiltersFor(ctx) {
		if len(f.Options) > 1 {
			out = append(out, map[string]any{"name": f.Name, "label": f.Label, "options": f.Options, "value": f.chosen(ctx)})
		}
	}
	return out
}

// dashboardFiltersHTML is the same for the web panel. Charts that load again
// find what is chosen in the address of the page.
func (p *Panel) dashboardFiltersHTML(ctx *Context) string {
	var sb strings.Builder
	for _, f := range p.dashboardFiltersFor(ctx) {
		if len(f.Options) < 2 {
			continue
		}
		fmt.Fprintf(&sb, `<label>%s <select class="form-control" name="filter_%s" onchange="this.form.submit()">`, html.EscapeString(f.Label), html.EscapeString(f.Name))
		chosen := f.chosen(ctx)
		for _, o := range f.Options {
			selected := ""
			if o.Value == chosen {
				selected = " selected"
			}
			fmt.Fprintf(&sb, `<option value="%s"%s>%s</option>`, html.EscapeString(o.Value), selected, html.EscapeString(o.Label))
		}
		sb.WriteString(`</select></label>`)
	}
	if sb.Len() == 0 {
		return ""
	}
	return `<form method="get" class="filament-dashboard-filters" style="display: flex; flex-wrap: wrap; gap: 0.75rem; margin-bottom: 1rem;">` + sb.String() + `</form>`
}
