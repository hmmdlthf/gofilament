package presentations

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

//go:embed static/deck.html
var deckHTML string

//go:embed static/deck.css
var deckCSS string

//go:embed static/deck.js
var deckJS string

//go:embed static/index.html
var indexHTML string

// Branding overrides a deck's theme and contact for one viewer: a tenant's
// or an affiliate's own name, logo and colours. Empty fields keep the deck's.
type Branding struct {
	Name    string
	Logo    string
	Brand   string
	Accent  string
	Contact *Contact
}

// RenderOptions are per-view settings.
type RenderOptions struct {
	// Branding, when set, overrides the theme.
	Branding *Branding
	// Ref is the viewer's referral code: it replaces "{ref}" in action URLs
	// and is added as ?ref= to http(s) and path links, so a deck shared by an
	// affiliate keeps their attribution all the way to the sign-up.
	Ref string
	// RefParam is the query parameter Ref is added as; default "ref".
	RefParam string
	// AssetBase is the URL the deck's assets/ files are served at; default
	// "assets/" (relative to the deck's own address, as Mount serves them).
	AssetBase string
	// URL is the deck's absolute address (no query). It makes the page
	// carry a canonical link, og:url and an absolute og:image; without it
	// those are left out.
	URL string
	// Robots is the robots meta directive; empty sends no tag.
	Robots string
}

var refRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidRef reports whether s can be used as a referral code in links.
func ValidRef(s string) bool { return refRe.MatchString(s) }

var pageTmpl = template.Must(template.New("deck").Funcs(template.FuncMap{
	"rich":  rich,
	"icon":  icon,
	"add":   func(a, b int) int { return a + b },
	"delay": func(i int) template.CSS { return template.CSS(fmt.Sprintf("--d:%d", i)) },
	"ems":   func(w float64) template.CSS { return template.CSS(fmt.Sprintf("--w:%.2f", w)) },
	"pad":   func(i int) string { return fmt.Sprintf("%02d", i) },
}).Parse(deckHTML))

var indexTmpl = template.Must(template.New("index").Parse(indexHTML))

type view struct {
	*Deck
	Theme   Theme
	Contact *Contact
	Lang    string
	Slides  []slideView
	CSS     template.CSS
	JS      template.JS
	Vars    template.CSS
	Ref     string
	// Head: the icon, canonical and link-preview data.
	Icon     template.URL
	URL      string
	ImageURL string
	Robots   string
	HasURL   bool
}

type slideView struct {
	Slide
	N       int
	Anchor  string
	Items   []itemView
	Actions []Action
	ImgSrc  string
	Framed  bool
	Plain   string
	// Long marks a headline long enough to need a smaller size.
	Long bool
	// FigureWidth is the width of the widest figure on a stats slide, in ems;
	// the stylesheet sizes the figures so that one fits its card.
	FigureWidth float64
	// WideFigures marks a stats slide whose figures need wider cards.
	WideFigures bool
}

type itemView struct {
	Item
	Final string
	To    string
}

// Render draws a deck as one self-contained HTML page.
func Render(d *Deck, o RenderOptions) ([]byte, error) {
	if o.Ref != "" && !ValidRef(o.Ref) {
		return nil, fmt.Errorf("presentations: referral code %q has characters links cannot carry", o.Ref)
	}
	if o.RefParam == "" {
		o.RefParam = "ref"
	}
	if o.AssetBase == "" {
		o.AssetBase = "assets/"
	}
	v := view{Deck: d, Theme: d.Theme, Contact: d.Contact, Lang: d.Language, CSS: template.CSS(deckCSS), JS: template.JS(deckJS), Ref: o.Ref}
	if v.Lang == "" {
		v.Lang = "en"
	}
	if b := o.Branding; b != nil {
		if b.Name != "" {
			v.Theme.Name = b.Name
		}
		if b.Logo != "" && safeImage(b.Logo) {
			v.Theme.Logo = b.Logo
		}
		if colorRe.MatchString(b.Brand) {
			v.Theme.Brand = b.Brand
		}
		if colorRe.MatchString(b.Accent) {
			v.Theme.Accent = b.Accent
		}
		if b.Contact != nil {
			v.Contact = b.Contact
		}
	}
	if v.Theme.Brand == "" {
		v.Theme.Brand = "#0f9d6b"
	}
	if v.Theme.Accent == "" {
		v.Theme.Accent = "#38bdf8"
	}
	if v.Theme.Mode == "" {
		v.Theme.Mode = "dark"
	}
	v.URL, v.Robots, v.HasURL = o.URL, o.Robots, o.URL != ""
	if img := d.Image; img != "" {
		switch {
		case strings.HasPrefix(img, "https://"), strings.HasPrefix(img, "http://"):
			v.ImageURL = img
		case o.URL != "" && !strings.Contains(img, ".."):
			v.ImageURL = o.URL + "/assets/" + strings.TrimPrefix(img, "/")
		}
	}
	v.Icon = template.URL("data:image/svg+xml," + url.PathEscape(fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="%s"/><circle cx="32" cy="32" r="12" fill="#fff"/></svg>`, v.Theme.Brand)))
	v.Theme.Logo = assetURL(v.Theme.Logo, o.AssetBase)
	v.Vars = template.CSS(fmt.Sprintf("--brand:%s;--accent:%s", v.Theme.Brand, v.Theme.Accent))
	for i, s := range d.Slides {
		sv := slideView{Slide: s, N: i + 1, Anchor: s.ID, Plain: plain(s)}
		sv.Long = len([]rune(sv.Plain)) > 64
		for _, it := range s.Items {
			iv := itemView{Item: it}
			if it.Value != nil {
				iv.Final = formatNumber(*it.Value, it.Decimals)
				iv.To = strconv.FormatFloat(*it.Value, 'f', -1, 64)
				sv.FigureWidth = max(sv.FigureWidth, figureWidth(it.Prefix, iv.Final, it.Suffix))
			}
			sv.Items = append(sv.Items, iv)
		}
		sv.WideFigures = s.Type == "stats" && len(s.Items) >= 4 && sv.FigureWidth > 4
		for _, a := range s.Actions {
			a.URL = withRef(a.URL, o.Ref, o.RefParam)
			sv.Actions = append(sv.Actions, a)
		}
		if s.Image != nil {
			sv.ImgSrc = assetURL(s.Image.Src, o.AssetBase)
			sv.Framed = s.Image.Frame == nil || *s.Image.Frame
		}
		v.Slides = append(v.Slides, sv)
	}
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func assetURL(src, base string) string {
	if strings.HasPrefix(strings.ToLower(src), "assets/") {
		return strings.TrimRight(base, "/") + "/" + src[len("assets/"):]
	}
	return src
}

// withRef puts the referral code into a link.
func withRef(u, ref, param string) string {
	if ref == "" {
		return strings.ReplaceAll(u, "{ref}", "")
	}
	if strings.Contains(u, "{ref}") {
		return strings.ReplaceAll(u, "{ref}", ref)
	}
	l := strings.ToLower(u)
	if !(strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "/")) {
		return u
	}
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	q := p.Query()
	if q.Get(param) == "" {
		q.Set(param, ref)
		p.RawQuery = q.Encode()
	}
	return p.String()
}

var emRe = regexp.MustCompile(`\*([^*\n]+)\*`)

// rich escapes text, then turns *words* into highlights and line breaks
// into <br>.
func rich(s string) template.HTML {
	e := template.HTMLEscapeString(s)
	e = emRe.ReplaceAllString(e, `<em>$1</em>`)
	e = strings.ReplaceAll(e, "\n", "<br>")
	return template.HTML(e)
}

func plain(s Slide) string {
	t := s.Title
	if t == "" && s.Quote != nil {
		t = "“" + s.Quote.Text + "”"
	}
	return strings.ReplaceAll(strings.ReplaceAll(t, "*", ""), "\n", " ")
}

// figureWidth estimates how wide a stats figure is drawn, in ems of its own
// size. It rounds up, for any of the page's fonts: a figure a little small is
// fine, one cut off by its card is not.
func figureWidth(prefix, number, suffix string) float64 {
	w := 0.1
	for _, c := range number {
		if c == ',' || c == '.' {
			w += 0.32
		} else {
			w += 0.67
		}
	}
	for _, s := range []string{prefix, suffix} { // drawn as <small>: .42em, with margins
		if s != "" {
			w += 0.17 + 0.42*0.8*float64(len([]rune(s)))
		}
	}
	return w
}

// formatNumber writes v with thousands separators and dec decimals.
func formatNumber(v float64, dec int) string {
	neg := v < 0
	s := strconv.FormatFloat(math.Abs(v), 'f', dec, 64)
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := b.String()
	if frac != "" {
		out += "." + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}
