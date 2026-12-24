package filament

import (
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/golaravel/gofilament/pkg/icons"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

// Meter is a number that stays in sight in the top bar, such as the credits
// a tenant has left. Pressing it shows Rows and Links.
type Meter struct {
	Label string `json:"label"` // what it counts: "AI credits"
	Value string `json:"value"` // shown in the bar: "1,240"
	Icon  string `json:"icon,omitempty"`
	// Color is "" (normal), "warning" or "danger".
	Color string `json:"color,omitempty"`
	// Percent, when set, draws a bar of how much is used (0 to 100).
	Percent *int        `json:"percent,omitempty"`
	Rows    []MeterRow  `json:"rows,omitempty"`
	Note    string      `json:"note,omitempty"`
	Links   []MeterLink `json:"links,omitempty"`
}

// MeterRow is one line of a Meter's details.
type MeterRow struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// MeterLink opens a screen of the panel from a Meter. URL starts with the
// panel's path. Leave out links the user may not open.
type MeterLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// TopbarMeter puts a number in the top bar of every screen, in the web panel
// and the Flutter admin. fn runs for each signed-in user; nil shows nothing.
// An error hides the meter and never breaks the page.
func (p *Panel) TopbarMeter(fn func(ctx *Context) (*Meter, error)) *Panel {
	p.topbarMeter = fn
	return p
}

func (p *Panel) meter(ctx *Context) *Meter {
	if p.topbarMeter == nil || ctx == nil || ctx.User() == nil {
		return nil
	}
	m, err := p.topbarMeter(ctx)
	if err != nil || m == nil {
		return nil
	}
	if m.Percent != nil {
		pct := min(max(*m.Percent, 0), 100)
		m.Percent = &pct
	}
	return m
}

// registerMeterRoute mounts GET api/meter, which the Flutter admin reads:
// {"meter": {...}} or {"meter": null}.
func (p *Panel) registerMeterRoute(r *router.Router) {
	if p.topbarMeter == nil {
		return
	}
	path := p.path + "/api/meter"
	r.OPTIONS(path, func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		return c.NoContent(http.StatusNoContent)
	})
	r.GET(path, func(c *gcontext.Context) error {
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"meter": p.meter(ctx)})
	})
}

func (p *Panel) renderMeterHTML(ctx *Context) string {
	m := p.meter(ctx)
	if m == nil {
		return ""
	}
	class := "filament-tenant-btn filament-meter-btn"
	if m.Color == "warning" || m.Color == "danger" {
		class += " filament-meter-" + m.Color
	}
	esc := html.EscapeString
	var sb strings.Builder
	fmt.Fprintf(&sb, `<details class="filament-dropdown filament-meter"><summary class="%s" title="%s" aria-label="%s: %s">%s<span>%s</span></summary><div class="filament-menu"><div class="filament-menu-head">%s</div>`,
		class, esc(m.Label), esc(m.Label), esc(m.Value), icons.SVG(m.Icon), esc(m.Value), esc(m.Label))
	if m.Percent != nil {
		fmt.Fprintf(&sb, `<div class="filament-meter-bar" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="%d" aria-label="%s"><span style="width: %d%%"></span></div>`,
			*m.Percent, esc(m.Label), *m.Percent)
	}
	for _, row := range m.Rows {
		fmt.Fprintf(&sb, `<div class="filament-meter-row"><span>%s</span><strong>%s</strong></div>`, esc(row.Label), esc(row.Value))
	}
	if m.Note != "" {
		fmt.Fprintf(&sb, `<p class="filament-meter-note">%s</p>`, esc(m.Note))
	}
	for _, l := range m.Links {
		fmt.Fprintf(&sb, `<a href="%s">%s</a>`, esc(l.URL), esc(l.Label))
	}
	sb.WriteString(`</div></details>`)
	return sb.String()
}
