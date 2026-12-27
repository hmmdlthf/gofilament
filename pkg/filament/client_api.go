package filament

import (
	"context"
	"html"
	"maps"
	"net/http"
	"regexp"
	"strconv"

	json "github.com/goccy/go-json"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/flutter"
	"github.com/hmmdlthf/golaravel/pkg/middleware"
	"github.com/hmmdlthf/golaravel/pkg/paneltheme"
	"github.com/hmmdlthf/golaravel/pkg/router"
	"github.com/hmmdlthf/golaravel/pkg/seo"

	"github.com/golaravel/gofilament/pkg/colors"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Brand is the identity a panel presents: name, artwork and colours. A panel
// has a static brand (BrandName, Colors, ...); BrandUsing overrides it per
// request, e.g. per tenant or per host for white-label deployments.
type Brand struct {
	Name          string `json:"name"`
	Tagline       string `json:"tagline,omitempty"`
	LogoURL       string `json:"logo_url,omitempty"`
	LogoDarkURL   string `json:"logo_dark_url,omitempty"`
	IconURL       string `json:"icon_url,omitempty"`
	FaviconURL    string `json:"favicon_url,omitempty"`
	LoginImageURL string `json:"login_image_url,omitempty"`
	// PrimaryColor / AccentColor are hex colours ("#4F46E5"). When set they
	// replace the panel's primary / accent palettes.
	PrimaryColor string `json:"primary_color,omitempty"`
	AccentColor  string `json:"accent_color,omitempty"`
	// ThemeMode forces "light" or "dark"; empty follows the user's choice.
	ThemeMode     string `json:"theme_mode,omitempty"`
	FontFamily    string `json:"font_family,omitempty"`
	SupportEmail  string `json:"support_email,omitempty"`
	SupportPhone  string `json:"support_phone,omitempty"`
	HidePoweredBy bool   `json:"hide_powered_by,omitempty"`
	// ShareImageURL is the picture messaging apps show with a link to the
	// panel: an absolute URL of a JPEG or PNG, best 1200 × 630.
	ShareImageURL string `json:"-"`

	// Theme tokens, so a panel can look like the site it belongs to (a
	// customer panel next to a storefront). Empty means the client default.
	//
	// Style is a preset name the client maps to shapes and spacing
	// ("modern", "boutique", "minimal", "bold").
	Style string `json:"style,omitempty"`
	// Radius is the corner radius of cards and controls, in pixels.
	Radius *int `json:"radius,omitempty"`
	// BackgroundColor / SurfaceColor / TextColor are hex colours for the
	// page, cards and body text in light mode.
	BackgroundColor string `json:"background_color,omitempty"`
	SurfaceColor    string `json:"surface_color,omitempty"`
	TextColor       string `json:"text_color,omitempty"`
	// DarkBackgroundColor / DarkSurfaceColor / DarkTextColor are the same
	// in dark mode.
	DarkBackgroundColor string `json:"dark_background_color,omitempty"`
	DarkSurfaceColor    string `json:"dark_surface_color,omitempty"`
	DarkTextColor       string `json:"dark_text_color,omitempty"`
	// HeadingFont is the font family for titles (FontFamily for body text).
	HeadingFont string `json:"heading_font,omitempty"`
	// HeadingFontURL is a TrueType or OpenType file (absolute, or a path on
	// the panel's host) the Flutter client loads as HeadingFont: web apps
	// can't use the device's own fonts.
	HeadingFontURL string `json:"heading_font_url,omitempty"`
	// ButtonShape is "pill", "rounded" or "square".
	ButtonShape string `json:"button_shape,omitempty"`
	// Density is "comfortable" (default) or "compact".
	Density string `json:"density,omitempty"`

	// NeutralColor tints the greys: borders, muted text and hovers.
	NeutralColor string `json:"neutral_color,omitempty"`
	// SidebarColor / TopbarColor are the side menu's and top bar's own
	// colours, with their text; empty means the surface. In dark mode the
	// top bar keeps the surface colour.
	SidebarColor         string `json:"sidebar_color,omitempty"`
	SidebarTextColor     string `json:"sidebar_text_color,omitempty"`
	TopbarColor          string `json:"topbar_color,omitempty"`
	TopbarTextColor      string `json:"topbar_text_color,omitempty"`
	DarkSidebarColor     string `json:"dark_sidebar_color,omitempty"`
	DarkSidebarTextColor string `json:"dark_sidebar_text_color,omitempty"`
	// FontFiles are TrueType files of font families, regular (400), semibold
	// (600) and bold (700) in that order, for families the clients don't
	// have: FontFamily's, HeadingFont's or both.
	FontFiles map[string][]string `json:"font_files,omitempty"`
}

// WithTheme returns the brand wearing a theme (golaravel's pkg/paneltheme):
// what the theme sets replaces the brand's own look, and the name, logos and
// contact details stay.
func (b Brand) WithTheme(t paneltheme.Theme) Brand {
	for _, f := range []struct {
		to   *string
		from string
	}{
		{&b.PrimaryColor, t.Primary}, {&b.AccentColor, t.Accent}, {&b.NeutralColor, t.Neutral},
		{&b.BackgroundColor, t.Background}, {&b.SurfaceColor, t.Surface}, {&b.TextColor, t.Text},
		{&b.SidebarColor, t.Sidebar}, {&b.SidebarTextColor, t.SidebarText},
		{&b.TopbarColor, t.Topbar}, {&b.TopbarTextColor, t.TopbarText},
		{&b.DarkBackgroundColor, t.DarkBackground}, {&b.DarkSurfaceColor, t.DarkSurface}, {&b.DarkTextColor, t.DarkText},
		{&b.DarkSidebarColor, t.DarkSidebar}, {&b.DarkSidebarTextColor, t.DarkSidebarText},
		{&b.FontFamily, t.Font}, {&b.ButtonShape, t.ButtonShape}, {&b.Density, t.Density}, {&b.ThemeMode, t.Mode},
	} {
		if f.from != "" {
			*f.to = f.from
		}
	}
	if t.Radius != nil {
		b.Radius = t.Radius
	}
	if t.HeadingFont != "" {
		b.HeadingFont, b.HeadingFontURL = t.HeadingFont, ""
	}
	files := maps.Clone(b.FontFiles)
	for _, name := range []string{t.Font, t.HeadingFont} {
		if f, ok := paneltheme.FindFont(name); ok {
			if files == nil {
				files = map[string][]string{}
			}
			files[f.Name] = f.Files
		}
	}
	b.FontFiles = files
	return b
}

// BrandResolver returns the brand for a request. Return nil to use the panel's
// static brand.
type BrandResolver func(ctx *Context) *Brand

// BrandUsing resolves the panel brand per request (tenant, host, partner).
// The resolver runs on every boot / schema request, so cache what it reads.
func (p *Panel) BrandUsing(fn BrandResolver) *Panel {
	p.brandResolver = fn
	return p
}

// ResolveBrand returns the brand for the request.
func (p *Panel) ResolveBrand(ctx *Context) Brand {
	b := Brand{Name: p.brandName, LogoURL: p.brandLogo, FaviconURL: p.favicon, FontFamily: p.fontFamily}
	if p.brandResolver != nil {
		if o := p.brandResolver(ctx); o != nil {
			if o.Name == "" {
				o.Name = b.Name
			}
			if o.LogoURL == "" {
				o.LogoURL = b.LogoURL
			}
			if o.FaviconURL == "" {
				o.FaviconURL = b.FaviconURL
			}
			if o.FontFamily == "" {
				o.FontFamily = b.FontFamily
			}
			return *o
		}
	}
	return b
}

const ctxBrand = "filament_brand"

// BrandFor is ResolveBrand, once per request.
func (p *Panel) BrandFor(ctx *Context) Brand {
	if ctx == nil {
		return Brand{Name: p.brandName, LogoURL: p.brandLogo, FaviconURL: p.favicon, FontFamily: p.fontFamily}
	}
	if v, ok := ctx.Get(ctxBrand); ok {
		if b, ok := v.(Brand); ok {
			return b
		}
	}
	b := p.ResolveBrand(ctx)
	ctx.Set(ctxBrand, b)
	return b
}

// brandHTML is the request's brand name, escaped for HTML.
func (p *Panel) brandHTML(ctx *Context) string { return html.EscapeString(p.BrandFor(ctx).Name) }

// headPage is what the panel's page says about itself in the request's brand
// (golaravel pkg/seo). Empty fields keep what the page has.
func (p *Panel) headPage(b Brand) seo.Page {
	desc := b.Tagline
	if desc == "" {
		desc = p.metaDescription
	}
	icon := b.FaviconURL
	if icon == "" {
		icon = b.IconURL
	}
	return seo.Page{
		Title: b.Name, SiteName: b.Name, Description: desc,
		Icon: icon, TouchIcon: b.IconURL, Image: b.ShareImageURL,
	}
}

var hexBrandColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}`)

// brandedFlutterPage gives the Flutter admin's page and its loading screen
// the name, icon and colour of the request's brand (BrandUsing), before the
// app starts and for messaging apps, which never start it.
func (p *Panel) brandedFlutterPage(o *flutter.Options) {
	if p.brandResolver == nil {
		return // one brand: what the build and FlutterLoading say
	}
	o.PageUsing = func(c *gcontext.Context) seo.Page {
		return p.headPage(p.BrandFor(NewContext(c, p)))
	}
	o.LoadingUsing = func(c *gcontext.Context, cfg *flutter.LoadingConfig) {
		b := p.BrandFor(NewContext(c, p))
		if b.Name != "" {
			cfg.BrandName = b.Name
		}
		if b.IconURL != "" { // logos may be drawn for a light page
			cfg.LogoURL = b.IconURL
		}
		if hex := hexBrandColor.FindString(b.PrimaryColor); hex != "" {
			cfg.PrimaryColor = hex
		}
	}
}

// themeColors returns the panel palettes with the brand's colours applied.
func (p *Panel) themeColors(b Brand) map[string]map[string]string {
	out := make(map[string]map[string]string, len(p.colors)+2)
	add := func(role string, pal colors.Palette) {
		if pal == nil {
			return
		}
		m := make(map[string]string, len(pal))
		for shade, hex := range pal {
			m[strconv.Itoa(shade)] = hex
		}
		out[role] = m
	}
	for role, pal := range p.colors {
		add(role, pal)
	}
	if b.PrimaryColor != "" {
		add(colors.RolePrimary, colors.FromHex(b.PrimaryColor))
	}
	if b.AccentColor != "" {
		add("accent", colors.FromHex(b.AccentColor))
	}
	if b.NeutralColor != "" {
		add(colors.RoleGray, colors.NeutralFrom(b.NeutralColor))
	}
	return out
}

// MaxPerPage caps the page size API clients may request (default 200), so a
// single request can never pull an unbounded number of rows.
func (p *Panel) MaxPerPage(n int) *Panel {
	p.maxPerPage = n
	return p
}

// GetMaxPerPage returns the page size cap.
func (p *Panel) GetMaxPerPage() int {
	if p.maxPerPage <= 0 {
		return 200
	}
	return p.maxPerPage
}

// ExportMaxRows sets how many rows a client-side export may collect (default
// 5000). Exports are built by the client from normal list pages.
func (p *Panel) ExportMaxRows(n int) *Panel {
	p.exportMaxRows = func(*Context) int { return n }
	return p
}

// ExportMaxRowsUsing resolves the export row limit per request, e.g. from the
// tenant's plan. Return 0 to disable exporting.
func (p *Panel) ExportMaxRowsUsing(fn func(ctx *Context) int) *Panel {
	p.exportMaxRows = fn
	return p
}

// ResourceMeta is what an API client needs to know about a resource beyond
// its columns and filters.
type ResourceMeta struct {
	HasForm     bool             `json:"has_form"`
	SoftDeletes bool             `json:"soft_deletes"`
	Table       tables.TableMeta `json:"table"`
	Abilities   map[string]bool  `json:"abilities"`
	// BulkEdit lists the fields that can be set on many records at once.
	BulkEdit []string `json:"bulk_edit,omitempty"`
	// Board is the kanban board's field and columns (Resource.Kanban).
	Board map[string]any `json:"board,omitempty"`
	// AfterCreate is "edit" when a new record opens in its edit form
	// after it is created (EditAfterCreate) instead of closing the form,
	// and "view" when it opens in its view page (ViewAfterCreate).
	AfterCreate string `json:"after_create,omitempty"`
	// AfterImport is offered once an import is done (Resource.AfterImport).
	AfterImport *ImportFollowUp `json:"after_import,omitempty"`
	// ImportHelp is shown before a file is chosen (Resource.ImportHelp).
	ImportHelp string `json:"import_help,omitempty"`
	// RefreshesPanel makes clients load the panel's schema again after a
	// change here (Resource.RefreshesPanel).
	RefreshesPanel bool `json:"refreshes_panel,omitempty"`
}

// ImportFollowUp is a button in the import's result that opens a page.
type ImportFollowUp struct {
	Label string `json:"label"`
	Page  string `json:"page"`
}

// DescribeForm returns the resource form as JSON nodes with dynamic options
// resolved for the request.
func (r *BaseResource[T]) DescribeForm(ctx *Context) []forms.Node {
	withSelf(ctx)
	if r.formBuilder == nil {
		return []forms.Node{}
	}
	return ctx.Panel().filterCreateOptions(ctx, forms.Describe(ctx.GoContext(), r.formBuilder(forms.New()).GetSchema()))
}

// FormField returns a field of the resource form by name.
func (r *BaseResource[T]) FormField(name string) forms.Component {
	if r.formBuilder == nil {
		return nil
	}
	return forms.FindField(r.formBuilder(forms.New()).GetSchema(), name)
}

// FormFieldFor is FormField for a request: fields hidden by a feature gate
// for ctx are not found, so their option search, uploads and create-option
// forms are refused too.
func (r *BaseResource[T]) FormFieldFor(ctx *Context, name string) forms.Component {
	if r.formBuilder == nil {
		return nil
	}
	withSelf(ctx) // gates and option searches may ask who is signed in
	return forms.FindFieldFor(ctx.GoContext(), r.formBuilder(forms.New()).GetSchema(), name)
}

// hasForm reports whether the resource has a form (ResourceMeta.HasForm).
func (r *BaseResource[T]) hasForm() bool { return r.formBuilder != nil }

// Meta describes the resource's actions and what the current user may do.
func (r *BaseResource[T]) Meta(ctx *Context) ResourceMeta {
	m := ResourceMeta{
		HasForm:     r.hasForm(),
		SoftDeletes: r.IsSoftDeletesEnabled(),
		Table:       tables.TableMeta{Actions: []tables.ActionDTO{}, BulkActions: []tables.ActionDTO{}, HeaderActions: []tables.ActionDTO{}},
		BulkEdit:    r.BulkEditFields(),
		Board:       r.boardMeta(ctx),
		AfterCreate: r.afterCreate,

		RefreshesPanel: r.refreshesPanel,
		Abilities: map[string]bool{
			"create":     r.onCreate != nil && (r.canCreate == nil || r.canCreate(ctx)),
			"delete_any": r.onDelete != nil && (r.canDeleteAny == nil || r.canDeleteAny(ctx)),
			"history":    r.historyAvailable(ctx),
		},
	}
	if r.tableBuilder != nil {
		tbl := r.table(ctx)
		if ctx != nil {
			withSelf(ctx)
			tbl.HeaderActions(headerActionsFor(ctx, tbl.GetHeaderActions())...)
		}
		m.Table = tbl.Meta()
		for _, a := range m.Table.HeaderActions {
			if a.Name == "import" {
				m.Abilities["import"] = m.Abilities["create"]
				m.ImportHelp = r.importHelp
				if r.afterImport != nil && ctx != nil && ctx.Panel().showsClientPage(ctx, r.afterImport.Page) {
					m.AfterImport = r.afterImport
				}
			}
		}
	}
	return m
}

// RecordAbilities loads a record and reports what the current user may do with it.
func (r *BaseResource[T]) RecordAbilities(ctx *Context, id string) (any, map[string]bool, error) {
	if r.onFind == nil {
		return nil, nil, ErrForbidden
	}
	record, err := r.onFind(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if r.canView != nil && !r.canView(ctx, record) {
		return nil, nil, ErrForbidden
	}
	return record, map[string]bool{
		"view":   true,
		"update": r.onUpdate != nil && (r.canEdit == nil || r.canEdit(ctx, record)),
		"delete": r.onDelete != nil && (r.canDelete == nil || r.canDelete(ctx, record)),
		// may_edit ignores whether the resource itself has an update handler:
		// it is the permission that governs changes to related rows.
		"may_edit": r.canEdit == nil || r.canEdit(ctx, record),
	}, nil
}

// decorateSchema adds the brand, brand colours and per-resource metadata to
// the panel schema payload.
func (p *Panel) decorateSchema(ctx *Context, schema map[string]any) {
	brand := p.ResolveBrand(ctx)
	schema["brand"] = brand
	schema["brand_name"] = brand.Name
	if theme, ok := schema["theme"].(map[string]any); ok {
		theme["colors"] = p.themeColors(brand)
		if brand.FontFamily != "" {
			theme["font_family"] = brand.FontFamily
		}
	}

	meta := make(map[string]ResourceMeta, len(p.resources))
	for _, res := range p.resources {
		if res.NavigationItem(ctx) == nil || !gateAllows(ctx, res) {
			continue
		}
		if d, ok := res.(interface {
			Meta(ctx *Context) ResourceMeta
		}); ok {
			meta[res.Slug()] = d.Meta(ctx)
		}
	}
	schema["resource_meta"] = meta
	if layout, nav := p.layoutPayload(ctx); nav != nil {
		schema["layout"], schema["storefront"] = layout, nav
	} else {
		schema["layout"] = layout
	}
	schema["client_pages"] = p.clientPages(ctx)
	if p.startPage != "" {
		schema["start_page"] = p.startPage
	}
	if p.currencyResolver != nil {
		schema["currency"] = p.currencyResolver(ctx)
	}

	maxRows := 5000
	if p.exportMaxRows != nil {
		maxRows = p.exportMaxRows(ctx)
	}
	schema["saved_views"] = p.viewStore != nil
	schema["tenancy"] = p.tenantConfig != nil && p.tenantConfig.Enabled
	schema["tenant"] = ctx.Tenant()
	schema["manage_roles"] = p.canManageRoles(ctx)
	if p.mcp != nil && p.mcp.as != nil && ctx.User() != nil && DelegationOf(ctx) == nil {
		// the Connect AI / Connected apps / AI requests screen (API at api/mcp)
		schema["ai_connector"] = map[string]any{"enabled": true, "path": "/mcp", "url": p.mcp.as.Audience(ctx.Request)}
	}
	schema["notifications"] = p.hasNotifications
	schema["topbar_meter"] = p.topbarMeter != nil
	if p.seasonalLook != nil {
		// present, also as null, when the panel can have one
		schema["season"] = p.season(ctx)
	}
	schema["background_jobs"] = p.jobs != nil
	schema["export"] = map[string]any{
		"enabled":      maxRows > 0,
		"max_rows":     maxRows,
		"max_per_page": p.GetMaxPerPage(),
		"formats":      []string{"csv", "xlsx"},
	}
}

// registerClientRoutes mounts the endpoints used by clients that render the
// panel themselves (the Flutter engine and other API clients).
func (p *Panel) registerClientRoutes(r *router.Router) {
	apiPrefix := p.path + "/api"
	preflight := func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		return c.NoContent(http.StatusNoContent)
	}

	// Public boot payload: everything needed to draw the login screen in the
	// right brand before the user is known. Contains no data.
	r.OPTIONS(apiPrefix+"/boot", preflight)
	r.GET(apiPrefix+"/boot", func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		ctx := NewContext(c, p)
		brand := p.ResolveBrand(ctx)
		layout, storefront := p.layoutPayload(ctx)
		return c.JSON(http.StatusOK, map[string]any{
			"layout":     layout,
			"storefront": storefront,
			"id":         p.id,
			"path":       p.path,
			"brand":      brand,
			"brand_name": brand.Name,
			"dark_mode":  p.darkMode,
			"theme": map[string]any{
				"font_family": brand.FontFamily,
				"font_url":    p.fontURL,
				"colors":      p.themeColors(brand),
			},
			"auth": map[string]any{
				"required":       p.requiresAuth,
				"login":          p.hasLogin,
				"registration":   p.hasRegistration && (p.registrationUsing == nil || p.registrationUsing(ctx)),
				"password_reset": p.hasPasswordReset,
				"accounts":       p.apiAccountsFeatures(ctx),
				"sign_in":        p.signInOptions(ctx),
			},
			"locale":            ctx.Locale(),
			"direction":         ctx.Direction(),
			"supported_locales": p.locales,
			"locale_labels":     p.GetLocaleLabels(),
			"translations":      p.GetTranslations(ctx.Locale()),
			"ui_translations":   p.GetUITranslations(ctx.Locale()),
			"version":           p.GetVersion(),
			"build_id":          p.GetBuildID(),
			"offline":           p.offline,
		})
	})

	p.registerEndpoints(r, preflight)
	p.registerPageRoutes(r, preflight)

	for _, res := range p.resources {
		res := res
		resPath := apiPrefix + "/resources/" + res.Slug()

		// GET .../form            -> create form: schema + defaults
		// GET .../form?id=<id>    -> edit form: schema + record + abilities
		r.OPTIONS(resPath+"/form", preflight)
		r.GET(resPath+"/form", func(c *gcontext.Context) error {
			p.setCorsHeaders(c)
			ctx, err := p.AuthorizeAccess(c)
			if err != nil {
				return err
			}
			describer, ok := res.(interface {
				DescribeForm(ctx *Context) []forms.Node
				Meta(ctx *Context) ResourceMeta
				RecordAbilities(ctx *Context, id string) (any, map[string]bool, error)
				FormFieldFor(ctx *Context, name string) forms.Component
			})
			if !ok {
				return c.JSON(http.StatusNotImplemented, map[string]string{"error": "Form not available"})
			}

			id := c.Query("id")
			if id == "" {
				if !describer.Meta(ctx).Abilities["create"] {
					return p.apiError(c, ErrForbidden)
				}
				nodes := describer.DescribeForm(ctx)
				state := linkFill(ctx, nodes)
				return c.JSON(http.StatusOK, map[string]any{
					"mode":          "create",
					"schema":        nodes,
					"state":         state,
					"option_labels": remoteLabels(ctx, describer.FormFieldFor, nodes, state),
					"abilities":     map[string]bool{"create": true},
				})
			}

			record, abilities, err := describer.RecordAbilities(ctx, id)
			if err != nil {
				return p.apiErrorStatus(c, err, http.StatusNotFound)
			}
			nodes := describer.DescribeForm(ctx)

			// Remote selects only carry the saved value: resolve its label so the
			// client can show it without another round trip.
			state := map[string]any{}
			if raw, err := json.Marshal(record); err == nil {
				_ = json.Unmarshal(raw, &state)
			}
			labels := remoteLabels(ctx, describer.FormFieldFor, nodes, state)

			out := map[string]any{
				"mode":          "edit",
				"schema":        nodes,
				"state":         record,
				"option_labels": labels,
				"abilities":     abilities,
			}
			if v, ok := res.(interface{ RecordVersion(record any) string }); ok {
				if ver := v.RecordVersion(record); ver != "" {
					out["version"] = ver
				}
			}
			if rf, ok := res.(interface {
				RecordFiles(ctx *Context, record any) map[string][]FileInfo
			}); ok {
				if files := rf.RecordFiles(ctx, record); len(files) > 0 {
					out["files"] = files
				}
			}
			return c.JSON(http.StatusOK, out)
		})

		p.registerRelationClientRoutes(r, res, resPath, preflight)
		p.registerUploadRoute(r, res, resPath, preflight)
		p.registerActionRoutes(r, res, resPath, preflight)
		p.registerCreateOptionRoutes(r, res, resPath, preflight)
		p.registerFieldActionRoute(r, res, resPath, preflight)

		// GET .../form/options?field=<name>&q=<text>&limit=<n>
		r.OPTIONS(resPath+"/form/options", preflight)
		r.GET(resPath+"/form/options", func(c *gcontext.Context) error {
			p.setCorsHeaders(c)
			ctx, err := p.AuthorizeAccess(c)
			if err != nil {
				return err
			}
			finder, ok := res.(interface {
				FormFieldFor(ctx *Context, name string) forms.Component
				Meta(ctx *Context) ResourceMeta
			})
			if !ok {
				return c.JSON(http.StatusNotImplemented, map[string]string{"error": "Form not available"})
			}
			// Options can expose other records' names: require the right to see the resource.
			if res.NavigationItem(ctx) == nil {
				return p.apiError(c, ErrForbidden)
			}
			sel, ok := finder.FormFieldFor(ctx, c.Query("field")).(*forms.SelectField)
			if !ok {
				return c.JSON(http.StatusNotFound, map[string]string{"error": "Unknown field"})
			}
			limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
			if limit <= 0 || limit > 100 {
				limit = 25
			}
			opts := sel.SearchOptions(ctx.GoContext(), c.Query("q"), limit)
			if opts == nil {
				opts = []forms.Option{}
			}
			return c.JSON(http.StatusOK, map[string]any{"options": opts})
		})
	}
}

// remoteLabels is the labels of the values that server-searched selects hold
// in a record's state: by field name, and for a select in the rows of a
// repeater or builder by "<field>:<value>".
func remoteLabels(ctx *Context, find func(*Context, string) forms.Component, nodes []forms.Node, state map[string]any) map[string]string {
	labels := map[string]string{}
	set := func(n forms.Node, v any, key string) {
		if v == nil || formatScalar(v) == "" {
			return
		}
		if _, done := labels[key]; done {
			return
		}
		if sel, ok := find(ctx, n.Name).(*forms.SelectField); ok {
			labels[key] = sel.OptionLabel(ctx.GoContext(), formatScalar(v))
		}
	}
	var walk func(ns []forms.Node, state map[string]any, inRow bool)
	walk = func(ns []forms.Node, state map[string]any, inRow bool) {
		for _, n := range ns {
			switch {
			case n.Kind == "field" && n.Remote:
				if v := state[n.Name]; inRow {
					set(n, v, n.Name+":"+formatScalar(v))
				} else {
					set(n, v, n.Name)
				}
			case n.Kind == "repeater":
				rows, _ := state[n.Name].([]any)
				for _, r := range rows {
					row, _ := r.(map[string]any)
					walk(n.Children, row, true)
					for _, b := range n.Blocks {
						if b.Name == row["type"] {
							walk(b.Children, row, true)
						}
					}
				}
			default:
				walk(n.Children, state, inRow)
			}
		}
	}
	walk(nodes, state, false)
	return labels
}

// authorizeRelation checks that the user may see (or, for writes, edit) the
// parent record before any of its related rows are read or changed.
// authorizeRelationTab is authorizeRelation for one relation manager: a
// manager whose feature gate is shut is not there (404).
func (p *Panel) authorizeRelationTab(ctx *Context, res ResourceInterface, rel RelationManager, parentID string, write bool) error {
	if !gateAllows(ctx, rel) {
		return errRelationGated
	}
	return p.authorizeRelation(ctx, res, parentID, write)
}

func (p *Panel) authorizeRelation(ctx *Context, res ResourceInterface, parentID string, write bool) error {
	if p.screenAccess != nil {
		ctx.Set(ctxScreenReadOnly, p.AccessTo(ctx, res.Slug()) < ScreenFull)
	}
	guard, ok := res.(interface {
		RecordAbilities(ctx *Context, id string) (any, map[string]bool, error)
	})
	if !ok {
		return nil
	}
	finder, hasFinder := res.(interface{ HasFinder() bool })
	if hasFinder && !finder.HasFinder() {
		return nil // the resource cannot load records, so there is nothing to check against
	}
	_, abilities, err := guard.RecordAbilities(ctx, parentID)
	if err != nil {
		return err
	}
	if write && !abilities["may_edit"] {
		return ErrForbidden
	}
	return nil
}

// HasFinder reports whether the resource can load a single record.
func (r *BaseResource[T]) HasFinder() bool { return r.onFind != nil }

type relationParentKey struct{}

// RelationParentID returns the id of the parent record while a relation
// manager's form or options are being resolved ("" otherwise). Option loaders
// use it to offer choices that depend on the parent.
func RelationParentID(ctx context.Context) string {
	id, _ := ctx.Value(relationParentKey{}).(string)
	return id
}

func withRelationParent(ctx *Context, parentID string) {
	if ctx.Request != nil {
		ctx.Request = ctx.Request.WithContext(context.WithValue(ctx.Request.Context(), relationParentKey{}, parentID))
	}
}

// relationFormer is implemented by relation managers that can describe their form.
type relationFormer interface {
	DescribeForm(ctx *Context) []forms.Node
	FormFieldFor(ctx *Context, name string) forms.Component
	HandleFind(ctx *Context, parentID, childID string) (any, error)
}

// registerRelationClientRoutes mounts the form endpoints of a resource's relation managers.
func (p *Panel) registerRelationClientRoutes(r *router.Router, res ResourceInterface, resPath string, preflight gcontext.HandlerFunc) {
	for _, rel := range res.GetRelations() {
		rel := rel
		former, ok := rel.(relationFormer)
		if !ok {
			continue
		}
		relPath := resPath + "/:id/relations/" + rel.Relationship()

		// GET .../relations/<rel>/form[?child_id=<id>]
		r.OPTIONS(relPath+"/form", preflight)
		r.GET(relPath+"/form", func(c *gcontext.Context) error {
			p.setCorsHeaders(c)
			ctx, err := p.AuthorizeAccess(c)
			if err != nil {
				return err
			}
			parentID := c.Param("id")
			childID := c.Query("child_id")
			if err := p.authorizeRelationTab(ctx, res, rel, parentID, childID == ""); err != nil {
				return p.apiErrorStatus(c, err, http.StatusNotFound)
			}
			withRelationParent(ctx, parentID)
			nodes := former.DescribeForm(ctx)
			abilities, _ := rel.GetAPISchema()["abilities"].(map[string]bool)
			if childID == "" {
				return c.JSON(http.StatusOK, map[string]any{
					"mode": "create", "schema": nodes, "state": map[string]any{}, "abilities": abilities,
				})
			}
			record, err := former.HandleFind(ctx, parentID, childID)
			if err != nil {
				return p.apiErrorStatus(c, err, http.StatusNotFound)
			}
			state := map[string]any{}
			if raw, err := json.Marshal(record); err == nil {
				_ = json.Unmarshal(raw, &state)
			}
			labels := remoteLabels(ctx, former.FormFieldFor, nodes, state)
			parentAbilities := map[string]bool{"may_edit": true}
			if guard, ok := res.(interface {
				RecordAbilities(ctx *Context, id string) (any, map[string]bool, error)
			}); ok {
				_, parentAbilities, _ = guard.RecordAbilities(ctx, parentID)
			}
			out := map[string]any{
				"mode": "edit", "schema": nodes, "state": record, "option_labels": labels,
				"abilities": map[string]bool{
					"view":   true,
					"update": abilities["update"] && parentAbilities["may_edit"],
					"delete": abilities["delete"] && parentAbilities["may_edit"],
				},
			}
			if v, ok := rel.(interface{ RecordVersion(record any) string }); ok {
				if ver := v.RecordVersion(record); ver != "" {
					out["version"] = ver
				}
			}
			if rf, ok := rel.(interface {
				RecordFiles(ctx *Context, record any) map[string][]FileInfo
			}); ok {
				if files := rf.RecordFiles(ctx, record); len(files) > 0 {
					out["files"] = files
				}
			}
			return c.JSON(http.StatusOK, out)
		})

		// POST .../relations/<rel>/uploads?field=<name> (multipart "file"):
		// files of the relation form, staged until the related record is saved.
		r.OPTIONS(relPath+"/uploads", preflight)
		r.POST(relPath+"/uploads", middleware.MaxBodySize(maxUploadBytes+1<<20), func(c *gcontext.Context) error {
			p.setCorsHeaders(c)
			ctx, err := p.AuthorizeAccess(c)
			if err != nil {
				return err
			}
			if err := p.authorizeRelationTab(ctx, res, rel, c.Param("id"), false); err != nil {
				return p.apiErrorStatus(c, err, http.StatusNotFound)
			}
			withRelationParent(ctx, c.Param("id"))
			field, ok := former.FormFieldFor(ctx, c.Query("field")).(*forms.FileUploadField)
			if !ok {
				return c.JSON(http.StatusNotFound, map[string]string{"error": "Unknown file field"})
			}
			return p.serveUpload(c, ctx, field, res.Slug(), relationUploadScope(res.Slug(), rel.Relationship()))
		})

		// GET .../relations/<rel>/form/options?field=&q=
		r.OPTIONS(relPath+"/form/options", preflight)
		r.GET(relPath+"/form/options", func(c *gcontext.Context) error {
			p.setCorsHeaders(c)
			ctx, err := p.AuthorizeAccess(c)
			if err != nil {
				return err
			}
			if err := p.authorizeRelationTab(ctx, res, rel, c.Param("id"), false); err != nil {
				return p.apiErrorStatus(c, err, http.StatusNotFound)
			}
			withRelationParent(ctx, c.Param("id"))
			sel, ok := former.FormFieldFor(ctx, c.Query("field")).(*forms.SelectField)
			if !ok {
				return c.JSON(http.StatusNotFound, map[string]string{"error": "Unknown field"})
			}
			limit, _ := strconv.Atoi(c.DefaultQuery("limit", "25"))
			if limit <= 0 || limit > 100 {
				limit = 25
			}
			opts := sel.SearchOptions(ctx.GoContext(), c.Query("q"), limit)
			if opts == nil {
				opts = []forms.Option{}
			}
			return c.JSON(http.StatusOK, map[string]any{"options": opts})
		})
	}
}

func formatScalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// Layouts a client can draw a panel in.
const (
	// LayoutAdmin is the default: sidebar navigation and a top bar.
	LayoutAdmin = "admin"
	// LayoutStorefront draws the panel like a shop: a header with the logo,
	// search, cart and account, the site's own links, bottom navigation on
	// phones and a footer. For customer panels next to a storefront.
	LayoutStorefront = "storefront"
)

// NavLink is a link to a page outside the panel (or inside it).
type NavLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
	Icon  string `json:"icon,omitempty"`
}

// StorefrontNav is what the storefront layout shows around the panel.
// URLs are usually on the sibling site ("/shop/cart").
type StorefrontNav struct {
	HomeURL   string `json:"home_url,omitempty"`
	SearchURL string `json:"search_url,omitempty"` // the query goes in ?q=
	CartURL   string `json:"cart_url,omitempty"`
	CartCount int    `json:"cart_count,omitempty"`
	// Links are the header links (categories, collections).
	Links []NavLink `json:"links,omitempty"`
	// FooterLinks and FooterText fill the footer (policies, contact).
	FooterLinks []NavLink `json:"footer_links,omitempty"`
	FooterText  string    `json:"footer_text,omitempty"`
	// Announcement is a line above the header ("Free delivery over …").
	Announcement string `json:"announcement,omitempty"`
}

// Layout sets how clients draw the panel: LayoutAdmin (default) or
// LayoutStorefront.
func (p *Panel) Layout(name string) *Panel {
	p.layout = name
	return p
}

// StorefrontUsing supplies the storefront layout's links per request (the
// signed-in user's cart count, the shop's categories).
func (p *Panel) StorefrontUsing(fn func(ctx *Context) *StorefrontNav) *Panel {
	p.storefrontNav = fn
	return p
}

func (p *Panel) layoutPayload(ctx *Context) (string, *StorefrontNav) {
	if p.layout != LayoutStorefront {
		return LayoutAdmin, nil
	}
	nav := &StorefrontNav{}
	if p.storefrontNav != nil {
		if n := p.storefrontNav(ctx); n != nil {
			nav = n
		}
	}
	return LayoutStorefront, nav
}
