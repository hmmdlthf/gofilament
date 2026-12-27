package campaigns

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/campaigns"
	"github.com/hmmdlthf/golaravel/pkg/landing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// OwnConfig is for pages an owner makes with an AI of its own: it copies a
// prompt, pastes back what the AI wrote, looks at it and publishes it.
type OwnConfig struct {
	// Brief is what the prompts say about the owner and a topic ("": the
	// page's own). Its Pictures are what the page may show. Required.
	Brief func(ctx *filament.Context, topic string) (landing.Brief, error)
	// Languages to ask the page in, the usual one first. nil: English.
	Languages []forms.Option
}

// Styles are ways a page can look and sound, for the prompts.
var Styles = []string{
	"Clean and modern",
	"Warm and friendly, like a neighbour",
	"Bold, with very large words and strong colours",
	"Calm and elegant",
	"Serious and exact, for people who compare",
	"Playful and colourful",
}

// OwnRow is an own page on the screen.
type OwnRow struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	State     string `json:"state"`
	Added     string `json:"added"`
	By        string `json:"by"`
	Published string `json:"published"`
	Look      string `json:"look"`
	Reason    string `json:"reason,omitempty"`
	HTML      string `json:"html,omitempty"`
}

// States of an own page.
const (
	OwnShown = "Visitors see it"
	OwnDraft = "Not published"
	OwnTaken = "Taken down"
)

var ownStates = map[string]string{OwnShown: "success", OwnDraft: "gray", OwnTaken: "danger"}

func ownState(x *campaigns.Own, shown bool) string {
	switch {
	case !x.TakenDown.IsZero():
		return OwnTaken
	case shown:
		return OwnShown
	}
	return OwnDraft
}

func moment(t time.Time, at *time.Location) string {
	if t.IsZero() {
		return ""
	}
	return t.In(cmp.Or(at, time.UTC)).Format("2006-01-02 15:04")
}

func (s *Screens) ownRow(ctx *filament.Context, x *campaigns.Own, p campaigns.Page) (*OwnRow, error) {
	r := &OwnRow{ID: x.ID, Name: x.Name, State: ownState(x, p.On && p.NoOwn == "" && p.Own == x.ID), Added: moment(x.CreatedAt, s.cfg.Location), By: x.By, Published: moment(x.Published, s.cfg.Location), Reason: x.Reason}
	if !x.TakenDown.IsZero() {
		return r, nil
	}
	var err error
	r.Look, err = s.cfg.Look(ctx, x.ID)
	return r, err
}

// Owns are the own pages of the signed-in user's owner, the newest first.
func (s *Screens) Owns(ctx *filament.Context) ([]*OwnRow, error) {
	if s.cfg.Own == nil || !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	p, err := s.cfg.Campaigns.Page(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	all, err := s.cfg.Campaigns.Owns(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]*OwnRow, len(all))
	for i, x := range all {
		if out[i], err = s.ownRow(ctx, x, p); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// OwnPage is one of them with its HTML.
func (s *Screens) OwnPage(ctx *filament.Context, id string) (*OwnRow, error) {
	if s.cfg.Own == nil || !s.sees(ctx) {
		return nil, filament.ErrForbidden
	}
	x, html, err := s.cfg.Campaigns.Own(ctx.GoContext(), s.owner(ctx), id)
	if err != nil {
		return nil, explain(err)
	}
	p, err := s.cfg.Campaigns.Page(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	r, err := s.ownRow(ctx, x, p)
	if r != nil && x.TakenDown.IsZero() {
		r.HTML = html
	}
	return r, err
}

// Wishes are what an owner wants from the prompts. All are optional.
type Wishes struct{ Topic, Style, Lang, Wish string }

// Prompts are texts to copy into any AI.
func (s *Screens) Prompts(ctx *filament.Context, w Wishes) ([]landing.NamedPrompt, error) {
	if s.cfg.Own == nil || !s.edits(ctx) {
		return nil, filament.ErrForbidden
	}
	b, err := s.cfg.Own.Brief(ctx, w.Topic)
	if err != nil {
		return nil, err
	}
	b.Style, b.Wish = cmp.Or(w.Style, b.Style), cmp.Or(w.Wish, b.Wish)
	for _, l := range s.cfg.Own.Languages {
		if l.Value == w.Lang {
			b.Lang, b.Language = l.Value, l.Label
		}
	}
	p, err := s.cfg.Campaigns.Page(ctx.GoContext(), s.owner(ctx))
	if err != nil {
		return nil, err
	}
	b.Theme = theme(landing.Themes(), p.Theme).ID
	// the page to change: what visitors see, or the newest
	id := p.Own
	if id == "" {
		all, err := s.cfg.Campaigns.Owns(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(all, func(x *campaigns.Own) bool { return x.TakenDown.IsZero() }); i >= 0 {
			id = all[i].ID
		}
	}
	html := ""
	if id != "" {
		if _, html, err = s.cfg.Campaigns.Own(ctx.GoContext(), s.owner(ctx), id); err != nil && !errors.Is(err, campaigns.ErrNotFound) {
			return nil, err
		}
	}
	return landing.Prompts(b, html), nil
}

// Check says what is wrong with the HTML of a page.
func (s *Screens) Check(ctx *filament.Context, html string) (landing.Report, error) {
	if s.cfg.Own == nil || !s.edits(ctx) {
		return landing.Report{}, filament.ErrForbidden
	}
	b, err := s.cfg.Own.Brief(ctx, "")
	if err != nil {
		return landing.Report{}, err
	}
	_, r := landing.Check(html, b.Rules())
	return r, nil
}

// AddOwn keeps a page that passes Check, as a draft: Report has Problems and
// the row is nil when it doesn't.
func (s *Screens) AddOwn(ctx *filament.Context, name, html string) (*OwnRow, landing.Report, error) {
	r, err := s.Check(ctx, html)
	if err != nil || len(r.Problems) > 0 {
		return nil, r, err
	}
	by := ""
	if u, ok := ctx.User().(interface{ GetName() string }); ok {
		by = u.GetName()
	}
	x, err := s.cfg.Campaigns.AddOwn(ctx.GoContext(), s.owner(ctx), name, by, html)
	if err != nil {
		return nil, r, explain(err)
	}
	row, err := s.OwnPage(ctx, x.ID)
	return row, r, err
}

func (s *Screens) owns() *filament.BaseResource[*OwnRow] {
	res := filament.NewResource[*OwnRow](SlugOwn)
	never := func(*filament.Context, *OwnRow) bool { return false }
	res.ModelName("Page from my AI").PluralModelName("Pages from my AI").NavigationGroup(s.cfg.Group).NavigationIcon("heroicon-sparkles").
		NavigationSort(s.cfg.Sort).
		RecordID(func(r *OwnRow) string { return r.ID }).
		CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *OwnRow) bool { return s.sees(ctx) }).
		CanCreate(s.edits).CanEdit(never).
		CanDelete(func(ctx *filament.Context, _ *OwnRow) bool { return s.edits(ctx) }).
		CanDeleteAny(func(*filament.Context) bool { return false }).ViewAfterCreate()
	res.Table(func(t *tables.Table[*OwnRow]) *tables.Table[*OwnRow] {
		return t.Columns(
			tables.TextColumn[*OwnRow]("name").Label("Page").Weight("bold"),
			tables.BadgeColumn[*OwnRow]("state").Label("State").Colors(ownStates),
			tables.TextColumn[*OwnRow]("added").Label("Added"),
			tables.TextColumn[*OwnRow]("published").Label("Published").Toggleable(),
			tables.TextColumn[*OwnRow]("by").Label("By").Toggleable().ToggledHiddenByDefault(),
		).Actions(s.ownActions()...)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		state := infolists.BadgeEntry("state").Colors(ownStates)
		state.Label("State")
		return il.Schema(infolists.Section("Page").
			Description("Look at it on a phone and a computer first. Publish it when every word is true: visitors see it at once, at the same address as before.").
			Columns(2).Schema(infolists.TextEntry("name").Label("Page").Weight("bold"), state,
			infolists.TextEntry("added").Label("Added"), infolists.TextEntry("published").Label("Published"),
			infolists.TextEntry("reason").Label("Why it was taken down")))
	})
	res.Form(s.ownForm)
	res.OnList(func(ctx *filament.Context, search, _, _ string, _, _ int, _ map[string]string) ([]*OwnRow, int, error) {
		if !s.sees(ctx) {
			return nil, 0, nil
		}
		all, err := s.Owns(ctx)
		q := strings.ToLower(strings.TrimSpace(search))
		all = slices.DeleteFunc(all, func(r *OwnRow) bool { return !strings.Contains(strings.ToLower(r.Name), q) })
		return all, len(all), err
	})
	res.OnFind(func(ctx *filament.Context, id string) (*OwnRow, error) {
		r, err := s.OwnPage(ctx, id)
		if r != nil {
			r.HTML = "" // long, and the prompts have it
		}
		return r, err
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		r, report, err := s.AddOwn(ctx, text(data["name"]), text(data["html"]))
		if err != nil {
			return err
		}
		if len(report.Problems) > 0 {
			return &forms.ValidationError{Errors: map[string]string{"html": strings.Join(report.Problems, "\n") + "\nPress \"Check it\" for a text to give back to your AI."}}
		}
		filament.SetCreatedID(ctx, r.ID)
		return nil
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !s.edits(ctx) {
			return filament.ErrForbidden
		}
		return explain(s.cfg.Campaigns.DeleteOwn(ctx.GoContext(), s.owner(ctx), id))
	})
	return res
}

func (s *Screens) ownActions() []*tables.TableAction[*OwnRow] {
	may := func(ctx context.Context, _ *OwnRow) bool { return s.edits(filament.FromContext(ctx)) }
	return []*tables.TableAction[*OwnRow]{
		tables.Action[*OwnRow]("look").Label("Look at it").Icon("heroicon-arrow-top-right-on-square").URL(func(r *OwnRow) string { return r.Look }).
			Visible(func(r *OwnRow) bool { return r.Look != "" }),
		tables.Action[*OwnRow]("publish").Label("Publish").Icon("heroicon-rocket-launch").Color("success").RequiresConfirmation().
			ModalHeading("Show this page to everyone?").
			ModalDescription("It takes the place of the page visitors see now, at the same address. You are responsible for its words: check that everything on it is true. You can go back at any time.").
			Visible(func(r *OwnRow) bool { return r.State == OwnDraft }).Authorize(may).
			Handle(func(ctx context.Context, r *OwnRow, _ map[string]any) error {
				fc := filament.FromContext(ctx)
				// the rules may have changed since it was added
				_, html, err := s.cfg.Campaigns.Own(ctx, s.owner(fc), r.ID)
				if err != nil {
					return explain(err)
				}
				report, err := s.Check(fc, html)
				if err != nil {
					return err
				}
				if len(report.Problems) > 0 {
					return &forms.ValidationError{Errors: map[string]string{"": report.Problems[0]}}
				}
				return explain(s.cfg.Campaigns.Publish(ctx, s.owner(fc), r.ID))
			}).SuccessMessage("Visitors see it now"),
		tables.Action[*OwnRow]("hide").Label("Back to the ready-made page").Icon("heroicon-arrow-uturn-left").RequiresConfirmation().
			ModalDescription("Visitors see the ready-made page again. This one stays on your list.").
			Visible(func(r *OwnRow) bool { return r.State == OwnShown }).Authorize(may).
			Handle(func(ctx context.Context, _ *OwnRow, _ map[string]any) error {
				return explain(s.cfg.Campaigns.Publish(ctx, s.owner(filament.FromContext(ctx)), ""))
			}).SuccessMessage("Visitors see the ready-made page"),
		tables.ViewAction[*OwnRow](),
		tables.DeleteAction[*OwnRow]().Authorize(may).Visible(func(r *OwnRow) bool { return r.State != OwnShown }),
	}
}

func (s *Screens) ownForm(f *forms.Form) *forms.Form {
	languages := s.cfg.Own.Languages
	if len(languages) == 0 {
		languages = []forms.Option{{Value: "en", Label: "English"}}
	}
	styles := make([]forms.Option, len(Styles))
	for i, x := range Styles {
		styles[i] = forms.Option{Value: x, Label: x}
	}
	var ask []forms.Component
	if s.cfg.Topics != nil {
		ask = append(ask, s.topicField())
	}
	wish := forms.Textarea("wish").Label("Anything special").Rows(2).Placeholder("Say that we also repair printers")
	wish.HelperText("Optional. In your own words")
	wish.Actions(forms.FieldAction{Name: "prompts", Label: "Get the prompts", Icon: "clipboard-document",
		Run: func(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
			all, err := s.Prompts(filament.FromContext(ctx), Wishes{in.Text("topic"), in.Text("style"), in.Text("lang"), in.Text("wish")})
			if err != nil {
				return forms.FieldActionResult{}, err
			}
			out := &forms.CopyTexts{Title: "Make your page with your own AI",
				Help: "Copy one into ChatGPT, Claude, Gemini or another AI. Then copy the whole code it answers with, and paste it here."}
			for _, p := range all {
				out.Texts = append(out.Texts, forms.CopyText{Label: p.Name, Description: p.About, Text: p.Text})
			}
			return forms.FieldActionResult{Copy: out}, nil
		}})
	ask = append(ask, forms.Select("style").Label("Style").OptionList(styles...).Default(Styles[0]),
		forms.Select("lang").Label("Language").OptionList(languages...).Default(languages[0].Value), wish)

	html := forms.Textarea("html").Label("The code from your AI").Rows(12).Required().Placeholder("<!DOCTYPE html>")
	html.HelperText("The form, your phone number and your prices are put in where the AI wrote marks such as {{form}}")
	html.Actions(forms.FieldAction{Name: "check", Label: "Check it", Icon: "check-circle",
		Run: func(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
			r, err := s.Check(filament.FromContext(ctx), in.Text("html"))
			switch {
			case err != nil:
				return forms.FieldActionResult{}, err
			case len(r.Problems) > 0:
				return forms.FieldActionResult{Copy: &forms.CopyTexts{Title: "Something has to change first",
					Help: "Give this text to your AI, in the same chat. Then paste the new code here.", Texts: []forms.CopyText{{Label: "For your AI", Text: r.ToFix()}}}}, nil
			case len(r.Notes) > 0:
				return forms.FieldActionResult{Message: "It can be used. " + strings.Join(r.Notes, " ")}, nil
			}
			return forms.FieldActionResult{Message: "It can be used. Save it to look at it."}, nil
		}})
	return f.Schema(
		forms.Section("1. Copy a prompt").Description("It tells your AI what you sell, what is true, and the rules for the page.").Columns(2).Schema(ask...),
		forms.Section("2. Paste the page").Description("Nobody else sees it before you publish it.").Schema(
			forms.TextInput("name").Label("Name in your list").Required().MaxLength(100).Placeholder("Christmas page"), html))
}

// ReviewConfig configures Review. Campaigns and Name are required.
type ReviewConfig struct {
	Campaigns *campaigns.Campaigns
	// Name is what an owner is called.
	Name func(ctx context.Context, owner string) string
	// Look is where to look at a page, also at one that was taken down.
	Look func(ctx context.Context, owner, id string) (string, error)
	// CanSee decides who sees the screen, CanEdit who takes pages down.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// TakenDown is called after a page was taken down, such as to tell its
	// owner. Optional.
	TakenDown func(ctx context.Context, owner string, page *campaigns.Own)
	// Location is where the times on the screen are told. nil: UTC.
	Location *time.Location

	Group string
	Sort  int
}

// ReviewRow is somebody's own page on the screen of the people who run the
// app.
type ReviewRow struct {
	ID        string `json:"id"` // owner:page
	Owner     string `json:"owner"`
	Name      string `json:"name"`
	State     string `json:"state"`
	Added     string `json:"added"`
	Published string `json:"published"`
	Look      string `json:"look"`
	Reason    string `json:"reason,omitempty"`
	Stopped   string `json:"stopped,omitempty"`
}

// Review is the screen where the people who run the app see the own pages of
// all owners, and take one down.
func Review(cfg ReviewConfig) *filament.BaseResource[*ReviewRow] {
	if cfg.Campaigns == nil || cfg.Name == nil || cfg.Look == nil || cfg.CanSee == nil || cfg.CanEdit == nil {
		panic("campaigns: Review needs Campaigns, Name, Look, CanSee and CanEdit")
	}
	sees := func(ctx *filament.Context) bool { return ctx != nil && ctx.User() != nil && cfg.CanSee(ctx) }
	may := func(ctx context.Context, _ *ReviewRow) bool {
		fc := filament.FromContext(ctx)
		return sees(fc) && cfg.CanEdit(fc)
	}
	list := func(ctx context.Context) ([]*ReviewRow, error) {
		all, err := cfg.Campaigns.AllOwns(ctx)
		if err != nil {
			return nil, err
		}
		names := map[string]string{}
		out := make([]*ReviewRow, len(all))
		for i, x := range all {
			if _, ok := names[x.Owner]; !ok {
				names[x.Owner] = cmp.Or(cfg.Name(ctx, x.Owner), x.Owner)
			}
			r := &ReviewRow{ID: x.Owner + ":" + x.ID, Owner: names[x.Owner], Name: x.Name, State: ownState(&x.Own, x.Shown), Added: moment(x.CreatedAt, cfg.Location), Published: moment(x.Published, cfg.Location),
				Reason: x.Reason, Stopped: x.Stopped}
			if r.Look, err = cfg.Look(ctx, x.Owner, x.ID); err != nil {
				return nil, err
			}
			out[i] = r
		}
		// what people can see comes first
		shown := slices.DeleteFunc(slices.Clone(out), func(r *ReviewRow) bool { return r.State != OwnShown })
		return append(shown, slices.DeleteFunc(out, func(r *ReviewRow) bool { return r.State == OwnShown })...), nil
	}
	res := filament.NewResource[*ReviewRow](SlugReview)
	never := func(*filament.Context, *ReviewRow) bool { return false }
	res.ModelName("Own landing page").PluralModelName("Own landing pages").NavigationGroup(cfg.Group).NavigationIcon("heroicon-globe-alt").NavigationSort(cfg.Sort).Pagination(50).
		RecordID(func(r *ReviewRow) string { return r.ID }).
		CanViewAny(sees).CanView(func(ctx *filament.Context, _ *ReviewRow) bool { return sees(ctx) }).
		CanCreate(func(*filament.Context) bool { return false }).CanEdit(never).CanDelete(never).CanDeleteAny(func(*filament.Context) bool { return false })
	do := func(ctx context.Context, r *ReviewRow, f func(owner, id string) error) error {
		owner, id, _ := strings.Cut(r.ID, ":")
		return explain(f(owner, id))
	}
	res.Table(func(t *tables.Table[*ReviewRow]) *tables.Table[*ReviewRow] {
		return t.Columns(
			tables.TextColumn[*ReviewRow]("owner").Label("Whose").Weight("bold").Searchable(),
			tables.TextColumn[*ReviewRow]("name").Label("Page").Searchable(),
			tables.BadgeColumn[*ReviewRow]("state").Label("State").Colors(ownStates),
			tables.TextColumn[*ReviewRow]("published").Label("Published"),
			tables.TextColumn[*ReviewRow]("added").Label("Added").Toggleable().ToggledHiddenByDefault(),
			tables.TextColumn[*ReviewRow]("reason").Label("Why it was taken down").Toggleable(),
			tables.TextColumn[*ReviewRow]("stopped").Label("May not publish, because").Toggleable().ToggledHiddenByDefault(),
		).Actions(
			tables.Action[*ReviewRow]("look").Label("Look at it").Icon("heroicon-arrow-top-right-on-square").URL(func(r *ReviewRow) string { return r.Look }),
			tables.Action[*ReviewRow]("take_down").Label("Take down").Icon("heroicon-no-symbol").Color("danger").
				ModalHeading("Take this page down").ModalDescription("The ready-made page is there instead, at the same address, so links and printed codes keep working.").
				Visible(func(r *ReviewRow) bool { return r.State != OwnTaken }).Authorize(may).
				Form(func(f *forms.Form) *forms.Form {
					reason := forms.Textarea("reason").Label("Why").Rows(3).Required()
					reason.HelperText("Its owner reads this")
					stop := forms.Toggle("stop").Label("They can't publish pages of their own any more")
					stop.HelperText("Until you allow it again")
					return f.Schema(reason, stop)
				}).
				Handle(func(ctx context.Context, r *ReviewRow, data map[string]any) error {
					return do(ctx, r, func(owner, id string) error {
						stop, _ := data["stop"].(bool)
						if err := cfg.Campaigns.TakeDown(ctx, owner, id, text(data["reason"]), stop); err != nil {
							return err
						}
						if cfg.TakenDown != nil {
							x, _, err := cfg.Campaigns.Own(ctx, owner, id)
							if err != nil {
								return err
							}
							cfg.TakenDown(ctx, owner, x)
						}
						return nil
					})
				}).SuccessMessage("It is gone. Visitors see the ready-made page."),
			tables.Action[*ReviewRow]("allow").Label("They may publish again").Icon("heroicon-check-circle").RequiresConfirmation().
				Visible(func(r *ReviewRow) bool { return r.Stopped != "" }).Authorize(may).
				Handle(func(ctx context.Context, r *ReviewRow, _ map[string]any) error {
					return do(ctx, r, func(owner, _ string) error { return cfg.Campaigns.AllowOwn(ctx, owner) })
				}).SuccessMessage("They can publish pages of their own again"))
	})
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]*ReviewRow, int, error) {
		if !sees(ctx) {
			return nil, 0, nil
		}
		all, err := list(ctx.GoContext())
		if err != nil {
			return nil, 0, err
		}
		q := strings.ToLower(strings.TrimSpace(search))
		all = slices.DeleteFunc(all, func(r *ReviewRow) bool { return !strings.Contains(strings.ToLower(r.Owner+" "+r.Name), q) })
		total := len(all)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			all = all[from:min(from+perPage, total)]
		}
		return all, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*ReviewRow, error) {
		if !sees(ctx) {
			return nil, filament.ErrForbidden
		}
		all, err := list(ctx.GoContext())
		if err != nil {
			return nil, err
		}
		for _, r := range all {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	return res
}
