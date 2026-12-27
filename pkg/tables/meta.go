package tables

// ActionDTO describes a row, header or bulk action to API clients.
type ActionDTO struct {
	Name                 string   `json:"name"`
	Label                string   `json:"label"`
	Icon                 string   `json:"icon,omitempty"`
	Color                string   `json:"color,omitempty"`
	RequiresConfirmation bool     `json:"requires_confirmation,omitempty"`
	ModalHeading         string   `json:"modal_heading,omitempty"`
	ModalDescription     string   `json:"modal_description,omitempty"`
	Formats              []string `json:"formats,omitempty"`
	// Custom marks actions run through the API (not view / edit / delete).
	Custom  bool `json:"custom,omitempty"`
	HasForm bool `json:"has_form,omitempty"`
	// Link marks actions that open a per-row URL (row meta "links") instead
	// of running on the server. A bulk action's URL comes from the bulk
	// endpoint, as "url".
	Link bool `json:"link,omitempty"`
	// URL is the page a header action opens (TableAction.LinkTo).
	URL string `json:"url,omitempty"`
	// RefreshOnReturn: reload the list when the user comes back from the
	// link (TableAction.RefreshOnReturn).
	RefreshOnReturn bool `json:"refresh_on_return,omitempty"`
}

// ToDTO describes the action.
func (a *TableAction[T]) ToDTO() ActionDTO {
	return ActionDTO{
		Name: a.name, Label: a.label, Icon: a.icon, Color: a.color,
		RequiresConfirmation: a.requiresConfirmation,
		ModalHeading:         a.modalHeading, ModalDescription: a.modalDescription,
		Custom:  a.runner != nil || a.IsLink(),
		HasForm: a.formBuilder != nil,
		Link:    a.IsLink(),
		URL:     a.href,

		RefreshOnReturn: a.IsLink() && a.refreshOnReturn,
	}
}

// ToDTO describes the bulk action.
func (b *BulkActionDef) ToDTO() ActionDTO {
	return ActionDTO{
		Name: b.name, Label: b.label, Icon: b.icon, Color: b.color,
		RequiresConfirmation: b.requiresConfirmation, Formats: b.formats,
		Link: b.IsLink(),
	}
}

// TableMeta lists the actions a table offers.
type TableMeta struct {
	Actions       []ActionDTO `json:"actions"`
	BulkActions   []ActionDTO `json:"bulk_actions"`
	HeaderActions []ActionDTO `json:"header_actions"`
	Reorderable   bool        `json:"reorderable,omitempty"`
	// TotalsOnly: show only the all-results summary row (Table.TotalsOnly).
	TotalsOnly bool `json:"totals_only,omitempty"`
	// Poll: refresh the list this often (Table.Poll), e.g. "10s".
	Poll string `json:"poll,omitempty"`
	// ColumnFilters: filters are opened from the column headings.
	ColumnFilters bool `json:"column_filters,omitempty"`
}

// Meta describes the table's actions.
func (t *Table[T]) Meta() TableMeta {
	t.applyGates()
	m := TableMeta{Actions: []ActionDTO{}, BulkActions: []ActionDTO{}, HeaderActions: []ActionDTO{}, Reorderable: t.IsReorderable(), TotalsOnly: t.totalsOnly, Poll: t.poll, ColumnFilters: t.HasColumnFilters()}
	for _, a := range t.GetActions() {
		m.Actions = append(m.Actions, a.ToDTO())
	}
	for _, a := range t.GetBulkActions() {
		m.BulkActions = append(m.BulkActions, a.ToDTO())
	}
	for _, a := range t.GetHeaderActions() {
		m.HeaderActions = append(m.HeaderActions, a.ToDTO())
	}
	return m
}

// columnDescriber lets a column add type-specific details to its DTO.
type columnDescriber interface {
	describeColumn(dto *ColumnDTO)
}

func (c *BaseColumn[T]) describeColumn(dto *ColumnDTO) {
	dto.Weight = c.weight
	dto.Icon = c.icon
	dto.Copyable = c.copyable
	dto.Editable = c.editable
}

func (c *TextColumnDef[T]) describeColumn(dto *ColumnDTO) {
	c.BaseColumn.describeColumn(dto)
	dto.DateTime = c.isDateTime
	dto.DateTimeFormat = c.dateTimeFmt
	dto.Currency = c.currency
	dto.Limit = c.limit
	switch {
	case c.isDateTime:
		dto.Type = "datetime"
	case c.currency != "" || c.isMoney:
		dto.Type = "money"
	}
}

func (c *BadgeColumnDef[T]) describeColumn(dto *ColumnDTO) {
	c.BaseColumn.describeColumn(dto)
	dto.Type = "badge"
	dto.Colors = c.colors
	dto.Options = c.labels
}

func (c *ToggleColumnDef[T]) describeColumn(dto *ColumnDTO) {
	c.BaseColumn.describeColumn(dto)
	dto.Type = "toggle"
	dto.Editable = true
}

func (c *IconColumnDef[T]) describeColumn(dto *ColumnDTO) {
	c.BaseColumn.describeColumn(dto)
	dto.Type = "icon"
}

func (c *ImageColumnDef[T]) describeColumn(dto *ColumnDTO) {
	c.BaseColumn.describeColumn(dto)
	dto.Type = "image"
	dto.Circular = c.isCircular
}

func (c *SelectColumnDef[T]) describeColumn(dto *ColumnDTO) {
	c.BaseColumn.describeColumn(dto)
	dto.Type = "select"
	dto.Editable = true
	dto.Options = c.options
}

func (c *TextInputColumnDef[T]) describeColumn(dto *ColumnDTO) {
	c.BaseColumn.describeColumn(dto)
	dto.Type = "text_input"
	dto.Editable = true
}

func (c *ColorColumnDef[T]) describeColumn(dto *ColumnDTO) {
	c.BaseColumn.describeColumn(dto)
	dto.Type = "color"
}

// ValueLabels are the labels a badge shows for its values.
func (c *BadgeColumnDef[T]) ValueLabels() map[string]string { return c.labels }

// ValueLabels are the labels of the column's choices.
func (c *SelectColumnDef[T]) ValueLabels() map[string]string { return c.options }
