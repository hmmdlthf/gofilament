package tests

import (
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/tables"
)

type binRow struct {
	ID      string
	Name    string
	Deleted bool
}

// Row actions are icons with a name; Restore is offered only in the trash.
func TestRowActionsAreNamedIcons(t *testing.T) {
	out := tables.New[*binRow]().
		Columns(tables.TextColumn[*binRow]("Name")).
		SoftDeletes().
		IsTrashed(func(r *binRow) bool { return r.Deleted }).
		Actions(tables.EditAction[*binRow](), tables.RestoreAction[*binRow]()).
		SetData([]*binRow{{ID: "1", Name: "Live"}, {ID: "2", Name: "Gone", Deleted: true}}, 2, 1, 15, "", "", "", nil).
		Render("/admin/rows")
	if !strings.Contains(out, "btn-icon") || !strings.Contains(out, `title="Edit"`) || !strings.Contains(out, `class="sr-only">Edit</span>`) {
		t.Errorf("Edit must be an icon button with a name, got %s", out)
	}
	if n := strings.Count(out, `title="Restore"`); n != 1 {
		t.Errorf("Restore shown on %d rows, want only the one in the trash", n)
	}
}
