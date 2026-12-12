package reports

import (
	"fmt"
	"strings"
	"time"
)

// Span is a stretch of time on a lane of a Strip.
type Span struct {
	From, To time.Time // both days inclusive
	Label    string
	// Tone colours the span: "" (the lane's own colour), "good", "warn",
	// "serious", "bad", "muted" or "slot1" to "slot8".
	Tone string
	Hint string
}

// Lane is one row of a Strip.
type Lane struct {
	Name  string
	Spans []Span
}

// Mark is a single day on a Strip: a payment, an invoice, a decision.
type Mark struct {
	At    time.Time
	Label string
	Lane  int // the lane it sits on
	Tone  string
}

// Strip draws what happened to one record over time as lanes of coloured
// spans with single-day marks: a student's enrolment, leaves, invoices and
// payments on one line of sight.
type Strip struct {
	from, to time.Time
	lanes    []Lane
	marks    []Mark
	today    time.Time
}

// NewStrip starts a strip covering from..to.
func NewStrip(from, to time.Time) *Strip { return &Strip{from: from, to: to} }

// Lane adds a lane.
func (s *Strip) Lane(name string, spans ...Span) *Strip {
	s.lanes = append(s.lanes, Lane{Name: name, Spans: spans})
	return s
}

// Mark adds a single-day mark on a lane.
func (s *Strip) Mark(lane int, at time.Time, label, tone string) *Strip {
	s.marks = append(s.marks, Mark{At: at, Label: label, Lane: lane, Tone: tone})
	return s
}

// Today draws a rule at a day.
func (s *Strip) Today(t time.Time) *Strip { s.today = t; return s }

func toneColor(tone, fallback string) string {
	switch tone {
	case "good":
		return "var(--rp-good)"
	case "warn":
		return "var(--rp-warn)"
	case "serious":
		return "var(--rp-serious)"
	case "bad":
		return "var(--rp-bad)"
	case "muted":
		return "var(--rp-muted)"
	}
	if strings.HasPrefix(tone, "slot") {
		return "var(--rp-s" + strings.TrimPrefix(tone, "slot") + ")"
	}
	return fallback
}

// Render draws the strip.
func (s *Strip) Render() string {
	days := s.to.Sub(s.from).Hours()/24 + 1
	if days < 1 || len(s.lanes) == 0 {
		return ""
	}
	const W, left, right, laneH, top = 1280.0, 110.0, 12.0, 30.0, 22.0
	H := top + laneH*float64(len(s.lanes)) + 8
	pw := W - left - right
	x := func(t time.Time) float64 { return left + pw*(t.Sub(s.from).Hours()/24)/days }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="rp-svg rp-strip" viewBox="0 0 %d %d" role="img" aria-label="Timeline">`, int(W), int(H))
	// Month ticks.
	m := time.Date(s.from.Year(), s.from.Month(), 1, 0, 0, 0, 0, time.UTC)
	if m.Before(s.from) {
		m = m.AddDate(0, 1, 0)
	}
	months := int(days / 30)
	every := 1
	if months > 14 {
		every = 3
	} else if months > 8 {
		every = 2
	}
	for i := 0; !m.After(s.to); i, m = i+1, m.AddDate(0, 1, 0) {
		fmt.Fprintf(&b, `<line class="rp-grid" x1="%s" x2="%s" y1="%s" y2="%s"/>`, f1(x(m)), f1(x(m)), f1(top-4), f1(H-6))
		if i%every == 0 {
			label := m.Format("Jan")
			if m.Month() == time.January || i == 0 {
				label = m.Format("Jan 2006")
			}
			fmt.Fprintf(&b, `<text class="rp-tick" x="%s" y="11">%s</text>`, f1(x(m)+3), label)
		}
	}
	for li, lane := range s.lanes {
		y := top + laneH*float64(li)
		fmt.Fprintf(&b, `<text class="rp-tick rp-lane" x="0" y="%s">%s</text>`, f1(y+laneH/2+3.5), esc(lane.Name))
		fallback := fmt.Sprintf("var(--rp-s%d)", li%8+1)
		for _, sp := range lane.Spans {
			from, to := sp.From, sp.To.AddDate(0, 0, 1)
			if from.Before(s.from) {
				from = s.from
			}
			if to.After(s.to.AddDate(0, 0, 1)) {
				to = s.to.AddDate(0, 0, 1)
			}
			w := x(to) - x(from)
			if w <= 0 {
				continue
			}
			if w < 3 {
				w = 3
			}
			hint := sp.Hint
			if hint == "" {
				hint = sp.From.Format("2 Jan 2006") + " to " + sp.To.Format("2 Jan 2006")
			}
			col := toneColor(sp.Tone, fallback)
			fmt.Fprintf(&b, `<g class="rp-hit" tabindex="0" data-tip="%s"><rect x="%s" y="%s" width="%s" height="%s" rx="3" style="fill:%s;opacity:1"/></g>`,
				tipAttr(tip{T: sp.Label, R: []tipRow{{C: col, N: lane.Name, V: hint}}}), f1(x(from)+1), f1(y+7), f1(w-2), f1(laneH-14), col)
			if sp.Label != "" && w > float64(len(sp.Label))*6+10 {
				fmt.Fprintf(&b, `<text class="rp-inbar" x="%s" y="%s">%s</text>`, f1(x(from)+7), f1(y+laneH/2+3.5), esc(sp.Label))
			}
		}
	}
	for _, mk := range s.marks {
		if mk.At.Before(s.from) || mk.At.After(s.to) || mk.Lane >= len(s.lanes) {
			continue
		}
		y := top + laneH*float64(mk.Lane) + laneH/2
		col := toneColor(mk.Tone, "var(--rp-ink)")
		fmt.Fprintf(&b, `<g class="rp-hit" tabindex="0" data-tip="%s"><rect x="%s" y="%s" width="16" height="%s"/><circle class="rp-dot" cx="%s" cy="%s" r="4.5" style="fill:%s"/></g>`,
			tipAttr(tip{T: mk.Label, R: []tipRow{{C: col, N: s.lanes[mk.Lane].Name, V: mk.At.Format("2 Jan 2006")}}}),
			f1(x(mk.At)-8), f1(y-laneH/2), f1(laneH), f1(x(mk.At)), f1(y), col)
	}
	if !s.today.IsZero() && !s.today.Before(s.from) && !s.today.After(s.to) {
		fmt.Fprintf(&b, `<line class="rp-ref" x1="%s" x2="%s" y1="%s" y2="%s"/><text class="rp-tick" x="%s" y="%s" text-anchor="end">today</text>`,
			f1(x(s.today)), f1(x(s.today)), f1(top-4), f1(H-6), f1(x(s.today)-4), f1(H-8))
	}
	b.WriteString(`</svg>`)
	return b.String()
}
