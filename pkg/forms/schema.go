package forms

import (
	"context"
	"sort"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/storage"
)

// Option is one choice of a select, radio or checkbox list.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	// Description is optional secondary text (shown under the label where supported).
	Description string `json:"description,omitempty"`
	// Image is the URL of a picture of the choice, with its host (the client
	// may be an app). Radio and CheckboxList show their choices as picture
	// cards when any of them has one. Square pictures fit best.
	Image string `json:"image,omitempty"`
}

// OptionsFunc loads the options of a field for the current request, e.g. the
// categories of the active tenant.
type OptionsFunc func(ctx context.Context) []Option

// OptionSearchFunc returns the options matching a search text. Use it for
// large lists (products, customers) that should not be sent in full.
type OptionSearchFunc func(ctx context.Context, query string, limit int) []Option

// OptionLabelFunc resolves the label of an already selected value of a
// searchable remote select.
type OptionLabelFunc func(ctx context.Context, value string) string

// Node is the JSON description of one form component. Clients that render
// forms themselves (the Flutter engine, mobile apps, headless integrations)
// build their widgets from a tree of nodes.
type Node struct {
	// Kind is "field" for inputs or the container kind: section, grid, tabs,
	// tab, fieldset, split, wizard, step, repeater (Type "builder" for a
	// Builder), block.
	Kind string `json:"kind"`
	// Type is the input type of a field: text, email, password, number, tel,
	// url, textarea, select, toggle, date, datetime, time, file, image, tags,
	// color, hidden, radio, checkbox_list, rich_text, markdown, key_value, code.
	Type string `json:"type,omitempty"`

	Name             string `json:"name,omitempty"`
	Label            string `json:"label,omitempty"`
	Placeholder      string `json:"placeholder,omitempty"`
	HelperText       string `json:"helper_text,omitempty"`
	Default          any    `json:"default,omitempty"`
	Required         bool   `json:"required,omitempty"`
	RequiredOnCreate bool   `json:"required_on_create,omitempty"`
	HiddenOnEdit     bool   `json:"hidden_on_edit,omitempty"`
	Disabled         bool   `json:"disabled,omitempty"`
	ColumnSpan       int    `json:"column_span,omitempty"`
	Live             bool   `json:"live,omitempty"`
	// VisibleWhen shows the component only while another field holds one
	// of some values; clients evaluate it as the user edits.
	VisibleWhen *Condition `json:"visible_when,omitempty"`

	// text
	MinLength int    `json:"min_length,omitempty"`
	MaxLength int    `json:"max_length,omitempty"`
	Prefix    string `json:"prefix,omitempty"`
	Suffix    string `json:"suffix,omitempty"`
	Rows      int    `json:"rows,omitempty"`

	// choices
	Options    []Option `json:"options,omitempty"`
	Searchable bool     `json:"searchable,omitempty"`
	Multiple   bool     `json:"multiple,omitempty"`
	// Remote is true when options must be fetched from the options endpoint
	// with a search text instead of being listed in Options.
	Remote bool `json:"remote,omitempty"`
	// DynamicOptions is true when Options were resolved for this request
	// (OptionsUsing) rather than declared, so they may change between requests.
	DynamicOptions bool `json:"dynamic_options,omitempty"`
	// CreateOption is set when users may create a missing option from the
	// field (SelectField.CreateOptionFrom / CreateOptionForm).
	CreateOption *CreateOption `json:"create_option,omitempty"`

	// Actions are buttons under the field (FieldAction).
	Actions []FieldActionNode `json:"actions,omitempty"`

	// Component / Props: a field drawn by a Flutter field component (Custom).
	Component string `json:"component,omitempty"`
	Props     any    `json:"props,omitempty"`

	// files
	Accept   []string `json:"accept,omitempty"`
	MaxFiles int      `json:"max_files,omitempty"`
	MaxSize  int64    `json:"max_size,omitempty"`
	MinSize  int64    `json:"min_size,omitempty"`
	MinFiles int      `json:"min_files,omitempty"`
	// Downloadable / Openable show buttons for stored files; Reorderable
	// lets users reorder a multiple field; AppendFiles adds new files last.
	Downloadable bool `json:"downloadable,omitempty"`
	Openable     bool `json:"openable,omitempty"`
	Reorderable  bool `json:"reorderable,omitempty"`
	AppendFiles  bool `json:"append_files,omitempty"`
	// Avatar draws an image field as a round picture.
	Avatar bool `json:"avatar,omitempty"`
	// CropAspectRatio ("16:9") asks clients to let users crop images to
	// that ratio before uploading; ImageResizeWidth/Height are the size the
	// server shrinks images to.
	CropAspectRatio   string `json:"crop_aspect_ratio,omitempty"`
	ImageResizeWidth  int    `json:"image_resize_width,omitempty"`
	ImageResizeHeight int    `json:"image_resize_height,omitempty"`
	// Private is true when files are only reachable through signed links.
	Private bool `json:"private,omitempty"`
	// AllowURL lets users paste a link instead of uploading a file.
	AllowURL bool `json:"allow_url,omitempty"`

	// misc field settings
	Language   string   `json:"language,omitempty"`
	KeyLabel   string   `json:"key_label,omitempty"`
	ValueLabel string   `json:"value_label,omitempty"`
	Presets    []string `json:"presets,omitempty"`

	// containers
	Heading     string `json:"heading,omitempty"`
	Description string `json:"description,omitempty"`
	Columns     int    `json:"columns,omitempty"`
	Collapsible bool   `json:"collapsible,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Badge       string `json:"badge,omitempty"`
	MinItems    int    `json:"min_items,omitempty"`
	MaxItems    int    `json:"max_items,omitempty"`
	Children    []Node `json:"children,omitempty"`
	// AddLabel is the add button's text of a repeater or builder.
	AddLabel string `json:"add_label,omitempty"`
	// Blocks are a builder's block types (Type "builder"): each row has a
	// "type" naming one, and that block's Children are the row's fields.
	Blocks []Node `json:"blocks,omitempty"`
}

// Describe converts a component tree into its JSON description. Dynamic
// options (OptionsFunc) are resolved with ctx, so they reflect the request.
func Describe(ctx context.Context, components []Component) []Node {
	nodes := make([]Node, 0, len(components))
	for _, c := range components {
		if !gateAllows(ctx, c) {
			continue
		}
		if n, ok := describe(ctx, c); ok {
			n.VisibleWhen = conditionOf(c)
			if bf, ok := c.(basicField); ok {
				if bf.basic().defaultFunc != nil {
					n.Default = bf.basic().resolvedDefault(ctx)
				}
				n.Actions = describeActions(ctx, bf.basic())
			}
			nodes = append(nodes, n)
		}
	}
	return nodes
}

func baseNode(f *BaseField, typ string) Node {
	return Node{
		Kind:             "field",
		Type:             typ,
		Name:             f.name,
		Label:            f.formatLabel(),
		Placeholder:      f.placeholder,
		HelperText:       f.helperText,
		Default:          f.defaultValue,
		Required:         f.required,
		RequiredOnCreate: f.requiredOnCreate,
		HiddenOnEdit:     f.hiddenOnEdit,
		Disabled:         f.disabled,
		ColumnSpan:       f.columnSpan,
		Live:             f.live,
	}
}

// withImages gives the options their pictures, by value.
func withImages(options []Option, images map[string]string) []Option {
	for i, o := range options {
		if img := images[o.Value]; img != "" {
			options[i].Image = img
		}
	}
	return options
}

func sortedOptions(options map[string]string, order []string, descriptions map[string]string) []Option {
	out := make([]Option, 0, len(options))
	for k, v := range options {
		out = append(out, Option{Value: k, Label: v, Description: descriptions[k]})
	}
	// Options built from a Go map have no stable order: sort by label so every
	// request and every client shows the same list.
	sort.SliceStable(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Label), strings.ToLower(out[j].Label)
		if li != lj {
			return li < lj
		}
		return out[i].Value < out[j].Value
	})
	_ = order
	return out
}

func describe(ctx context.Context, c Component) (Node, bool) {
	switch f := c.(type) {
	case *TextInputField:
		typ := f.inputType
		if typ == "" {
			typ = "text"
		}
		n := baseNode(&f.BaseField, typ)
		n.MinLength, n.MaxLength, n.Prefix, n.Suffix = f.minLength, f.maxLength, f.prefix, f.suffix
		return n, true
	case *TextareaField:
		n := baseNode(&f.BaseField, "textarea")
		n.Rows = f.rows
		return n, true
	case *SelectField:
		n := baseNode(&f.BaseField, "select")
		n.Searchable, n.Multiple = f.searchable, f.multiple
		if f.searchFunc != nil {
			n.Remote, n.Searchable = true, true
		} else {
			n.Options = f.ResolveOptions(ctx)
			n.DynamicOptions = f.optionsFunc != nil
		}
		n.CreateOption = f.describeCreateOption()
		return n, true
	case *ToggleField:
		return baseNode(&f.BaseField, "toggle"), true
	case *DatePickerField:
		if f.includeTime {
			return baseNode(&f.BaseField, "datetime"), true
		}
		return baseNode(&f.BaseField, "date"), true
	case *FileUploadField:
		typ := "file"
		if f.isImage || f.isAvatar {
			typ = "image"
		}
		n := baseNode(&f.BaseField, typ)
		n.Accept, n.MaxFiles, n.MaxSize, n.Multiple = f.accepted, f.maxFiles, f.maxSize, f.multiple
		n.MinSize, n.MinFiles = f.minSize, f.minFiles
		n.Downloadable, n.Openable, n.Reorderable, n.AppendFiles = f.downloadable, f.openable, f.reorderable, f.appendFiles
		n.Avatar, n.CropAspectRatio = f.isAvatar, f.cropAspectRatio
		n.ImageResizeWidth, n.ImageResizeHeight = f.resizeWidth, f.resizeHeight
		n.Private = storage.Visibility(f.disk) != storage.VisibilityPublic
		n.AllowURL = f.allowURL
		return n, true
	case *TagsInputField:
		n := baseNode(&f.BaseField, "tags")
		for _, s := range f.suggestions {
			n.Options = append(n.Options, Option{Value: s, Label: s})
		}
		n.MaxItems = f.maxTags
		return n, true
	case *ColorPickerField:
		n := baseNode(&f.BaseField, "color")
		n.Presets = f.presets
		return n, true
	case *CustomField:
		n := baseNode(&f.BaseField, "custom")
		n.Component, n.Props = f.component, f.props
		return n, true
	case *HiddenField:
		return baseNode(&f.BaseField, "hidden"), true
	case *RadioField:
		n := baseNode(&f.BaseField, "radio")
		n.Options = withImages(sortedOptions(f.options, f.order, f.descriptions), f.images)
		return n, true
	case *CheckboxListField:
		n := baseNode(&f.BaseField, "checkbox_list")
		n.Options = f.ResolveOptions(ctx)
		n.DynamicOptions = f.optionsFunc != nil
		n.Multiple = true
		return n, true
	case *TimePickerField:
		return baseNode(&f.BaseField, "time"), true
	case *RichEditorField:
		return baseNode(&f.BaseField, "rich_text"), true
	case *MarkdownEditorField:
		n := baseNode(&f.BaseField, "markdown")
		n.Rows = f.rows
		return n, true
	case *KeyValueField:
		n := baseNode(&f.BaseField, "key_value")
		n.KeyLabel, n.ValueLabel = f.keyLabel, f.valueLabel
		return n, true
	case *CodeEditorField:
		n := baseNode(&f.BaseField, "code")
		n.Language = f.language
		return n, true

	case *SectionComponent:
		return Node{Kind: "section", Heading: f.heading, Description: f.description,
			Columns: f.columns, Collapsible: f.collapsible, HiddenOnEdit: f.hiddenOnEdit, Children: Describe(ctx, f.schema)}, true
	case *GridComponent:
		return Node{Kind: "grid", Columns: f.columns, HiddenOnEdit: f.hiddenOnEdit, Children: Describe(ctx, f.schema)}, true
	case *FieldsetComponent:
		return Node{Kind: "fieldset", Heading: f.legend, Children: Describe(ctx, f.schema)}, true
	case *SplitComponent:
		return Node{Kind: "split", Children: Describe(ctx, f.schema)}, true
	case *TabsComponent:
		n := Node{Kind: "tabs"}
		for _, t := range f.tabs {
			label := t.label
			if label == "" {
				label = t.name
			}
			n.Children = append(n.Children, Node{Kind: "tab", Name: t.name, Label: label,
				Badge: t.badge, Children: Describe(ctx, t.schema)})
		}
		return n, true
	case *WizardComponent:
		n := Node{Kind: "wizard"}
		for _, s := range f.steps {
			n.Children = append(n.Children, Node{Kind: "step", Label: s.title, Description: s.description,
				Icon: s.icon, Badge: s.badge, Children: Describe(ctx, s.schema)})
		}
		return n, true
	case *RepeaterComponent:
		n := baseNode(&f.BaseField, "")
		n.Kind = "repeater"
		n.MinItems, n.MaxItems, n.Columns, n.Collapsible = f.minItems, f.maxItems, f.gridColumns, f.collapsible
		n.Children = Describe(ctx, f.GetSchema())
		n.AddLabel = f.addActionLabel
		if f.builder {
			n.Type = "builder"
			for _, b := range f.blocks {
				n.Blocks = append(n.Blocks, Node{Kind: "block", Name: b.name, Label: b.displayLabel(),
					Icon: b.icon, MaxItems: b.maxItems, Children: Describe(ctx, b.schema)})
			}
		}
		return n, true
	}
	return Node{}, false
}

// FindField returns the field named name anywhere in the component tree.
// Feature-gated components (RequiresFeature) are skipped, since there is no
// request to check them against; use FindFieldFor in a request.
func FindField(components []Component, name string) Component {
	return findField(nil, components, name)
}

// FindFieldFor is FindField for a request: components whose feature gate
// fails for ctx, and everything inside them, are not found.
func FindFieldFor(ctx context.Context, components []Component, name string) Component {
	return findField(ctx, components, name)
}

func findField(ctx context.Context, components []Component, name string) Component {
	for _, c := range components {
		if !gateAllows(ctx, c) {
			continue
		}
		var children []Component
		switch f := c.(type) {
		case *SectionComponent:
			children = f.schema
		case *GridComponent:
			children = f.schema
		case *FieldsetComponent:
			children = f.schema
		case *SplitComponent:
			children = f.schema
		case *TabsComponent:
			for _, t := range f.tabs {
				if found := findField(ctx, t.schema, name); found != nil {
					return found
				}
			}
			continue
		case *WizardComponent:
			for _, s := range f.steps {
				if found := findField(ctx, s.schema, name); found != nil {
					return found
				}
			}
			continue
		case *RepeaterComponent:
			if f.name == name {
				return c
			}
			children = f.GetSchema()
		default:
			if c.GetName() == name {
				return c
			}
			continue
		}
		if found := findField(ctx, children, name); found != nil {
			return found
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Select: ordered and dynamic options
// ---------------------------------------------------------------------------

// OptionList sets the options in the given order (Options takes a map, whose
// order is not defined).
func (f *SelectField) OptionList(opts ...Option) *SelectField {
	f.options = make(map[string]string, len(opts))
	f.order = make([]string, 0, len(opts))
	for _, o := range opts {
		f.options[o.Value] = o.Label
		f.order = append(f.order, o.Value)
	}
	f.ordered = true
	return f
}

// OptionsUsing loads the options on every request, e.g. from the database for
// the active tenant. Suitable for short lists (up to a few hundred rows).
func (f *SelectField) OptionsUsing(fn OptionsFunc) *SelectField {
	f.optionsFunc = fn
	return f
}

// SearchUsing makes the select fetch matching options as the user types.
// label resolves the text of the current value when editing a record.
func (f *SelectField) SearchUsing(search OptionSearchFunc, label OptionLabelFunc) *SelectField {
	f.searchFunc = search
	f.labelFunc = label
	f.searchable = true
	return f
}

// ResolveOptions returns the options of the select for this request.
func (f *SelectField) ResolveOptions(ctx context.Context) []Option {
	if f.optionsFunc != nil {
		return f.optionsFunc(ctx)
	}
	if f.ordered {
		out := make([]Option, 0, len(f.order))
		for _, k := range f.order {
			out = append(out, Option{Value: k, Label: f.options[k]})
		}
		return out
	}
	return sortedOptions(f.options, f.order, nil)
}

// SearchOptions runs the remote search of the select (nil when not remote).
func (f *SelectField) SearchOptions(ctx context.Context, query string, limit int) []Option {
	if f.searchFunc != nil {
		return f.searchFunc(ctx, query, limit)
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var out []Option
	for _, o := range f.ResolveOptions(ctx) {
		if q == "" || strings.Contains(strings.ToLower(o.Label), q) {
			out = append(out, o)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out
}

// OptionLabel resolves the label of value (for remote selects showing a saved value).
func (f *SelectField) OptionLabel(ctx context.Context, value string) string {
	if f.labelFunc != nil {
		return f.labelFunc(ctx, value)
	}
	for _, o := range f.ResolveOptions(ctx) {
		if o.Value == value {
			return o.Label
		}
	}
	return ""
}
