package widgets

import (
	"fmt"
	"github.com/golaravel/gofilament/pkg/icons"
	"html"
	"math"
	"strings"

	"github.com/golaravel/gofilament/pkg/filament"
)

// Stat represents an individual metric card.
type Stat struct {
	label           string
	value           string
	description     string
	descriptionIcon string
	color           string // success, danger, warning, primary, gray
	chart           []int
	values          []float64 // trend line (ChartValues); takes precedence over chart
	url             string    // click-through drilldown URL
	change          *float64  // % change against the comparison period
	changeCaption   string    // e.g. "vs last week"
	lowerIsBetter   bool      // a fall is good news (costs, returns, overdue)
}

// NewStat creates a new KPI stat metric.
func NewStat(label, value string) *Stat {
	return &Stat{
		label: label,
		value: value,
		color: "primary",
	}
}

func (s *Stat) Description(desc string) *Stat {
	s.description = desc
	return s
}

func (s *Stat) DescriptionIcon(icon string) *Stat {
	s.descriptionIcon = icon
	return s
}

func (s *Stat) Color(color string) *Stat {
	s.color = color
	return s
}

func (s *Stat) Chart(data []int) *Stat {
	s.chart = data
	return s
}

// ChartValues sets the stat's trend line from any numbers (amounts, not
// only counts). It replaces Chart.
func (s *Stat) ChartValues(values []float64) *Stat {
	s.values = values
	return s
}

func (s *Stat) URL(u string) *Stat {
	s.url = u
	return s
}

// Change shows the percentage change against a comparison period, e.g.
// Change(12.5, "vs last week") draws "+12.5% vs last week" with an up arrow.
func (s *Stat) Change(percent float64, caption ...string) *Stat {
	s.change = &percent
	if len(caption) > 0 {
		s.changeCaption = caption[0]
	}
	return s
}

// ChangeBetween computes the change from previous to current. Nothing is
// shown when previous is zero (there is nothing to compare with).
func (s *Stat) ChangeBetween(current, previous float64, caption ...string) *Stat {
	if previous == 0 {
		return s
	}
	return s.Change((current-previous)/math.Abs(previous)*100, caption...)
}

// LowerIsBetter colours a fall green and a rise red (costs, returns, debts).
func (s *Stat) LowerIsBetter() *Stat {
	s.lowerIsBetter = true
	return s
}

// GetChange returns the percentage change, if one was set.
func (s *Stat) GetChange() (float64, bool) {
	if s.change == nil {
		return 0, false
	}
	return *s.change, true
}

func (s *Stat) GetLabel() string {
	return s.label
}

func (s *Stat) GetValue() string {
	return s.value
}

func (s *Stat) GetURL() string {
	return s.url
}

// trend is the stat's trend line as numbers.
func (s *Stat) trend() []float64 {
	if len(s.values) > 0 {
		return s.values
	}
	out := make([]float64, 0, len(s.chart))
	for _, v := range s.chart {
		out = append(out, float64(v))
	}
	return out
}

// changeText is the change as shown, e.g. "+12.5% vs last week".
func (s *Stat) changeText() string {
	if s.change == nil {
		return ""
	}
	t := fmt.Sprintf("%+.1f%%", *s.change)
	if s.changeCaption != "" {
		t += " " + s.changeCaption
	}
	return t
}

func (s *Stat) renderSparkline() string {
	values := s.trend()
	if len(values) < 2 {
		return ""
	}

	minVal := values[0]
	maxVal := values[0]
	for _, v := range values {
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	diff := maxVal - minVal
	if diff == 0 {
		diff = 1
	}

	const width, height = 72, 28
	step := float64(width) / float64(len(values)-1)

	var points []string
	for i, v := range values {
		// Invert y because SVG y goes downwards
		y := float64(height-2) - (v-minVal)/diff*float64(height-4)
		points = append(points, fmt.Sprintf("%.1f,%.1f", float64(i)*step, y))
	}
	line := strings.Join(points, " ")
	return fmt.Sprintf(`<svg class="stat-spark" width="%d" height="%d" viewBox="0 0 %d %d" aria-hidden="true"><polygon points="%s %d,%d 0,%d" /><polyline points="%s" /></svg>`,
		width, height, width, height, line, width, height, height, line)
}

// StatsOverviewWidget renders a grid of Stat cards with sparklines.
type StatsOverviewWidget struct {
	BaseWidget
	statsProvider func(ctx *filament.Context) []Stat
}

func NewStatsOverviewWidget(provider func(ctx *filament.Context) []Stat) *StatsOverviewWidget {
	w := &StatsOverviewWidget{
		statsProvider: provider,
	}
	w.columnSpan = 3
	return w
}

func (w *StatsOverviewWidget) EvaluateStats(ctx *filament.Context) []Stat {
	if w.statsProvider == nil {
		return nil
	}
	return w.statsProvider(ctx)
}

func (w *StatsOverviewWidget) EvaluateStatsMap(ctx *filament.Context) []map[string]any {
	stats := w.EvaluateStats(ctx)
	var result []map[string]any
	for _, s := range stats {
		result = append(result, map[string]any{
			"label":            s.label,
			"value":            s.value,
			"description":      s.description,
			"description_icon": s.descriptionIcon,
			"color":            s.color,
			"chart":            s.trend(),
			"url":              s.url,
			"change":           s.change,
			"change_caption":   s.changeCaption,
			"lower_is_better":  s.lowerIsBetter,
		})
	}
	return result
}

func (w *StatsOverviewWidget) WidgetType() string {
	return "stats_overview"
}

func (w *StatsOverviewWidget) ToWidgetDTO(ctx *filament.Context) map[string]any {
	return map[string]any{
		"type":  "stats_overview",
		"stats": w.EvaluateStatsMap(ctx),
	}
}

func (w *StatsOverviewWidget) Render(ctx *filament.Context) string {
	if w.statsProvider == nil {
		return ""
	}

	stats := w.statsProvider(ctx)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`<div class="filament-stats-box"><div class="filament-stats" style="--stats: %d; --stats-half: %d;">`, max(1, min(4, len(stats))), max(1, min(2, len(stats)))))

	for _, s := range stats {
		descHTML := ""
		if s.change != nil {
			tone, icon := "success", "trending_up"
			if (*s.change >= 0) == s.lowerIsBetter {
				tone = "danger"
			}
			switch {
			case *s.change == 0:
				tone, icon = "gray", "trending_flat"
			case *s.change < 0:
				icon = "trending_down"
			}
			percent, caption, _ := strings.Cut(s.changeText(), " ")
			if caption != "" {
				caption = " " + html.EscapeString(caption)
			}
			descHTML += fmt.Sprintf(`<div class="stat-change"><span class="stat-tone-%s">%s<b>%s</b></span>%s</div>`,
				tone, icons.SVG(icon), html.EscapeString(percent), caption)
		}
		if s.description != "" {
			icon := ""
			if s.descriptionIcon != "" {
				icon = icons.SVG(s.descriptionIcon)
			}
			descHTML += fmt.Sprintf(`<div class="stat-description">%s%s</div>`, icon, html.EscapeString(s.description))
		}

		open, chevron, end := `<div class="stat-card filament-card">`, "", `</div>`
		if s.url != "" {
			open = fmt.Sprintf(`<a href="%s" class="stat-card filament-card">`, html.EscapeString(s.url))
			chevron, end = icons.SVG("chevron_right"), `</a>`
		}
		// the colour goes on an inner element: the card's own tag is a hook for app styles
		sb.WriteString(fmt.Sprintf(`
%s<div class="stat-body stat-tone-%s">
  <div class="stat-label"><i class="stat-dot"></i><span>%s</span>%s</div>
  <div class="stat-row"><div class="stat-value">%s</div>%s</div>
  %s
</div>%s`,
			open, statTone(s.color), html.EscapeString(s.label), chevron,
			html.EscapeString(s.value), s.renderSparkline(), descHTML, end))
	}

	sb.WriteString(`</div></div>`)
	return sb.String()
}

// statTone is the stat's colour as a class the stylesheet knows.
func statTone(color string) string {
	switch color {
	case "danger", "warning", "success", "info", "gray", "accent":
		return color
	}
	return "primary"
}
