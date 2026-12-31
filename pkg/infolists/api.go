package infolists

import (
	"context"
	"fmt"
	"time"
)

// APIContext is what an entry needs to describe itself to API clients.
type APIContext struct {
	Ctx context.Context
	// AudioURL is the audio endpoint for a top-level entry name and an
	// item index (-1 for none). Nil: audio entries send no url.
	AudioURL func(name string, index int) string
}

// APIEntry is an Entry that can describe itself as data for API clients.
// Returning false hides the entry.
type APIEntry interface {
	Entry
	APIData(ac APIContext, record any) (map[string]any, bool)
}

// AudioSourcer is an entry that holds recordings, for the audio endpoint.
type AudioSourcer interface {
	Entry
	AudioSource(ctx context.Context, record any, index int) (src, mime string)
}

// APIEntries describes il's entries for record. Entries that are not an
// APIEntry fall back to {"name","type":"text","label","value": field by
// name, stringified} and are left out when that value is empty.
func APIEntries(ac APIContext, il *Infolist, record any) []map[string]any {
	return describeEntries(ac, il.Entries(), record)
}

// FindAudio returns the entry named name that is an AudioSourcer, looking
// inside sections too.
func FindAudio(il *Infolist, name string) (AudioSourcer, bool) {
	return findAudio(il.Entries(), name)
}

// findAudio searches entries, and the children of sections, for name.
func findAudio(entries []Entry, name string) (AudioSourcer, bool) {
	for _, e := range entries {
		if sec, ok := e.(*SectionComponent); ok {
			if a, found := findAudio(sec.schema, name); found {
				return a, true
			}
			continue
		}
		if e.GetName() != name {
			continue
		}
		if a, ok := e.(AudioSourcer); ok {
			return a, true
		}
	}
	return nil, false
}

func describeEntries(ac APIContext, entries []Entry, record any) []map[string]any {
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		var m map[string]any
		var ok bool
		if ae, isAPI := e.(APIEntry); isAPI {
			m, ok = ae.APIData(ac, record)
		} else {
			m, ok = fallbackData(e, record)
		}
		if ok {
			out = append(out, m)
		}
	}
	return out
}

func fallbackData(e Entry, record any) (map[string]any, bool) {
	raw := extractValue(record, e.GetName())
	if raw == nil {
		return nil, false
	}
	val := fmt.Sprint(raw)
	if val == "" {
		return nil, false
	}
	label := ""
	if l, ok := e.(interface{ FormatLabel() string }); ok {
		label = l.FormatLabel()
	}
	return map[string]any{"name": e.GetName(), "type": "text", "label": label, "value": val}, true
}

func (e *BaseEntry) base(typ string) map[string]any {
	return map[string]any{"name": e.name, "type": typ, "label": e.FormatLabel()}
}

func (e *TextEntryDef) APIData(_ APIContext, record any) (map[string]any, bool) {
	m := e.base("text")
	m["value"] = e.text(record)
	m["weight"] = e.weight
	m["copyable"] = e.copyable
	if e.formatted {
		m["formatted"] = true
	}
	return m, true
}

func (e *BadgeEntryDef) APIData(_ APIContext, record any) (map[string]any, bool) {
	val, color := e.badge(record)
	m := e.base("badge")
	m["value"] = val
	m["color"] = color
	return m, true
}

func (e *IconEntryDef) APIData(_ APIContext, record any) (map[string]any, bool) {
	val, on := e.icon(record)
	m := e.base("icon")
	if e.isBoolean {
		m["value"] = on
	} else {
		m["value"] = val
	}
	m["boolean"] = e.isBoolean
	return m, true
}

func (e *ImageEntryDef) APIData(_ APIContext, record any) (map[string]any, bool) {
	m := e.base("image")
	m["url"] = e.url(record)
	m["circular"] = e.circular
	if e.large {
		m["large"] = true
	}
	return m, true
}

func (e *RepeatableEntryDef) APIData(ac APIContext, record any) (map[string]any, bool) {
	items := make([][]map[string]any, 0)
	for i, item := range e.itemList(record) {
		child := ac
		if ac.AudioURL != nil {
			idx := i
			child.AudioURL = func(_ string, _ int) string { return ac.AudioURL(e.name, idx) }
		}
		items = append(items, describeEntries(child, e.schema, item))
	}
	m := e.base("repeatable")
	m["columns"] = e.columns
	m["items"] = items
	return m, true
}

// AudioSource returns the first AudioEntry child's source for item index.
func (e *RepeatableEntryDef) AudioSource(ctx context.Context, record any, index int) (src, mime string) {
	items := e.itemList(record)
	if index < 0 || index >= len(items) {
		return "", ""
	}
	for _, sub := range e.schema {
		if a, ok := sub.(*AudioEntryDef); ok {
			return a.AudioSource(ctx, items[index], index)
		}
	}
	return "", ""
}

func (s *SectionComponent) APIData(ac APIContext, record any) (map[string]any, bool) {
	if s.hidden != nil && s.hidden(record) {
		return nil, false
	}
	m := map[string]any{
		"name":    "",
		"type":    "section",
		"label":   s.heading,
		"heading": s.heading,
		"columns": s.columns,
		"entries": describeEntries(ac, s.schema, record),
	}
	if s.description != "" {
		m["description"] = s.description
	}
	return m, true
}

func (e *AudioEntryDef) APIData(ac APIContext, record any) (map[string]any, bool) {
	src, mime := e.AudioSource(ac.Ctx, record, -1)
	if src == "" {
		return nil, false
	}
	m := e.base("audio")
	m["mime"] = mime
	if ac.AudioURL != nil {
		m["url"] = ac.AudioURL(e.name, -1)
	}
	return m, true
}

func (e *TimelineEntryDef) APIData(_ APIContext, record any) (map[string]any, bool) {
	items := e.sortedItems(record)
	// With an Items func, an empty timeline is sent (the client says
	// "Nothing yet"); without one, nothing to show means hidden.
	if e.items == nil && len(items) == 0 {
		return nil, false
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		at := ""
		if !it.At.IsZero() {
			at = it.At.Format(time.RFC3339)
		}
		item := map[string]any{
			"at": at, "title": it.Title, "body": it.Body, "color": timelineColorName(it.Color),
		}
		if _, ok := timelineTicks[it.State]; ok {
			item["state"] = it.State
		}
		if it.Formatted {
			item["formatted"] = true
		}
		out = append(out, item)
	}
	m := e.base("timeline")
	m["items"] = out
	return m, true
}
