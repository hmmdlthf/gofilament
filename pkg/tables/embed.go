package tables

import (
	"cmp"
	"fmt"
	"html"
	neturl "net/url"
	"sort"
	"strconv"
	"strings"
)

// embedding is where a table inside another record's page keeps its search,
// sort, group and page: in that page's own address, under parameters of its own.
type embedding struct {
	pageURL string
	prefix  string
	keep    neturl.Values
	query   string
}

// Embed renders the table as part of the page at pageURL. Its search, sort,
// group and page links stay on that page and use query parameters that begin with
// prefix, so several tables can share it; keep holds the parameters of the
// others. Filters are not shown.
func (t *Table[T]) Embed(pageURL, prefix string, keep neturl.Values) *Table[T] {
	t.embed = &embedding{pageURL: pageURL, prefix: prefix, keep: keep}
	return t
}

// ActionQuery adds a query to the addresses of an embedded table's own row
// and bulk actions, such as the page to come back to.
func (t *Table[T]) ActionQuery(q neturl.Values) *Table[T] {
	if t.embed != nil && len(q) > 0 {
		t.embed.query = "?" + q.Encode()
	}
	return t
}

func (t *Table[T]) actionQuery() string {
	if t.embed == nil {
		return ""
	}
	return t.embed.query
}

func (t *Table[T]) listURL(basePath string) string {
	if t.embed != nil {
		return t.embed.pageURL
	}
	return basePath
}

func (t *Table[T]) param(name string) string {
	if t.embed != nil {
		return t.embed.prefix + name
	}
	return name
}

func (t *Table[T]) embeddedURL(search, sortCol, sortDir string, page int) string {
	q := neturl.Values{}
	for k, vs := range t.embed.keep {
		q[k] = vs
	}
	if search != "" {
		q.Set(t.param("search"), search)
	}
	if sortCol != "" {
		q.Set(t.param("sort"), sortCol)
		q.Set(t.param("direction"), sortDir)
	}
	if g := t.embeddedGroup(); g != "" {
		q.Set(t.param("group"), g)
	}
	if page > 1 {
		q.Set(t.param("page"), strconv.Itoa(page))
	}
	if len(q) == 0 {
		return t.embed.pageURL
	}
	return t.embed.pageURL + "?" + q.Encode()
}

// embeddedGroup is the group parameter of an embedded table's address, ""
// while it is grouped as it is by default.
func (t *Table[T]) embeddedGroup() string {
	if t.activeGroup == t.defaultGroup {
		return ""
	}
	return cmp.Or(t.activeGroup, "none")
}

// sortURL sorts by a column, the other way round when it is sorted already.
func (t *Table[T]) sortURL(basePath, column string) string {
	dir := "asc"
	if t.sortCol == column && t.sortDir == "asc" {
		dir = "desc"
	}
	if t.embed != nil {
		return html.EscapeString(t.embeddedURL(t.searchQuery, column, dir, 1))
	}
	return html.EscapeString(t.listURLWith(basePath, "sort", column, "direction", dir))
}

func (t *Table[T]) clearSearchURL(basePath string) string {
	if t.embed != nil {
		return t.embeddedURL("", t.sortCol, t.sortDir, 1)
	}
	return t.listURLWith(basePath, "search", "")
}

// embedAttr marks an embedded table for the browser script, which swaps the
// tables alone and leaves the rest of the page as it is.
func (t *Table[T]) embedAttr() string {
	if t.embed == nil {
		return ""
	}
	return fmt.Sprintf(` data-embedded-list="%s"`, html.EscapeString(t.embed.prefix))
}

// embedInputs carries what a search keeps: this table's sort and the state
// of the page's other tables.
func (t *Table[T]) embedInputs() string {
	if t.embed == nil {
		return ""
	}
	q := neturl.Values{}
	for k, vs := range t.embed.keep {
		q[k] = vs
	}
	if t.sortCol != "" && t.sortCol != t.activeGroup {
		q.Set(t.param("sort"), t.sortCol)
		q.Set(t.param("direction"), t.sortDir)
	}
	names := make([]string, 0, len(q))
	for k := range q {
		names = append(names, k)
	}
	sort.Strings(names)
	var sb strings.Builder
	for _, k := range names {
		for _, v := range q[k] {
			fmt.Fprintf(&sb, `<input type="hidden" name="%s" value="%s" />`, html.EscapeString(k), html.EscapeString(v))
		}
	}
	return sb.String()
}

// pollSelector finds this table in the page that polling fetches.
func (t *Table[T]) pollSelector() string {
	if t.embed == nil {
		return ".filament-table-wrapper"
	}
	return fmt.Sprintf(`[data-embedded-list="%s"] .filament-table-wrapper`, t.embed.prefix)
}
