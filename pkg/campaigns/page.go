package campaigns

import (
	"cmp"
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/campaigns"
	"github.com/hmmdlthf/golaravel/pkg/imaging"
	"github.com/hmmdlthf/golaravel/pkg/landing"
	"github.com/hmmdlthf/golaravel/pkg/qrcode"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// PageRow is the owner's page on the screen.
type PageRow struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	On        bool   `json:"on"`
	Topic     string `json:"topic"`
	About     string `json:"about"`
	Headline  string `json:"headline"`
	Text      string `json:"text"`
	Thanks    string `json:"thanks"`
	Prices    bool   `json:"prices"`
	Link      string `json:"link"`
	QR        string `json:"qr"`
	Opened    int    `json:"opened"`
	Leads     int    `json:"leads"`
	Customers int    `json:"customers"`

	// Shows is what visitors see: a theme, or the name of an own page.
	Shows string `json:"shows"`
	// Look is where to look at the ready-made page (Config.Look).
	Look  string `json:"look,omitempty"`
	IsOwn bool   `json:"is_own"`
	// NoOwn says why there can be no own pages.
	NoOwn     string            `json:"no_own,omitempty"`
	Front     bool              `json:"front"`
	Theme     string            `json:"theme"`
	Parts     []PartRow         `json:"parts"`
	Lang      string            `json:"lang"`
	AboutUs   string            `json:"about_us"`
	Points    []campaigns.Point `json:"points"`
	Questions []campaigns.Point `json:"questions"`
	Photos    []string          `json:"photos"`
}

// PartRow is a part of the page in the form.
type PartRow struct {
	Part string `json:"part"`
}

// partNames are the parts of a page in the form.
var partNames = map[string]string{
	landing.PartPoints: "What is good about it", landing.PartAbout: "About me", landing.PartPhotos: "Photos",
	landing.PartForm: "The form", landing.PartPrices: "Prices", landing.PartQuestions: "Questions and answers",
}

func (s *Screens) themes(ctx *filament.Context) []landing.Theme {
	if s.cfg.Themes == nil || ctx == nil {
		return nil
	}
	return s.cfg.Themes(ctx)
}

// theme is the one with that ID, or the usual one.
func theme(list []landing.Theme, id string) landing.Theme {
	for _, t := range list {
		if t.ID == id {
			return t
		}
	}
	if len(list) > 0 {
		return list[0]
	}
	return landing.Theme{}
}

// Page is the page of the signed-in user, with what came of it without a
// campaign.
func (s *Screens) Page(ctx *filament.Context) (*PageRow, error) {
	if !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	p, err := s.cfg.Campaigns.Page(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	counts, results, err := s.numbers(ctx)
	if err != nil {
		return nil, err
	}
	r := &PageRow{ID: campaigns.PageID, State: "Off", On: p.On, Topic: p.Topic, About: about(s.topics(ctx), p.Topic), Headline: p.Headline, Text: p.Text, Thanks: p.Thanks,
		Prices: !p.HidePrices, Opened: counts[campaigns.PageID][campaigns.Opened], Leads: results[campaigns.PageID].Leads, Customers: results[campaigns.PageID].Customers}
	if p.On {
		r.State = "On"
	}
	look := theme(s.themes(ctx), p.Theme)
	r.Theme, r.Shows, r.Lang, r.AboutUs, r.Points, r.Questions, r.Photos, r.Front, r.NoOwn = look.ID, look.Name, p.Lang, p.About, p.Points, p.Questions, p.Photos, p.Front, p.NoOwn
	if len(s.cfg.Languages) > 0 {
		r.Lang = cmp.Or(r.Lang, s.cfg.Languages[0].Value)
	}
	parts := p.Parts
	if len(parts) == 0 {
		parts = look.Parts
	}
	for _, x := range parts {
		r.Parts = append(r.Parts, PartRow{x})
	}
	if s.cfg.Own != nil && p.Own != "" && p.NoOwn == "" {
		if x, _, err := s.cfg.Campaigns.Own(ctx.GoContext(), s.owner(ctx), p.Own); err == nil && x.TakenDown.IsZero() {
			r.Shows, r.IsOwn = x.Name, true
		} else if err != nil && !errors.Is(err, campaigns.ErrNotFound) {
			return nil, err
		}
	}
	if s.cfg.Look != nil {
		if r.Look, err = s.cfg.Look(ctx, campaigns.PageID); err != nil {
			return nil, err
		}
	}
	if r.Link, err = s.cfg.Link(ctx, ""); err != nil {
		return nil, err
	}
	r.QR, err = qrcode.PNGDataURI(r.Link, qrcode.Size(600))
	return r, err
}

func (s *Screens) page() *filament.BaseResource[*PageRow] {
	res := filament.NewResource[*PageRow](SlugPage)
	res.ModelName("My page").PluralModelName("My page").NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-globe-alt").
		NavigationSort(s.cfg.Sort).
		RecordID(func(r *PageRow) string { return r.ID }).
		CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *PageRow) bool { return s.sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).
		CanEdit(func(ctx *filament.Context, _ *PageRow) bool { return s.edits(ctx) }).
		CanDelete(func(*filament.Context, *PageRow) bool { return false }).
		CanDeleteAny(func(*filament.Context) bool { return false })
	states := map[string]string{"On": "success", "Off": "gray"}
	res.Table(func(t *tables.Table[*PageRow]) *tables.Table[*PageRow] {
		cols := []tables.ColumnRenderer[*PageRow]{
			tables.TextColumn[*PageRow]("link").Label("Your page").Weight("bold").Copyable(),
			tables.BadgeColumn[*PageRow]("state").Label("Everyone can open it").Colors(states),
		}
		if s.cfg.Themes != nil {
			cols = append(cols, tables.TextColumn[*PageRow]("shows").Label("Visitors see"))
		}
		cols = append(cols, tables.TextColumn[*PageRow]("opened").Label("Opened without a campaign"))
		if s.cfg.Results != nil {
			cols = append(cols, tables.TextColumn[*PageRow]("leads").Label("Left their details"), tables.TextColumn[*PageRow]("customers").Label("Customers"))
		}
		return t.Columns(cols...).Actions(
			tables.EditAction[*PageRow]().Label("Change or turn on"),
			tables.Action[*PageRow]("open").Label("Look at it").Icon("heroicon-arrow-top-right-on-square").URL(func(r *PageRow) string { return r.Link + "?look=1" }).
				Visible(func(r *PageRow) bool { return r.On }),
			tables.Action[*PageRow]("look").Label("Look at the ready-made page").Icon("heroicon-eye").URL(func(r *PageRow) string { return r.Look }).
				Visible(func(r *PageRow) bool { return r.Look != "" && (!r.On || r.IsOwn) }),
			tables.Action[*PageRow]("ready").Label("Back to the ready-made page").Icon("heroicon-arrow-uturn-left").RequiresConfirmation().
				ModalDescription("Visitors see the ready-made page again. Your own page stays on your list.").
				Visible(func(r *PageRow) bool { return r.IsOwn }).
				Authorize(func(ctx context.Context, _ *PageRow) bool { return s.edits(filament.FromContext(ctx)) }).
				Handle(func(ctx context.Context, _ *PageRow, _ map[string]any) error {
					return explain(s.cfg.Campaigns.Publish(ctx, s.owner(filament.FromContext(ctx)), ""))
				}).SuccessMessage("Visitors see the ready-made page"),
			tables.ViewAction[*PageRow]().Label("Link and QR code").Icon("heroicon-qr-code"))
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(states)
		state.Label("Everyone can open it")
		qr := infolists.ImageEntry("qr").Large()
		qr.Label("QR code")
		return il.Schema(infolists.Section("Your page").Schema(state, infolists.TextEntry("link").Label("Link").Copyable(), qr))
	})
	res.Form(func(f *forms.Form) *forms.Form {
		on := forms.Toggle("on").Label("Everyone can open my page")
		on.HelperText("Off: links to it, also of campaigns, say that it isn't there")
		headline := forms.TextInput("headline").Label("Headline").MaxLength(120)
		headline.HelperText("Empty: we write one about the topic, and also for each campaign")
		words := forms.Textarea("text").Label("A few sentences about it").Rows(4)
		words.HelperText("Empty: we write them")
		thanks := forms.Textarea("thanks").Label("What they read after sending the form").Rows(2)
		thanks.HelperText("Empty: that you got their message and will get back to them soon")
		first := []forms.Component{on}
		if s.cfg.Topics != nil {
			topic := s.topicField()
			topic.HelperText("Campaigns can have a page about something else")
			first = append(first, topic)
		}
		first = append(first, forms.Toggle("prices").Label("Show my prices"))
		if s.cfg.Front != nil {
			front := forms.Toggle("front").Label("Also show it at the front of my own website")
			front.HelperText(cmp.Or(s.cfg.FrontHint, "Who types only your address sees this page"))
			front.RequiresFeature(func(ctx context.Context) bool {
				fc := filament.FromContext(ctx)
				return fc != nil && fc.User() != nil && s.cfg.Front(fc) != ""
			})
			first = append(first, front)
		}
		out := []forms.Component{forms.Section("My page").Description(s.cfg.Hint).Schema(first...)}
		if s.cfg.Themes != nil {
			out = append(out, s.lookSection())
		}
		own := []forms.Component{headline, words}
		if s.cfg.Themes != nil {
			about := forms.Textarea("about_us").Label("About me").Rows(4)
			about.HelperText("Who you are and since when. Customers buy from people they know")
			own = append(own, about)
		}
		out = append(out, forms.Section("Your own words").Schema(append(own, thanks)...))
		if s.cfg.PhotoDisk != "" {
			photos := forms.FileUpload("photos").Label("Your photos").Disk(s.cfg.PhotoDisk).AcceptedFileTypes("image/jpeg", "image/png", "image/webp").
				ImagePreview().Multiple().MaxFiles(campaigns.MaxPhotos).MaxSize(10 * 1024).Reorderable().Sizes(imaging.DefaultSizes).
				DirectoryUsing(func(ctx context.Context) string { return s.photoDirectory(filament.FromContext(ctx)) }).
				HelperText("Your shop, your team, a customer who is happy about it. Everyone can see them, so ask the people in them first")
			out = append(out, forms.Section("Photos").Schema(photos))
		}
		if s.cfg.Themes != nil {
			points := func(name, title, help, one, more, add string) forms.Component {
				return forms.Section(title).Description(help).Collapsible().Schema(
					forms.Repeater(name).Label("").AddActionLabel(add).Reorderable().MaxItems(campaigns.MaxPoints).Schema(
						forms.TextInput("title").Label(one).Required().MaxLength(150),
						forms.Textarea("text").Label(more).Rows(2)))
			}
			out = append(out,
				points("points", "What is good about it", "Empty: we write them. With one of your own, only yours are there.", "In a few words", "A sentence about it", "Add a point"),
				points("questions", "Questions and answers", "Empty: we write them. With one of your own, only yours are there.", "Question", "Answer", "Add a question"))
		}
		return f.Schema(out...)
	})
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*PageRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		r, err := s.Page(ctx)
		return []*PageRow{r}, 1, err
	})
	res.OnFind(func(ctx *filament.Context, id string) (*PageRow, error) {
		if id != campaigns.PageID {
			return nil, filament.ErrRecordNotFound
		}
		return s.Page(ctx)
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		p, err := s.cfg.Campaigns.Page(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return err
		}
		for k, to := range map[string]*string{"topic": &p.Topic, "headline": &p.Headline, "text": &p.Text, "thanks": &p.Thanks, "about_us": &p.About} {
			if v, ok := data[k]; ok {
				*to = text(v)
			}
		}
		if data["topic"] != nil && p.Topic != "" && about(s.topics(ctx), p.Topic) == "" {
			return &forms.ValidationError{Errors: map[string]string{"topic": "Choose what the page is about."}}
		}
		if v, ok := data["on"].(bool); ok {
			p.On = v
		}
		if v, ok := data["prices"].(bool); ok {
			p.HidePrices = !v
		}
		if err := s.look(ctx, &p, data); err != nil {
			return err
		}
		return explain(s.cfg.Campaigns.SavePage(ctx.GoContext(), s.owner(ctx), p))
	})
	return res
}

// photoDirectory keeps each owner's photos apart.
func (s *Screens) photoDirectory(ctx *filament.Context) string {
	return path.Join(s.cfg.PhotoDirectory, path.Base(path.Clean("/"+s.owner(ctx))))
}

func (s *Screens) lookSection() forms.Component {
	looks := forms.Radio("theme").Label("Look").OptionsUsing(func(ctx context.Context) []forms.Option {
		fc := filament.FromContext(ctx)
		var out []forms.Option
		for _, t := range s.themes(fc) {
			o := forms.Option{Value: t.ID, Label: t.Name, Description: t.About}
			if s.cfg.ThemePicture != nil {
				o.Image = s.cfg.ThemePicture(fc, t.ID)
			}
			out = append(out, o)
		}
		return out
	})
	var names []forms.Option
	for _, p := range landing.Parts() {
		names = append(names, forms.Option{Value: p, Label: partNames[p]})
	}
	parts := forms.Repeater("parts").Label("What is on it, from top to bottom").AddActionLabel("Add a part").Reorderable().MaxItems(len(names)).
		Schema(forms.Select("part").Label("Part").Required().OptionList(names...))
	fields := []forms.Component{looks}
	if len(s.cfg.Languages) > 0 {
		lang := forms.Select("lang").Label("Language of the page").OptionList(s.cfg.Languages...)
		lang.HelperText("What you write yourself stays as you write it")
		fields = append(fields, lang)
	}
	return forms.Section("How it looks").Description("Your logo and colour are in every look.").Schema(append(fields, parts)...)
}

// look puts what the form says about the look into p.
func (s *Screens) look(ctx *filament.Context, p *campaigns.Page, data map[string]any) error {
	bad := func(field, message string) error {
		return &forms.ValidationError{Errors: map[string]string{field: message}}
	}
	all := s.themes(ctx)
	before := theme(all, p.Theme)
	if v, ok := data["theme"]; ok && all != nil {
		if p.Theme = text(v); p.Theme != "" && theme(all, p.Theme).ID != p.Theme {
			return bad("theme", "Choose one of the looks.")
		}
	}
	if v, ok := data["parts"]; ok && all != nil {
		var parts []string
		for _, r := range rows(v) {
			if x := text(r["part"]); partNames[x] != "" && !slices.Contains(parts, x) {
				parts = append(parts, x)
			}
		}
		// what a look has by itself goes with it
		if slices.Equal(parts, before.Parts) || slices.Equal(parts, theme(all, p.Theme).Parts) {
			parts = nil
		}
		p.Parts = parts
	}
	if v, ok := data["lang"]; ok && len(s.cfg.Languages) > 0 {
		p.Lang = text(v)
		if p.Lang != "" && !slices.ContainsFunc(s.cfg.Languages, func(o forms.Option) bool { return o.Value == p.Lang }) {
			return bad("lang", "Choose one of the languages.")
		}
	}
	if v, ok := data["front"].(bool); ok && s.cfg.Front != nil && s.cfg.Front(ctx) != "" {
		p.Front = v
	}
	for name, to := range map[string]*[]campaigns.Point{"points": &p.Points, "questions": &p.Questions} {
		if v, ok := data[name]; ok && all != nil {
			*to = nil
			for _, r := range rows(v) {
				*to = append(*to, campaigns.Point{Title: text(r["title"]), Text: text(r["text"])})
			}
		}
	}
	if v, ok := data["photos"]; ok && s.cfg.PhotoDisk != "" {
		old := p.Photos
		p.Photos = nil
		for _, x := range list(v) {
			// a path comes from the client: only the owner's own folder counts
			if !slices.Contains(old, x) && (path.Clean(x) != x || !strings.HasPrefix(x, s.photoDirectory(ctx)+"/")) {
				return bad("photos", "Upload the photo again.")
			}
			p.Photos = append(p.Photos, x)
		}
	}
	return nil
}

// rows reads a repeater's value.
func rows(v any) (out []map[string]any) {
	l, _ := v.([]any)
	for _, x := range l {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// list reads the value of a field with many files.
func list(v any) (out []string) {
	switch v := v.(type) {
	case string:
		if v != "" {
			out = append(out, v)
		}
	case []string:
		return v
	case []any:
		for _, x := range v {
			if t := text(x); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}
