package infolists

import (
	"context"
	"fmt"
	"html"
)

// AudioEntryDef shows a recording with the browser's audio player.
type AudioEntryDef struct {
	BaseEntry
	source func(record any) (src, mime string)
}

// AudioEntry shows the recording at the record's name field (a URL or a
// data: URI) as an audio player. Use Source when the URL and type come from
// elsewhere. Nothing is shown when there is no recording.
func AudioEntry(name string) *AudioEntryDef {
	return &AudioEntryDef{BaseEntry: BaseEntry{name: name}}
}

func (e *AudioEntryDef) Label(l string) *AudioEntryDef {
	e.BaseEntry.Label(l)
	return e
}

// Source returns the recording's URL (or data: URI) and MIME type, such as
// "audio/webm". An empty src shows nothing; an empty mime leaves the type
// to the browser.
func (e *AudioEntryDef) Source(fn func(record any) (src, mime string)) *AudioEntryDef {
	e.source = fn
	return e
}

// AudioSource returns the recording's source and MIME type. index is
// ignored: an audio entry holds one recording.
func (e *AudioEntryDef) AudioSource(_ context.Context, record any, _ int) (src, mime string) {
	if e.source != nil {
		return e.source(record)
	}
	if raw := extractValue(record, e.name); raw != nil {
		src = fmt.Sprint(raw)
	}
	return src, ""
}

func (e *AudioEntryDef) Render(record any) string {
	src, mime := e.AudioSource(context.Background(), record, -1)
	if src == "" {
		return ""
	}
	return fmt.Sprintf(`
<div style="margin-bottom: 1rem;">
  <div style="font-size: 0.75rem; font-weight: 500; color: var(--gray-500); text-transform: uppercase;">%s</div>
  <div style="margin-top: 0.25rem;">%s</div>
</div>`, html.EscapeString(e.FormatLabel()), audioPlayerHTML(src, mime, "width: 100%; max-width: 24rem;"))
}

// audioPlayerHTML is the player markup (tables.AudioColumn draws the same):
// src and mime are escaped, style is written as given. It returns "" when
// src is empty.
func audioPlayerHTML(src, mime, style string) string {
	if src == "" {
		return ""
	}
	typeAttr := ""
	if mime != "" {
		typeAttr = fmt.Sprintf(` type="%s"`, html.EscapeString(mime))
	}
	return fmt.Sprintf(`<audio controls preload="none" style="%s"><source src="%s"%s>Your browser cannot play this recording.</audio>`,
		style, html.EscapeString(src), typeAttr)
}
