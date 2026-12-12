// Package reports is a kit for analytics pages: stat tiles, server-drawn
// charts, a filter bar, report tables and a timeline strip. Everything
// renders to an HTML string, so it works inside a filament.Page, a widget or
// a printed report, with no JavaScript library to load. The styles and the
// small hover script ship in the panel's own filament.css and filament.js.
//
// Charts follow one set of rules: thin marks, a recessive grid, a legend for
// two or more series, a tooltip that lists every series, and a table view of
// the same numbers behind every chart.
package reports

import (
	"html"
	"math"
	"strconv"
	"strings"
)

// HTML is markup that is written out as it is. Everything else a component
// is given is escaped.
type HTML string

func esc(s string) string { return html.EscapeString(s) }

// Compact formats a number in a few characters: 1,284 · 12.9K · 4.2M · 3.1B.
func Compact(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e9:
		return trim(v/1e9, 2) + "B"
	case a >= 1e6:
		return trim(v/1e6, 1) + "M"
	case a >= 1e4:
		return trim(v/1e3, 1) + "K"
	}
	return Number(v)
}

func trim(v float64, digits int) string {
	s := strconv.FormatFloat(v, 'f', digits, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// Number formats a whole number with thousands separators.
func Number(v float64) string {
	neg := v < 0
	n := int64(math.Round(math.Abs(v)))
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg && n != 0 {
		return "-" + b.String()
	}
	return b.String()
}

// Percent formats a ratio as a percentage: 0.584 → 58.4%.
func Percent(ratio float64) string { return trim(ratio*100, 1) + "%" }

// niceMax returns a round number at or above v and the step between ticks.
func niceScale(lo, hi float64, ticks int) (min, max, step float64) {
	if hi <= lo {
		hi = lo + 1
	}
	raw := (hi - lo) / float64(ticks)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	switch f := raw / mag; {
	case f <= 1:
		step = mag
	case f <= 2:
		step = 2 * mag
	case f <= 2.5:
		step = 2.5 * mag
	case f <= 5:
		step = 5 * mag
	default:
		step = 10 * mag
	}
	min = math.Floor(lo/step) * step
	max = math.Ceil(hi/step) * step
	return
}

func f1(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) }
