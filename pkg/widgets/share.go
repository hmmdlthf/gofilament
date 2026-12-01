package widgets

import (
	"fmt"
	"html"
	"strings"

	"github.com/golaravel/golaravel/pkg/qrcode"

	"github.com/golaravel/gofilament/pkg/filament"
)

// ShareItem is a link to pass on: a referral link, an invite, a public
// page.
type ShareItem struct {
	Label string `json:"label"`
	URL   string `json:"url"`
	// Message goes with the link when shared (the share sheet's text).
	Message  string `json:"message,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
}

// ShareWidget shows links for the user to pass on, each with copy, share
// (the system share sheet where there is one) and a QR code to scan:
//
//	widgets.NewShareWidget("Your referral links").Items(func(ctx *filament.Context) []widgets.ShareItem {
//		return []widgets.ShareItem{{Label: "Main", URL: link, Message: "Try Acme"}}
//	})
type ShareWidget struct {
	BaseWidget
	heading     string
	description string
	noQR        bool
	empty       string
	provider    func(ctx *filament.Context) []ShareItem
}

// NewShareWidget makes a share widget with a heading.
func NewShareWidget(heading string) *ShareWidget {
	w := &ShareWidget{heading: heading, empty: "Nothing to share yet."}
	w.columnSpan = 2
	return w
}

// Description sets the text under the heading.
func (w *ShareWidget) Description(d string) *ShareWidget { w.description = d; return w }

// Items sets the links, evaluated per request.
func (w *ShareWidget) Items(fn func(ctx *filament.Context) []ShareItem) *ShareWidget {
	w.provider = fn
	return w
}

// WithoutQR hides the QR codes.
func (w *ShareWidget) WithoutQR() *ShareWidget { w.noQR = true; return w }

// EmptyText is shown when there are no links.
func (w *ShareWidget) EmptyText(t string) *ShareWidget { w.empty = t; return w }

// Span sets how many dashboard columns it takes.
func (w *ShareWidget) Span(columns int) *ShareWidget { w.columnSpan = columns; return w }

// Key sets the widget's id.
func (w *ShareWidget) Key(id string) *ShareWidget { w.id = id; return w }

// EvaluateItems returns the request's links (those with a URL).
func (w *ShareWidget) EvaluateItems(ctx *filament.Context) []ShareItem {
	if w.provider == nil {
		return nil
	}
	var out []ShareItem
	for _, it := range w.provider(ctx) {
		if it.URL != "" {
			out = append(out, it)
		}
	}
	return out
}

func (w *ShareWidget) WidgetType() string { return "share" }

// qrRows is the code as rows of '1' (dark) and '0', for clients that draw
// it themselves.
func qrRows(url string) []string {
	m, err := qrcode.Matrix(url)
	if err != nil {
		return nil
	}
	rows := make([]string, len(m))
	for y, r := range m {
		b := make([]byte, len(r))
		for x, dark := range r {
			b[x] = '0'
			if dark {
				b[x] = '1'
			}
		}
		rows[y] = string(b)
	}
	return rows
}

func (w *ShareWidget) ToWidgetDTO(ctx *filament.Context) map[string]any {
	items := []map[string]any{}
	for _, it := range w.EvaluateItems(ctx) {
		m := map[string]any{"label": it.Label, "url": it.URL, "message": it.Message, "subtitle": it.Subtitle}
		if !w.noQR {
			if rows := qrRows(it.URL); rows != nil {
				m["qr"] = rows
			}
		}
		items = append(items, m)
	}
	return map[string]any{
		"type":        "share",
		"heading":     w.heading,
		"description": w.description,
		"empty":       w.empty,
		"items":       items,
	}
}

func (w *ShareWidget) Render(ctx *filament.Context) string {
	items := w.EvaluateItems(ctx)
	var sb strings.Builder
	fmt.Fprintf(&sb, `<div class="filament-card filament-share-widget"><div style="margin-bottom: 1rem;"><h3 style="font-size: 1.125rem; font-weight: 600;">%s</h3>`, html.EscapeString(w.heading))
	if w.description != "" {
		fmt.Fprintf(&sb, `<p style="font-size: 0.875rem; color: var(--gray-500); margin-top: 0.25rem;">%s</p>`, html.EscapeString(w.description))
	}
	sb.WriteString(`</div>`)
	if len(items) == 0 {
		fmt.Fprintf(&sb, `<p style="font-size: 0.875rem; color: var(--gray-500);">%s</p></div>`, html.EscapeString(w.empty))
		return sb.String()
	}
	sb.WriteString(`<div style="display: flex; flex-direction: column; gap: 1rem;">`)
	for _, it := range items {
		u, msg := html.EscapeString(it.URL), html.EscapeString(it.Message)
		sb.WriteString(`<div class="filament-share-item" style="display: flex; gap: 1rem; align-items: flex-start; flex-wrap: wrap;">`)
		if !w.noQR {
			if svg, err := qrcode.SVG(it.URL, qrcode.Size(112)); err == nil {
				// Generated here from our own path data: safe to inline.
				fmt.Fprintf(&sb, `<div class="filament-share-qr" title="Scan to open" style="flex: none; width: 112px; height: 112px; border-radius: 0.5rem; overflow: hidden;">%s</div>`, svg)
			}
		}
		sb.WriteString(`<div style="flex: 1; min-width: 12rem;">`)
		if it.Label != "" {
			fmt.Fprintf(&sb, `<div style="font-weight: 600; font-size: 0.875rem;">%s</div>`, html.EscapeString(it.Label))
		}
		if it.Subtitle != "" {
			fmt.Fprintf(&sb, `<div style="font-size: 0.75rem; color: var(--gray-500);">%s</div>`, html.EscapeString(it.Subtitle))
		}
		fmt.Fprintf(&sb, `<input type="text" readonly value="%s" aria-label="Link" onclick="this.select()" style="width: 100%%; margin: 0.5rem 0; font-family: ui-monospace, monospace; font-size: 0.8125rem;" class="form-input">`, u)
		fmt.Fprintf(&sb, `<div style="display: flex; gap: 0.5rem; flex-wrap: wrap;">`+
			`<button type="button" class="btn btn-secondary btn-sm" data-url="%s" onclick="navigator.clipboard.writeText(this.dataset.url); Filament.notify({type:'info', title:'Link copied'});">Copy link</button>`+
			`<button type="button" class="btn btn-primary btn-sm" data-url="%s" data-text="%s" data-title="%s" onclick="var d=this.dataset; if(navigator.share){navigator.share({url:d.url,text:d.text||undefined,title:d.title||undefined}).catch(function(){})}else{navigator.clipboard.writeText(d.text?d.text+' '+d.url:d.url); Filament.notify({type:'info', title:'Link copied'})}">Share</button>`+
			`</div></div></div>`, u, u, msg, html.EscapeString(it.Label))
	}
	sb.WriteString(`</div></div>`)
	return sb.String()
}
