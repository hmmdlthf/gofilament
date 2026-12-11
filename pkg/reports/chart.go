package reports

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Series is one set of values on a chart, one value per label.
type Series struct {
	Name   string
	Values []float64
	// Slot is the colour, 1 to 8, from the fixed categorical order. 0 takes
	// the series' position. Give a series the same slot on every chart it
	// appears in, so that its colour follows it.
	Slot int
	// Line draws the series as a line on a bar chart.
	Line bool
	// Dashed draws a line dashed: a budget, a target, a forecast.
	Dashed bool
	// Muted draws the series in gray: context for the series that matter.
	Muted bool
	// Step, 1 to 5, colours the series as a step of one hue, light to dark:
	// for series that are in an order (age bands, tiers), where the colour
	// should show the order. It replaces Slot.
	Step int
}

// Chart is a bar or line chart over a list of labels (months, programmes).
type Chart struct {
	title, subtitle string
	line            bool
	labels          []string
	series          []Series
	stacked         bool
	area            bool
	width, height   int
	format          func(float64) string
	axis            func(float64) string
	links           []string
	refName         string
	refValue        float64
	hasRef          bool
	mark            int // index of a label to mark with a rule ("today"), -1 for none
	markName        string
	note            string
}

// NewBarChart starts a bar chart. With several series the bars sit side by
// side; call Stacked to stack them.
func NewBarChart(title string) *Chart {
	return &Chart{title: title, width: 720, height: 280, format: Number, axis: Compact, mark: -1}
}

// NewLineChart starts a line chart.
func NewLineChart(title string) *Chart {
	c := NewBarChart(title)
	c.line = true
	return c
}

// Subtitle sets the line under the title: what is plotted, in which unit.
func (c *Chart) Subtitle(s string) *Chart { c.subtitle = s; return c }

// Labels sets the categories along the bottom.
func (c *Chart) Labels(labels ...string) *Chart { c.labels = labels; return c }

// Add adds a series.
func (c *Chart) Add(s ...Series) *Chart { c.series = append(c.series, s...); return c }

// Stacked stacks the bar series on top of one another.
func (c *Chart) Stacked() *Chart { c.stacked = true; return c }

// Area fills under the line of a single-series line chart.
func (c *Chart) Area() *Chart { c.area = true; return c }

// Size sets the drawing size in pixels at full scale. The chart scales to
// the width of its container. The default is 720 by 280.
func (c *Chart) Size(width, height int) *Chart { c.width, c.height = width, height; return c }

// Format sets how values are written in the tooltip and the table view.
func (c *Chart) Format(fn func(float64) string) *Chart { c.format = fn; return c }

// AxisFormat sets how the axis ticks are written. The default is Compact.
func (c *Chart) AxisFormat(fn func(float64) string) *Chart { c.axis = fn; return c }

// Links makes each label's column a link, one URL per label ("" for none).
func (c *Chart) Links(urls ...string) *Chart { c.links = urls; return c }

// Reference draws a dashed line across the chart at value, named at its end:
// a limit, a target, an average.
func (c *Chart) Reference(name string, value float64) *Chart {
	c.refName, c.refValue, c.hasRef = name, value, true
	return c
}

// MarkLabel draws a vertical rule at a label, named at the top: "today".
func (c *Chart) MarkLabel(index int, name string) *Chart { c.mark, c.markName = index, name; return c }

// Note sets a line of small print under the chart.
func (c *Chart) Note(s string) *Chart { c.note = s; return c }

func slotOf(s Series, i int) int {
	if s.Slot >= 1 && s.Slot <= 8 {
		return s.Slot
	}
	return i%8 + 1
}

func colorOf(s Series, i int) string {
	if s.Muted {
		return "var(--rp-muted)"
	}
	if s.Step >= 1 && s.Step <= 5 {
		return fmt.Sprintf("var(--rp-o%d)", s.Step)
	}
	return fmt.Sprintf("var(--rp-s%d)", slotOf(s, i))
}

type tipRow struct {
	C string `json:"c"` // colour
	N string `json:"n"` // name
	V string `json:"v"` // value
	L bool   `json:"l,omitempty"`
}

type tip struct {
	T string   `json:"t"`
	R []tipRow `json:"r"`
}

func tipAttr(t tip) string {
	b, _ := json.Marshal(t)
	return esc(string(b))
}

// Render draws the chart.
func (c *Chart) Render() string {
	n := len(c.labels)
	var b strings.Builder
	b.WriteString(`<figure class="rp-chart">`)
	c.head(&b)
	if n == 0 || len(c.series) == 0 {
		b.WriteString(`<div class="rp-empty">Nothing to show for this selection.</div></figure>`)
		return b.String()
	}

	// Scale.
	lo, hi := 0.0, 0.0
	for i := 0; i < n; i++ {
		pos, neg := 0.0, 0.0
		for _, s := range c.series {
			v := at(s.Values, i)
			if c.stacked && !s.Line && !c.line {
				if v >= 0 {
					pos += v
				} else {
					neg += v
				}
				continue
			}
			hi, lo = math.Max(hi, v), math.Min(lo, v)
		}
		hi, lo = math.Max(hi, pos), math.Min(lo, neg)
	}
	if c.hasRef {
		hi, lo = math.Max(hi, c.refValue), math.Min(lo, c.refValue)
	}
	min, max, step := niceScale(lo, hi, 4)

	W, H := float64(c.width), float64(c.height)
	left, right, top, bottom := 46.0, 14.0, 14.0, 26.0
	if c.hasRef {
		right = 14 + 6.2*float64(len(c.refName)+len(c.axis(c.refValue))+1)
		if right > 150 {
			right = 150
		}
	}
	pw, ph := W-left-right, H-top-bottom
	y := func(v float64) float64 { return top + ph*(1-(v-min)/(max-min)) }
	band := pw / float64(n)
	cx := func(i int) float64 { return left + band*(float64(i)+0.5) }

	fmt.Fprintf(&b, `<svg class="rp-svg" viewBox="0 0 %d %d" role="img" aria-label="%s">`, c.width, c.height, esc(c.title))
	// Grid and y ticks.
	for v := min; v <= max+step/2; v += step {
		cls := "rp-grid"
		if math.Abs(v) < step/1000 {
			cls = "rp-axis"
		}
		fmt.Fprintf(&b, `<line class="%s" x1="%s" x2="%s" y1="%s" y2="%s"/>`, cls, f1(left), f1(W-right), f1(y(v)), f1(y(v)))
		fmt.Fprintf(&b, `<text class="rp-tick" x="%s" y="%s" text-anchor="end">%s</text>`, f1(left-6), f1(y(v)+3.5), esc(c.axis(v)))
	}
	// X labels: as many as fit.
	longest := 0
	for _, l := range c.labels {
		if len(l) > longest {
			longest = len(l)
		}
	}
	every := int(math.Ceil((float64(longest)*6.0 + 10) / band))
	if every < 1 {
		every = 1
	}
	for i, l := range c.labels {
		if i%every != 0 && !(i == n-1 && (n-1)%every > every/2) {
			continue
		}
		fmt.Fprintf(&b, `<text class="rp-tick" x="%s" y="%s" text-anchor="middle">%s</text>`, f1(cx(i)), f1(H-8), esc(l))
	}

	// Bars.
	var bars []int
	for si, s := range c.series {
		if !c.line && !s.Line {
			bars = append(bars, si)
		}
	}
	if len(bars) > 0 {
		if c.stacked {
			bw := math.Min(24, band*0.62)
			for i := 0; i < n; i++ {
				pos, neg := 0.0, 0.0
				lastPos := -1
				for _, si := range bars {
					if at(c.series[si].Values, i) > 0 {
						lastPos = si
					}
				}
				for _, si := range bars {
					v := at(c.series[si].Values, i)
					if v == 0 {
						continue
					}
					var y0, y1 float64
					if v > 0 {
						y0, y1 = y(pos), y(pos+v)
						pos += v
					} else {
						y0, y1 = y(neg+v), y(neg)
						neg += v
					}
					h := math.Abs(y0 - y1)
					yTop := math.Min(y0, y1)
					if h > 3 {
						// A 2px gap in the surface colour separates the segments.
						h -= 2
						if v > 0 {
							yTop += 2
						}
					}
					r := 0.0
					if si == lastPos && h > 5 {
						r = 4
					}
					b.WriteString(barPath(cx(i)-bw/2, yTop, bw, h, r, colorOf(c.series[si], si)))
				}
			}
		} else {
			m := float64(len(bars))
			bw := math.Min(24, (band*0.72-2*(m-1))/m)
			if bw < 2 {
				bw = 2
			}
			total := bw*m + 2*(m-1)
			for i := 0; i < n; i++ {
				for k, si := range bars {
					v := at(c.series[si].Values, i)
					if v == 0 {
						continue
					}
					x := cx(i) - total/2 + float64(k)*(bw+2)
					if v > 0 {
						b.WriteString(barPath(x, y(v), bw, y(0)-y(v), 4, colorOf(c.series[si], si)))
					} else {
						b.WriteString(barPathDown(x, y(0), bw, y(v)-y(0), 4, colorOf(c.series[si], si)))
					}
				}
			}
		}
	}

	// Reference line: over the bars, under the lines.
	if c.hasRef {
		fmt.Fprintf(&b, `<line class="rp-ref" x1="%s" x2="%s" y1="%s" y2="%s"/>`, f1(left), f1(W-right), f1(y(c.refValue)), f1(y(c.refValue)))
		fmt.Fprintf(&b, `<text class="rp-tick" x="%s" y="%s">%s %s</text>`, f1(W-right+5), f1(y(c.refValue)+3.5), esc(c.refName), esc(c.axis(c.refValue)))
	}
	if c.mark >= 0 && c.mark < n {
		fmt.Fprintf(&b, `<line class="rp-ref" x1="%s" x2="%s" y1="%s" y2="%s"/>`, f1(cx(c.mark)), f1(cx(c.mark)), f1(top), f1(top+ph))
		anchor, dx := "start", 5.0
		if c.mark > n/2 {
			anchor, dx = "end", -5.0
		}
		fmt.Fprintf(&b, `<text class="rp-tick" x="%s" y="%s" text-anchor="%s">%s</text>`, f1(cx(c.mark)+dx), f1(top+9), anchor, esc(c.markName))
	}

	// Lines.
	for si, s := range c.series {
		if !c.line && !s.Line {
			continue
		}
		col := colorOf(s, si)
		var d strings.Builder
		last := -1
		for i := 0; i < n && i < len(s.Values); i++ {
			if math.IsNaN(s.Values[i]) {
				continue
			}
			cmd := "L"
			if last < 0 {
				cmd = "M"
			}
			fmt.Fprintf(&d, "%s%s %s", cmd, f1(cx(i)), f1(y(s.Values[i])))
			last = i
		}
		if last < 0 {
			continue
		}
		if c.area && len(c.series) == 1 {
			fmt.Fprintf(&b, `<path d="%sL%s %sL%s %sZ" fill="%s" opacity="0.1"/>`, d.String(), f1(cx(last)), f1(y(0)), f1(cx(0)), f1(y(0)), col)
		}
		dash := ""
		if s.Dashed {
			dash = ` stroke-dasharray="6 4"`
		}
		fmt.Fprintf(&b, `<path class="rp-line" d="%s" stroke="%s"%s/>`, d.String(), col, dash)
		if !s.Dashed {
			fmt.Fprintf(&b, `<circle class="rp-dot" cx="%s" cy="%s" r="4" fill="%s"/>`, f1(cx(last)), f1(y(s.Values[last])), col)
		}
	}

	// One hover column per label: the tooltip lists every series there.
	for i := 0; i < n; i++ {
		t := tip{T: c.labels[i]}
		for si, s := range c.series {
			if i >= len(s.Values) || math.IsNaN(s.Values[i]) {
				continue
			}
			t.R = append(t.R, tipRow{C: colorOf(s, si), N: s.Name, V: c.format(s.Values[i]), L: c.line || s.Line})
		}
		href := ""
		if i < len(c.links) && c.links[i] != "" {
			href = fmt.Sprintf(` data-href="%s"`, esc(c.links[i]))
		}
		fmt.Fprintf(&b, `<g class="rp-hit" tabindex="0" data-tip="%s"%s><rect x="%s" y="%s" width="%s" height="%s"/>`,
			tipAttr(t), href, f1(left+band*float64(i)), f1(top), f1(band), f1(ph))
		if c.line {
			fmt.Fprintf(&b, `<line class="rp-cross" x1="%s" x2="%s" y1="%s" y2="%s"/>`, f1(cx(i)), f1(cx(i)), f1(top), f1(top+ph))
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</svg>`)
	c.table(&b)
	if c.note != "" {
		fmt.Fprintf(&b, `<figcaption class="rp-note">%s</figcaption>`, esc(c.note))
	}
	b.WriteString(`</figure>`)
	return b.String()
}

func (c *Chart) head(b *strings.Builder) {
	b.WriteString(`<div class="rp-chart-head"><div>`)
	if c.title != "" {
		fmt.Fprintf(b, `<h3 class="rp-h">%s</h3>`, esc(c.title))
	}
	if c.subtitle != "" {
		fmt.Fprintf(b, `<p class="rp-sub">%s</p>`, esc(c.subtitle))
	}
	b.WriteString(`</div><button type="button" class="rp-toggle" data-rp-toggle aria-pressed="false" title="Show the numbers as a table">Table</button></div>`)
	if len(c.series) >= 2 {
		b.WriteString(`<div class="rp-legend">`)
		for si, s := range c.series {
			key := "rp-key"
			if c.line || s.Line {
				key = "rp-key rp-key-line"
				if s.Dashed {
					key += " rp-key-dash"
				}
			}
			fmt.Fprintf(b, `<span><i class="%s" style="--c:%s"></i>%s</span>`, key, colorOf(s, si), esc(s.Name))
		}
		b.WriteString(`</div>`)
	}
}

// table writes the table view: the same numbers, readable without hovering.
func (c *Chart) table(b *strings.Builder) {
	b.WriteString(`<div class="rp-tableview"><table class="rp-table"><thead><tr><th></th>`)
	for _, s := range c.series {
		fmt.Fprintf(b, `<th class="rp-num">%s</th>`, esc(s.Name))
	}
	b.WriteString(`</tr></thead><tbody>`)
	for i, l := range c.labels {
		fmt.Fprintf(b, `<tr><td>%s</td>`, esc(l))
		for _, s := range c.series {
			v := ""
			if i < len(s.Values) && !math.IsNaN(s.Values[i]) {
				v = c.format(s.Values[i])
			}
			fmt.Fprintf(b, `<td class="rp-num">%s</td>`, esc(v))
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
}

func at(v []float64, i int) float64 {
	if i < len(v) && !math.IsNaN(v[i]) {
		return v[i]
	}
	return 0
}

// barPath draws a bar that grows upward: rounded at the top, square at the
// baseline.
func barPath(x, y, w, h, r float64, fill string) string {
	if h <= 0 {
		return ""
	}
	if r > h {
		r = h
	}
	if r > w/2 {
		r = w / 2
	}
	return fmt.Sprintf(`<path d="M%s %sV%sQ%s %s %s %sH%sQ%s %s %s %sV%sZ" fill="%s"/>`,
		f1(x), f1(y+h), f1(y+r), f1(x), f1(y), f1(x+r), f1(y), f1(x+w-r), f1(x+w), f1(y), f1(x+w), f1(y+r), f1(y+h), fill)
}

// barPathDown draws a bar that grows downward from the baseline.
func barPathDown(x, y, w, h, r float64, fill string) string {
	if h <= 0 {
		return ""
	}
	if r > h {
		r = h
	}
	if r > w/2 {
		r = w / 2
	}
	return fmt.Sprintf(`<path d="M%s %sV%sQ%s %s %s %sH%sQ%s %s %s %sV%sZ" fill="%s"/>`,
		f1(x), f1(y), f1(y+h-r), f1(x), f1(y+h), f1(x+r), f1(y+h), f1(x+w-r), f1(x+w), f1(y+h), f1(x+w), f1(y+h-r), f1(y), fill)
}

// Step is one bar of a waterfall.
type Step struct {
	Label string
	Value float64
	// Total marks a bar that shows a running total (the opening and closing
	// figures) and not a change.
	Total bool
	Href  string
}

// Waterfall draws how a figure becomes another: an opening total, the
// changes that add to it and take from it, and the closing total. Totals are
// neutral; increases and decreases take the two poles of the diverging pair.
func Waterfall(title, subtitle string, format func(float64) string, steps ...Step) string {
	var b strings.Builder
	b.WriteString(`<figure class="rp-chart"><div class="rp-chart-head"><div>`)
	if title != "" {
		fmt.Fprintf(&b, `<h3 class="rp-h">%s</h3>`, esc(title))
	}
	if subtitle != "" {
		fmt.Fprintf(&b, `<p class="rp-sub">%s</p>`, esc(subtitle))
	}
	b.WriteString(`</div><button type="button" class="rp-toggle" data-rp-toggle aria-pressed="false">Table</button></div>`)
	b.WriteString(`<div class="rp-legend"><span><i class="rp-key" style="--c:var(--rp-total)"></i>Total</span><span><i class="rp-key" style="--c:var(--rp-up)"></i>Adds</span><span><i class="rp-key" style="--c:var(--rp-down)"></i>Takes away</span></div>`)
	n := len(steps)
	if n == 0 {
		b.WriteString(`<div class="rp-empty">Nothing to show for this selection.</div></figure>`)
		return b.String()
	}
	// Running totals.
	type box struct{ from, to float64 }
	boxes := make([]box, n)
	run, lo, hi := 0.0, 0.0, 0.0
	for i, s := range steps {
		if s.Total {
			boxes[i] = box{0, s.Value}
			run = s.Value
		} else {
			boxes[i] = box{run, run + s.Value}
			run += s.Value
		}
		lo = math.Min(lo, math.Min(boxes[i].from, boxes[i].to))
		hi = math.Max(hi, math.Max(boxes[i].from, boxes[i].to))
	}
	min, max, step := niceScale(lo, hi, 4)
	W, H := 720.0, 300.0
	left, right, top, bottom := 46.0, 10.0, 22.0, 40.0
	pw, ph := W-left-right, H-top-bottom
	y := func(v float64) float64 { return top + ph*(1-(v-min)/(max-min)) }
	band := pw / float64(n)
	bw := math.Min(36, band*0.6)
	fmt.Fprintf(&b, `<svg class="rp-svg" viewBox="0 0 %d %d" role="img" aria-label="%s">`, int(W), int(H), esc(title))
	for v := min; v <= max+step/2; v += step {
		cls := "rp-grid"
		if math.Abs(v) < step/1000 {
			cls = "rp-axis"
		}
		fmt.Fprintf(&b, `<line class="%s" x1="%s" x2="%s" y1="%s" y2="%s"/>`, cls, f1(left), f1(W-right), f1(y(v)), f1(y(v)))
		fmt.Fprintf(&b, `<text class="rp-tick" x="%s" y="%s" text-anchor="end">%s</text>`, f1(left-6), f1(y(v)+3.5), esc(Compact(v)))
	}
	for i, s := range steps {
		x := left + band*(float64(i)+0.5) - bw/2
		bx := boxes[i]
		fill := "var(--rp-total)"
		if !s.Total {
			fill = "var(--rp-up)"
			if s.Value < 0 {
				fill = "var(--rp-down)"
			}
		}
		yt, yb := y(math.Max(bx.from, bx.to)), y(math.Min(bx.from, bx.to))
		h := math.Max(yb-yt, 1.5)
		if s.Total || s.Value >= 0 {
			b.WriteString(barPath(x, yt, bw, h, 4, fill))
		} else {
			b.WriteString(barPathDown(x, yt, bw, h, 4, fill))
		}
		// Connector to the next bar.
		if i < n-1 {
			fmt.Fprintf(&b, `<line class="rp-axis" x1="%s" x2="%s" y1="%s" y2="%s"/>`, f1(x+bw), f1(x+band), f1(y(bx.to)), f1(y(bx.to)))
		}
		label := format(s.Value)
		if !s.Total && s.Value > 0 {
			label = "+" + label
		}
		fmt.Fprintf(&b, `<text class="rp-val" x="%s" y="%s" text-anchor="middle">%s</text>`, f1(x+bw/2), f1(yt-5), esc(label))
		for li, line := range wrapLabel(s.Label, int(band/5.6)) {
			fmt.Fprintf(&b, `<text class="rp-tick" x="%s" y="%s" text-anchor="middle">%s</text>`, f1(x+bw/2), f1(H-bottom+14+float64(li)*12), esc(line))
		}
		href := ""
		if s.Href != "" {
			href = fmt.Sprintf(` data-href="%s"`, esc(s.Href))
		}
		fmt.Fprintf(&b, `<g class="rp-hit" tabindex="0" data-tip="%s"%s><rect x="%s" y="%s" width="%s" height="%s"/></g>`,
			tipAttr(tip{T: s.Label, R: []tipRow{{C: fill, N: "Amount", V: format(s.Value)}}}), href, f1(left+band*float64(i)), f1(top), f1(band), f1(ph))
	}
	b.WriteString(`</svg><div class="rp-tableview"><table class="rp-table"><tbody>`)
	for _, s := range steps {
		cls := ""
		if s.Total {
			cls = ` class="rp-total-row"`
		}
		fmt.Fprintf(&b, `<tr%s><td>%s</td><td class="rp-num">%s</td></tr>`, cls, esc(s.Label), esc(format(s.Value)))
	}
	b.WriteString(`</tbody></table></div></figure>`)
	return b.String()
}

// wrapLabel breaks a label into at most two lines of about width characters.
func wrapLabel(s string, width int) []string {
	if width < 6 {
		width = 6
	}
	if len(s) <= width {
		return []string{s}
	}
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for _, w := range words {
		if cur != "" && len(cur)+1+len(w) > width && len(lines) < 1 {
			lines = append(lines, cur)
			cur = w
			continue
		}
		if cur != "" {
			cur += " "
		}
		cur += w
	}
	lines = append(lines, cur)
	return lines
}

// Sparkline draws a small trend line with no axes, for a stat tile or a
// table cell. The last point is marked.
func Sparkline(values []float64) string {
	n := len(values)
	if n < 2 {
		return ""
	}
	lo, hi := values[0], values[0]
	for _, v := range values {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	if hi == lo {
		hi = lo + 1
	}
	const W, H = 96.0, 28.0
	var d strings.Builder
	var lx, ly float64
	for i, v := range values {
		lx = 3 + (W-8)*float64(i)/float64(n-1)
		ly = 4 + (H-8)*(1-(v-lo)/(hi-lo))
		cmd := "L"
		if i == 0 {
			cmd = "M"
		}
		fmt.Fprintf(&d, "%s%s %s", cmd, f1(lx), f1(ly))
	}
	return fmt.Sprintf(`<svg class="rp-spark" viewBox="0 0 %d %d" aria-hidden="true"><path d="%s"/><circle cx="%s" cy="%s" r="2.5"/></svg>`,
		int(W), int(H), d.String(), f1(lx), f1(ly))
}
