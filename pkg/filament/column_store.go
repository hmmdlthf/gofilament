package filament

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/golaravel/gofilament/pkg/tables"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

// ColumnStore keeps the columns each user chose for a list, so that the
// choice follows them to any device. table is the slug of the resource or
// report.
type ColumnStore interface {
	// Columns returns the names chosen, or nil when the user chose none.
	Columns(ctx context.Context, user, table string) ([]string, error)
	// SaveColumns keeps a choice; no columns forgets it.
	SaveColumns(ctx context.Context, user, table string, columns []string) error
}

// MemoryColumnStore keeps the choices in process memory.
type MemoryColumnStore struct {
	mu   sync.RWMutex
	cols map[[2]string][]string
}

// NewMemoryColumnStore returns an empty in-memory column store.
func NewMemoryColumnStore() *MemoryColumnStore {
	return &MemoryColumnStore{cols: map[[2]string][]string{}}
}

func (m *MemoryColumnStore) Columns(_ context.Context, user, table string) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return slices.Clone(m.cols[[2]string{user, table}]), nil
}

func (m *MemoryColumnStore) SaveColumns(_ context.Context, user, table string, columns []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(columns) == 0 {
		delete(m.cols, [2]string{user, table})
		return nil
	}
	m.cols[[2]string{user, table}] = slices.Clone(columns)
	return nil
}

// RememberColumns keeps the columns each signed-in user chooses in the web
// lists, in store (nil: in memory), instead of in their browser. Downloads
// from a list then hold the columns the user chose.
func (p *Panel) RememberColumns(store ColumnStore) *Panel {
	if store == nil {
		store = NewMemoryColumnStore()
	}
	p.columnStore = store
	return p
}

// chosenColumns are the columns a list shows: those of the address (a saved
// view) or the user's own choice; nil for the usual ones.
func (p *Panel) chosenColumns(ctx *Context, table string) []string {
	if q := splitColumns(ctx.Query("columns")); len(q) > 0 {
		return q
	}
	if p == nil || p.columnStore == nil || viewOwner(ctx) == "" {
		return nil
	}
	cols, err := p.columnStore.Columns(ctx.GoContext(), viewOwner(ctx), table)
	if err != nil {
		return nil // the usual columns rather than no list
	}
	return cols
}

func splitColumns(s string) []string {
	var out []string
	for _, c := range strings.Split(s, ",") {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// rememberColumns hands the table its user's columns.
func (r *BaseResource[T]) rememberColumns(ctx *Context, tbl *tables.Table[T], basePath string) {
	p := ctx.Panel()
	saveURL, token := "", ""
	if p != nil && p.columnStore != nil && viewOwner(ctx) != "" {
		saveURL, token = basePath+"/columns", p.CSRFToken(ctx.Context)
	}
	tbl.RememberColumns(saveURL, token, p.chosenColumns(ctx, r.slug))
}

// mountColumns adds POST <list>/columns, which keeps the user's choice.
func (r *BaseResource[T]) mountColumns(p *Panel, rt *router.Router, basePath string) {
	if p.columnStore == nil {
		return
	}
	rt.POST(basePath+"/columns", func(c *gcontext.Context) error {
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		user := viewOwner(ctx)
		if user == "" || !p.formGuard(c) || !canSeeResource(ctx, r) {
			return c.String(http.StatusForbidden, "403 Forbidden")
		}
		tbl := r.table(ctx)
		if tbl == nil {
			return c.String(http.StatusNotFound, "Not found")
		}
		asked := splitColumns(c.FormValue("columns"))
		var cols []string
		for _, col := range tbl.GetColumns() {
			if slices.Contains(asked, col.GetName()) {
				cols = append(cols, col.GetName())
			}
		}
		if len(asked) > 0 && len(cols) == 0 {
			return c.String(http.StatusUnprocessableEntity, "Choose at least one column.")
		}
		if err := p.columnStore.SaveColumns(ctx.GoContext(), user, r.slug, cols); err != nil {
			return c.String(http.StatusInternalServerError, "The columns could not be saved.")
		}
		return c.String(http.StatusOK, "ok")
	})
}
