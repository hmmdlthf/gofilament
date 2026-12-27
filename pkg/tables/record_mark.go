package tables

import (
	"fmt"
	"html"
	"reflect"
	"strings"
	"time"
	"unicode"
)

// recordMark marks a cell whose text comes from the record, so a page in
// another language keeps it as it was typed (see the words of a panel). A
// switch, a number, a date and a value shown by its label are not marked:
// what they say is the panel's.
func recordMark[T any](col ColumnRenderer[T], raw any) string {
	if !typed(raw) || labelled(col, raw) {
		return ""
	}
	return fmt.Sprintf(` data-record="%s"`, html.EscapeString(col.GetName()))
}

// shownValue is what a cell shows: a column's Value goes before the field of
// its name, which a computed column doesn't have.
func shownValue[T any](col ColumnRenderer[T], rec T, raw any) any {
	if c, ok := col.(interface{ computed(T) (any, bool) }); ok {
		if v, ok := c.computed(rec); ok {
			return v
		}
	}
	return raw
}

// groupMark is recordMark for the heading of a group of rows.
func (t *Table[T]) groupMark(value string) string {
	if value == "" {
		return ""
	}
	for _, col := range t.columns {
		if col.GetName() == t.activeGroup && labelled(col, value) {
			return ""
		}
	}
	return fmt.Sprintf(` data-record="%s"`, html.EscapeString(t.activeGroup))
}

func labelled[T any](col ColumnRenderer[T], raw any) bool {
	o, ok := col.(interface{ ValueLabels() map[string]string })
	return ok && o.ValueLabels()[fmt.Sprint(raw)] != ""
}

func typed(raw any) bool {
	v := reflect.ValueOf(raw)
	for v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Invalid, reflect.Pointer, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return false
	}
	if v.Kind() == reflect.String && !strings.ContainsFunc(v.String(), unicode.IsLetter) {
		return false
	}
	_, isTime := v.Interface().(time.Time)
	return !isTime
}
