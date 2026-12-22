package forms

import (
	"fmt"
	"html"
	"strings"

	"context"
)

// SectionComponent groups form fields inside a bordered card container.
type SectionComponent struct {
	heading      string
	description  string
	columns      int
	collapsible  bool
	hiddenOnEdit bool
	schema       []Component
	visibleWhen  *Condition
	gate         func(ctx context.Context) bool
}

func Section(heading string) *SectionComponent {
	return &SectionComponent{
		heading: heading,
		columns: 1,
		schema:  make([]Component, 0),
	}
}

func (s *SectionComponent) GetName() string {
	return ""
}

func (s *SectionComponent) Description(d string) *SectionComponent {
	s.description = d
	return s
}

func (s *SectionComponent) Columns(c int) *SectionComponent {
	s.columns = c
	return s
}

func (s *SectionComponent) Collapsible(c ...bool) *SectionComponent {
	s.collapsible = len(c) == 0 || c[0]
	return s
}

// HiddenOnEdit hides the section and all of its fields on edit forms.
func (s *SectionComponent) HiddenOnEdit(h ...bool) *SectionComponent {
	s.hiddenOnEdit = len(h) == 0 || h[0]
	return s
}

func (s *SectionComponent) Schema(components ...Component) *SectionComponent {
	s.schema = components
	return s
}

func (s *SectionComponent) GetSchema() []Component {
	return s.schema
}

func (s *SectionComponent) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	var body strings.Builder
	colClass := fmt.Sprintf("grid-cols-%d", s.columns)
	body.WriteString(fmt.Sprintf(`<div class="grid %s">`, colClass))
	for _, comp := range s.schema {
		body.WriteString(renderChild(ctx, comp, state, errors))
	}
	body.WriteString(`</div>`)

	descHTML := ""
	if s.description != "" {
		descHTML = fmt.Sprintf(`<p class="filament-description">%s</p>`, html.EscapeString(s.description))
	}

	return fmt.Sprintf(`
<div class="filament-card">
  <div style="margin-bottom: 0.875rem;">
    <h3 class="filament-card-title">%s</h3>
    %s
  </div>
  %s
</div>`,
		html.EscapeString(s.heading),
		descHTML,
		body.String(),
	)
}

// ----------------------------------------------------
// Grid
// ----------------------------------------------------

type GridComponent struct {
	columns      int
	hiddenOnEdit bool
	schema       []Component
	visibleWhen  *Condition
	gate         func(ctx context.Context) bool
}

func Grid(columns int) *GridComponent {
	return &GridComponent{
		columns: columns,
		schema:  make([]Component, 0),
	}
}

func (g *GridComponent) GetName() string {
	return ""
}

func (g *GridComponent) Schema(components ...Component) *GridComponent {
	g.schema = components
	return g
}

// HiddenOnEdit hides the grid and all of its fields on edit forms.
func (g *GridComponent) HiddenOnEdit(h ...bool) *GridComponent {
	g.hiddenOnEdit = len(h) == 0 || h[0]
	return g
}

func (g *GridComponent) GetSchema() []Component {
	return g.schema
}

func (g *GridComponent) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	var body strings.Builder
	colClass := fmt.Sprintf("grid-cols-%d", g.columns)
	body.WriteString(fmt.Sprintf(`<div class="grid %s">`, colClass))
	for _, comp := range g.schema {
		body.WriteString(renderChild(ctx, comp, state, errors))
	}
	body.WriteString(`</div>`)
	return body.String()
}

// ----------------------------------------------------
// Tabs & Tab
// ----------------------------------------------------

type TabComponent struct {
	name   string
	label  string
	badge  string
	schema []Component
}

func Tab(name string) *TabComponent {
	return &TabComponent{
		name:   name,
		label:  name,
		schema: make([]Component, 0),
	}
}

func (t *TabComponent) Label(l string) *TabComponent {
	t.label = l
	return t
}

func (t *TabComponent) Badge(b string) *TabComponent {
	t.badge = b
	return t
}

func (t *TabComponent) Schema(components ...Component) *TabComponent {
	t.schema = components
	return t
}

type TabsComponent struct {
	tabs []*TabComponent
}

func Tabs(tabs ...*TabComponent) *TabsComponent {
	return &TabsComponent{tabs: tabs}
}

func (t *TabsComponent) GetName() string {
	return ""
}

func (t *TabsComponent) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	if len(t.tabs) == 0 {
		return ""
	}

	active := 0
	for i, tab := range t.tabs {
		if hasErrorIn(tab.schema, errors) {
			active = i
			break
		}
	}

	var nav strings.Builder
	var content strings.Builder

	nav.WriteString(`<div class="gf-tabs" role="tablist">`)
	for i, tab := range t.tabs {
		on, display := "", "none"
		if i == active {
			on, display = " is-current", "block"
		}
		badgeHTML := ""
		if tab.badge != "" {
			badgeHTML = fmt.Sprintf(` <span class="badge badge-gray">%s</span>`, html.EscapeString(tab.badge))
		}
		fmt.Fprintf(&nav, `<button type="button" role="tab" class="gf-tab%s" data-step-go="%d" aria-selected="%t">%s%s</button>`,
			on, i+1, i == active, html.EscapeString(tab.label), badgeHTML)

		var tabBody strings.Builder
		for _, comp := range tab.schema {
			tabBody.WriteString(renderChild(ctx, comp, state, errors))
		}
		fmt.Fprintf(&content, `<div role="tabpanel" data-step-pane="%d" style="display: %s;">%s</div>`, i+1, display, tabBody.String())
	}
	nav.WriteString(`</div>`)

	return fmt.Sprintf(`<div class="filament-card" data-steps="tabs" data-step="%d">%s%s</div>`, active+1, nav.String(), content.String())
}
