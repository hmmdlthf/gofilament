package filament

import (
	"bytes"
	"context"
	"html"
	"log"
	"net/http"

	"github.com/golaravel/gofilament/pkg/forms"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/guide"
	"github.com/hmmdlthf/golaravel/pkg/router"
	gosupport "github.com/hmmdlthf/golaravel/pkg/support"
)

// webHelpGuard protects the web panel's help chat and guide, which sign in
// with the session cookie: a request that changes state must come from this
// origin and carry the panel's CSRF token (widget.js and guide.js send it as
// X-XSRF-TOKEN from the page's csrf-token meta tag).
func (p *Panel) webHelpGuard(c *gcontext.Context) error {
	switch c.Request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if !p.checkCrossOrigin(c) || !p.VerifyCSRF(c) {
		_ = c.JSON(http.StatusForbidden, map[string]string{"error": "csrf"})
		return ErrAccessDenied
	}
	return nil
}

// mountWebHelp serves the help chat at <panel path>/help, and the guide at
// <panel path>/help/guide when the panel has one, for the web panel's own
// pages. The user is the same as under <panel>/api/help (helpIdentity reads
// the session cookie outside <panel>/api), so a ticket started in one admin
// continues in the other. No CORS headers: only the panel's own pages call
// it. The API mount is always the first mount of the service, so this one
// never broadcasts.
func (p *Panel) mountWebHelp(r *router.Router, svc *gosupport.Service) {
	if p.hasSlug("help") {
		// The resource or page owns <panel>/help/...: the chat would take
		// its record and sub-pages. Keep it; the Flutter admin's chat at
		// <panel>/api/help is unaffected.
		log.Printf("filament: panel %s has a resource or page slugged \"help\"; the web help chat is off", p.id)
		return
	}
	p.helpWebURL = p.panelBase() + "/help" // "/help" for a root panel, never "//help"
	web := r.Group("", p.webHelpGuard)
	gosupport.Mount(web, p.helpWebURL, svc, gosupport.Options{User: p.helpIdentity, SkipBroadcast: true})
	if p.supportGuide != nil {
		p.helpWebGuideURL = p.helpWebURL + "/guide"
		guide.Mount(web, p.helpWebGuideURL, p.supportGuide, guide.Options{User: p.helpIdentity})
	}
}

// helpWidgetOn reports whether the page shows the help chat: the web mount is
// on, someone is signed in, and the chat would serve them. A page may be open
// to a user the chat refuses (the verify-email notice is exempt from the
// verification rule, /help is not), so the panel's access rules are asked
// for the chat's own path, as helpIdentity will ask them.
func (p *Panel) helpWidgetOn(ctx *Context) bool {
	if p.helpWebURL == "" || ctx == nil || ctx.User() == nil || ctx.Context == nil || ctx.Request == nil {
		return false
	}
	c := ctx.Context
	orig := c.Request
	probe := orig.Clone(orig.Context())
	probe.Method = http.MethodGet
	probe.URL.Path = p.helpWebURL + "/config"
	c.Request = probe
	refused := p.accessRefusal(c, ctx) != nil
	c.Request = orig
	return !refused
}

// helpHeadHTML is the csrf-token meta tag widget.js and guide.js read, on
// pages that show the help chat.
func (p *Panel) helpHeadHTML(ctx *Context) string {
	if !p.helpWidgetOn(ctx) {
		return ""
	}
	return `<meta name="csrf-token" content="` + html.EscapeString(p.CSRFToken(ctx.Context)) + `">`
}

// helpWidgetHTML is GoLaravel's chat widget (a floating button and its panel),
// in the page's language and the panel's colours (filament.css), with the guide's endpoint when the panel has one.
func (p *Panel) helpWidgetHTML(ctx *Context) string {
	if !p.helpWidgetOn(ctx) {
		return ""
	}
	var buf bytes.Buffer
	props := p.helpChatFor(ctx.Locale()).widgetProps()
	props.Endpoint, props.Lang, props.Guide = p.helpWebURL, ctx.Locale(), p.helpWebGuideURL
	if err := gosupport.Widget(props).Render(ctx.GoContext(), &buf); err != nil {
		return ""
	}
	return buf.String()
}

// webScreenAliases reports whether the web panel also answers the walkthrough
// screens' addresses (<panel>/resources/<slug> and .../new, the Flutter
// admin's locations that GuideScreens lists). guide.js checks the page
// address, so these are the pages themselves, not redirects. Off for Flutter
// panels and when a resource or page is itself slugged "resources".
func (p *Panel) webScreenAliases() bool {
	return !p.IsFlutter() && p.IsSupportEnabled() && !p.hasSlug("resources")
}

// hasSlug reports whether a resource or page of the panel is slugged slug.
func (p *Panel) hasSlug(slug string) bool {
	for _, res := range p.resources {
		if res.Slug() == slug {
			return true
		}
	}
	for _, pg := range p.pages {
		if pg.Slug() == slug {
			return true
		}
	}
	return false
}

// guideAttr is the data-guide attribute for key, or "" when guide.js would
// refuse the key.
func guideAttr(key string) string {
	if !forms.ValidGuideKey(key) {
		return ""
	}
	return ` data-guide="` + key + `"`
}

// pageGuideKey is the sidebar mark of a page: nav.pages.<id> with the Flutter
// admin's page ID when the page has one, else its slug.
func pageGuideKey(pg PageInterface) string {
	if fp, ok := pg.(FlutterPager); ok {
		return "nav.pages." + fp.FlutterPage().ID
	}
	return "nav.pages." + pg.Slug()
}

// guideFormContext is the context a resource form renders with, so its fields
// carry the walkthrough marks form.<slug>.<field>.
func (r *BaseResource[T]) guideFormContext(ctx *Context) context.Context {
	return forms.WithGuidePrefix(ctx.GoContext(), "form."+r.slug)
}
