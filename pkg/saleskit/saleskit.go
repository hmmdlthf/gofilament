// Package saleskit is the screen with everything someone needs to sell:
// messages to send, presentations to show and files to hand over. The app
// gives the ready ones; users write messages of their own next to them
// (golaravel's pkg/saleskit). Links and prices are filled in, so every
// message can be copied, or sent with WhatsApp, as it is.
//
//	s, err := saleskit.New(saleskit.Config{Owner: tenantOf, Kit: kit, Ready: ready, Values: values})
//	s.Screens(panel)
package saleskit

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/saleskit"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slug is the slug of the screen when Config.Slug is empty.
const Slug = "sales-kit"

// KindMessage is the kind of items that are a text to send.
const KindMessage = "Message"

// KindAnswer is the kind of items that answer a question customers ask: Title
// is the question, Text the answer. They have a tab of their own.
const KindAnswer = "Answer"

// Item is something ready to sell with.
type Item struct {
	// ID stays the same from one day to the next.
	ID string
	// Kind is KindMessage, or what the app calls it: "Presentation",
	// "Price sheet".
	Kind, Title string
	// Note says when to use it.
	Note string
	// Text is a message, with placeholders such as {link}. For something
	// with a Link it is what is said when sharing it. Optional then.
	Text string
	// Link opens it: a full address, because it is sent to people.
	Link string
	// Language is the name of the language of Text when it isn't the usual
	// one, such as "Español": each has a tab of its own. Title and Note stay in
	// the language of the panel, for who sends it.
	Language string
}

// Config configures the screen. Owner is required, and Ready or Kit.
type Config struct {
	// Owner is whose kit the signed-in user works with ("": nobody's).
	Owner func(ctx *filament.Context) string
	// CanSee decides who sees the kit, CanEdit who writes the owner's own
	// messages. nil: everyone with an Owner.
	CanSee, CanEdit func(ctx *filament.Context) bool
	// Ready are the items the app gives this user.
	Ready func(ctx *filament.Context) ([]Item, error)
	// Kit keeps the owner's own messages. nil: only the ready ones.
	Kit *saleskit.Kit
	// Values are what the placeholders in messages become.
	Values func(ctx *filament.Context) (map[string]string, error)
	// Placeholders explains them to who writes a message, in the order given.
	Placeholders []Placeholder

	// Languages are the other languages Ready items are in (Item.Language), in
	// the order of their tabs.
	Languages []string

	// Slug, Group, Icon and Sort are how the panel shows it.
	Slug, Group, Icon string
	Sort              int
}

// Placeholder is one of Config.Values: Name without the braces, and what it
// becomes.
type Placeholder struct{ Name, Means string }

// Screens is the screen of one Config.
type Screens struct{ cfg Config }

// New checks the configuration.
func New(cfg Config) (*Screens, error) {
	if cfg.Owner == nil || cfg.Ready == nil && cfg.Kit == nil {
		return nil, errors.New("saleskit: Owner is required, and Ready or Kit")
	}
	cfg.Slug, cfg.Icon = cmp.Or(cfg.Slug, Slug), cmp.Or(cfg.Icon, "heroicon-presentation-chart-bar")
	return &Screens{cfg}, nil
}

// Row is an item on the screen, with everything filled in.
type Row struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Note  string `json:"note"`
	// Share is what is copied and sent.
	Share string `json:"share"`
	Link  string `json:"link"`
	// Text is an own message as it was written, for the form.
	Text string `json:"text"`
	Own  bool   `json:"own"`
	Mine string `json:"mine"`
	// Language is Item.Language ("" for own messages).
	Language string `json:"language"`
}

// Name is the title, with the language when it isn't the usual one.
func (r *Row) Name() string {
	if r.Language == "" {
		return r.Title
	}
	return r.Title + " (" + r.Language + ")"
}

const own = "own-"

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
	return s.cfg.Kit != nil && s.sees(ctx) && (s.cfg.CanEdit == nil || s.cfg.CanEdit(ctx))
}

// List is the kit of the signed-in user in every language, own messages first.
func (s *Screens) List(ctx *filament.Context) ([]*Row, error) {
	if !s.sees(ctx) {
		return nil, nil
	}
	values, err := s.values(ctx)
	if err != nil {
		return nil, err
	}
	var out []*Row
	if s.cfg.Kit != nil {
		list, err := s.cfg.Kit.Messages(ctx.GoContext(), s.owner(ctx))
		if err != nil {
			return nil, err
		}
		for _, m := range list {
			out = append(out, &Row{ID: own + m.ID, Kind: KindMessage, Title: m.Title, Note: m.Note, Text: m.Text,
				Share: saleskit.Fill(m.Text, values), Own: true, Mine: "Yours"})
		}
	}
	if s.cfg.Ready != nil {
		list, err := s.cfg.Ready(ctx)
		if err != nil {
			return nil, err
		}
		for _, it := range list {
			r := &Row{ID: it.ID, Kind: it.Kind, Title: it.Title, Note: it.Note, Share: saleskit.Fill(it.Text, values), Link: it.Link, Text: it.Text, Language: it.Language}
			if it.Link != "" && !strings.Contains(r.Share, it.Link) {
				r.Share = strings.TrimSpace(r.Share + "\n" + it.Link)
			}
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Screens) values(ctx *filament.Context) (map[string]string, error) {
	if s.cfg.Values == nil {
		return nil, nil
	}
	return s.cfg.Values(ctx)
}

// Screens adds the screen to a panel. Call it before p.Register.
func (s *Screens) Screens(p *filament.Panel) { p.Resources(s.resource()) }

func (s *Screens) resource() *filament.BaseResource[*Row] {
	res := filament.NewResource[*Row](s.cfg.Slug)
	mine := func(ctx *filament.Context, r *Row) bool { return s.edits(ctx) && (r == nil || r.Own) }
	tabs := []*filament.ResourceTab{{Key: "all", Label: "All"}}
	for _, l := range s.cfg.Languages { // before the others, to be seen on a phone
		tabs = append(tabs, &filament.ResourceTab{Key: "in-" + l, Label: l, Query: map[string]string{"language": l}})
	}
	tabs = append(tabs, &filament.ResourceTab{Key: "messages", Label: "Messages", Query: map[string]string{"show": "messages"}},
		&filament.ResourceTab{Key: "answers", Label: "Answers", Query: map[string]string{"show": "answers"}},
		&filament.ResourceTab{Key: "material", Label: "To show and hand over", Query: map[string]string{"show": "material"}})
	res.ModelName("Message").PluralModelName("Sales kit").NavigationGroup(s.cfg.Group).NavigationIcon(s.cfg.Icon).
		NavigationSort(s.cfg.Sort).Pagination(50).
		RecordID(func(r *Row) string { return r.ID }).
		CanViewAny(s.sees).CanView(func(ctx *filament.Context, _ *Row) bool { return s.sees(ctx) }).
		CanCreate(s.edits).CanEdit(mine).CanDelete(mine).CanDeleteAny(func(*filament.Context) bool { return false }).
		Tabs(tabs...)
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		return t.Columns(
			tables.TextColumn[*Row]("title").Label("What").Weight("bold").Searchable(),
			tables.BadgeColumn[*Row]("kind").Label("Kind").Colors(map[string]string{KindMessage: "info", KindAnswer: "warning", "Presentation": "primary", "Price sheet": "success"}),
			tables.TextColumn[*Row]("note").Label("When to use it"),
			tables.TextColumn[*Row]("share").Label("Your message or link").Copyable().Limit(90),
			tables.TextColumn[*Row]("mine").Label("Written by").Toggleable().ToggledHiddenByDefault(),
		).Actions(s.actions()...)
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(infolists.Section("Ready to send").Schema(
			infolists.TextEntry("title").Label("What").Weight("bold"), infolists.TextEntry("note").Label("When to use it"),
			infolists.TextEntry("share").Label("Your message or link").Copyable()))
	})
	if s.cfg.Kit != nil {
		res.Form(s.form)
	}
	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, filters map[string]string) ([]*Row, int, error) {
		list, err := s.List(ctx)
		if err != nil {
			return nil, 0, err
		}
		q := strings.ToLower(strings.TrimSpace(search))
		list = slices.DeleteFunc(list, func(r *Row) bool {
			if r.Language != filters["language"] {
				return true
			}
			switch filters["show"] {
			case "messages":
				if r.Link != "" || r.Kind == KindAnswer {
					return true
				}
			case "answers":
				if r.Kind != KindAnswer {
					return true
				}
			case "material":
				if r.Link == "" {
					return true
				}
			}
			return !strings.Contains(strings.ToLower(r.Title+" "+r.Kind+" "+r.Note+" "+r.Share), q)
		})
		total := len(list)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			list = list[from:min(from+perPage, total)]
		}
		return list, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		if !s.sees(ctx) {
			return nil, filament.ErrForbidden
		}
		list, err := s.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			if r.ID == id {
				return r, nil
			}
		}
		return nil, filament.ErrRecordNotFound
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		m, err := s.save(ctx, saleskit.Message{}, data)
		if err != nil {
			return err
		}
		filament.SetCreatedID(ctx, own+m.ID)
		return nil
	})
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
		m, err := s.message(ctx, id)
		if err != nil {
			return err
		}
		_, err = s.save(ctx, m, data)
		return err
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		m, err := s.message(ctx, id)
		if err != nil {
			return err
		}
		return explain(s.cfg.Kit.Delete(ctx.GoContext(), s.owner(ctx), m.ID))
	})
	return res
}

// message is one of the owner's own.
func (s *Screens) message(ctx *filament.Context, id string) (saleskit.Message, error) {
	if !s.edits(ctx) {
		return saleskit.Message{}, filament.ErrForbidden
	}
	id, ok := strings.CutPrefix(id, own)
	if !ok {
		return saleskit.Message{}, filament.ErrRecordNotFound
	}
	m, err := s.cfg.Kit.Message(ctx.GoContext(), s.owner(ctx), id)
	return m, explain(err)
}

func (s *Screens) save(ctx *filament.Context, m saleskit.Message, data map[string]any) (saleskit.Message, error) {
	if !s.edits(ctx) {
		return m, filament.ErrForbidden
	}
	for k, to := range map[string]*string{"title": &m.Title, "note": &m.Note, "text": &m.Text} {
		if v, ok := data[k].(string); ok {
			*to = v
		}
	}
	values, err := s.values(ctx)
	if err != nil {
		return m, err
	}
	if bad := saleskit.Unknown(m.Text, values); len(bad) > 0 {
		return m, &forms.ValidationError{Errors: map[string]string{"text": bad[0] + " can't be filled in. " + s.placeholders()}}
	}
	m, err = s.cfg.Kit.Save(ctx.GoContext(), s.owner(ctx), m)
	return m, explain(err)
}

// Save writes one of the owner's own messages as the signed-in user, for apps
// with another way in than the screen. id is a Row's ID, "" for a new one.
func (s *Screens) Save(ctx *filament.Context, id, title, note, text string) (*Row, error) {
	var m saleskit.Message
	var err error
	if id != "" {
		if m, err = s.message(ctx, id); err != nil {
			return nil, err
		}
	}
	data := map[string]any{"title": title, "text": text}
	if note != "" || id == "" {
		data["note"] = note
	}
	if m, err = s.save(ctx, m, data); err != nil {
		return nil, err
	}
	values, err := s.values(ctx)
	return &Row{ID: own + m.ID, Kind: KindMessage, Title: m.Title, Note: m.Note, Text: m.Text, Share: saleskit.Fill(m.Text, values), Own: true, Mine: "Yours"}, err
}

// placeholders says which there are.
func (s *Screens) placeholders() string {
	if len(s.cfg.Placeholders) == 0 {
		return ""
	}
	parts := make([]string, len(s.cfg.Placeholders))
	for i, p := range s.cfg.Placeholders {
		parts[i] = "{" + p.Name + "} is " + p.Means
	}
	return "You can use: " + strings.Join(parts, ", ") + "."
}

func (s *Screens) form(f *forms.Form) *forms.Form {
	note := forms.TextInput("note").Label("When to use it").MaxLength(200)
	text := forms.Textarea("text").Label("Message").Required().Rows(8)
	text.HelperText(strings.TrimSpace("Write it in any language. " + s.placeholders()))
	return f.Schema(forms.Section("Your message").Schema(
		forms.TextInput("title").Label("Name").Required().MaxLength(100).Placeholder("First hello"), note, text))
}

func (s *Screens) actions() []*tables.TableAction[*Row] {
	out := []*tables.TableAction[*Row]{
		tables.Action[*Row]("open").Label("Open").Icon("heroicon-arrow-top-right-on-square").Color("primary").
			Visible(func(r *Row) bool { return r.Link != "" }).URL(func(r *Row) string { return r.Link }),
		tables.Action[*Row]("whatsapp").Label("WhatsApp").Icon("heroicon-chat-bubble-left-right").Color("success").
			URL(func(r *Row) string { return WhatsApp(r.Share) }),
		tables.ViewAction[*Row](),
	}
	if s.cfg.Kit == nil {
		return out
	}
	may := func(want bool) func(context.Context, *Row) bool {
		return func(ctx context.Context, r *Row) bool { return s.edits(filament.FromContext(ctx)) && r.Own == want }
	}
	return append(out,
		tables.EditAction[*Row]().Label("Change").Visible(func(r *Row) bool { return r.Own }).Authorize(may(true)),
		tables.Action[*Row]("copy").Label("Make my own version").Icon("heroicon-document-duplicate").
			Visible(func(r *Row) bool { return !r.Own && r.Link == "" }).Authorize(may(false)).
			Handle(func(ctx context.Context, r *Row, _ map[string]any) error {
				_, err := s.Save(filament.FromContext(ctx), "", r.Name()+" (mine)", r.Note, r.Text)
				return err
			}).SuccessMessage("It is the last of your messages now. Change it as you like."),
		tables.DeleteAction[*Row]().Visible(func(r *Row) bool { return r.Own }).Authorize(may(true)))
}

// WhatsApp opens WhatsApp with a message. Whoever sends it chooses to whom.
func WhatsApp(text string) string {
	return "https://wa.me/?text=" + strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
}

// explain says a mistake on the field of the form it belongs to.
func explain(err error) error {
	var f *saleskit.FieldError
	switch {
	case errors.As(err, &f):
		return &forms.ValidationError{Errors: map[string]string{f.Field: strings.ToUpper(f.Message[:1]) + f.Message[1:] + "."}}
	case errors.Is(err, saleskit.ErrConflict):
		return filament.ActionConflict("Someone else changed this at the same time. Please try again.")
	case errors.Is(err, saleskit.ErrNotFound):
		return filament.ErrRecordNotFound
	}
	return err
}
