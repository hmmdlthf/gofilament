package filament

// NavigationItem represents a link in the panel's sidebar or topbar navigation.
type NavigationItem struct {
	// ID is how clients know the item: dashboard, resource:<slug> or
	// page:<slug>. BuildNavigation sets it.
	ID         string
	Label      string
	URL        string
	Icon       string
	Badge      string
	BadgeColor string
	Group      string
	Sort       int
	// Folder is the folder of the group the item is in, "" for none (see
	// Panel.NavigationLayout).
	Folder string
	Active bool
	// GuideKey is the walkthrough mark of the sidebar link (data-guide), e.g.
	// nav.resources.tickets. BuildNavigation sets it for the dashboard,
	// resources and pages.
	GuideKey string
	Visible  func(ctx *Context) bool
	// Feature hides the item unless the Condition holds for the request,
	// e.g. filament.FeatureEnabled(appfeatures.RecurringInvoices).
	Feature Condition
}

// UserMenuItem represents an action item inside the topbar user avatar dropdown.
type UserMenuItem struct {
	Label   string
	URL     string
	Icon    string
	Color   string
	OnClick string
}

// UserMenu builder allows configuring profile dropdown links.
type UserMenu struct {
	items []UserMenuItem
}

// NewUserMenu creates an empty UserMenu.
func NewUserMenu() *UserMenu {
	return &UserMenu{
		items: make([]UserMenuItem, 0),
	}
}

// Item appends a new user menu link.
func (m *UserMenu) Item(label, url string) *UserMenuItemBuilder {
	item := UserMenuItem{Label: label, URL: url}
	m.items = append(m.items, item)
	return &UserMenuItemBuilder{item: &m.items[len(m.items)-1]}
}

// Items returns all configured menu items.
func (m *UserMenu) Items() []UserMenuItem {
	return m.items
}

// UserMenuItemBuilder is a fluent modifier for UserMenuItem.
type UserMenuItemBuilder struct {
	item *UserMenuItem
}

// Icon sets the item SVG icon name.
func (b *UserMenuItemBuilder) Icon(icon string) *UserMenuItemBuilder {
	b.item.Icon = icon
	return b
}

// Color sets the item text/highlight color.
func (b *UserMenuItemBuilder) Color(color string) *UserMenuItemBuilder {
	b.item.Color = color
	return b
}
