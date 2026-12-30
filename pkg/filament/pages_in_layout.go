package filament

// PagesInLayout opens a record's page beside the menu on desktops, with the
// sidebar and the top bar still there, instead of over the whole window. So
// do the pages an app's own screens push. It is off unless a panel asks for
// it, and is for the Flutter admin; the web panel always works like this.
//
//	p.PagesInLayout()
//
// On tablets and phones, where the menu is a drawer, a page keeps the whole
// screen. Forms stay dialogs over the panel, and a page that asks for the
// full screen (FlutterPage) keeps it. BrowserTabs includes this: there a
// record opens in its tab. The storefront layout has no such pages.
func (p *Panel) PagesInLayout(on ...bool) *Panel {
	p.pagesInLayout = len(on) == 0 || on[0]
	return p
}

// HasPagesInLayout reports whether record pages open beside the menu.
func (p *Panel) HasPagesInLayout() bool { return p.pagesInLayout || p.browserTabs != nil }
