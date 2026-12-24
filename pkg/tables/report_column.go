package tables

import (
	"fmt"
	"html"
)

// Kinds of value a column holds. They decide the comparisons the refined
// search offers and how the web list aligns the column.
const (
	KindText   = "text"
	KindNumber = "number"
	KindDate   = "date"
)

// ReportColumnDef is a column of a report (filament.Report): it draws its
// cell itself, gives downloads the plain value, and says what kind of value
// it holds.
type ReportColumnDef[T any] struct {
	BaseColumn[T]
	kind   string
	hint   string
	cell   func(record T) string
	export func(record T) string
}

// ReportColumn declares a column whose cell is the markup cell returns
// (escape any text in it). It is sortable, can be shown or hidden, and is
// offered in the refined search; see Fixed, Sortable and AdvancedSearchable.
func ReportColumn[T any](name, label string, cell func(record T) string) *ReportColumnDef[T] {
	c := &ReportColumnDef[T]{BaseColumn: BaseColumn[T]{name: name, label: label}, kind: KindText, cell: cell}
	c.sortable, c.toggleable, c.advancedSearchable = true, true, true
	return c
}

// Number marks a column of figures: aligned to the right, compared as numbers.
func (c *ReportColumnDef[T]) Number() *ReportColumnDef[T] {
	c.kind, c.align = KindNumber, "right"
	return c
}

// Date marks a column of dates.
func (c *ReportColumnDef[T]) Date() *ReportColumnDef[T] { c.kind = KindDate; return c }

// Hint explains the column when its heading is pointed at.
func (c *ReportColumnDef[T]) Hint(h string) *ReportColumnDef[T] { c.hint = h; return c }

// Optional hides the column until the user chooses it.
func (c *ReportColumnDef[T]) Optional() *ReportColumnDef[T] {
	c.toggledHiddenByDefault = true
	return c
}

// Fixed keeps the column always shown.
func (c *ReportColumnDef[T]) Fixed() *ReportColumnDef[T] { c.toggleable = false; return c }

// Sortable says whether the list can be sorted by the column.
func (c *ReportColumnDef[T]) Sortable(on ...bool) *ReportColumnDef[T] {
	c.BaseColumn.Sortable(on...)
	return c
}

// AdvancedSearchable says whether the refined search offers the column.
func (c *ReportColumnDef[T]) AdvancedSearchable(on ...bool) *ReportColumnDef[T] {
	c.BaseColumn.AdvancedSearchable(on...)
	return c
}

// Options lists the values the column can hold (value to label); the refined
// search then offers them to choose from.
func (c *ReportColumnDef[T]) Options(opts map[string]string) *ReportColumnDef[T] {
	c.filterOptions = opts
	return c
}

// Export sets the plain value written in downloads, such as an amount with
// no thousands separators, which Excel then reads as a number.
func (c *ReportColumnDef[T]) Export(fn func(record T) string) *ReportColumnDef[T] {
	c.export = fn
	return c
}

// ValueKind is KindText, KindNumber or KindDate.
func (c *ReportColumnDef[T]) ValueKind() string { return c.kind }

// GetHint returns the explanation of the heading.
func (c *ReportColumnDef[T]) GetHint() string { return c.hint }

// RenderCell draws the cell.
func (c *ReportColumnDef[T]) RenderCell(record T, raw any) string {
	if c.cell != nil {
		return c.cell(record)
	}
	if raw == nil {
		return ""
	}
	return html.EscapeString(fmt.Sprint(raw))
}

// ExportCell is the value written in downloads; ok is false when the
// download should use the cell's own text.
func (c *ReportColumnDef[T]) ExportCell(record T) (value string, ok bool) {
	if c.export == nil {
		return "", false
	}
	return c.export(record), true
}
