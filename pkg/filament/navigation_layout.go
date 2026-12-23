package filament

import (
	"sort"
	"strings"
)

// NavigationGroupDef is a group of the sidebar, or a folder inside one, in
// a Panel.NavigationLayout. Build it with NavGroup.
type NavigationGroupDef struct {
	name  string
	icon  string
	items []any
}

// NavGroup lists what a sidebar group holds, in order. An item is the slug
// of a resource or page ("orders", "theme-studio"), or another NavGroup,
// which becomes a folder that opens and closes. Folders are one level deep:
// a folder inside a folder is shown as part of the outer one.
func NavGroup(name string, items ...any) *NavigationGroupDef {
	return &NavigationGroupDef{name: name, items: items}
}

// Icon sets the icon of a group that can close (see
// Panel.CollapsibleNavigationGroups). Folders have a folder icon.
func (g *NavigationGroupDef) Icon(icon string) *NavigationGroupDef {
	g.icon = icon
	return g
}

// slugs returns the slugs g names, folders included, in order.
func (g *NavigationGroupDef) slugs() []string {
	var out []string
	for _, it := range g.items {
		switch v := it.(type) {
		case string:
			out = append(out, v)
		case *NavigationGroupDef:
			out = append(out, v.slugs()...)
		}
	}
	return out
}

// NavigationLayout arranges the whole sidebar in one place: the groups in
// order, what each holds, and folders inside them. It wins over the group
// and sort the resources and pages set themselves, so it can also place
// screens that come from other packages. What it does not name stays in its
// own group, after the named items; NavigationGroups orders the groups it
// does not name.
//
//	p.NavigationLayout(
//		filament.NavGroup("Shop", "shop-dashboard",
//			filament.NavGroup("Themes", "theme-studio", "my-themes"),
//			"collections").Icon("shopping-bag"),
//	)
func (p *Panel) NavigationLayout(groups ...*NavigationGroupDef) *Panel {
	p.navigationLayout = groups
	return p
}

// NavigationLayoutSlugs returns every slug the layout names, for a test
// that checks them against the panel's resources and pages.
func (p *Panel) NavigationLayoutSlugs() []string {
	var out []string
	for _, g := range p.navigationLayout {
		out = append(out, g.slugs()...)
	}
	return out
}

// CollapsibleNavigationGroups makes the sidebar's named groups open and
// close. They start closed, except the one with the current screen, and
// each device remembers what its user left open.
func (p *Panel) CollapsibleNavigationGroups(enabled ...bool) *Panel {
	p.navigationCollapsible = len(enabled) == 0 || enabled[0]
	return p
}

// groupNavigation sorts items into the sidebar's groups and folders.
func (p *Panel) groupNavigation(items []*NavigationItem) []NavigationGroup {
	type place struct {
		group, folder string
		pos           int
	}
	places := map[string]place{}
	icons := map[string]string{}
	order := []string{""}
	seen := map[string]bool{"": true}
	addGroup := func(name string) {
		if !seen[name] {
			seen[name] = true
			order = append(order, name)
		}
	}
	var walk func(group, folder string, defs []any)
	walk = func(group, folder string, defs []any) {
		for _, d := range defs {
			switch v := d.(type) {
			case string:
				if _, dup := places[v]; !dup {
					places[v] = place{group, folder, len(places)}
				}
			case *NavigationGroupDef:
				name := folder
				if name == "" {
					name = v.name
				}
				walk(group, name, v.items)
			}
		}
	}
	for _, g := range p.navigationLayout {
		addGroup(g.name)
		if g.icon != "" {
			icons[g.name] = g.icon
		}
		walk(g.name, "", g.items)
	}
	for _, g := range p.navigationGroups {
		addGroup(g)
	}

	grouped := map[string][]*NavigationItem{}
	pos := map[*NavigationItem]int{}
	var rest []string
	for _, item := range items {
		if at, ok := places[item.slug()]; ok {
			item.Group, item.Folder = at.group, at.folder
			pos[item] = at.pos
		} else {
			pos[item] = len(places)
		}
		if !seen[item.Group] {
			seen[item.Group] = true
			rest = append(rest, item.Group)
		}
		grouped[item.Group] = append(grouped[item.Group], item)
	}
	sort.Strings(rest)

	var out []NavigationGroup
	for _, name := range append(order, rest...) {
		in := grouped[name]
		if len(in) == 0 {
			continue
		}
		sort.SliceStable(in, func(i, j int) bool {
			if pos[in[i]] != pos[in[j]] {
				return pos[in[i]] < pos[in[j]]
			}
			return in[i].Sort < in[j].Sort
		})
		// a folder with one screen in it is that screen
		inFolder := map[string]int{}
		for _, item := range in {
			inFolder[item.Folder]++
		}
		for _, item := range in {
			if inFolder[item.Folder] == 1 {
				item.Folder = ""
			}
		}
		out = append(out, NavigationGroup{
			Name: name, Icon: icons[name], Items: in,
			Collapsible: name != "" && p.navigationCollapsible,
		})
	}
	return out
}

// slug is the resource or page slug behind the item ("" for other links).
func (i *NavigationItem) slug() string {
	_, slug, _ := strings.Cut(i.ID, ":")
	return slug
}
