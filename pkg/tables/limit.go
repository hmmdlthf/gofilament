package tables

import "context"

// ReadOnly marks an action that changes nothing, such as a link to a PDF. It
// stays for users who may only see the table (filament.Panel.ScreenAccess).
func (a *TableAction[T]) ReadOnly() *TableAction[T] {
	a.readOnly = true
	return a
}

func (a *TableAction[T]) isReadOnly() bool { return a.readOnly || a.name == "view" }

// ReadOnly marks a bulk action that changes nothing, such as printing labels.
func (b *BulkActionDef) ReadOnly() *BulkActionDef {
	b.readOnly = true
	return b
}

func (b *BulkActionDef) isReadOnly() bool { return b.readOnly }

// LimitActions leaves out, for requests where may returns false, every action
// that may change something: all but view, exports and those marked ReadOnly.
// An action left out can't be run either.
func (t *Table[T]) LimitActions(may func(ctx context.Context) bool) *Table[T] {
	limit := func(own func(ctx context.Context) bool) func(ctx context.Context) bool {
		return func(ctx context.Context) bool { return may(ctx) && (own == nil || own(ctx)) }
	}
	// copies: a builder may hand out the same actions every time
	rows := func(in []*TableAction[T]) []*TableAction[T] {
		out := make([]*TableAction[T], 0, len(in))
		for _, a := range in {
			if a != nil && !a.isReadOnly() {
				c := *a
				c.gate = limit(a.gate)
				a = &c
			}
			out = append(out, a)
		}
		return out
	}
	t.actions, t.headerActions = rows(t.actions), rows(t.headerActions)
	bulk := make([]*BulkActionDef, 0, len(t.bulkActions))
	for _, b := range t.bulkActions {
		if b != nil && !b.isReadOnly() {
			c := *b
			c.gate = limit(b.gate)
			b = &c
		}
		bulk = append(bulk, b)
	}
	t.bulkActions = bulk
	t.markGates()
	return t
}
