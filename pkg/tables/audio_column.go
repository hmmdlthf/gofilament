package tables

import (
	"fmt"
	"html"
)

// AudioColumnDef shows a recording with a compact audio player in the cell.
type AudioColumnDef[T any] struct {
	BaseColumn[T]
	source func(record T) (src, mime string)
}

// AudioColumn shows the recording at the record's name field (a URL or a
// data: URI) as a compact audio player. Use Source when the URL and type
// come from elsewhere. The cell is empty when there is no recording.
func AudioColumn[T any](name string) *AudioColumnDef[T] {
	return &AudioColumnDef[T]{BaseColumn: BaseColumn[T]{name: name, columnType: "audio"}}
}

func (c *AudioColumnDef[T]) Label(l string) *AudioColumnDef[T] {
	c.BaseColumn.Label(l)
	return c
}

// Source returns the recording's URL (or data: URI) and MIME type, such as
// "audio/webm". An empty src shows nothing; an empty mime leaves the type
// to the browser.
func (c *AudioColumnDef[T]) Source(fn func(record T) (src, mime string)) *AudioColumnDef[T] {
	c.source = fn
	return c
}

func (c *AudioColumnDef[T]) Toggleable(t ...bool) *AudioColumnDef[T] {
	c.BaseColumn.Toggleable(t...)
	return c
}

func (c *AudioColumnDef[T]) ToggledHiddenByDefault(h ...bool) *AudioColumnDef[T] {
	c.BaseColumn.ToggledHiddenByDefault(h...)
	return c
}

// AudioSource returns the recording's source and MIME type for record, from
// Source or, without one, the column's field value rawValue.
func (c *AudioColumnDef[T]) AudioSource(record T, rawValue any) (src, mime string) {
	if c.source != nil {
		return c.source(record)
	}
	if rawValue != nil {
		src = fmt.Sprint(rawValue)
	}
	return src, ""
}

func (c *AudioColumnDef[T]) RenderCell(record T, rawValue any) string {
	src, mime := c.AudioSource(record, rawValue)
	if src == "" {
		return ""
	}
	typeAttr := ""
	if mime != "" {
		typeAttr = fmt.Sprintf(` type="%s"`, html.EscapeString(mime))
	}
	return fmt.Sprintf(`<audio controls preload="none" style="height: 2rem; max-width: 14rem;"><source src="%s"%s>Your browser cannot play this recording.</audio>`,
		html.EscapeString(src), typeAttr)
}
