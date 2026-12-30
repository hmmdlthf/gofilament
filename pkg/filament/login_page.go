package filament

import (
	"fmt"
	"html"
	"strings"
)

// LoginLayout is how the web sign-in pages are laid out.
type LoginLayout string

const (
	// LoginCard is a card in the middle of the page, the default.
	LoginCard LoginLayout = ""
	// LoginSplit puts the artwork beside the form (above it on a phone).
	LoginSplit LoginLayout = "split"
	// LoginCover fills the page with the artwork, with the form on a panel
	// over it (below it on a phone).
	LoginCover LoginLayout = "cover"
)

func (l LoginLayout) valid() bool { return l == LoginSplit || l == LoginCover }

// LoginLink is a line under the sign-in form, such as the way to another
// sign-in: "Are you a student? Go to the student portal".
type LoginLink struct {
	Before string // plain text before the link
	Label  string
	URL    string
}

// LoginPage is a panel's own sign-in page on the web. Everything is optional.
// The layout, artwork, colours and font also apply to the pages around signing
// in (two-factor, forgotten password, registration); the words only to
// signing in.
type LoginPage struct {
	Layout LoginLayout

	// Headline is the large line on the artwork. A cover without one shows
	// the brand's name there.
	Headline string
	// Artwork returns HTML (an inline SVG, say) for the artwork, under the
	// headline in a split and behind everything in a cover. It is written as
	// it is: escape anything in it that comes from users. It runs on every
	// view of the page, before anyone has signed in.
	Artwork func(ctx *Context) string
	// ImageURL is a picture that fills the artwork.
	ImageURL string
	// Background and TextColor are hex colours of the artwork. By default the
	// primary colour with white text.
	Background string
	TextColor  string

	// Title and Subtitle replace "Sign in" and "Enter your details to
	// continue."; a Subtitle of "-" leaves the line out.
	Title    string
	Subtitle string
	// IdentifierLabel names what people sign in with when it is not an email
	// address: "Student number". The field then takes any text, and the
	// AuthValidator gets it as it was typed.
	IdentifierLabel string
	// SubmitLabel and RememberLabel replace "Sign In" and "Remember me"; a
	// RememberLabel of "-" leaves the box out.
	SubmitLabel   string
	RememberLabel string
	Links         []LoginLink

	// Font is a font for these pages only, loaded from FontURL: a font file
	// (woff2, woff, ttf, otf), not a stylesheet.
	Font    string
	FontURL string
}

// LoginPage sets the look and words of the web sign-in page. The Flutter
// client has its own.
func (p *Panel) LoginPage(page LoginPage) *Panel {
	p.loginPage = page
	return p
}

// identifierHTML is the label and box for what people sign in with.
func (l LoginPage) identifierHTML(value string) string {
	label, attrs := "Email address", `type="email" placeholder="admin@example.com"`
	if l.IdentifierLabel != "" {
		label, attrs = l.IdentifierLabel, `type="text" autocapitalize="none" spellcheck="false"`
	}
	return fmt.Sprintf(`<label class="form-label" for="email">%s</label>
        <input %s id="email" name="email" required value="%s" class="form-control" autocomplete="username" />`,
		html.EscapeString(label), attrs, html.EscapeString(value))
}

func (l LoginPage) rememberHTML() string {
	if l.RememberLabel == "-" {
		return ""
	}
	return fmt.Sprintf(`<label><input type="checkbox" name="remember" value="1" /> %s</label>`, html.EscapeString(orDefault(l.RememberLabel, "Remember me")))
}

func (l LoginPage) linksHTML() string {
	var sb strings.Builder
	for _, k := range l.Links {
		before := ""
		if k.Before != "" {
			before = html.EscapeString(k.Before) + " "
		}
		fmt.Fprintf(&sb, `<p class="filament-auth-foot">%s<a href="%s">%s</a></p>`, before, html.EscapeString(k.URL), html.EscapeString(k.Label))
	}
	return sb.String()
}

// renderLoginLayout is an auth page in the split or cover layout.
func (p *Panel) renderLoginLayout(ctx *Context, status int, pageTitle, heading, subtitle, body string) error {
	l, brand, esc := p.loginPage, p.BrandFor(ctx), html.EscapeString

	var css strings.Builder
	if okColor(l.Background) {
		fmt.Fprintf(&css, " --gf-auth-art: %s;", strings.TrimSpace(l.Background))
	}
	if okColor(l.TextColor) {
		fmt.Fprintf(&css, " --gf-auth-ink: %s;", strings.TrimSpace(l.TextColor))
	}
	face := ""
	if l.Font != "" {
		font := strings.ReplaceAll(cssSafe(l.Font), "'", "")
		if l.FontURL != "" {
			face = fmt.Sprintf("@font-face { font-family: '%s'; src: url('%s'); font-weight: 100 900; font-display: swap; } ",
				font, strings.ReplaceAll(cssSafe(l.FontURL), "'", "%27"))
		}
		fmt.Fprintf(&css, " --font-sans: '%s', ui-sans-serif, system-ui, sans-serif;", font)
	}
	head := ""
	if css.Len() > 0 {
		head = fmt.Sprintf("\n  <style>%sbody.filament-auth {%s }</style>", face, css.String())
	}

	mark, headline := "", l.Headline
	if brand.LogoURL != "" || brand.IconURL != "" {
		mark = p.brandMarkHTML(ctx)
	}
	name := fmt.Sprintf(`<div class="filament-auth-name">%s<p>%s</p></div>`, mark, esc(brand.Name))
	if headline == "" && l.Layout == LoginCover {
		headline, name = brand.Name, mark
	}
	if headline != "" {
		headline = fmt.Sprintf(`<p class="filament-auth-headline">%s</p>`, esc(headline))
	}
	picture, art := "", ""
	if l.ImageURL != "" {
		picture = fmt.Sprintf(`<img class="filament-auth-picture" src="%s" alt="">`, esc(l.ImageURL))
	}
	if l.Artwork != nil {
		if art = l.Artwork(ctx); art != "" {
			art = `<div class="filament-auth-artwork">` + art + `</div>`
		}
	}
	sub := ""
	if subtitle != "" && subtitle != "-" {
		sub = fmt.Sprintf(`<p class="filament-auth-sub">%s</p>`, esc(subtitle))
	}
	return p.renderAuthDocument(ctx, status, pageTitle, head, fmt.Sprintf(`<body class="filament-auth filament-auth-%s">
  <header class="filament-auth-art">%s%s<div class="filament-auth-lead">%s%s</div></header>
  <main class="filament-auth-side">
    <div class="filament-auth-form">
    <h1 class="filament-auth-title login-title">%s</h1>
    %s
    %s
    </div>
  </main>`, l.Layout, picture, name, headline, art, esc(heading), sub, body))
}
