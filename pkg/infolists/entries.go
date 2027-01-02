package infolists

import (
	"fmt"
	"html"
	"math"
	"reflect"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/payment"
)

// extractValue fetches a property from a map or struct/pointer to struct. A
// pointer to a plain value or a time (a nullable column) gives the value, or
// nil.
func extractValue(record any, name string) any {
	raw := fieldValue(record, name)
	v := reflect.ValueOf(raw)
	if v.Kind() != reflect.Pointer {
		return raw
	}
	if _, isTime := raw.(*time.Time); !isTime && v.Type().Elem().Kind() == reflect.Struct {
		return raw
	}
	if v.IsNil() {
		return nil
	}
	return v.Elem().Interface()
}

func fieldValue(record any, name string) any {
	if record == nil {
		return nil
	}
	if m, ok := record.(map[string]any); ok {
		return m[name]
	}
	val := reflect.ValueOf(record)
	if val.Kind() == reflect.Pointer {
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return nil
	}
	field := lookupStructField(val, name)
	if field.IsValid() && field.CanInterface() {
		return field.Interface()
	}
	return nil
}

// lookupStructField finds the field a column name refers to: the exact Go
// field name, its TitleCase form ("created_at" -> "CreatedAt"), the field
// whose json tag matches ("install_id" -> InstallID `json:"install_id"`), or
// a case-insensitive match of the TitleCase form, which covers Go initialisms
// (InstallID, RemoteIP, CustomerID).
func lookupStructField(val reflect.Value, name string) reflect.Value {
	// A private field of the same name can't be read, and must not hide the
	// public one.
	if f := val.FieldByName(name); f.IsValid() && f.CanInterface() {
		return f
	}
	parts := strings.Split(name, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	titleName := strings.Join(parts, "")
	if f := val.FieldByName(titleName); f.IsValid() {
		return f
	}
	fields := reflect.VisibleFields(val.Type())
	byIndex := func(sf reflect.StructField) reflect.Value {
		f, err := val.FieldByIndexErr(sf.Index)
		if err != nil {
			return reflect.Value{}
		}
		return f
	}
	for _, sf := range fields {
		if !sf.IsExported() || sf.Anonymous {
			continue
		}
		if tag, _, _ := strings.Cut(sf.Tag.Get("json"), ","); tag != "" && tag == name {
			return byIndex(sf)
		}
	}
	for _, sf := range fields {
		if sf.IsExported() && !sf.Anonymous && strings.EqualFold(sf.Name, titleName) {
			return byIndex(sf)
		}
	}
	return reflect.Value{}
}

// Entry defines the contract for infolist entries and containers.
type Entry interface {
	GetName() string
	Render(record any) string
}

// ----------------------------------------------------
// BaseEntry
// ----------------------------------------------------

type BaseEntry struct {
	name      string
	label     string
	weight    string
	copyable  bool
	valueFunc func(record any) any
}

func (e *BaseEntry) GetName() string {
	return e.name
}

func (e *BaseEntry) Label(l string) *BaseEntry {
	e.label = l
	return e
}

func (e *BaseEntry) Weight(w string) *BaseEntry {
	e.weight = w
	return e
}

func (e *BaseEntry) Copyable(c ...bool) *BaseEntry {
	e.copyable = len(c) == 0 || c[0]
	return e
}

func (e *BaseEntry) FormatLabel() string {
	if e.label != "" {
		return e.label
	}
	words := strings.Split(e.name, "_")
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// ----------------------------------------------------
// TextEntry
// ----------------------------------------------------

type TextEntryDef struct {
	BaseEntry
	isDateTime  bool
	dateTimeFmt string
	currency    string
	currencyOf  func(record any) string
	formatted   bool
}

func TextEntry(name string) *TextEntryDef {
	return &TextEntryDef{
		BaseEntry: BaseEntry{name: name},
	}
}

func (e *TextEntryDef) Label(l string) *TextEntryDef {
	e.BaseEntry.Label(l)
	return e
}

func (e *TextEntryDef) Weight(w string) *TextEntryDef {
	e.BaseEntry.Weight(w)
	return e
}

func (e *TextEntryDef) Copyable(c ...bool) *TextEntryDef {
	e.BaseEntry.Copyable(c...)
	return e
}

func (e *TextEntryDef) DateTime(fmt ...string) *TextEntryDef {
	e.isDateTime = true
	if len(fmt) > 0 {
		e.dateTimeFmt = fmt[0]
	} else {
		e.dateTimeFmt = "2006-01-02 15:04"
	}
	return e
}

func (e *TextEntryDef) Money(currency string) *TextEntryDef {
	e.currency = currency
	return e
}

// MoneyIn shows a number as money in the currency currency gives for the
// record, such as "LKR 25,000.00". Inside a RepeatableEntry the record is the
// item.
func (e *TextEntryDef) MoneyIn(currency func(record any) string) *TextEntryDef {
	e.currencyOf = currency
	return e
}

// money is a number as money in the record's currency.
func (e *TextEntryDef) money(record, raw any) (string, bool) {
	v := reflect.ValueOf(raw)
	if e.currencyOf == nil || !v.IsValid() || !v.CanFloat() && !v.CanInt() {
		return "", false
	}
	cur := e.currencyOf(record)
	if cur == "" {
		return "", false
	}
	amount := v.Convert(reflect.TypeFor[float64]()).Float()
	return payment.FormatMoney(int64(math.Round(amount*math.Pow10(payment.Exponent(cur)))), cur), true
}

// Formatted shows the headings, lists and **bold** words of a Markdown text as
// such, for a text an assistant or a document's writer wrote.
func (e *TextEntryDef) Formatted() *TextEntryDef {
	e.formatted = true
	return e
}

// text is the entry's value as shown: date-time and money applied.
func (e *TextEntryDef) text(record any) string {
	val := ""
	raw := extractValue(record, e.name)
	if e.valueFunc != nil {
		raw = e.valueFunc(record)
	}
	if m, ok := e.money(record, raw); ok {
		return m
	}
	if t, ok := raw.(time.Time); ok && e.isDateTime {
		val = t.Format(e.dateTimeFmt)
	} else if raw != nil {
		val = fmt.Sprintf("%v", raw)
	}

	if e.currency != "" && val != "" {
		val = fmt.Sprintf("%s %s", e.currency, val)
	}
	return val
}

func (e *TextEntryDef) Render(record any) string {
	val := e.text(record)

	style := ""
	if e.weight == "bold" {
		style = "font-weight: 700;"
	}

	// a record's own text, for pages in other languages (see the words of a
	// panel)
	mark, text := fmt.Sprintf(`data-record="%s"`, html.EscapeString(e.name)), html.EscapeString(val)
	copyAttr := mark
	if e.copyable && val != "" {
		text = `<span ` + mark + `>` + text + `</span>`
		copyAttr = fmt.Sprintf(`onclick="navigator.clipboard.writeText('%s'); Filament.notify({type:'info', title:'Copied'});" style="cursor: pointer;" title="Click to copy"`, html.EscapeString(val))
	}

	if e.formatted {
		text = formattedHTML(val)
	}
	return fmt.Sprintf(`
<div style="margin-bottom: 1rem;">
  <div style="font-size: 0.75rem; font-weight: 600; color: var(--gf-muted);">%s</div>
  <div class="filament-entry-value" style="margin-top: 0.25rem; font-size: 0.9375rem; %s" %s>%s</div>
</div>`,
		html.EscapeString(e.FormatLabel()), style, copyAttr, text,
	)
}

// ----------------------------------------------------
// BadgeEntry
// ----------------------------------------------------

type BadgeEntryDef struct {
	BaseEntry
	colors map[string]string
	labels map[string]string
}

func BadgeEntry(name string) *BadgeEntryDef {
	return &BadgeEntryDef{
		BaseEntry: BaseEntry{name: name},
		colors:    make(map[string]string),
	}
}

func (e *BadgeEntryDef) Colors(c map[string]string) *BadgeEntryDef {
	e.colors = c
	return e
}

// Labels gives the text shown for each value, e.g. {"PENDING": "Waiting for DNS"}.
func (e *BadgeEntryDef) Labels(l map[string]string) *BadgeEntryDef {
	e.labels = l
	return e
}

// badge is the entry's text and the color name it resolves to.
func (e *BadgeEntryDef) badge(record any) (val, colorName string) {
	raw := extractValue(record, e.name)
	if e.valueFunc != nil {
		raw = e.valueFunc(record)
	}
	if raw != nil {
		val = fmt.Sprintf("%v", raw)
	}
	colorName = "gray"
	if col, ok := e.colors[val]; ok {
		colorName = col
	}
	if label, ok := e.labels[val]; ok {
		val = label
	}
	return val, colorName
}

func (e *BadgeEntryDef) Render(record any) string {
	val, colorName := e.badge(record)

	return fmt.Sprintf(`
<div style="margin-bottom: 1rem;">
  <div style="font-size: 0.75rem; font-weight: 600; color: var(--gf-muted);">%s</div>
  <div style="margin-top: 0.25rem;"><span class="badge badge-%s">%s</span></div>
</div>`,
		html.EscapeString(e.FormatLabel()), colorName, html.EscapeString(val),
	)
}
