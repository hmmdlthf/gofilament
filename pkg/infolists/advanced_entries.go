package infolists

import (
	"fmt"
	"html"
	"reflect"
	"strings"
)

// ----------------------------------------------------
// IconEntry
// ----------------------------------------------------

type IconEntryDef struct {
	BaseEntry
	isBoolean bool
}

func IconEntry(name string) *IconEntryDef {
	return &IconEntryDef{BaseEntry: BaseEntry{name: name}}
}

func (e *IconEntryDef) Boolean() *IconEntryDef {
	e.isBoolean = true
	return e
}

func (e *IconEntryDef) Label(l string) *IconEntryDef {
	e.BaseEntry.Label(l)
	return e
}

// icon is the entry's value and whether it counts as on.
func (e *IconEntryDef) icon(record any) (val string, on bool) {
	raw := extractValue(record, e.name)
	if e.valueFunc != nil {
		raw = e.valueFunc(record)
	}
	if raw != nil {
		val = fmt.Sprintf("%v", raw)
	}
	return val, !(val == "false" || val == "0" || val == "")
}

func (e *IconEntryDef) Render(record any) string {
	_, on := e.icon(record)
	icon := "✓"
	color := "#10b981"
	if !on {
		icon = "✕"
		color = "#ef4444"
	}

	return fmt.Sprintf(`
<div style="margin-bottom: 1rem;">
  <div style="font-size: 0.75rem; font-weight: 600; color: var(--gf-muted);">%s</div>
  <div style="margin-top: 0.25rem; font-size: 1.125rem; font-weight: bold; color: %s;">%s</div>
</div>`, html.EscapeString(e.FormatLabel()), color, html.EscapeString(icon))
}

// ----------------------------------------------------
// ImageEntry
// ----------------------------------------------------

type ImageEntryDef struct {
	BaseEntry
	circular bool
	large    bool
	size     string
}

func ImageEntry(name string) *ImageEntryDef {
	return &ImageEntryDef{
		BaseEntry: BaseEntry{name: name},
		size:      "3rem",
	}
}

func (e *ImageEntryDef) Circular(circ ...bool) *ImageEntryDef {
	e.circular = len(circ) == 0 || circ[0]
	return e
}

// Large shows the whole picture across the card instead of a small square.
func (e *ImageEntryDef) Large(large ...bool) *ImageEntryDef {
	e.large = len(large) == 0 || large[0]
	return e
}

// url is the image address the entry shows.
func (e *ImageEntryDef) url(record any) string {
	raw := extractValue(record, e.name)
	if e.valueFunc != nil {
		raw = e.valueFunc(record)
	}
	if raw != nil {
		return fmt.Sprintf("%v", raw)
	}
	return ""
}

func (e *ImageEntryDef) Render(record any) string {
	url := e.url(record)

	radius := "0.375rem"
	if e.circular {
		radius = "9999px"
	}

	size := fmt.Sprintf("width: %s; height: %s; object-fit: cover;", e.size, e.size)
	if e.large {
		size = "max-width: 100%; max-height: 24rem;"
	}
	return fmt.Sprintf(`
<div style="margin-bottom: 1rem;">
  <div style="font-size: 0.75rem; font-weight: 600; color: var(--gf-muted);">%s</div>
  <div style="margin-top: 0.25rem;">
    <img src="%s" alt="image" style="%s border-radius: %s;" />
  </div>
</div>`, html.EscapeString(e.FormatLabel()), html.EscapeString(url), size, radius)
}

// ----------------------------------------------------
// RepeatableEntry
// ----------------------------------------------------

type RepeatableEntryDef struct {
	BaseEntry
	columns int
	schema  []Entry
}

func RepeatableEntry(name string) *RepeatableEntryDef {
	return &RepeatableEntryDef{
		BaseEntry: BaseEntry{name: name},
		columns:   1,
		schema:    make([]Entry, 0),
	}
}

func (e *RepeatableEntryDef) Columns(c int) *RepeatableEntryDef {
	e.columns = c
	return e
}

func (e *RepeatableEntryDef) Schema(entries ...Entry) *RepeatableEntryDef {
	e.schema = entries
	return e
}

// itemList returns the record's repeated items, or nil when there are none.
func (e *RepeatableEntryDef) itemList(record any) []any {
	raw := extractValue(record, e.name)
	if e.valueFunc != nil {
		raw = e.valueFunc(record)
	}
	if raw == nil {
		return nil
	}
	v := reflect.ValueOf(raw)
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil
	}
	items := make([]any, v.Len())
	for i := range items {
		items[i] = v.Index(i).Interface()
	}
	return items
}

func (e *RepeatableEntryDef) Render(record any) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`<div style="margin-bottom: 1.5rem;"><div style="font-size: 0.75rem; font-weight: 600; text-transform: uppercase; color: var(--gf-muted); margin-bottom: 0.5rem;">%s</div>`, html.EscapeString(e.FormatLabel())))

	for _, item := range e.itemList(record) {
		colClass := fmt.Sprintf("grid-cols-%d", e.columns)
		sb.WriteString(fmt.Sprintf(`<div class="grid %s" style="border: 1px solid var(--gf-line); border-radius: 0.5rem; padding: 0.75rem; margin-bottom: 0.5rem; background-color: var(--gf-wash);">`, colClass))
		for _, sub := range e.schema {
			sb.WriteString(sub.Render(item))
		}
		sb.WriteString(`</div>`)
	}

	sb.WriteString(`</div>`)
	return sb.String()
}
