package panelthemes

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/paneltheme"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	SlugThemes    = "panel-themes"
	SlugCustomers = "customer-themes"
)

// The actions of the screens, for MCPActions: a theme's and a customer's.
var (
	ThemeActions    = []string{"use", "use_for_customers", "customers_follow", "copy"}
	CustomerActions = []string{"choose"}
	// HiddenFields are fields of the themes screen an AI app has no use for:
	// the picture and the box for the built-in AI (MCPHidden).
	HiddenFields = []string{"preview", "wishes"}
)

// Config configures the screens. Themes and Account are required.
type Config struct {
	Themes *Themes
	// Account is the account the signed-in user belongs to ("": none).
	Account func(ctx *filament.Context) string
	// CanView decides who sees the screens, CanManage who changes things
	// (nil: everyone with an account).
	CanView, CanManage func(ctx *filament.Context) bool

	// Inherited is how the panel looks without a theme of its own: its
	// brand's colours or the theme somebody above chose. Drawn on the
	// Standard card. Optional.
	Inherited func(ctx *filament.Context) paneltheme.Theme

	// Write makes a theme with AI for an account, usually paneltheme.Write
	// with a metered provider. nil: no AI button.
	Write func(ctx *filament.Context, account string, b paneltheme.Brief) (paneltheme.Idea, error)
	// CanWrite decides who sees the AI button (nil: whoever may change).
	CanWrite func(ctx *filament.Context) bool
	// Brand is what the AI should know about the account: its name and
	// colours. New themes start with these colours. Optional.
	Brand func(ctx *filament.Context) paneltheme.Brief

	// Customers are the accounts below the signed-in one. nil: none.
	Customers *Customers

	// Changed is called after a change that can alter a panel's look, to
	// drop cached brands.
	Changed func()

	// Group is the menu group ("Settings" when empty).
	Group string
}

// Customer is an account whose look the signed-in account may choose.
type Customer struct {
	ID   string
	Name string
}

// Customers finds the accounts below the signed-in one.
type Customers struct {
	// One and Many name them: "Customer", "Customers" (the default).
	One, Many string
	// List pages through them, by name.
	List func(ctx *filament.Context, search string, page, perPage int) ([]Customer, int, error)
	// Find returns one. It must refuse an account that is not below the
	// signed-in one: IDs come from the client.
	Find func(ctx *filament.Context, id string) (Customer, error)
}

// Screens is the screens of one Config.
type Screens struct{ cfg Config }

// NewScreens checks the configuration.
func NewScreens(cfg Config) (*Screens, error) {
	if cfg.Themes == nil || cfg.Account == nil {
		return nil, errors.New("panelthemes: Config.Themes and Config.Account are required")
	}
	if c := cfg.Customers; c != nil {
		if c.List == nil || c.Find == nil {
			return nil, errors.New("panelthemes: Customers needs List and Find")
		}
		names := *c
		names.One, names.Many = cmp.Or(c.One, "Customer"), cmp.Or(c.Many, "Customers")
		cfg.Customers = &names
	}
	cfg.Group = cmp.Or(cfg.Group, "Settings")
	return &Screens{cfg}, nil
}

func (s *Screens) account(ctx *filament.Context) string {
	if ctx == nil {
		return ""
	}
	return s.cfg.Account(ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool {
	return s.account(ctx) != "" && (s.cfg.CanView == nil || s.cfg.CanView(ctx))
}

func (s *Screens) manages(ctx *filament.Context) bool {
	return s.sees(ctx) && (s.cfg.CanManage == nil || s.cfg.CanManage(ctx))
}

func (s *Screens) writes(ctx *filament.Context) bool {
	return s.cfg.Write != nil && s.manages(ctx) && (s.cfg.CanWrite == nil || s.cfg.CanWrite(ctx))
}

func (s *Screens) changed() {
	if s.cfg.Changed != nil {
		s.cfg.Changed()
	}
}

func (s *Screens) brand(ctx *filament.Context) paneltheme.Brief {
	if ctx == nil || s.cfg.Brand == nil {
		return paneltheme.Brief{}
	}
	return s.cfg.Brand(ctx)
}

// Kinds of themes on the screen.
const (
	KindStandard = "standard"
	KindReady    = "ready"
	KindOwn      = "own"
)

// ThemeRow is a theme on the screen. The fields of Theme are its own.
type ThemeRow struct {
	ID      string `json:"id"`
	Preview string `json:"preview"` // a picture, as a data URI
	Name    string `json:"name"`
	About   string `json:"about"`
	Status  string `json:"status"`
	Kind    string `json:"kind"`
	paneltheme.Theme

	used, forCustomers, customersChosen bool
}

func (s *Screens) row(ctx *filament.Context, n Named, about, kind string, choices map[string]string) *ThemeRow {
	account := s.account(ctx)
	r := &ThemeRow{ID: n.Key, Name: n.Name, About: about, Kind: kind, Theme: n.Theme}
	look := n.Theme
	if kind == KindStandard {
		r.used = choices[account] == ""
		if s.cfg.Inherited != nil {
			look = s.cfg.Inherited(ctx)
		}
	} else {
		r.used = choices[account] == n.Key
	}
	if s.cfg.Customers != nil {
		r.forCustomers, r.customersChosen = choices[Everyone] == n.Key, choices[Everyone] != ""
	}
	var status []string
	if r.used {
		status = append(status, "In use")
	}
	if r.forCustomers {
		status = append(status, "For "+strings.ToLower(s.cfg.Customers.Many))
	}
	r.Status = strings.Join(status, " · ")
	brand := s.brand(ctx)
	if png, err := look.Picture(480, 360, paneltheme.Theme{Primary: brand.Primary, Accent: brand.Accent}); err == nil {
		r.Preview = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	return r
}

func (s *Screens) standard(ctx *filament.Context, choices map[string]string) *ThemeRow {
	return s.row(ctx, Named{Key: Standard, Name: "Standard"}, "The look without a theme of your own", KindStandard, choices)
}

// rows are the themes the account can use: the standard look, its own ones,
// then the ready-made ones.
func (s *Screens) rows(ctx *filament.Context, search string) ([]*ThemeRow, error) {
	account := s.account(ctx)
	choices, err := s.cfg.Themes.store.Choices(ctx.GoContext(), account)
	if err != nil {
		return nil, err
	}
	saved, err := s.cfg.Themes.store.List(ctx.GoContext(), account)
	if err != nil {
		return nil, err
	}
	search = strings.ToLower(strings.TrimSpace(search))
	matches := func(texts ...string) bool {
		return strings.Contains(strings.ToLower(strings.Join(texts, " ")), search)
	}
	var out []*ThemeRow
	if matches("Standard") {
		out = append(out, s.standard(ctx, choices))
	}
	for _, t := range saved {
		if matches(t.Name) {
			out = append(out, s.row(ctx, Named{t.ID, t.Name, t.Theme}, "Made by you", KindOwn, choices))
		}
	}
	for _, p := range paneltheme.Presets() {
		if matches(p.Name, p.Description) {
			out = append(out, s.row(ctx, Named{p.Key, p.Name, p.Theme}, p.Description, KindReady, choices))
		}
	}
	return out, nil
}

func (s *Screens) find(ctx *filament.Context, id string) (*ThemeRow, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	account := s.account(ctx)
	n, err := s.cfg.Themes.Find(ctx.GoContext(), account, id)
	if err != nil {
		return nil, err
	}
	choices, err := s.cfg.Themes.store.Choices(ctx.GoContext(), account)
	if err != nil {
		return nil, err
	}
	if id == Standard {
		return s.standard(ctx, choices), nil
	}
	if p, ok := paneltheme.Find(id); ok {
		return s.row(ctx, n, p.Description, KindReady, choices), nil
	}
	return s.row(ctx, n, "Made by you", KindOwn, choices), nil
}

// Themes is the screen to pick, change and create the panel's theme. Add
// .MCP(…) to let AI apps use it, with ThemeActions and HiddenFields.
func (s *Screens) Themes() *filament.BaseResource[*ThemeRow] {
	res := filament.NewResource[*ThemeRow](SlugThemes)
	res.ModelName("Theme").PluralModelName("Themes").
		NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-swatch").
		RecordID(func(r *ThemeRow) string { return r.ID }).
		RefreshesPanel().ContentGrid(240).PerPage(100)
	own := func(ctx *filament.Context, r *ThemeRow) bool { return r != nil && r.Kind == KindOwn && s.manages(ctx) }
	res.CanViewAny(s.sees).
		CanView(func(ctx *filament.Context, _ *ThemeRow) bool { return s.sees(ctx) }).
		CanCreate(s.manages).CanEdit(own).CanDelete(own).
		CanDeleteAny(func(*filament.Context) bool { return false })

	res.Table(func(t *tables.Table[*ThemeRow]) *tables.Table[*ThemeRow] {
		text := func(name, label string, v func(*ThemeRow) string) tables.ColumnRenderer[*ThemeRow] {
			return tables.TextColumn[*ThemeRow](name).Label(label).Value(func(r *ThemeRow) any { return v(r) })
		}
		return t.Columns(
			tables.ImageColumn[*ThemeRow]("preview").Label("Preview"),
			text("name", "Name", func(r *ThemeRow) string { return r.Name }),
			text("about", "About", func(r *ThemeRow) string { return r.About }),
			tables.BadgeColumn[*ThemeRow]("status").Label("Status").
				Colors(map[string]string{"In use": "success"}).
				Value(func(r *ThemeRow) any { return r.Status }),
		).Actions(s.themeActions()...)
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]*ThemeRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		rows, err := s.rows(ctx, search)
		if err != nil {
			return nil, 0, err
		}
		total := len(rows)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			rows = rows[from:min(from+perPage, total)]
		}
		return rows, total, nil
	})
	res.OnFind(s.find)
	res.Form(s.form)
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		t, err := s.save(ctx, "", data)
		if err != nil {
			return err
		}
		filament.SetCreatedID(ctx, t.ID)
		if on, _ := data["use_now"].(bool); on {
			err = s.cfg.Themes.Use(ctx.GoContext(), t.Owner, t.ID)
		}
		s.changed()
		return err
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		_, err := s.save(ctx, id, data)
		s.changed()
		return err
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		return s.cfg.Themes.Delete(ctx.GoContext(), s.account(ctx), id)
	})
	return res
}

func (s *Screens) themeActions() []*tables.TableAction[*ThemeRow] {
	// every action checks the right again: it can be called without the button
	manages := func(ctx context.Context, _ *ThemeRow) bool { return s.manages(filament.FromContext(ctx)) }
	run := func(name string, fn func(ctx *filament.Context, r *ThemeRow) error) *tables.TableAction[*ThemeRow] {
		return tables.Action[*ThemeRow](name).Authorize(manages).
			Handle(func(ctx context.Context, r *ThemeRow, _ map[string]any) error {
				fctx := filament.FromContext(ctx)
				if fctx == nil || r == nil {
					return filament.ErrForbidden
				}
				err := fn(fctx, r)
				s.changed()
				return err
			})
	}
	actions := []*tables.TableAction[*ThemeRow]{
		run("use", func(ctx *filament.Context, r *ThemeRow) error {
			if err := s.cfg.Themes.Use(ctx.GoContext(), s.account(ctx), r.ID); err != nil {
				return err
			}
			return filament.ActionNotice("Your panel now uses " + r.Name)
		}).Label("Use").Icon("check").Visible(func(r *ThemeRow) bool { return !r.used }),
	}
	if c := s.cfg.Customers; c != nil {
		many := strings.ToLower(c.Many)
		actions = append(actions,
			run("use_for_customers", func(ctx *filament.Context, r *ThemeRow) error {
				if err := s.cfg.Themes.UseFor(ctx.GoContext(), s.account(ctx), Everyone, r.ID); err != nil {
					return err
				}
				return filament.ActionNotice("Your " + many + " now get " + r.Name + ", unless one has a theme of its own")
			}).Label("Use for "+many).Icon("users").Visible(func(r *ThemeRow) bool { return !r.forCustomers }),
			run("customers_follow", func(ctx *filament.Context, _ *ThemeRow) error {
				return s.cfg.Themes.UseFor(ctx.GoContext(), s.account(ctx), Everyone, "")
			}).Label("Same as mine for "+many).Icon("arrow-uturn-left").
				SuccessMessage("Your "+many+" now get the same theme as you").
				Visible(func(r *ThemeRow) bool { return r.forCustomers && r.customersChosen }))
	}
	return append(actions, run("copy", func(ctx *filament.Context, r *ThemeRow) error {
		name := []rune("My " + strings.TrimPrefix(r.Name, "My "))
		t, err := s.cfg.Themes.Save(ctx.GoContext(), Saved{Owner: s.account(ctx), Name: string(name[:min(len(name), 60)]), Theme: r.Theme})
		if err != nil {
			return err
		}
		return filament.ActionNotice(fmt.Sprintf("Copied as %q. Open it to change it", t.Name))
	}).Label("Copy to change").Icon("document-duplicate").Visible(func(r *ThemeRow) bool { return r.Kind != KindStandard }))
}

// colourFields are the form's colours by section, with their labels.
var colourFields = []struct {
	heading, about string
	closed         bool
	fields         [][2]string
}{
	{"Main colours", "Buttons and links use the main colour", false,
		[][2]string{{"primary", "Main colour"}, {"accent", "Second colour"}, {"neutral", "Tint of the greys"}}},
	{"Page", "The page and the cards on it, by day", false,
		[][2]string{{"background", "Page"}, {"surface", "Cards"}, {"text", "Text"}}},
	{"Side menu and top bar", "Leave empty to match the cards", false,
		[][2]string{{"sidebar", "Side menu"}, {"sidebar_text", "Side menu text"}, {"topbar", "Top bar"}, {"topbar_text", "Top bar text"}}},
	{"Dark mode", "The same at night", true,
		[][2]string{{"dark_background", "Page"}, {"dark_surface", "Cards"}, {"dark_text", "Text"}, {"dark_sidebar", "Side menu"}, {"dark_sidebar_text", "Side menu text"}}},
}

func options(values ...string) []forms.Option {
	out := make([]forms.Option, len(values)/2)
	for i := range out {
		out[i] = forms.Option{Value: values[2*i], Label: values[2*i+1]}
	}
	return out
}

func (s *Screens) form(f *forms.Form) *forms.Form {
	useNow := forms.Toggle("use_now").Label("Use it for my panel now").Default(true)
	useNow.HiddenOnEdit()
	schema := []forms.Component{
		forms.Section("Create with AI").Description("Say how it should look. The AI fills in everything below, and you can still change it.").
			RequiresFeature(func(ctx context.Context) bool { return s.writes(filament.FromContext(ctx)) }).Schema(
			forms.Textarea("wishes").Label("How should it look?").Rows(3).
				Placeholder("Calm green for a tea shop, dark side menu, soft corners").
				Actions(forms.FieldAction{Name: "write", Label: "Create with AI", Icon: "sparkles", Run: s.write}),
		),
		forms.Section("Theme").Columns(2).Schema(
			forms.TextInput("name").Label("Name").Required().MaxLength(60), useNow),
	}
	for _, sec := range colourFields {
		section := forms.Section(sec.heading).Description(sec.about).Columns(3).Collapsible(sec.closed)
		var fields []forms.Component
		for _, c := range sec.fields {
			field := forms.ColorPicker(c[0]).Label(c[1])
			if c[0] == "primary" || c[0] == "accent" {
				field.DefaultUsing(func(ctx context.Context) any {
					b := s.brand(filament.FromContext(ctx))
					if c[0] == "primary" {
						return cmp.Or(b.Primary, "#4F46E5")
					}
					return b.Accent
				})
			}
			fields = append(fields, field)
		}
		schema = append(schema, section.Schema(fields...))
	}
	var fonts []string
	for _, font := range paneltheme.Fonts {
		fonts = append(fonts, font.Name, font.Name+": "+strings.ToLower(font.About))
	}
	mode := forms.Select("mode").Label("Light or dark").OptionList(options("light", "Always light", "dark", "Always dark")...)
	mode.HelperText("Leave empty to let each person choose")
	return f.Schema(append(schema, forms.Section("Text and shapes").Columns(3).Schema(
		forms.Select("font").Label("Font").OptionList(options(fonts...)...),
		forms.Select("heading_font").Label("Font of titles").OptionList(options(fonts...)...),
		forms.TextInput("radius").Label("Round corners").Numeric().Suffix("px").
			HelperText(fmt.Sprintf("0 is square, %d is very round", paneltheme.MaxRadius)),
		forms.Select("button_shape").Label("Buttons").OptionList(options("rounded", "Same corners", "pill", "Fully round", "square", "Square")...),
		forms.Select("density").Label("Spacing").OptionList(options("comfortable", "Comfortable", "compact", "Compact")...),
		mode,
	))...)
}

// themeFields are pointers to the text fields of t by name.
func themeFields(t *paneltheme.Theme) map[string]*string {
	return map[string]*string{
		"primary": &t.Primary, "accent": &t.Accent, "neutral": &t.Neutral,
		"background": &t.Background, "surface": &t.Surface, "text": &t.Text,
		"sidebar": &t.Sidebar, "sidebar_text": &t.SidebarText, "topbar": &t.Topbar, "topbar_text": &t.TopbarText,
		"dark_background": &t.DarkBackground, "dark_surface": &t.DarkSurface, "dark_text": &t.DarkText,
		"dark_sidebar": &t.DarkSidebar, "dark_sidebar_text": &t.DarkSidebarText,
		"font": &t.Font, "heading_font": &t.HeadingFont,
		"button_shape": &t.ButtonShape, "density": &t.Density, "mode": &t.Mode,
	}
}

func text(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// save stores the form as the theme id, or as a new one. Fields that are not
// in data keep their value.
func (s *Screens) save(ctx *filament.Context, id string, data map[string]any) (Saved, error) {
	t := Saved{Owner: s.account(ctx)}
	if id != "" {
		var err error
		if t, err = s.cfg.Themes.store.Find(ctx.GoContext(), t.Owner, id); err != nil {
			return t, err
		}
	}
	if v, ok := data["name"]; ok {
		t.Name = text(v)
	}
	for name, field := range themeFields(&t.Theme) {
		if v, ok := data[name]; ok {
			*field = text(v)
		}
	}
	if v, ok := data["radius"]; ok {
		t.Theme.Radius = nil
		if n := text(v); n != "" {
			px, err := strconv.ParseFloat(n, 64)
			if err != nil {
				return t, &forms.ValidationError{Errors: map[string]string{"radius": "Give a number of pixels"}}
			}
			t.Theme.Radius = paneltheme.Int(int(px))
		}
	}
	t, err := s.cfg.Themes.Save(ctx.GoContext(), t)
	var bad *paneltheme.FieldError
	if errors.As(err, &bad) {
		return t, &forms.ValidationError{Errors: map[string]string{bad.Field: bad.Problem}}
	}
	return t, err
}

// write is the Create with AI button.
func (s *Screens) write(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
	fctx := filament.FromContext(ctx)
	if !s.writes(fctx) {
		return forms.FieldActionResult{}, filament.ErrForbidden
	}
	brief := s.brand(fctx)
	brief.Wishes = in.Text("wishes")
	idea, err := s.cfg.Write(fctx, s.account(fctx), brief)
	switch {
	case errors.Is(err, paneltheme.ErrNoBrief):
		return forms.FieldActionResult{}, &problem{http.StatusUnprocessableEntity, "Say how it should look first"}
	case errors.Is(err, paneltheme.ErrDeclined), errors.Is(err, paneltheme.ErrNoTheme):
		return forms.FieldActionResult{}, &problem{http.StatusUnprocessableEntity, "The AI made no theme from this. Try other words"}
	case err != nil:
		return forms.FieldActionResult{}, err
	}
	// every field, so nothing of the theme before stays
	set := map[string]any{"name": idea.Name, "radius": ""}
	for name, field := range themeFields(&idea.Theme) {
		set[name] = *field
	}
	if idea.Theme.Radius != nil {
		set["radius"] = strconv.Itoa(*idea.Theme.Radius)
	}
	return forms.FieldActionResult{Set: set, Message: "Here is " + idea.Name + ". Save to keep it."}, nil
}

// CustomerRow is an account below the signed-in one with its theme.
type CustomerRow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Theme string `json:"theme"`
	Note  string `json:"note"`
}

const follows = "same"

func (s *Screens) customer(ctx *filament.Context, c Customer, choices map[string]string, all string) (*CustomerRow, error) {
	r := &CustomerRow{ID: c.ID, Name: c.Name, Theme: all}
	if key := choices[c.ID]; key != "" {
		n, err := s.cfg.Themes.Find(ctx.GoContext(), s.account(ctx), key)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		if err == nil {
			r.Theme = n.Name
		}
	}
	own, err := s.cfg.Themes.store.Choice(ctx.GoContext(), c.ID, c.ID)
	if err != nil {
		return nil, err
	}
	if own != "" {
		r.Note = "Has a theme of its own"
	}
	return r, nil
}

// all says what accounts below get that nothing was chosen for.
func (s *Screens) all(ctx *filament.Context, choices map[string]string) string {
	if key := choices[Everyone]; key != "" {
		if n, err := s.cfg.Themes.Find(ctx.GoContext(), s.account(ctx), key); err == nil {
			return "Same as all (" + n.Name + ")"
		}
	}
	return "Same as yours"
}

// CustomerThemes is the screen to choose a theme for single accounts below
// the signed-in one. It needs Config.Customers. Add .MCP(…) to let AI apps
// use it, with CustomerActions.
func (s *Screens) CustomerThemes() *filament.BaseResource[*CustomerRow] {
	c := s.cfg.Customers
	if c == nil {
		panic("panelthemes: CustomerThemes needs Config.Customers")
	}
	never := func(*filament.Context, *CustomerRow) bool { return false }
	res := filament.NewResource[*CustomerRow](SlugCustomers)
	res.ModelName(c.One + " theme").PluralModelName(c.One + " themes").
		NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-paint-brush").
		RecordID(func(r *CustomerRow) string { return r.ID }).
		CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *CustomerRow) bool { return s.sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).CanEdit(never).CanDelete(never).
		CanDeleteAny(func(*filament.Context) bool { return false })
	res.Table(func(t *tables.Table[*CustomerRow]) *tables.Table[*CustomerRow] {
		return t.Columns(
			tables.TextColumn[*CustomerRow]("name").Label(c.One).Weight("bold").Searchable().Value(func(r *CustomerRow) any { return r.Name }),
			tables.TextColumn[*CustomerRow]("theme").Label("Theme from you").Value(func(r *CustomerRow) any { return r.Theme }),
			tables.TextColumn[*CustomerRow]("note").Label("Note").Value(func(r *CustomerRow) any { return r.Note }),
		).Actions(tables.Action[*CustomerRow]("choose").Label("Choose theme").Icon("swatch").
			Form(func(f *forms.Form) *forms.Form {
				pick := forms.Select("theme").Label("Theme").Required().OptionsUsing(s.themeOptions)
				pick.HelperText("A theme they choose themselves comes before this one")
				return f.Schema(pick)
			}).
			Authorize(func(ctx context.Context, _ *CustomerRow) bool { return s.manages(filament.FromContext(ctx)) }).
			Handle(func(ctx context.Context, r *CustomerRow, data map[string]any) error {
				fctx := filament.FromContext(ctx)
				if fctx == nil || r == nil {
					return filament.ErrForbidden
				}
				key := text(data["theme"])
				if key == follows {
					key = ""
				}
				if err := s.cfg.Themes.UseFor(ctx, s.account(fctx), r.ID, key); err != nil {
					return err
				}
				s.changed()
				return nil
			}).SuccessMessage("Theme chosen"))
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]*CustomerRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		list, total, err := c.List(ctx, strings.TrimSpace(search), max(page, 1), perPage)
		if err != nil {
			return nil, 0, err
		}
		choices, err := s.cfg.Themes.store.Choices(ctx.GoContext(), s.account(ctx))
		if err != nil {
			return nil, 0, err
		}
		all := s.all(ctx, choices)
		rows := make([]*CustomerRow, len(list))
		for i, one := range list {
			if rows[i], err = s.customer(ctx, one, choices, all); err != nil {
				return nil, 0, err
			}
		}
		return rows, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*CustomerRow, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		one, err := c.Find(ctx, id)
		if err != nil {
			return nil, err
		}
		choices, err := s.cfg.Themes.store.Choices(ctx.GoContext(), s.account(ctx))
		if err != nil {
			return nil, err
		}
		return s.customer(ctx, one, choices, s.all(ctx, choices))
	})
	return res
}

func (s *Screens) themeOptions(ctx context.Context) []forms.Option {
	fctx := filament.FromContext(ctx)
	out := options(follows, "Same as all", Standard, "Standard")
	if !s.sees(fctx) {
		return out
	}
	saved, err := s.cfg.Themes.store.List(ctx, s.account(fctx))
	if err != nil {
		return out
	}
	for _, t := range saved {
		out = append(out, forms.Option{Value: t.ID, Label: t.Name, Description: "Made by you"})
	}
	for _, p := range paneltheme.Presets() {
		out = append(out, forms.Option{Value: p.Key, Label: p.Name, Description: p.Description})
	}
	return slices.Clip(out)
}
