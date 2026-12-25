package filament

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/golaravel/gofilament/pkg/tables"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

// ReportQuery is what a report's user asked for.
type ReportQuery struct {
	Search    string
	Sort      string // a column's name, "" for the report's own order
	Direction string // "asc" or "desc"
	Page      int    // from 1
	PerPage   int
	Filters   map[string]string // the table's filters, by name
}

// Refined returns the rules of the refined search, or nil.
func (q ReportQuery) Refined() *tables.AdvancedSearchCondition {
	return tables.GetAdvancedSearch(q.Filters)
}

// listHooks is what a report changes in a resource's list page.
type listHooks struct {
	description   string
	defaultSort   string
	defaultDir    string
	keep          []string
	exportPage    int
	totals        func(ctx *Context, search string, filters map[string]string) (map[string]string, error)
	headerActions func(ctx *Context) string
	above, below  PageContent
}

// Report is a page that is one table: the students, who owes, the receipts
// to check. It has what a resource's list has (search, filters, refined
// search, sorting, choice of columns, page size, grouping, saved views,
// downloads of every matching row, cards on a phone) and nothing to create
// or edit.
//
//	panel.Page(filament.NewReport[Debtor]("reports/who-owes", "Who owes").
//	    Group("Reports").Icon("receipt_long").
//	    Table(func(ctx *filament.Context, t *tables.Table[Debtor]) *tables.Table[Debtor] {
//	        return t.Columns(
//	            tables.ReportColumn("name", "Student", func(d Debtor) string { return html.EscapeString(d.Name) }).Fixed(),
//	            tables.ReportColumn("owes", "Owes", func(d Debtor) string { return money(d.Owes) }).Number(),
//	        ).Filters(tables.RefinedFilter("status"))
//	    }).
//	    Rows(func(ctx *filament.Context, q filament.ReportQuery) ([]Debtor, int, error) {
//	        return store.Debtors(ctx.GoContext(), q)
//	    }))
type Report[T any] struct {
	page *Page
	res  *BaseResource[T]
}

// NewReport starts a report served at <panel>/<slug>.
func NewReport[T any](slug, title string) *Report[T] {
	slug = strings.Trim(slug, "/")
	res := NewResource[T](title).PluralModelName(title)
	res.slug = slug
	res.canCreate = func(*Context) bool { return false }
	res.tableBuilder = func(t *tables.Table[T]) *tables.Table[T] { return t }
	res.web = &listHooks{exportPage: 5000}
	pg := NewPage(slug, title).Icon("table_view")
	res.canViewAny = pg.allowed
	return &Report[T]{page: pg, res: res}
}

// Description sets the line under the title.
func (rp *Report[T]) Description(d string) *Report[T] { rp.res.web.description = d; return rp }

// NavigationLabel sets the sidebar label. It defaults to the title.
func (rp *Report[T]) NavigationLabel(l string) *Report[T] { rp.page.navLabel = l; return rp }

// Icon sets the sidebar icon.
func (rp *Report[T]) Icon(i string) *Report[T] { rp.page.icon = i; return rp }

// Group puts the report in a sidebar group.
func (rp *Report[T]) Group(g string) *Report[T] { rp.page.group = g; return rp }

// Sort orders the report within its group.
func (rp *Report[T]) Sort(n int) *Report[T] { rp.page.sort = n; return rp }

// HiddenFromNavigation keeps the report out of the sidebar.
func (rp *Report[T]) HiddenFromNavigation() *Report[T] { rp.page.hidden = true; return rp }

// CanAccess decides who may open the report.
func (rp *Report[T]) CanAccess(fn func(ctx *Context) bool) *Report[T] {
	rp.page.canAccess = fn
	return rp
}

// Permission requires a role permission (see Panel.Roles) to open the report.
func (rp *Report[T]) Permission(perm string) *Report[T] { rp.page.permission = perm; return rp }

// RequiresFeature shows the report only while the condition holds.
func (rp *Report[T]) RequiresFeature(c Condition) *Report[T] { rp.page.feature = c; return rp }

// Table declares the columns, filters and grouping. Every column that isn't
// Fixed can be shown or hidden, and is filtered from its heading: see
// tables.Table.ColumnFilters for the filters that columns get by themselves.
func (rp *Report[T]) Table(fn func(ctx *Context, t *tables.Table[T]) *tables.Table[T]) *Report[T] {
	rp.res.tableFor = func(ctx *Context, t *tables.Table[T]) *tables.Table[T] {
		return fn(ctx, t.Toggleable().FoldCards(6).ColumnFilters())
	}
	return rp
}

// Rows answers one page of the rows that match q, and how many match in all.
// Downloads ask for every page in turn.
func (rp *Report[T]) Rows(fn func(ctx *Context, q ReportQuery) ([]T, int, error)) *Report[T] {
	rp.res.onList = func(ctx *Context, search, sort, dir string, page, perPage int, filters map[string]string) ([]T, int, error) {
		return fn(ctx, ReportQuery{Search: search, Sort: sort, Direction: dir, Page: page, PerPage: perPage, Filters: filters})
	}
	return rp
}

// RecordID gives each row its id.
func (rp *Report[T]) RecordID(fn func(record T) string) *Report[T] {
	rp.res.idExtractor = fn
	return rp
}

// Totals answers the total row, by column name and already formatted, over
// every matching row and not only the page.
func (rp *Report[T]) Totals(fn func(ctx *Context, q ReportQuery) (map[string]string, error)) *Report[T] {
	rp.res.web.totals = func(ctx *Context, search string, filters map[string]string) (map[string]string, error) {
		return fn(ctx, ReportQuery{Search: search, Filters: filters})
	}
	return rp
}

// FacetCounts answers how many rows each value of a refined filter's column
// has, given the search and the other filters.
func (rp *Report[T]) FacetCounts(fn func(ctx *Context, column string, q ReportQuery) (map[string]int, error)) *Report[T] {
	rp.res.facetCounts = func(ctx *Context, column, search string, filters map[string]string) (map[string]int, error) {
		return fn(ctx, column, ReportQuery{Search: search, Filters: filters})
	}
	return rp
}

// DefaultSort sorts the report until the user picks a column.
func (rp *Report[T]) DefaultSort(column, direction string) *Report[T] {
	rp.res.web.defaultSort, rp.res.web.defaultDir = column, direction
	return rp
}

// Keep names parameters of the address that belong to the page rather than
// to the table, such as the month of a filter bar shown Above. The table's
// links, form and downloads carry them.
func (rp *Report[T]) Keep(params ...string) *Report[T] { rp.res.web.keep = params; return rp }

// Above and Below add HTML over and under the table.
func (rp *Report[T]) Above(fn PageContent) *Report[T] { rp.res.web.above = fn; return rp }
func (rp *Report[T]) Below(fn PageContent) *Report[T] { rp.res.web.below = fn; return rp }

// HeaderActions adds HTML, such as buttons, at the end of the page header.
func (rp *Report[T]) HeaderActions(fn func(ctx *Context) string) *Report[T] {
	rp.res.web.headerActions = fn
	return rp
}

// ID, Title, Slug, NavigationItem and FeatureGate implement PageInterface
// and FeatureGated.
func (rp *Report[T]) ID() string                                  { return rp.page.ID() }
func (rp *Report[T]) Title() string                               { return rp.page.Title() }
func (rp *Report[T]) Slug() string                                { return rp.page.Slug() }
func (rp *Report[T]) NavigationItem(ctx *Context) *NavigationItem { return rp.page.NavigationItem(ctx) }
func (rp *Report[T]) FeatureGate() Condition                      { return rp.page.feature }

// URL returns the report's address in a panel.
func (rp *Report[T]) URL(p *Panel) string { return rp.page.URL(p) }

// RegisterRoutes implements PageInterface.
func (rp *Report[T]) RegisterRoutes(p *Panel, r *router.Router) {
	base := rp.URL(p)
	get := func(path string, h func(ctx *Context) error) {
		r.GET(path, func(c *gcontext.Context) error {
			ctx, err := p.AuthorizeAccess(c)
			if err != nil {
				return err
			}
			return h(ctx)
		})
	}
	get(base, func(ctx *Context) error { return rp.res.handleList(ctx, base) })
	get(base+"/export", func(ctx *Context) error { return rp.res.handleExport(ctx) })
	p.mountSavedViewWeb(r, rp.res, base)
	rp.res.mountColumns(p, r, base)
}

// keptQuery picks the page's own parameters from the address.
func (h *listHooks) keptQuery(q url.Values) url.Values {
	out := url.Values{}
	if h != nil {
		for _, k := range h.keep {
			if vs := q[k]; len(vs) > 0 {
				out[k] = vs
			}
		}
	}
	return out
}

// renderReport puts the table in the report's page.
func (r *BaseResource[T]) renderReport(ctx *Context, views, table string) error {
	h := r.web
	part := func(fn PageContent) (string, error) {
		if fn == nil {
			return "", nil
		}
		return fn(ctx)
	}
	above, err := part(h.above)
	if err != nil {
		return err
	}
	below, err := part(h.below)
	if err != nil {
		return err
	}
	desc, actions := "", ""
	if h.description != "" {
		desc = fmt.Sprintf(`<p class="filament-description">%s</p>`, html.EscapeString(h.description))
	}
	if h.headerActions != nil {
		actions = `<div class="filament-page-actions" style="display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap;">` + h.headerActions(ctx) + `</div>`
	}
	return r.renderPageStatus(ctx, http.StatusOK, r.pluralModelName, fmt.Sprintf(
		`<div class="filament-header"><div><h1 class="filament-title">%s</h1>%s</div>%s</div>%s%s<div class="gf-report">%s</div>%s`,
		html.EscapeString(r.pluralModelName), desc, actions, above, views, table, below))
}
