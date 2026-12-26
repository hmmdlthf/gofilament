// Package presentations turns JSON files into sales presentations: one
// self-contained HTML page per deck, with keyboard, swipe and click
// navigation, animated numbers, presenter notes, an overview and a
// print-to-PDF view. The engine decides how slides look; the JSON decides
// what every slide says. A new presentation is a new JSON file.
//
// A deck is a list of slides of fixed types (see SlideTypes). Load decks into
// a Library and Mount it on a router to serve them at /p/<slug>:
//
//	lib, err := presentations.Load(os.DirFS("presentations"))
//	if err != nil {
//		log.Fatal(err) // names the file, the slide and the field that is wrong
//	}
//	presentations.Mount(app.Router, "/p", lib, presentations.Options{})
package presentations

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// Deck is one presentation.
type Deck struct {
	// Slug is the deck's address (/p/<slug>). Load takes it from the file
	// name when the JSON leaves it out.
	Slug string `json:"slug,omitempty"`
	// Title is the browser title and the name in lists.
	Title string `json:"title"`
	// Description is a sentence for lists, link previews and the affiliate
	// sales kit.
	Description string `json:"description,omitempty"`
	// Product names what the deck sells ("University Revenue", "GoPOS").
	Product string `json:"product,omitempty"`
	// Language is the page's language code; default "en".
	Language string `json:"language,omitempty"`
	Theme    Theme  `json:"theme,omitempty"`
	// Image is the picture link previews show (og:image): a file in the
	// deck's assets folder, or an absolute https URL. 1200x630 works best.
	Image string `json:"image,omitempty"`
	// Contact is who to talk to; the cta slide shows it.
	Contact *Contact `json:"contact,omitempty"`
	Slides  []Slide  `json:"slides"`
}

// Theme brands a deck. Branding can override it per request.
type Theme struct {
	// Name is the brand shown in the corner of every slide.
	Name string `json:"name,omitempty"`
	// Logo is an image URL (or a file under assets/) shown next to Name.
	Logo string `json:"logo,omitempty"`
	// Brand is the main colour, #rgb or #rrggbb; default a deep green.
	Brand string `json:"brand,omitempty"`
	// Accent is the second colour for highlights and gradients.
	Accent string `json:"accent,omitempty"`
	// Mode is "dark" (the default) or "light".
	Mode string `json:"mode,omitempty"`
}

// Contact is a person or team to reach.
type Contact struct {
	Name  string `json:"name,omitempty"`
	Role  string `json:"role,omitempty"`
	Email string `json:"email,omitempty"`
	Phone string `json:"phone,omitempty"`
	URL   string `json:"url,omitempty"`
}

// Slide is one slide. Which fields it uses depends on Type; Validate says
// which are required.
type Slide struct {
	// Type is one of SlideTypes.
	Type string `json:"type"`
	// ID is an optional anchor (#id) to link straight to the slide.
	ID string `json:"id,omitempty"`
	// Eyebrow is the small line above the title.
	Eyebrow string `json:"eyebrow,omitempty"`
	// Title is the slide's headline. Wrap words in *stars* to highlight them.
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	// Body is a paragraph under the title.
	Body string `json:"body,omitempty"`
	// Notes are presenter notes: shown only in the presenter view.
	Notes string `json:"notes,omitempty"`
	// Background is "" (the theme's), "brand" (a brand-coloured slide) or
	// "contrast" (the opposite mode, for emphasis).
	Background string `json:"background,omitempty"`
	// Items are the problem points, stats, steps, features or callouts.
	Items []Item `json:"items,omitempty"`
	// Before and After are the two sides of a before_after slide.
	Before *Side `json:"before,omitempty"`
	After  *Side `json:"after,omitempty"`
	// Image is the screenshot slide's picture.
	Image *Image `json:"image,omitempty"`
	// Quote is the quote slide's words. Use only real, attributable quotes.
	Quote *Quote `json:"quote,omitempty"`
	// Plans are the pricing slide's plans.
	Plans []Plan `json:"plans,omitempty"`
	// Actions are buttons (title and cta slides).
	Actions []Action `json:"actions,omitempty"`
	// Footnote is small print at the bottom: a source, or "illustration".
	Footnote string `json:"footnote,omitempty"`
}

// Item is a point, a number, a step, a feature or a callout.
type Item struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	// Icon is one of Icons.
	Icon string `json:"icon,omitempty"`
	// Tag is a short label (who does a step, "manual", "new").
	Tag string `json:"tag,omitempty"`
	// Value is a stats item's number; it counts up when the slide opens.
	Value *float64 `json:"value,omitempty"`
	// Prefix and Suffix go around Value ("LKR ", "%"); Decimals is how many
	// decimals it shows.
	Prefix   string `json:"prefix,omitempty"`
	Suffix   string `json:"suffix,omitempty"`
	Decimals int    `json:"decimals,omitempty"`
}

// Side is one column of a before_after slide.
type Side struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}

// Image is a picture: a URL, or a file of the library's assets/ folder.
type Image struct {
	Src     string `json:"src"`
	Alt     string `json:"alt"`
	Caption string `json:"caption,omitempty"`
	// Frame draws a browser window around a screenshot; default true.
	Frame *bool `json:"frame,omitempty"`
}

// Quote is something a real person said.
type Quote struct {
	Text   string `json:"text"`
	Author string `json:"author"`
	Role   string `json:"role,omitempty"`
}

// Plan is a price.
type Plan struct {
	Name     string   `json:"name"`
	Price    string   `json:"price"`
	Period   string   `json:"period,omitempty"`
	Text     string   `json:"text,omitempty"`
	Features []string `json:"features,omitempty"`
	// Featured highlights the plan.
	Featured bool `json:"featured,omitempty"`
}

// Action is a button.
type Action struct {
	Label string `json:"label"`
	// URL is http(s), a path, mailto: or tel:. "{ref}" in it becomes the
	// viewer's referral code; http(s) links and paths also get ?ref=CODE.
	URL     string `json:"url"`
	Primary bool   `json:"primary,omitempty"`
}

// SlideTypes are the kinds of slide the engine draws.
var SlideTypes = []string{
	"title", "statement", "problem", "before_after", "stats", "steps",
	"features", "screenshot", "quote", "pricing", "cta",
}

var (
	slugRe  = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	idRe    = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	colorRe = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)
	langRe  = regexp.MustCompile(`^[a-zA-Z]{2,3}(?:-[a-zA-Z0-9]{2,8})*$`)
)

// ValidationError lists everything wrong with a deck.
type ValidationError struct {
	// Deck is the file or slug the problems are in.
	Deck     string
	Problems []string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("presentation %s: %s", e.Deck, strings.Join(e.Problems, "; "))
}

// Map returns a copy of the deck with fn applied to every text in it, such as
// to fill in the name of who sells. nil only copies.
func (d *Deck) Map(fn func(string) string) *Deck {
	out := reflect.New(reflect.TypeFor[Deck]())
	mapText(out.Elem(), reflect.ValueOf(d).Elem(), fn)
	return out.Interface().(*Deck)
}

func mapText(to, from reflect.Value, fn func(string) string) {
	switch from.Kind() {
	case reflect.String:
		if fn != nil {
			to.SetString(fn(from.String()))
			return
		}
		to.Set(from)
	case reflect.Pointer:
		if !from.IsNil() {
			to.Set(reflect.New(from.Type().Elem()))
			mapText(to.Elem(), from.Elem(), fn)
		}
	case reflect.Slice:
		if !from.IsNil() {
			to.Set(reflect.MakeSlice(from.Type(), from.Len(), from.Len()))
			for i := range from.Len() {
				mapText(to.Index(i), from.Index(i), fn)
			}
		}
	case reflect.Struct:
		for i := range from.NumField() {
			mapText(to.Field(i), from.Field(i), fn)
		}
	default:
		to.Set(from)
	}
}

// Validate checks the deck and returns a *ValidationError naming every
// problem, or nil.
func (d *Deck) Validate() error {
	v := &validator{}
	if !slugRe.MatchString(d.Slug) {
		v.add("slug %q must be lowercase letters, digits and dashes", d.Slug)
	}
	v.required("title", d.Title)
	if d.Language != "" && !langRe.MatchString(d.Language) {
		v.add("language %q is not a language code", d.Language)
	}
	for _, c := range []struct{ name, val string }{{"theme.brand", d.Theme.Brand}, {"theme.accent", d.Theme.Accent}} {
		if c.val != "" && !colorRe.MatchString(c.val) {
			v.add("%s %q must be a colour like #16a34a", c.name, c.val)
		}
	}
	if m := d.Theme.Mode; m != "" && m != "dark" && m != "light" {
		v.add(`theme.mode %q must be "dark" or "light"`, m)
	}
	v.image("theme.logo", d.Theme.Logo)
	if c := d.Contact; c != nil {
		v.link("contact.url", c.URL)
	}
	if len(d.Slides) == 0 {
		v.add("slides: a deck needs at least one slide")
	}
	ids := map[string]bool{}
	for i := range d.Slides {
		s := &d.Slides[i]
		at := fmt.Sprintf("slides[%d] (%s)", i, s.Type)
		if s.ID != "" {
			if !idRe.MatchString(s.ID) {
				v.add("%s: id %q must start with a letter and use lowercase letters, digits and dashes", at, s.ID)
			} else if ids[s.ID] {
				v.add("%s: id %q is used by another slide", at, s.ID)
			}
			ids[s.ID] = true
		}
		s.validate(v.at(at))
	}
	if len(v.problems) == 0 {
		return nil
	}
	name := d.Slug
	if name == "" {
		name = fmt.Sprintf("%q", d.Title)
	}
	return &ValidationError{Deck: name, Problems: v.problems}
}

func (s *Slide) validate(v *validator) {
	if b := s.Background; b != "" && b != "brand" && b != "contrast" {
		v.add(`background %q must be "brand" or "contrast"`, b)
	}
	for i, it := range s.Items {
		if it.Icon != "" && icons[it.Icon] == "" {
			v.add("items[%d].icon %q is not one of: %s", i, it.Icon, strings.Join(Icons(), ", "))
		}
		if it.Decimals < 0 || it.Decimals > 4 {
			v.add("items[%d].decimals must be 0 to 4", i)
		}
	}
	for i, a := range s.Actions {
		v.required(fmt.Sprintf("actions[%d].label", i), a.Label)
		if v.required(fmt.Sprintf("actions[%d].url", i), a.URL) {
			v.link(fmt.Sprintf("actions[%d].url", i), a.URL)
		}
	}
	items := func(min, max int, value bool) {
		if len(s.Items) < min || len(s.Items) > max {
			v.add("items: needs %d to %d, has %d", min, max, len(s.Items))
		}
		for i, it := range s.Items {
			v.required(fmt.Sprintf("items[%d].title", i), it.Title)
			if value && it.Value == nil {
				v.add("items[%d].value is required (a number)", i)
			}
		}
	}
	switch s.Type {
	case "title", "statement":
		v.required("title", s.Title)
	case "problem":
		v.required("title", s.Title)
		items(1, 6, false)
	case "before_after":
		v.required("title", s.Title)
		for _, side := range []struct {
			name string
			s    *Side
		}{{"before", s.Before}, {"after", s.After}} {
			if side.s == nil {
				v.add("%s is required: {\"title\": ..., \"items\": [...]}", side.name)
				continue
			}
			v.required(side.name+".title", side.s.Title)
			if len(side.s.Items) == 0 {
				v.add("%s.items needs at least one line", side.name)
			}
		}
	case "stats":
		v.required("title", s.Title)
		items(1, 6, true)
	case "steps":
		v.required("title", s.Title)
		items(2, 8, false)
	case "features":
		v.required("title", s.Title)
		items(1, 9, false)
	case "screenshot":
		v.required("title", s.Title)
		if s.Image == nil {
			v.add(`image is required: {"src": ..., "alt": ...}`)
		} else {
			if v.required("image.src", s.Image.Src) {
				v.image("image.src", s.Image.Src)
			}
			v.required("image.alt", s.Image.Alt)
		}
		if len(s.Items) > 4 {
			v.add("items: a screenshot takes at most 4 callouts, has %d", len(s.Items))
		}
		for i, it := range s.Items {
			v.required(fmt.Sprintf("items[%d].title", i), it.Title)
		}
	case "quote":
		if s.Quote == nil {
			v.add(`quote is required: {"text": ..., "author": ...}`)
		} else {
			v.required("quote.text", s.Quote.Text)
			v.required("quote.author", s.Quote.Author)
		}
	case "pricing":
		v.required("title", s.Title)
		if len(s.Plans) == 0 || len(s.Plans) > 4 {
			v.add("plans: needs 1 to 4, has %d", len(s.Plans))
		}
		for i, p := range s.Plans {
			v.required(fmt.Sprintf("plans[%d].name", i), p.Name)
			v.required(fmt.Sprintf("plans[%d].price", i), p.Price)
		}
	case "cta":
		v.required("title", s.Title)
	case "":
		v.add("type is required: one of %s", strings.Join(SlideTypes, ", "))
	default:
		v.add("type %q is not one of %s", s.Type, strings.Join(SlideTypes, ", "))
	}
}

type validator struct {
	prefix   string
	problems []string
	parent   *validator
}

func (v *validator) at(prefix string) *validator { return &validator{prefix: prefix, parent: v} }

func (v *validator) add(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if v.prefix != "" {
		msg = v.prefix + ": " + msg
	}
	root := v
	for root.parent != nil {
		root = root.parent
	}
	root.problems = append(root.problems, msg)
}

func (v *validator) required(field, val string) bool {
	if strings.TrimSpace(val) == "" {
		v.add("%s is required", field)
		return false
	}
	return true
}

// link accepts http(s), paths, fragments, mailto: and tel:.
func (v *validator) link(field, u string) {
	if u == "" || safeLink(u) {
		return
	}
	v.add("%s %q must be an http(s) address, a path, mailto: or tel:", field, u)
}

// image accepts http(s), paths, assets/ files and data:image/ URLs.
func (v *validator) image(field, u string) {
	if u == "" || safeImage(u) {
		return
	}
	v.add("%s %q must be an http(s) address, a path, a file under assets/ or a data:image/ URL", field, u)
}

func safeLink(u string) bool {
	l := strings.ToLower(strings.TrimSpace(u))
	for _, p := range []string{"https://", "http://", "mailto:", "tel:", "/", "#"} {
		if strings.HasPrefix(l, p) {
			return !strings.HasPrefix(l, "//")
		}
	}
	return false
}

func safeImage(u string) bool {
	l := strings.ToLower(strings.TrimSpace(u))
	if strings.HasPrefix(l, "data:image/") && !strings.HasPrefix(l, "data:image/svg") {
		return true
	}
	if strings.HasPrefix(l, "assets/") {
		return !strings.Contains(l, "..")
	}
	return strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") || (strings.HasPrefix(l, "/") && !strings.HasPrefix(l, "//"))
}
