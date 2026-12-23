package filament

import (
	"context"
	"fmt"
	"strings"

	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/guide"
)

// GuideDetails tells the help chat's assistant what is on a panel screen
// (guide.Config.Details), so it need not ask the user: the dashboard's
// widgets, a list's columns, filters, tabs and actions, a form's fields, and
// where the screen is in the menu. It lists only what the user may see.
//
// It names things and never gives their values: no record, number, default or
// option read from data is in the text, which goes to the AI provider.
//
// Without a panel context in ctx it returns "".
func GuideDetails(ctx context.Context, v guide.Viewer, s guide.Screen) string {
	if !GuideCanOpen(ctx, v, s) {
		return ""
	}
	pc, ok := panelContextFrom(ctx)
	if !ok {
		return ""
	}
	p := pc.Panel()
	parts := strings.Split(strings.TrimPrefix(s.Path, p.panelBase()+"/"), "/")
	var d detailLines
	switch {
	case len(parts) == 1:
		d.list("Widgets", widgetNames(p.EvaluateWidgetDTOs(pc)))
	case parts[0] == "pages":
		d.add("Menu", menuPlace(p, pc, "page:"+parts[1]))
	case len(parts) == 2:
		d.add("Menu", menuPlace(p, pc, "resource:"+parts[1]))
		describeList(&d, pc, p.resourceBySlug(parts[1]))
	default:
		if f, ok := p.resourceBySlug(parts[1]).(interface {
			DescribeForm(ctx *Context) []forms.Node
		}); ok {
			d.list("Form fields", fieldNames(f.DescribeForm(pc), ""))
		}
	}
	return strings.Join(d, "\n")
}

// detailLines are "Name: value" lines and lists; empty ones are left out.
type detailLines []string

func (d *detailLines) add(name, value string) {
	if value != "" {
		*d = append(*d, name+": "+value)
	}
}

func (d *detailLines) list(name string, items []string) {
	if len(items) > 0 {
		*d = append(*d, name+":\n- "+strings.Join(items, "\n- "))
	}
}

// menuPlace is where the navigation item is: "Group > Folder > Label".
func menuPlace(p *Panel, ctx *Context, id string) string {
	for _, g := range p.BuildNavigation(ctx) {
		for _, it := range g.Items {
			if it.ID != id {
				continue
			}
			var path []string
			for _, s := range []string{g.Name, it.Folder, it.Label} {
				if s != "" {
					path = append(path, s)
				}
			}
			return strings.Join(path, " > ")
		}
	}
	return ""
}

// widgetNames describes dashboard widgets by type, heading and the labels of
// their parts.
func widgetNames(widgets []map[string]any) []string {
	str := func(m map[string]any, key string) string { s, _ := m[key].(string); return strings.TrimSpace(s) }
	labels := func(list any) string {
		var out []string
		switch rows := list.(type) {
		case []map[string]any:
			for _, r := range rows {
				if l := str(r, "label"); l != "" {
					out = append(out, l)
				}
			}
		case []map[string]string: // a table widget's columns
			for _, r := range rows {
				if r["label"] != "" {
					out = append(out, r["label"])
				}
			}
		}
		return strings.Join(out, ", ")
	}
	var out []string
	for _, w := range widgets {
		kind := str(w, "type")
		name := str(w, "heading")
		if name == "" && kind != "stats_overview" {
			name = fmt.Sprint(w["id"])
		}
		parts := ""
		switch kind {
		case "stats_overview":
			kind, parts = "stats", labels(w["stats"])
		case "chart":
			kind = strings.TrimSpace(str(w, "chart_type") + " chart")
		case "table":
			parts = labels(w["columns"])
		case "quick_actions":
			kind = "quick actions"
			parts = labels(w["actions"])
		case "":
			kind = "widget"
		}
		line := kind
		if name != "" {
			line += " \"" + name + "\""
		}
		if parts != "" {
			line += ": " + parts
		}
		out = append(out, line)
	}
	return out
}

// describeList adds a resource's columns, filters, tabs and actions.
func describeList(d *detailLines, ctx *Context, res ResourceInterface) {
	var cols, filters, tabs []string
	var columns []tables.ColumnDTO
	if r, ok := res.(interface {
		ColumnsFor(ctx *Context) []tables.ColumnDTO
	}); ok {
		columns = r.ColumnsFor(ctx)
	}
	for _, c := range columns {
		cols = append(cols, orName(c.Label, c.Name))
	}
	if r, ok := res.(interface {
		FiltersFor(ctx *Context) []tables.FilterDTO
	}); ok {
		for _, f := range r.FiltersFor(ctx) {
			filters = append(filters, orName(f.Label, f.Name))
		}
	}
	for _, t := range res.GetTabs() {
		tabs = append(tabs, orName(t.Label, t.Key))
	}
	d.add("Columns", strings.Join(cols, ", "))
	d.add("Filters", strings.Join(filters, ", "))
	d.add("Tabs", strings.Join(tabs, ", "))
	if r, ok := res.(interface {
		Meta(ctx *Context) ResourceMeta
	}); ok {
		m := r.Meta(ctx)
		d.add("Actions on a row", actionNames(m.Table.Actions))
		d.add("Actions on several rows", actionNames(m.Table.BulkActions))
		d.add("Actions above the list", actionNames(m.Table.HeaderActions))
		if m.Abilities["create"] {
			d.add("New records", "yes, with the New button")
		}
	}
}

func actionNames(actions []tables.ActionDTO) string {
	var out []string
	for _, a := range actions {
		out = append(out, orName(a.Label, a.Name))
	}
	return strings.Join(out, ", ")
}

// maxDetailOptions is how many of a field's declared options are named.
const maxDetailOptions = 8

// fieldNames lists a form's fields under the heading of the section or tab
// they are in. Options are named only when the form declares them: options
// read for the request may be the user's records.
func fieldNames(nodes []forms.Node, in string) []string {
	var out []string
	for _, n := range nodes {
		if n.Kind != "field" {
			inner := in
			if h := orName(n.Heading, n.Label); h != "" {
				inner = h
			}
			out = append(out, fieldNames(n.Children, inner)...)
			continue
		}
		if n.Type == "hidden" {
			continue
		}
		line := orName(n.Label, n.Name)
		if in != "" {
			line = in + " > " + line
		}
		if n.Required || n.RequiredOnCreate {
			line += " (required)"
		}
		if len(n.Options) > 0 && !n.DynamicOptions && !n.Remote {
			var opts []string
			for _, o := range n.Options {
				if len(opts) == maxDetailOptions {
					opts = append(opts, "...")
					break
				}
				opts = append(opts, orName(o.Label, fmt.Sprint(o.Value)))
			}
			line += ": " + strings.Join(opts, ", ")
		}
		out = append(out, line)
	}
	return out
}

func orName(label, name string) string {
	if label != "" {
		return label
	}
	return name
}
