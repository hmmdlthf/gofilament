package tables

import (
	"context"
	"fmt"
	"html"
	neturl "net/url"
	"reflect"
	"regexp"
	"strings"
)

// ColumnRenderer is an internal interface for rendering typed column cells.
type ColumnRenderer[T any] interface {
	GetName() string
	FormatLabel() string
	RenderCell(record T, rawValue any) string
}

// CellContextRenderer is an optional interface for columns requiring record ID and basePath context.
type CellContextRenderer[T any] interface {
	RenderCellWithContext(record T, recordID, basePath string, rawValue any) string
}

// ColumnToggleable is an optional interface for columns that can be shown or hidden.
type ColumnToggleable interface {
	IsToggleable() bool
	IsToggledHiddenByDefault() bool
}

// Table represents a complete data table specification for model type T.
type Table[T any] struct {
	columns                   []ColumnRenderer[T]
	filters                   []FilterInterface
	actions                   []*TableAction[T]
	bulkActions               []*BulkActionDef
	headerActions             []*TableAction[T]
	guidePrefix               string // walkthrough marks prefix, e.g. "list.tickets"; "" for none
	records                   []T
	totalCount                int
	page                      int
	perPage                   int
	searchQuery               string
	sortCol                   string
	sortDir                   string
	activeFilters             map[string]string
	versionFunc               func(record T) string
	idFunc                    func(record T) string
	toggleable                bool
	reorderable               bool
	reorderCol                string
	softDeletes               bool
	isTrashed                 func(record T) bool
	listMode                  string
	perPageOptions            []int
	mobilePaginationPosition  string
	defaultColumns            []string
	selectableColumns         []string
	advancedSearchableColumns []string
	advancedSearchEnabled     bool
	groups                    []string
	defaultGroup              string
	activeGroup               string
	totals                    Summaries
	totalsOnly                bool
	ctx                       context.Context
	hasGates                  bool
	poll                      string
	currentURL                string
}

// New creates an empty Table instance.
func New[T any]() *Table[T] {
	return &Table[T]{
		columns:        make([]ColumnRenderer[T], 0),
		filters:        make([]FilterInterface, 0),
		actions:        make([]*TableAction[T], 0),
		bulkActions:    make([]*BulkActionDef, 0),
		headerActions:  make([]*TableAction[T], 0),
		page:           1,
		perPage:        15,
		perPageOptions: []int{10, 15, 25, 50, 100},
		listMode:       "pagination",
		activeFilters:  make(map[string]string),
	}
}

// Poll refreshes the table every interval ("10s", "1m", "500ms") while the
// list is open, keeping its search, sort, filters, tab and page. The web
// list swaps only the table; API clients get the interval as "poll".
func (t *Table[T]) Poll(interval string) *Table[T] {
	t.poll = interval
	return t
}

// GetPoll returns the polling interval ("" when the table does not poll).
func (t *Table[T]) GetPoll() string {
	return t.poll
}

// CurrentURL sets the URL the list is shown at, with its query string;
// polling fetches it again. Without it the table builds the URL from its
// own search, sort, filters and page.
func (t *Table[T]) CurrentURL(u string) *Table[T] {
	t.currentURL = u
	return t
}

// Pagination configures the table for paginated record browsing with an optional items-per-page.
func (t *Table[T]) Pagination(perPage ...int) *Table[T] {
	t.listMode = "pagination"
	if len(perPage) > 0 && perPage[0] > 0 {
		t.perPage = perPage[0]
	}
	return t
}

// InfiniteScroll configures the table for infinite scrolling with an optional chunk size.
func (t *Table[T]) InfiniteScroll(perPage ...int) *Table[T] {
	t.listMode = "infinite_scroll"
	if len(perPage) > 0 && perPage[0] > 0 {
		t.perPage = perPage[0]
	}
	return t
}

// ListMode sets the list loading mode ("pagination" or "infinite_scroll").
func (t *Table[T]) ListMode(mode string) *Table[T] {
	t.listMode = mode
	return t
}

// PerPage sets the records per page / chunk size.
func (t *Table[T]) PerPage(n int) *Table[T] {
	if n > 0 {
		t.perPage = n
	}
	return t
}

// PerPageOptions sets the selectable page size options.
func (t *Table[T]) PerPageOptions(opts ...int) *Table[T] {
	if len(opts) > 0 {
		t.perPageOptions = opts
	}
	return t
}

// GetListMode returns the configured list mode.
func (t *Table[T]) GetListMode() string {
	if t.listMode == "" {
		return "pagination"
	}
	return t.listMode
}

// GetPerPage returns the configured items per page.
func (t *Table[T]) GetPerPage() int {
	if t.perPage <= 0 {
		return 15
	}
	return t.perPage
}

// GetPerPageOptions returns the configured per page choices.
func (t *Table[T]) GetPerPageOptions() []int {
	if len(t.perPageOptions) == 0 {
		return []int{10, 15, 25, 50, 100}
	}
	return t.perPageOptions
}

// MobilePaginationPosition sets the mobile pagination position for the table ("top" or "fab").
func (t *Table[T]) MobilePaginationPosition(pos string) *Table[T] {
	t.mobilePaginationPosition = pos
	return t
}

// GetMobilePaginationPosition returns the mobile pagination position, defaulting to "top".
func (t *Table[T]) GetMobilePaginationPosition() string {
	if t.mobilePaginationPosition == "" {
		return "top"
	}
	return t.mobilePaginationPosition
}

// Toggleable enables or disables the column show/hide toggler.
func (t *Table[T]) Toggleable(enabled ...bool) *Table[T] {
	t.toggleable = len(enabled) == 0 || enabled[0]
	return t
}

// IsToggleable returns whether column toggling is enabled.
func (t *Table[T]) IsToggleable() bool {
	return t.toggleable
}

// DefaultColumns configures which columns are visible by default.
func (t *Table[T]) DefaultColumns(cols ...string) *Table[T] {
	t.defaultColumns = cols
	return t
}

// GetDefaultColumns returns the column names visible by default.
func (t *Table[T]) GetDefaultColumns() []string {
	t.applyGates()
	if len(t.defaultColumns) > 0 {
		return t.defaultColumns
	}
	var defs []string
	for _, col := range t.columns {
		if ct, ok := any(col).(interface{ IsToggledHiddenByDefault() bool }); ok && ct.IsToggledHiddenByDefault() {
			continue
		}
		defs = append(defs, col.GetName())
	}
	return defs
}

// SelectableColumns configures which columns are available for the user to select / toggle.
func (t *Table[T]) SelectableColumns(cols ...string) *Table[T] {
	t.selectableColumns = cols
	t.toggleable = true
	return t
}

// GetSelectableColumns returns the list of column names that can be toggled by the user.
func (t *Table[T]) GetSelectableColumns() []string {
	t.applyGates()
	if len(t.selectableColumns) > 0 {
		return t.selectableColumns
	}
	var sels []string
	for _, col := range t.columns {
		if ct, ok := any(col).(interface{ IsToggleable() bool }); ok {
			if ct.IsToggleable() {
				sels = append(sels, col.GetName())
			}
		}
	}
	if len(sels) == 0 && len(t.columns) > 0 {
		for _, col := range t.columns {
			sels = append(sels, col.GetName())
		}
	}
	return sels
}

// AdvancedSearchable configures which columns are available for user-driven advanced search.
func (t *Table[T]) AdvancedSearchable(cols ...string) *Table[T] {
	t.advancedSearchableColumns = cols
	t.advancedSearchEnabled = len(cols) > 0
	return t
}

// GetAdvancedSearchableColumns returns the list of column names enabled for advanced search.
func (t *Table[T]) GetAdvancedSearchableColumns() []string {
	t.applyGates()
	if len(t.advancedSearchableColumns) > 0 {
		return t.advancedSearchableColumns
	}
	var advs []string
	for _, col := range t.columns {
		if ca, ok := any(col).(interface{ IsAdvancedSearchable() bool }); ok && ca.IsAdvancedSearchable() {
			advs = append(advs, col.GetName())
		}
	}
	return advs
}

// IsAdvancedSearchEnabled reports whether advanced search is active on this table.
func (t *Table[T]) IsAdvancedSearchEnabled() bool {
	return t.advancedSearchEnabled || len(t.GetAdvancedSearchableColumns()) > 0
}

// GetColumnDTOs returns the ColumnDTO representation of all columns in the table.
func (t *Table[T]) GetColumnDTOs() []ColumnDTO {
	t.applyGates()
	dtos := make([]ColumnDTO, 0, len(t.columns))
	defaultSet := make(map[string]bool)
	for _, d := range t.GetDefaultColumns() {
		defaultSet[d] = true
	}
	selectableSet := make(map[string]bool)
	for _, s := range t.GetSelectableColumns() {
		selectableSet[s] = true
	}
	advSearchSet := make(map[string]bool)
	for _, a := range t.GetAdvancedSearchableColumns() {
		advSearchSet[a] = true
	}

	for _, col := range t.columns {
		dto := ColumnToDTO(col)
		if len(t.defaultColumns) > 0 {
			dto.IsDefault = defaultSet[dto.Name]
			dto.ToggledHiddenByDefault = !dto.IsDefault
		}
		if len(t.selectableColumns) > 0 {
			dto.Selectable = selectableSet[dto.Name]
			dto.Toggleable = dto.Selectable
		} else if !dto.Selectable && len(t.columns) > 0 {
			dto.Selectable = true
			dto.Toggleable = true
		}
		if len(advSearchSet) > 0 {
			dto.AdvancedSearchable = advSearchSet[dto.Name]
		}
		dtos = append(dtos, dto)
	}
	return dtos
}

// Reorderable enables drag-and-drop row reordering.
func (t *Table[T]) Reorderable(col ...string) *Table[T] {
	t.reorderable = true
	if len(col) > 0 {
		t.reorderCol = col[0]
	} else {
		t.reorderCol = "sort_order"
	}
	return t
}

// IsReorderable returns whether row reordering is enabled.
func (t *Table[T]) IsReorderable() bool {
	return t.reorderable
}

// reorderActive reports whether rows can be dragged now: only the plain
// list (no search, filters or grouping) in position order shows every row
// in its real place.
func (t *Table[T]) reorderActive() bool {
	if !t.reorderable || t.searchQuery != "" || t.activeGroup != "" {
		return false
	}
	if t.sortCol != "" && t.sortCol != t.reorderCol {
		return false
	}
	for k, v := range t.activeFilters {
		if v != "" && k != "trashed" {
			return false
		}
	}
	return true
}

// GetReorderColumn returns the sort order column name.
func (t *Table[T]) GetReorderColumn() string {
	return t.reorderCol
}

// SoftDeletes enables soft-delete awareness and trashed row presentation.
func (t *Table[T]) SoftDeletes(enabled ...bool) *Table[T] {
	t.softDeletes = len(enabled) == 0 || enabled[0]
	return t
}

// IsTrashed sets the closure to identify if a record is soft-deleted.
func (t *Table[T]) IsTrashed(fn func(record T) bool) *Table[T] {
	t.isTrashed = fn
	return t
}

// IsSoftDeletesEnabled returns true if soft-deletes are active on this table.
func (t *Table[T]) IsSoftDeletesEnabled() bool {
	return t.softDeletes
}

// HasFilter checks if a filter with the given name is registered.
func (t *Table[T]) HasFilter(name string) bool {
	t.applyGates()
	for _, f := range t.filters {
		if f.GetName() == name {
			return true
		}
	}
	return false
}

// ResolveFilters combines explicitly registered filters with auto-generated column filters.
func (t *Table[T]) ResolveFilters() []FilterInterface {
	t.applyGates()
	allFilters := make([]FilterInterface, 0, len(t.filters))
	existing := make(map[string]bool)

	// Add explicit filters first
	for _, f := range t.filters {
		allFilters = append(allFilters, f)
		existing[f.GetName()] = true
		if f.GetColumn() != "" {
			existing[f.GetColumn()] = true
		}
	}

	// Auto-create filters for columns marked Filterable() or RefinedFilter()
	for _, col := range t.columns {
		if c, ok := any(col).(interface {
			GetName() string
			GetLabel() string
			IsFilterable() bool
			IsRefinedFilter() bool
			GetFilterOptions() map[string]string
		}); ok {
			colName := c.GetName()
			if c.IsFilterable() && !existing[colName] {
				label := c.GetLabel()
				if c.IsRefinedFilter() {
					rf := RefinedFilter(colName).Label(label).Column(colName)
					if opts := c.GetFilterOptions(); len(opts) > 0 {
						rf.Options(opts)
					}
					allFilters = append(allFilters, rf)
				} else {
					sf := SelectFilter(colName).Label(label).Column(colName)
					if opts := c.GetFilterOptions(); len(opts) > 0 {
						sf.Options(opts)
					}
					allFilters = append(allFilters, sf)
				}
				existing[colName] = true
			}
		}
	}

	return allFilters
}

// GetFilters returns registered and column-resolved filters.
func (t *Table[T]) GetFilters() []FilterInterface {
	return t.ResolveFilters()
}

// Columns registers table columns.
func (t *Table[T]) Columns(cols ...ColumnRenderer[T]) *Table[T] {
	t.columns = cols
	t.markGates()
	return t
}

// Filters registers table filters.
func (t *Table[T]) Filters(filters ...FilterInterface) *Table[T] {
	t.filters = filters
	return t
}

// Actions registers row-level actions.
func (t *Table[T]) Actions(actions ...*TableAction[T]) *Table[T] {
	t.actions = actions
	t.markGates()
	return t
}

// AppendActions adds row-level actions after the ones already registered.
func (t *Table[T]) AppendActions(actions ...*TableAction[T]) *Table[T] {
	t.actions = append(t.actions, actions...)
	t.markGates()
	return t
}

// BulkActions registers multi-record actions.
func (t *Table[T]) BulkActions(actions ...*BulkActionDef) *Table[T] {
	t.bulkActions = actions
	t.markGates()
	return t
}

// HeaderActions registers table header actions.
func (t *Table[T]) HeaderActions(actions ...*TableAction[T]) *Table[T] {
	t.headerActions = actions
	t.markGates()
	return t
}

// RecordID sets the closure to extract a unique string ID from record T.
func (t *Table[T]) RecordID(fn func(record T) string) *Table[T] {
	t.idFunc = fn
	return t
}

// RecordVersion sets the closure giving a record's version token. Rows then
// carry it (data-version) so inline edits can detect conflicting changes.
func (t *Table[T]) RecordVersion(fn func(record T) string) *Table[T] {
	t.versionFunc = fn
	return t
}

// SetData populates records and pagination state into the table.
func (t *Table[T]) SetData(records []T, total, page, perPage int, search, sortCol, sortDir string, filters map[string]string) *Table[T] {
	t.records = records
	t.totalCount = total
	t.page = page
	if t.page < 1 {
		t.page = 1
	}
	t.perPage = perPage
	if t.perPage < 1 {
		t.perPage = 15
	}
	t.searchQuery = search
	t.sortCol = sortCol
	t.sortDir = sortDir
	if filters != nil {
		t.activeFilters = filters
	}
	return t
}

// extractRecordID safely gets an ID string from a record.
func (t *Table[T]) extractRecordID(record T) string {
	if t.idFunc != nil {
		return t.idFunc(record)
	}

	val := reflect.ValueOf(record)
	if val.Kind() == reflect.Pointer && !val.IsNil() {
		val = val.Elem()
	}
	if val.Kind() == reflect.Struct {
		field := val.FieldByName("ID")
		if field.IsValid() {
			return fmt.Sprintf("%v", field.Interface())
		}
	}
	return ""
}

// GetColumns returns the configured columns.
// ImageURLs returns the URL of each image column for a record, keyed by
// column name (columns without a value are left out).
func (t *Table[T]) ImageURLs(rec T) map[string]string {
	var out map[string]string
	for _, col := range t.GetColumns() {
		ic, ok := col.(*ImageColumnDef[T])
		if !ok {
			continue
		}
		if u := ic.ImageURL(rec, t.extractFieldValue(rec, col.GetName())); u != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[col.GetName()] = u
		}
	}
	return out
}

func (t *Table[T]) GetColumns() []ColumnRenderer[T] {
	t.applyGates()
	return t.columns
}

// GetHeaderActions returns the configured header actions.
func (t *Table[T]) GetHeaderActions() []*TableAction[T] {
	t.applyGates()
	return t.headerActions
}

// GetActions returns the row-level actions.
func (t *Table[T]) GetActions() []*TableAction[T] {
	t.applyGates()
	return t.actions
}

// GetBulkActions returns the bulk actions.
func (t *Table[T]) GetBulkActions() []*BulkActionDef {
	t.applyGates()
	return t.bulkActions
}

// ExtractFieldValue extracts a field value by name using reflection or closures.
func (t *Table[T]) ExtractFieldValue(record T, name string) any {
	return t.extractFieldValue(record, name)
}

// ExtractRecordID returns the record ID.
func (t *Table[T]) ExtractRecordID(record T) string {
	return t.extractRecordID(record)
}

func (t *Table[T]) ctxOrBg() context.Context {
	if t.ctx != nil {
		return t.ctx
	}
	return context.Background()
}

// HasContextColumns reports whether any column the request may see uses
// ValueUsing (feature-gated-off columns are left out).
func (t *Table[T]) HasContextColumns() bool {
	for _, col := range t.GetColumns() {
		if hc, ok := col.(interface{ HasContextValue() bool }); ok && hc.HasContextValue() {
			return true
		}
	}
	return false
}

// ContextColumnValues evaluates the ValueUsing columns the request may see
// for record (feature-gated-off columns are left out).
func (t *Table[T]) ContextColumnValues(ctx context.Context, record T) map[string]any {
	var out map[string]any
	for _, col := range t.GetColumns() {
		if ec, ok := col.(interface {
			EvalContextValue(ctx context.Context, record T) (any, bool)
		}); ok {
			if v, ok := ec.EvalContextValue(ctx, record); ok {
				if out == nil {
					out = map[string]any{}
				}
				out[col.GetName()] = v
			}
		}
	}
	return out
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// DisplayValues returns, for columns that compute their value with Value or
// ValueUsing, the cell's text as the web table shows it, when it differs from
// the record's field of the same name. Clients draw these instead of the
// field's raw value.
func (t *Table[T]) DisplayValues(ctx context.Context, record T) map[string]string {
	var out map[string]string
	for _, col := range t.GetColumns() {
		if hc, ok := col.(interface{ HasComputedValue() bool }); !ok || !hc.HasComputedValue() {
			continue
		}
		if _, isAudio := col.(interface{ AudioSource(T, any) (string, string) }); isAudio {
			continue
		}
		raw := t.extractFieldValue(record, col.GetName())
		if ec, ok := col.(interface {
			EvalContextValue(ctx context.Context, record T) (any, bool)
		}); ok {
			if v, ok := ec.EvalContextValue(ctx, record); ok {
				raw = v
			}
		}
		text := strings.TrimSpace(html.UnescapeString(htmlTag.ReplaceAllString(col.RenderCell(record, raw), "")))
		field := ""
		if v := t.extractFieldValue(record, col.GetName()); v != nil {
			field = fmt.Sprint(v)
		}
		if text == field {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[col.GetName()] = text
	}
	return out
}

// AudioColumns returns, for audio columns that have a recording, the column
// name mapped to its source (URL or data: URI) and MIME type.
func (t *Table[T]) AudioColumns(record T) map[string][2]string {
	var out map[string][2]string
	for _, col := range t.GetColumns() {
		ac, ok := col.(interface{ AudioSource(T, any) (string, string) })
		if !ok {
			continue
		}
		src, mime := ac.AudioSource(record, t.extractFieldValue(record, col.GetName()))
		if src == "" {
			continue
		}
		if out == nil {
			out = map[string][2]string{}
		}
		out[col.GetName()] = [2]string{src, mime}
	}
	return out
}

// extractFieldValue extracts a field by name using struct field matching.
func (t *Table[T]) extractFieldValue(record T, name string) any {
	val := reflect.ValueOf(record)
	if val.Kind() == reflect.Pointer && !val.IsNil() {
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
	if f := val.FieldByName(name); f.IsValid() {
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

// Render renders the entire table HTML.
func (t *Table[T]) Render(basePath string) string {
	t.applyGates()
	var sb strings.Builder

	storageKey := fmt.Sprintf("filament_cols_%s", strings.ReplaceAll(basePath, "/", "_"))

	// Setup Alpine x-data for column toggling
	alpineData := ""
	if t.toggleable {
		var colPairs []string
		defSet := make(map[string]bool)
		for _, d := range t.GetDefaultColumns() {
			defSet[d] = true
		}
		for _, col := range t.columns {
			visible := defSet[col.GetName()]
			colPairs = append(colPairs, fmt.Sprintf(`"%s": %t`, col.GetName(), visible))
		}
		initialJSON := fmt.Sprintf("{%s}", strings.Join(colPairs, ", "))
		alpineData = fmt.Sprintf(`x-data="{
  visibleCols: %s,
  toggleCol(name) {
    this.visibleCols[name] = !this.visibleCols[name];
    try { localStorage.setItem('%s', JSON.stringify(this.visibleCols)); } catch(e){}
  },
  init() {
    try {
      const saved = localStorage.getItem('%s');
      if (saved) { Object.assign(this.visibleCols, JSON.parse(saved)); }
    } catch(e){}
  }
}"`, initialJSON, storageKey, storageKey)
	}

	sb.WriteString(fmt.Sprintf(`<div class="filament-table-root" %s>`, alpineData))

	// Top controls: Search, Filters, Column Toggle, Header Actions
	sb.WriteString(`<div class="filament-card" style="padding: 1rem 1.25rem; margin-bottom: 1rem;">`)
	sb.WriteString(fmt.Sprintf(`<form method="GET" action="%s" style="display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 1rem;">`, basePath))
	if adv := t.activeFilters["_advanced_search"]; adv != "" {
		// the filter controls submit this form: keep the advanced search through it
		sb.WriteString(fmt.Sprintf(`<input type="hidden" name="advanced_search" value="%s" />`, html.EscapeString(adv)))
	}

	// Search bar
	sb.WriteString(`<div style="display: flex; align-items: center; gap: 0.75rem; flex: 1; max-width: 24rem;">`)
	sb.WriteString(fmt.Sprintf(`<input type="text" name="search" value="%s" placeholder="Search records..." class="form-control"%s />`, html.EscapeString(t.searchQuery), t.guideAttr("search")))
	if t.searchQuery != "" {
		sb.WriteString(fmt.Sprintf(`<a href="%s" class="btn btn-secondary btn-sm" title="Clear search">&times;</a>`, basePath))
	}
	sb.WriteString(`</div>`)

	// Filters
	if len(t.filters) > 0 {
		sb.WriteString(`<div style="display: flex; align-items: center; gap: 0.75rem; flex-wrap: wrap;">`)
		for _, f := range t.filters {
			currentVal := t.activeFilters[f.GetName()]
			sb.WriteString(t.markFilter(f.GetName(), f.Render(currentVal)))
		}
		sb.WriteString(`</div>`)
	}

	sb.WriteString(t.groupSelectHTML())

	// Right toolbar controls: Column Toggler & Header Actions
	sb.WriteString(`<div style="display: flex; gap: 0.5rem; align-items: center;">`)

	sb.WriteString(`<button type="button" class="btn btn-secondary btn-sm" data-density-toggle title="Compact or comfortable rows" aria-pressed="false">Compact</button>`)

	// Column Toggler Popover
	if t.toggleable {
		sb.WriteString(`<div class="filament-dropdown-wrapper" style="position: relative;" x-data="{ open: false }">`)
		sb.WriteString(`<button type="button" @click="open = !open" class="btn btn-secondary btn-sm" style="display: inline-flex; align-items: center; gap: 0.375rem;">`)
		sb.WriteString(`<svg style="width: 1rem; height: 1rem;" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 17V7m0 10a2 2 0 01-2 2H5a2 2 0 01-2-2V7a2 2 0 012-2h2a2 2 0 012 2m0 10a2 2 0 002 2h2a2 2 0 002-2M9 7a2 2 0 012-2h2a2 2 0 012 2m0 10V7m0 10a2 2 0 002 2h2a2 2 0 002-2V7a2 2 0 00-2-2h-2a2 2 0 00-2 2" /></svg>`)
		sb.WriteString(`<span>Columns</span></button>`)
		sb.WriteString(`<div x-show="open" @click.outside="open = false" style="display: none; position: absolute; right: 0; margin-top: 0.375rem; width: 14rem; background: white; border: 1px solid var(--gray-200); border-radius: 0.5rem; box-shadow: 0 10px 15px -3px rgba(0,0,0,0.1); padding: 0.5rem; z-index: 50;" :style="open ? 'display: block;' : 'display: none;'">`)
		sb.WriteString(`<div style="font-size: 0.75rem; font-weight: 600; color: var(--gray-500); padding: 0.25rem 0.5rem; text-transform: uppercase;">Toggle Columns</div>`)
		selSet := make(map[string]bool)
		for _, s := range t.GetSelectableColumns() {
			selSet[s] = true
		}
		for _, col := range t.columns {
			if !selSet[col.GetName()] {
				continue
			}
			isTogg := true
			if ct, ok := col.(ColumnToggleable); ok && !ct.IsToggleable() {
				isTogg = false
			}
			if isTogg {
				sb.WriteString(fmt.Sprintf(`
<label style="display: flex; align-items: center; gap: 0.5rem; padding: 0.375rem 0.5rem; font-size: 0.8125rem; cursor: pointer; border-radius: 0.25rem;" onmouseover="this.style.background='var(--gray-50)'" onmouseout="this.style.background='transparent'">
  <input type="checkbox" :checked="visibleCols['%s']" @change="toggleCol('%s')" style="accent-color: var(--primary-600);" />
  <span>%s</span>
</label>`, col.GetName(), col.GetName(), html.EscapeString(col.FormatLabel())))
			}
		}
		sb.WriteString(`</div></div>`)
	}

	// Header Actions
	if len(t.headerActions) > 0 {
		for _, ha := range t.headerActions {
			btnClass := "btn-primary"
			if ha.color == "secondary" {
				btnClass = "btn-secondary"
			} else if ha.color == "danger" {
				btnClass = "btn-danger"
			}
			if ha.name == "export" {
				sb.WriteString(t.exportLinks(basePath, ha.name, ha.label))
				continue
			}
			href := basePath + "/" + ha.name
			if ha.runner != nil {
				// confirm / form page that runs it (Handle)
				href = basePath + "/actions/" + neturl.PathEscape(ha.name)
			}
			sb.WriteString(fmt.Sprintf(`<a href="%s" class="btn %s"%s>%s</a>`, html.EscapeString(href), btnClass, t.headerGuideAttr(ha.name), html.EscapeString(ha.label)))
		}
	}
	sb.WriteString(`</div>`)

	sb.WriteString(`</form></div>`)
	sb.WriteString(t.filterChipsHTML(basePath))

	// Bulk Action Form Wrapper
	sb.WriteString(fmt.Sprintf(`<form method="POST" action="%s/bulk">`, basePath))

	// Bulk action bar (if bulk actions configured)
	if len(t.bulkActions) > 0 {
		sb.WriteString(`<div style="display: flex; align-items: center; justify-content: space-between; padding: 0.75rem 1rem; background-color: var(--gray-50); border: 1px solid var(--gray-200); border-bottom: none; border-radius: 0.75rem 0.75rem 0 0;">`)
		sb.WriteString(`<span style="font-size: 0.8125rem; color: var(--gray-500);">Select rows to perform bulk operations</span>`)
		sb.WriteString(`<div style="display: flex; gap: 0.5rem;">`)
		for _, ba := range t.bulkActions {
			sb.WriteString(ba.Render())
		}
		sb.WriteString(`</div></div>`)
	}

	// Table Container
	if t.poll != "" {
		pollURL := t.currentURL
		if pollURL == "" {
			pollURL = t.pageURL(basePath, t.page)
		}
		sb.WriteString(fmt.Sprintf(`<div class="filament-table-wrapper" hx-get="%s" hx-trigger="every %s" hx-select=".filament-table-wrapper" hx-swap="outerHTML">`,
			html.EscapeString(pollURL), html.EscapeString(t.poll)))
	} else {
		sb.WriteString(`<div class="filament-table-wrapper">`)
	}
	if t.reorderActive() {
		sb.WriteString(fmt.Sprintf(`<table class="filament-table" data-reorder-offset="%d">`, max(0, (t.page-1)*t.perPage)))
	} else {
		sb.WriteString(`<table class="filament-table">`)
	}
	sb.WriteString(`<thead><tr>`)

	// Reorder grip header
	if t.reorderActive() {
		sb.WriteString(`<th style="width: 2.5rem; text-align: center;" title="Drag to reorder">&#8942;&#8942;</th>`)
	}

	// Bulk checkbox header
	if len(t.bulkActions) > 0 {
		sb.WriteString(`<th style="width: 2.5rem; text-align: center;"><input type="checkbox" onclick="document.querySelectorAll('.row-select-checkbox').forEach(c => c.checked = this.checked)" /></th>`)
	}

	// Columns Header
	for _, col := range t.columns {
		sortLink := fmt.Sprintf("%s?sort=%s&direction=asc", basePath, col.GetName())
		if t.sortCol == col.GetName() && t.sortDir == "asc" {
			sortLink = fmt.Sprintf("%s?sort=%s&direction=desc", basePath, col.GetName())
		}
		arrow := ""
		if t.sortCol == col.GetName() {
			if t.sortDir == "asc" {
				arrow = " ↑"
			} else {
				arrow = " ↓"
			}
		}
		colStyle := ""
		if t.toggleable {
			colStyle = fmt.Sprintf(`:style="!visibleCols['%s'] ? 'display: none;' : ''"`, col.GetName())
		}
		sb.WriteString(fmt.Sprintf(`<th data-col="%s" %s><a href="%s" style="color: inherit; text-decoration: none;">%s%s</a></th>`,
			col.GetName(), colStyle, sortLink, html.EscapeString(col.FormatLabel()), arrow))
	}

	// Actions column header
	if len(t.actions) > 0 || t.softDeletes {
		sb.WriteString(`<th style="text-align: right;">Actions</th>`)
	}
	sb.WriteString(`</tr></thead><tbody>`)

	if len(t.records) == 0 {
		colspan := len(t.columns)
		if len(t.bulkActions) > 0 {
			colspan++
		}
		if t.reorderActive() {
			colspan++
		}
		if len(t.actions) > 0 || t.softDeletes {
			colspan++
		}
		sb.WriteString(fmt.Sprintf(`<tr class="empty-row"><td colspan="%d" style="text-align: center; padding: 3rem 1rem; color: var(--gray-400);">No records found.</td></tr>`, colspan))
	} else {
		lead := 0
		if t.reorderActive() {
			lead++
		}
		if len(t.bulkActions) > 0 {
			lead++
		}
		trail := 0
		if len(t.actions) > 0 || t.softDeletes {
			trail = 1
		}
		width := lead + len(t.columns) + trail
		hasSummaries := len(t.SummarizedColumns()) > 0
		var groupRecs []T
		curGroup, inGroup := "", false
		closeGroup := func() {
			if inGroup && hasSummaries && !t.totalsOnly {
				sb.WriteString(t.summaryRowHTML("Subtotal", t.summarize(groupRecs), lead, trail, "group-summary-row"))
			}
		}
		markedRow := false // walkthrough marks go on the first row's actions only
		for _, rec := range t.records {
			if t.activeGroup != "" {
				if k := groupKey(t.extractFieldValue(rec, t.activeGroup)); !inGroup || k != curGroup {
					closeGroup()
					n := 0
					for _, r := range t.records {
						if groupKey(t.extractFieldValue(r, t.activeGroup)) == k {
							n++
						}
					}
					label := k
					if label == "" {
						label = "(none)"
					}
					sb.WriteString(fmt.Sprintf(`<tr class="group-row"><td colspan="%d" style="background: var(--gray-100); font-weight: 600; font-size: 0.8125rem;">%s: %s <span style="color: var(--gray-500); font-weight: 400;">(%d)</span></td></tr>`,
						width, html.EscapeString(t.columnLabel(t.activeGroup)), html.EscapeString(label), n))
					curGroup, inGroup, groupRecs = k, true, nil
				}
				groupRecs = append(groupRecs, rec)
			}
			recID := t.extractRecordID(rec)
			isRecTrashed := t.softDeletes && t.isTrashed != nil && t.isTrashed(rec)
			trAttrs := ""
			if t.reorderActive() {
				trAttrs = fmt.Sprintf(`data-id="%s" class="table-row-draggable%s" draggable="true" ondragstart="event.dataTransfer.setData('text/plain', this.dataset.id); this.classList.add('table-row-dragging');" ondragend="this.classList.remove('table-row-dragging');" ondragover="event.preventDefault(); const dragging = document.querySelector('.table-row-draggable.table-row-dragging'); if (dragging && dragging !== this) { const rect = this.getBoundingClientRect(); const next = (event.clientY - rect.top)/(rect.bottom - rect.top) > 0.5; this.parentNode.insertBefore(dragging, next ? this.nextSibling : this); }" ondrop="event.preventDefault(); Filament.reorderRows('%s/reorder', this.closest('table'));"`, recID, func() string {
					if isRecTrashed {
						return " table-row-trashed"
					}
					return ""
				}(), basePath)
			} else {
				trAttrs = fmt.Sprintf(`data-id="%s"%s`, recID, func() string {
					if isRecTrashed {
						return ` class="table-row-trashed" style="background-color: rgba(254, 242, 242, 0.4);"`
					}
					return ""
				}())
			}

			if t.versionFunc != nil {
				trAttrs += fmt.Sprintf(` data-version="%s"`, html.EscapeString(t.versionFunc(rec)))
			}
			sb.WriteString(fmt.Sprintf(`<tr %s>`, trAttrs))

			// Reorder handle cell
			if t.reorderActive() {
				sb.WriteString(`<td class="drag-handle" data-label="Reorder" style="width: 2.5rem; text-align: center; cursor: grab; color: var(--gray-400); user-select: none;">&#8942;&#8942;</td>`)
			}

			// Bulk checkbox
			if len(t.bulkActions) > 0 {
				sb.WriteString(fmt.Sprintf(`<td class="table-cell-checkbox" data-label="Select" style="text-align: center;"><label class="table-checkbox-label"><input type="checkbox" name="selected_ids[]" value="%s" class="row-select-checkbox" /><span class="table-checkbox-text">Select</span></label></td>`, recID))
			}

			// Render columns
			for _, col := range t.columns {
				raw := t.extractFieldValue(rec, col.GetName())
				if ec, ok := col.(interface {
					EvalContextValue(ctx context.Context, record T) (any, bool)
				}); ok {
					if v, ok := ec.EvalContextValue(t.ctxOrBg(), rec); ok {
						raw = v
					}
				}
				colStyle := ""
				if t.toggleable {
					colStyle = fmt.Sprintf(`:style="!visibleCols['%s'] ? 'display: none;' : ''"`, col.GetName())
				}

				cellHTML := ""
				if ccr, ok := col.(CellContextRenderer[T]); ok {
					cellHTML = ccr.RenderCellWithContext(rec, recID, basePath, raw)
				} else {
					cellHTML = col.RenderCell(rec, raw)
				}

				sb.WriteString(fmt.Sprintf(`<td data-col="%s" data-label="%s" %s><span class="table-cell-value">%s</span></td>`, col.GetName(), html.EscapeString(col.FormatLabel()), colStyle, cellHTML))
			}

			if len(t.actions) > 0 || isRecTrashed {
				sb.WriteString(`<td class="table-cell-actions" data-label="Actions" style="text-align: right;"><div style="display: inline-flex; gap: 0.375rem; align-items: center;">`)
				if isRecTrashed {
					sb.WriteString(`<span class="badge badge-danger" style="font-size: 0.6875rem; margin-right: 0.25rem;">Trashed</span>`)
					restoreAct := RestoreAction[T]()
					forceDelAct := ForceDeleteAction[T]()
					sb.WriteString(restoreAct.Render(rec, recID, basePath))
					sb.WriteString(forceDelAct.Render(rec, recID, basePath))
				} else {
					for _, act := range t.actions {
						if act.IsAvailable(t.ctxOrBg(), rec) {
							sb.WriteString(t.markRowAction(act, act.Render(rec, recID, basePath), markedRow))
						}
					}
					markedRow = true
				}
				sb.WriteString(`</div></td>`)
			}
			sb.WriteString(`</tr>`)
		}
		closeGroup()
		if hasSummaries {
			sb.WriteString(`</tbody><tfoot>`)
			if !t.totalsOnly {
				sb.WriteString(t.summaryRowHTML("This page", t.summarize(t.records), lead, trail, "summary-row"))
			}
			if t.totals != nil {
				sb.WriteString(t.summaryRowHTML("All results", t.totals, lead, trail, "summary-row summary-row-total"))
			}
			sb.WriteString(`</tfoot><tbody>`)
		}
	}

	sb.WriteString(`</tbody></table></div>`)
	sb.WriteString(`</form>`)

	// Pagination
	totalPages := (t.totalCount + t.perPage - 1) / t.perPage
	if totalPages < 1 {
		totalPages = 1
	}

	sb.WriteString(`<div style="display: flex; align-items: center; justify-content: space-between; margin-top: 1rem; font-size: 0.875rem;">`)
	sb.WriteString(fmt.Sprintf(`<span style="color: var(--gray-500);">Showing page %d of %d (%d total records)</span>`, t.page, totalPages, t.totalCount))

	if totalPages > 1 {
		sb.WriteString(`<div style="display: flex; gap: 0.375rem;">`)
		if t.page > 1 {
			sb.WriteString(fmt.Sprintf(`<a href="%s" class="btn btn-secondary btn-sm">Previous</a>`, html.EscapeString(t.pageURL(basePath, t.page-1))))
		}
		if t.page < totalPages {
			sb.WriteString(fmt.Sprintf(`<a href="%s" class="btn btn-secondary btn-sm">Next</a>`, html.EscapeString(t.pageURL(basePath, t.page+1))))
		}
		sb.WriteString(`</div>`)
	}
	sb.WriteString(`</div>`)

	sb.WriteString(`</div>`) // Close filament-table-root

	return sb.String()
}
