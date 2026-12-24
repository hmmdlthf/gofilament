package filament

import (
	"net/http/httptest"
	"testing"

	"github.com/golaravel/gofilament/pkg/tables"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
)

func TestAfterImportShowsWithItsPage(t *testing.T) {
	type rec struct{ ID int }
	seen := true
	res := NewResource[rec]("things").
		OnCreate(func(*Context, map[string]any) error { return nil }).
		Table(func(tb *tables.Table[rec]) *tables.Table[rec] {
			return tb.HeaderActions(tables.ImportAction[rec]())
		}).
		AfterImport("Sort them", "sort")
	p := NewPanel("admin").Path("/admin")
	p.Resource(res)
	p.Page(FlutterPage("sort", "Sort").Visible(func(*Context) bool { return seen }))
	gc := gcontext.NewContext()
	gc.Request = httptest.NewRequest("GET", "/", nil)
	ctx := NewContext(gc, p)
	if m := res.Meta(ctx); m.AfterImport == nil || m.AfterImport.Page != "sort" {
		t.Errorf("no button after the import: %+v", m.AfterImport)
	}
	seen = false
	if m := res.Meta(ctx); m.AfterImport != nil {
		t.Error("the button leads to a page the user can't see")
	}
}
