// Package campaigns is the screens of golaravel's pkg/campaigns: a link for
// each post, ad or leaflet with what it brought, and the owner's own page.
//
//	s, err := campaigns.New(campaigns.Config{Campaigns: c, Owner: tenantOf, Link: link, Results: results})
//	s.Screens(panel)
package campaigns

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/campaigns"
	"github.com/hmmdlthf/golaravel/pkg/landing"
	"github.com/hmmdlthf/golaravel/pkg/payment"
	"github.com/hmmdlthf/golaravel/pkg/qrcode"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slugs of the screens.
const (
	Slug     = "campaigns"
	SlugPage = "my-page"
	SlugOwn  = "my-own-pages"
	// SlugReview is the screen of the people who run the app (Review).
	SlugReview = "own-pages"
)

// Config configures the screens. Campaigns, Owner and Link are required.
type Config struct {
	Campaigns *campaigns.Campaigns
	// Owner is whose campaigns the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees them, CanEdit who changes them. nil: everyone
	// with an Owner.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Link is the full address of a campaign's page. code is "" for the
	// owner's page without a campaign.
	Link func(ctx *filament.Context, code string) (string, error)
	// Topics are what a page can be about. nil: it isn't asked.
	Topics func(ctx *filament.Context) ([]Topic, error)
	// Results is what came of the campaigns, by their ID, and of the page
	// itself (campaigns.PageID), besides how often they were opened.
	Results func(ctx *filament.Context) (map[string]Result, error)
	// Currency is what the cost is typed in ("": it isn't asked).
	Currency func(ctx *filament.Context) string
	// OnNew runs before a new campaign is kept, such as to set its Ref.
	OnNew func(ctx *filament.Context, c *campaigns.Campaign) error
	// Hint is shown over the page's settings.
	Hint string

	// Themes are the looks to choose from (landing.Themes). nil: it isn't
	// asked. ThemePicture is the address of a picture of one.
	Themes       func(ctx *filament.Context) []landing.Theme
	ThemePicture func(ctx *filament.Context, id string) string
	// Languages are those the form of the page can be in. nil: it isn't
	// asked.
	Languages []forms.Option
	// PhotoDisk is where photos for the page are kept, PhotoDirectory the
	// folder on it. "": there are none.
	PhotoDisk, PhotoDirectory string
	// Front is the owner's own website that may show the page at its front
	// ("": none), such as "www.example.com". Optional.
	Front func(ctx *filament.Context) string
	// FrontHint says what else changes then, such as where to sign in.
	FrontHint string
	// Look is an address where only the owner can look at a page before
	// others can: one of its own pages by ID, or campaigns.PageID for the
	// ready-made one. Optional without Own.
	Look func(ctx *filament.Context, id string) (string, error)
	// Own adds pages made with the owner's own AI. Optional.
	Own *OwnConfig
	// Location is where the times of own pages are told. nil: UTC.
	Location *time.Location

	// Group and Sort are how the panel shows them.
	Group string
	Sort  int
}

// Topic is something a page can be about. ID is kept with the campaigns.
type Topic struct{ ID, Name string }

// Result is what came of a campaign.
type Result struct {
	// Leads left their details, Customers bought.
	Leads, Customers int
}

// Places are where campaigns are shown, for the form.
var Places = []string{"Facebook", "Instagram", "TikTok", "YouTube", "WhatsApp", "Google", "Leaflet or poster", "Event or visit", "Newspaper or radio", "Somewhere else"}

// Screens are the screens of one Config.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Campaigns == nil || cfg.Owner == nil || cfg.Link == nil {
		return nil, errors.New("campaigns: Campaigns, Owner and Link are required")
	}
	if cfg.Own != nil && (cfg.Own.Brief == nil || cfg.Look == nil) {
		return nil, errors.New("campaigns: Own needs Own.Brief and Look")
	}
	return &Screens{cfg}, nil
}

// Row is a campaign on the screen.
type Row struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Where     string  `json:"where"`
	Topic     string  `json:"topic"`
	About     string  `json:"about"`
	Link      string  `json:"link"`
	QR        string  `json:"qr"`
	State     string  `json:"state"`
	Opened    int     `json:"opened"`
	Leads     int     `json:"leads"`
	Customers int     `json:"customers"`
	Cost      float64 `json:"cost,omitempty"`
	Spent     string  `json:"spent"`
	Each      string  `json:"each"`
	Started   string  `json:"started"`
}

func (s *Screens) owner(ctx *filament.Context) string {
	if ctx == nil || ctx.User() == nil {
		return ""
	}
	return s.cfg.Owner(ctx)
}

func (s *Screens) sees(ctx *filament.Context) bool {
	return s.owner(ctx) != "" && (s.cfg.CanSee == nil || s.cfg.CanSee(ctx))
}

func (s *Screens) edits(ctx *filament.Context) bool {
	return s.sees(ctx) && (s.cfg.CanEdit == nil || s.cfg.CanEdit(ctx))
}

// Topics are what the signed-in user's pages can be about.
func (s *Screens) Topics(ctx *filament.Context) ([]Topic, error) {
	if s.cfg.Topics == nil || !s.sees(ctx) {
		return nil, nil
	}
	return s.cfg.Topics(ctx)
}

func (s *Screens) topics(ctx *filament.Context) []Topic {
	if s.cfg.Topics == nil || ctx == nil || ctx.User() == nil {
		return nil
	}
	list, _ := s.cfg.Topics(ctx)
	return list
}

func about(list []Topic, id string) string {
	for _, t := range list {
		if t.ID == id {
			return t.Name
		}
	}
	return ""
}

// numbers are how often each was opened, and what came of it.
func (s *Screens) numbers(ctx *filament.Context) (map[string]map[string]int, map[string]Result, error) {
	n, err := s.cfg.Campaigns.Counts(ctx.GoContext(), s.owner(ctx))
	if err != nil || s.cfg.Results == nil {
		return n, nil, err
	}
	r, err := s.cfg.Results(ctx)
	return n, r, err
}

// List are the campaigns of the signed-in user, running ones first.
func (s *Screens) List(ctx *filament.Context) ([]*Row, error) {
	if !s.sees(ctx) {
		return nil, nil
	}
	list, err := s.cfg.Campaigns.List(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	counts, results, err := s.numbers(ctx)
	if err != nil {
		return nil, err
	}
	topics := s.topics(ctx)
	out := make([]*Row, len(list))
	for i, c := range list {
		r := &Row{ID: c.ID, Name: c.Name, Where: c.Where, Topic: c.Topic, About: about(topics, c.Topic), State: "Running", Opened: counts[c.ID][campaigns.Opened],
			Leads: results[c.ID].Leads, Customers: results[c.ID].Customers, Started: c.CreatedAt.Format("2006-01-02")}
		if !c.Ended.IsZero() {
			r.State = "Ended"
		}
		if r.Link, err = s.cfg.Link(ctx, c.Code); err != nil {
			return nil, err
		}
		if c.Cost > 0 && c.Currency != "" {
			r.Cost = float64(c.Cost) / math.Pow10(payment.Exponent(c.Currency))
			r.Spent = payment.FormatMoney(c.Cost, c.Currency)
			if r.Leads > 0 {
				r.Each = payment.FormatMoney(c.Cost/int64(r.Leads), c.Currency)
			}
		}
		out[i] = r
	}
	return out, nil
}

func (s *Screens) row(ctx *filament.Context, id string) (*Row, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		if r.ID == id {
			r.QR, err = qrcode.PNGDataURI(r.Link, qrcode.Size(600))
			return r, err
		}
	}
	return nil, filament.ErrRecordNotFound
}

// Screens adds the screens to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) {
	p.Resources(s.campaigns(), s.page())
	if s.cfg.Own != nil {
		p.Resources(s.owns())
	}
}

func (s *Screens) campaigns() *filament.BaseResource[*Row] {
	res := filament.NewResource[*Row](Slug)
	edit := func(ctx *filament.Context, _ *Row) bool { return s.edits(ctx) }
	res.ModelName("Campaign").PluralModelName("Campaigns").NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-megaphone").
		NavigationSort(s.cfg.Sort).Pagination(50).
		RecordID(func(r *Row) string { return r.ID }).
		CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *Row) bool { return s.sees(ctx) }).
		CanCreate(s.edits).CanEdit(edit).CanDelete(edit).CanDeleteAny(func(*filament.Context) bool { return false })
	states := map[string]string{"Running": "success", "Ended": "gray"}
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		cols := []tables.ColumnRenderer[*Row]{
			tables.TextColumn[*Row]("name").Label("Campaign").Weight("bold").Searchable(),
			tables.TextColumn[*Row]("where").Label("Where").Toggleable().ToggledHiddenByDefault(),
			tables.TextColumn[*Row]("opened").Label("Opened"),
		}
		if s.cfg.Results != nil {
			cols = append(cols, tables.TextColumn[*Row]("leads").Label("Left their details"), tables.TextColumn[*Row]("customers").Label("Customers"))
		}
		if s.cfg.Currency != nil {
			cols = append(cols, tables.TextColumn[*Row]("spent").Label("Cost").Toggleable().ToggledHiddenByDefault(), tables.TextColumn[*Row]("each").Label("Cost of a lead").Toggleable())
		}
		cols = append(cols, tables.TextColumn[*Row]("link").Label("Link").Copyable().Limit(32),
			tables.BadgeColumn[*Row]("state").Label("State").Colors(states),
			tables.TextColumn[*Row]("started").Label("Since").Toggleable().ToggledHiddenByDefault())
		return t.Columns(cols...).Actions(s.actions()...)
	})
	res.Form(s.form)
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(states)
		state.Label("State")
		numbers := []infolists.Entry{infolists.TextEntry("opened").Label("Opened")}
		if s.cfg.Results != nil {
			numbers = append(numbers, infolists.TextEntry("leads").Label("Left their details"), infolists.TextEntry("customers").Label("Customers"))
		}
		if s.cfg.Currency != nil {
			numbers = append(numbers, infolists.TextEntry("spent").Label("Cost"), infolists.TextEntry("each").Label("Cost of a lead"))
		}
		qr := infolists.ImageEntry("qr").Large()
		qr.Label("QR code for leaflets and posters")
		what := []infolists.Entry{infolists.TextEntry("name").Label("Campaign").Weight("bold"), infolists.TextEntry("where").Label("Where"), state,
			infolists.TextEntry("started").Label("Since")}
		if s.cfg.Topics != nil {
			what = append(what, infolists.TextEntry("about").Label("The page is about"))
		}
		return il.Schema(infolists.Section("Campaign").Columns(2).Schema(what...),
			infolists.Section("What it brought").Columns(3).Schema(numbers...),
			infolists.Section("Its link").Schema(infolists.TextEntry("link").Label("Link").Copyable(), qr))
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]*Row, int, error) {
		list, err := s.List(ctx)
		if err != nil {
			return nil, 0, err
		}
		q := strings.ToLower(strings.TrimSpace(search))
		list = slices.DeleteFunc(list, func(r *Row) bool { return !strings.Contains(strings.ToLower(r.Name+" "+r.Where), q) })
		total := len(list)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			list = list[from:min(from+perPage, total)]
		}
		return list, total, nil
	})
	res.OnFind(s.row)
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		c, err := s.save(ctx, "", data)
		if err != nil {
			return err
		}
		filament.SetCreatedID(ctx, c.ID)
		return nil
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		_, err := s.save(ctx, id, data)
		return err
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Campaigns.Delete(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

// Save keeps a campaign as the signed-in user, for apps with another way in
// than the screen. id is a Row's ID, "" for a new one; cost is an amount in
// Config.Currency, "" for none.
func (s *Screens) Save(ctx *filament.Context, id, name, where, topic, cost string) (*Row, error) {
	data := map[string]any{"name": name, "where": where}
	if s.cfg.Topics != nil {
		data["topic"] = topic
	}
	if s.cfg.Currency != nil {
		data["cost"] = cost
	}
	c, err := s.save(ctx, id, data)
	if err != nil {
		return nil, err
	}
	return s.row(ctx, c.ID)
}

func (s *Screens) save(ctx *filament.Context, id string, data map[string]any) (*campaigns.Campaign, error) {
	if !s.edits(ctx) {
		return nil, filament.ErrForbidden
	}
	c := &campaigns.Campaign{}
	if id != "" {
		var err error
		if c, err = s.cfg.Campaigns.Campaign(ctx.GoContext(), s.owner(ctx), id); err != nil {
			return nil, explain(err)
		}
	}
	for k, to := range map[string]*string{"name": &c.Name, "where": &c.Where, "topic": &c.Topic} {
		if v, ok := data[k]; ok {
			*to = text(v)
		}
	}
	if c.Name == "" {
		return nil, &forms.ValidationError{Errors: map[string]string{"name": "Give it a name."}}
	}
	if c.Topic != "" && data["topic"] != nil && about(s.topics(ctx), c.Topic) == "" {
		return nil, &forms.ValidationError{Errors: map[string]string{"topic": "Choose what the page is about."}}
	}
	if v, ok := data["cost"]; ok && s.cfg.Currency != nil {
		cur := cmp.Or(c.Currency, s.cfg.Currency(ctx))
		n, err := strconv.ParseFloat(cmp.Or(strings.ReplaceAll(text(v), ",", ""), "0"), 64)
		if err != nil || math.IsNaN(n) || n < 0 || n > 1e12 {
			return nil, &forms.ValidationError{Errors: map[string]string{"cost": "Enter an amount."}}
		}
		c.Cost, c.Currency = int64(math.Round(n*math.Pow10(payment.Exponent(cur)))), cur
	}
	if id == "" && s.cfg.OnNew != nil {
		if err := s.cfg.OnNew(ctx, c); err != nil {
			return nil, err
		}
	}
	c, err := s.cfg.Campaigns.Save(ctx.GoContext(), s.owner(ctx), *c)
	if err != nil || id != "" {
		return c, explain(err)
	}
	// a link that leads nowhere would be a waste of the post
	p, err := s.cfg.Campaigns.Page(ctx.GoContext(), s.owner(ctx))
	if err == nil && !p.On {
		p.On = true
		err = s.cfg.Campaigns.SavePage(ctx.GoContext(), s.owner(ctx), p)
	}
	return c, explain(err)
}

func (s *Screens) topicField() *forms.SelectField {
	return forms.Select("topic").Label("What the page is about").OptionsUsing(func(ctx context.Context) []forms.Option {
		var out []forms.Option
		for _, t := range s.topics(filament.FromContext(ctx)) {
			out = append(out, forms.Option{Value: t.ID, Label: t.Name})
		}
		return out
	})
}

func (s *Screens) form(f *forms.Form) *forms.Form {
	var places []forms.Option
	for _, p := range Places {
		places = append(places, forms.Option{Value: p, Label: p})
	}
	fields := []forms.Component{
		forms.TextInput("name").Label("Name").Required().MaxLength(100).Placeholder("Christmas post"),
		forms.Select("where").Label("Where you show it").Required().OptionList(places...),
	}
	if s.cfg.Topics != nil {
		topic := s.topicField().Required()
		topic.HelperText("Who opens the link reads about this first")
		fields = append(fields, topic)
	}
	if s.cfg.Currency != nil {
		cost := forms.TextInput("cost").Label("What it costs").Numeric()
		cost.HelperText("Optional. Then you see what each lead cost you")
		fields = append(fields, cost)
	}
	return f.Schema(forms.Section("Campaign").Description("Each post, ad or leaflet gets a link of its own, so you see which one brings customers. It leads to your own page, which is switched on with it.").
		Columns(2).Schema(fields...))
}

func (s *Screens) actions() []*tables.TableAction[*Row] {
	may := func(ctx context.Context, _ *Row) bool { return s.edits(filament.FromContext(ctx)) }
	end := func(at time.Time) func(context.Context, *Row, map[string]any) error {
		return func(ctx context.Context, r *Row, _ map[string]any) error {
			fc := filament.FromContext(ctx)
			c, err := s.cfg.Campaigns.Campaign(ctx, s.owner(fc), r.ID)
			if err != nil {
				return explain(err)
			}
			c.Ended = time.Time{}
			if at.IsZero() {
				c.Ended = s.cfg.Campaigns.Now()
			}
			_, err = s.cfg.Campaigns.Save(ctx, s.owner(fc), *c)
			return explain(err)
		}
	}
	return []*tables.TableAction[*Row]{
		tables.ViewAction[*Row]().Label("Link and QR code").Icon("heroicon-qr-code"),
		tables.Action[*Row]("open").Label("Open the page").Icon("heroicon-arrow-top-right-on-square").URL(func(r *Row) string { return r.Link + "?look=1" }),
		tables.Action[*Row]("share").Label("Share with WhatsApp").Icon("heroicon-chat-bubble-left-right").Color("success").
			URL(func(r *Row) string { return "https://wa.me/?text=" + url.QueryEscape(r.Link) }),
		tables.EditAction[*Row]().Label("Change"),
		tables.Action[*Row]("end").Label("It is over").Icon("heroicon-check-circle").Visible(func(r *Row) bool { return r.State == "Running" }).
			Authorize(may).Handle(end(time.Time{})).SuccessMessage("It is under the running ones now. Its link still works."),
		tables.Action[*Row]("again").Label("It runs again").Icon("heroicon-arrow-uturn-left").Visible(func(r *Row) bool { return r.State != "Running" }).
			Authorize(may).Handle(end(time.Unix(1, 0))).SuccessMessage("It is running"),
		tables.DeleteAction[*Row]().Authorize(may),
	}
}

func text(v any) string {
	switch v := v.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	}
	return ""
}

// explain says a mistake on the field of the form it belongs to.
func explain(err error) error {
	var f *campaigns.FieldError
	switch {
	case errors.As(err, &f):
		return &forms.ValidationError{Errors: map[string]string{f.Field: strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."}}
	case errors.Is(err, campaigns.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, campaigns.ErrNotFound):
		return filament.ErrRecordNotFound
	}
	return err
}
