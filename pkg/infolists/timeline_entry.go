package infolists

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"
)

// TimelineItem is one event of a TimelineEntry. Color is a panel color
// name (success, danger, warning, info, primary, gray) or a #hex color.
type TimelineItem struct {
	At    time.Time
	Title string
	Body  string
	Color string
	// State draws WhatsApp-style ticks after the time: "sent" (one),
	// "delivered" (two) or "read" (two blue ones). Empty draws none.
	State string
	// Formatted shows Body's lists and **bold** words as such, for text an
	// assistant wrote. Otherwise Body is shown as it is.
	Formatted bool
}

// timelineTicks are the ticks of each TimelineItem.State.
var timelineTicks = map[string]struct{ marks, label string }{
	"sent":      {"✓", "Sent"},
	"delivered": {"✓✓", "Delivered"},
	"read":      {"✓✓", "Seen"},
}

// TimelineEntryDef shows a record's events as a vertical timeline.
type TimelineEntryDef struct {
	BaseEntry
	items func(record any) []TimelineItem
}

// TimelineEntry shows the []TimelineItem at the record's name field, or the
// items given by Items, newest first.
func TimelineEntry(name string) *TimelineEntryDef {
	return &TimelineEntryDef{BaseEntry: BaseEntry{name: name}}
}

func (e *TimelineEntryDef) Label(l string) *TimelineEntryDef {
	e.BaseEntry.Label(l)
	return e
}

// Items returns the record's events, in any order.
func (e *TimelineEntryDef) Items(fn func(record any) []TimelineItem) *TimelineEntryDef {
	e.items = fn
	return e
}

var timelineColors = map[string]string{
	"success": "#10b981",
	"danger":  "#ef4444",
	"warning": "#f59e0b",
	"info":    "#3b82f6",
	"primary": "var(--primary-500, #3b82f6)",
	"gray":    "#9ca3af",
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)

// timelineColorName is the color as a known name or a #hex value; anything
// else is gray.
func timelineColorName(name string) string {
	if _, ok := timelineColors[name]; ok || hexColor.MatchString(name) {
		return name
	}
	return "gray"
}

func timelineColor(name string) string {
	if c, ok := timelineColors[timelineColorName(name)]; ok {
		return c
	}
	return timelineColorName(name)
}

// sortedItems returns the record's events, newest first, without
// reordering the caller's slice.
func (e *TimelineEntryDef) sortedItems(record any) []TimelineItem {
	var items []TimelineItem
	if e.items != nil {
		items = e.items(record)
	} else if v, ok := extractValue(record, e.name).([]TimelineItem); ok {
		items = v
	}
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b TimelineItem) int { return b.At.Compare(a.At) })
	return items
}

func (e *TimelineEntryDef) Render(record any) string {
	items := e.sortedItems(record)

	var sb strings.Builder
	fmt.Fprintf(&sb, `<div style="margin-bottom: 1rem;"><div style="font-size: 0.75rem; font-weight: 600; color: var(--gf-muted);">%s</div>`,
		html.EscapeString(e.FormatLabel()))
	if len(items) == 0 {
		sb.WriteString(`<div style="margin-top: 0.25rem; font-size: 0.875rem; color: var(--gf-muted);">Nothing yet</div></div>`)
		return sb.String()
	}
	sb.WriteString(`<ol class="filament-timeline" style="list-style: none; margin: 0.5rem 0 0; padding: 0 0 0 1rem; border-inline-start: 2px solid var(--gf-line);">`)
	for _, it := range items {
		sb.WriteString(`<li style="position: relative; padding: 0 0 0.875rem 0.75rem;">`)
		fmt.Fprintf(&sb, `<span aria-hidden="true" style="position: absolute; inset-inline-start: calc(-1rem - 6px); top: 0.3rem; width: 10px; height: 10px; border-radius: 9999px; background: %s;"></span>`,
			timelineColor(it.Color))
		fmt.Fprintf(&sb, `<div class="filament-timeline-title" style="font-size: 0.875rem; font-weight: 600;">%s</div>`, html.EscapeString(it.Title))
		if !it.At.IsZero() {
			fmt.Fprintf(&sb, `<time datetime="%s" style="font-size: 0.75rem; color: var(--gf-muted);">%s</time>`,
				it.At.Format(time.RFC3339), it.At.Format("2006-01-02 15:04"))
		}
		if t, ok := timelineTicks[it.State]; ok {
			fmt.Fprintf(&sb, ` <span class="filament-timeline-tick filament-timeline-tick-%s" role="img" title="%s" aria-label="%s">%s</span>`,
				it.State, t.label, t.label, t.marks)
		}
		if it.Body != "" && it.Formatted {
			fmt.Fprintf(&sb, `<div class="filament-timeline-body filament-formatted" dir="auto" data-record="">%s</div>`, formattedHTML(it.Body))
		} else if it.Body != "" {
			fmt.Fprintf(&sb, `<div class="filament-timeline-body" style="margin-top: 0.125rem; font-size: 0.8125rem; white-space: pre-line;" data-record="">%s</div>`, html.EscapeString(it.Body))
		}
		sb.WriteString(`</li>`)
	}
	sb.WriteString(`</ol></div>`)
	return sb.String()
}
