package forms

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"slices"
	"strings"

	"github.com/golaravel/gofilament/pkg/icons"
)

// ----------------------------------------------------
// Radio
// ----------------------------------------------------

type RadioField struct {
	BaseField
	options      map[string]string
	descriptions map[string]string
	images       map[string]string
	order        []string
	optionsFunc  OptionsFunc
}

func Radio(name string) *RadioField {
	return &RadioField{
		BaseField:    BaseField{name: name},
		options:      make(map[string]string),
		descriptions: make(map[string]string),
	}
}

func (f *RadioField) Options(opts map[string]string) *RadioField {
	f.options = opts
	f.order = make([]string, 0, len(opts))
	for k := range opts {
		f.order = append(f.order, k)
	}
	return f
}

// OptionsUsing loads the options on every request, in the order fn returns
// them, with their own descriptions and pictures.
func (f *RadioField) OptionsUsing(fn OptionsFunc) *RadioField {
	f.optionsFunc = fn
	return f
}

// ResolveOptions returns the options for this request.
func (f *RadioField) ResolveOptions(ctx context.Context) []Option {
	if f.optionsFunc != nil {
		return f.optionsFunc(ctx)
	}
	return withImages(sortedOptions(f.options, f.order, f.descriptions), f.images)
}

func (f *RadioField) Descriptions(descs map[string]string) *RadioField {
	f.descriptions = descs
	return f
}

// OptionImages gives choices a picture: value → URL (Option.Image).
func (f *RadioField) OptionImages(images map[string]string) *RadioField {
	f.images = images
	return f
}

func (f *RadioField) Label(l string) *RadioField {
	f.BaseField.Label(l)
	return f
}

func (f *RadioField) Default(val any) *RadioField {
	f.BaseField.Default(val)
	return f
}

func (f *RadioField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	currentVal := ""
	if v, ok := state[f.name]; ok && v != nil {
		currentVal = fmt.Sprintf("%v", v)
	} else if d := f.resolvedDefault(ctx); d != nil {
		currentVal = fmt.Sprintf("%v", d)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`<div class="form-group"><label class="form-label">%s</label><div style="display: flex; flex-direction: column; gap: 0.5rem; margin-top: 0.375rem;">`, html.EscapeString(f.formatLabel())))

	for _, o := range f.ResolveOptions(ctx) {
		k, label, desc := o.Value, o.Label, o.Description
		checked := ""
		if k == currentVal {
			checked = "checked"
		}
		descHTML := ""
		if desc != "" {
			descHTML = fmt.Sprintf(`<span style="display: block; font-size: 0.75rem; color: var(--gf-muted);">%s</span>`, html.EscapeString(desc))
		}
		sb.WriteString(fmt.Sprintf(`
<label style="display: flex; align-items: flex-start; gap: 0.625rem; cursor: pointer;">
  <input type="radio" name="%s" value="%s" %s style="margin-top: 0.25rem; accent-color: var(--primary-600);" />
  <div>
    <span style="font-size: 0.875rem; font-weight: 500;">%s</span>
    %s
  </div>
</label>`, f.name, html.EscapeString(k), checked, html.EscapeString(label), descHTML))
	}

	sb.WriteString(`</div>` + helperNote(f.helperText) + errorNote(errors, f.name) + `</div>`)
	return sb.String()
}

// ----------------------------------------------------
// CheckboxList
// ----------------------------------------------------

type CheckboxListField struct {
	BaseField
	options     map[string]string
	images      map[string]string
	order       []string
	optionsFunc OptionsFunc
}

func CheckboxList(name string) *CheckboxListField {
	return &CheckboxListField{
		BaseField: BaseField{name: name},
		options:   make(map[string]string),
	}
}

func (f *CheckboxListField) Options(opts map[string]string) *CheckboxListField {
	f.options = opts
	f.order = make([]string, 0, len(opts))
	for k := range opts {
		f.order = append(f.order, k)
	}
	return f
}

// OptionsUsing loads the options on every request, in the order fn returns
// them. A saved value that is no longer an option fails validation, so leave
// such values out when the record is read.
func (f *CheckboxListField) OptionsUsing(fn OptionsFunc) *CheckboxListField {
	f.optionsFunc = fn
	return f
}

// OptionImages gives the choices of Options a picture: value → URL
// (Option.Image). OptionsUsing sets Image itself.
func (f *CheckboxListField) OptionImages(images map[string]string) *CheckboxListField {
	f.images = images
	return f
}

// ResolveOptions returns the options for this request.
func (f *CheckboxListField) ResolveOptions(ctx context.Context) []Option {
	if f.optionsFunc != nil {
		return f.optionsFunc(ctx)
	}
	return withImages(sortedOptions(f.options, f.order, nil), f.images)
}

// HelperText explains the field.
func (f *CheckboxListField) HelperText(h string) *CheckboxListField {
	f.BaseField.HelperText(h)
	return f
}

// Required asks for at least one choice.
func (f *CheckboxListField) Required() *CheckboxListField {
	f.BaseField.Required()
	return f
}

func (f *CheckboxListField) Label(l string) *CheckboxListField {
	f.BaseField.Label(l)
	return f
}

func (f *CheckboxListField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	selectedMap := make(map[string]bool)
	val := state[f.name]
	if val == nil {
		val = f.resolvedDefault(ctx)
	}
	for _, item := range choices(val) {
		selectedMap[item] = true
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`<div class="form-group"><label class="form-label">%s</label><div style="display: flex; flex-direction: column; gap: 0.5rem; margin-top: 0.375rem;">`, html.EscapeString(f.formatLabel())))

	for _, o := range f.ResolveOptions(ctx) {
		k, label := o.Value, o.Label
		checked := ""
		if selectedMap[k] {
			checked = "checked"
		}
		sb.WriteString(fmt.Sprintf(`
<label style="display: flex; align-items: center; gap: 0.625rem; cursor: pointer;">
  <input type="checkbox" name="%s[]" value="%s" %s style="accent-color: var(--primary-600);" />
  <span style="font-size: 0.875rem;">%s</span>
</label>`, f.name, html.EscapeString(k), checked, html.EscapeString(label)))
	}

	sb.WriteString(`</div>` + helperNote(f.helperText) + errorNote(errors, f.name) + f.offMarker(f.name+"[]") + `</div>`)
	return sb.String()
}

// ----------------------------------------------------
// TimePicker
// ----------------------------------------------------

type TimePickerField struct {
	BaseField
}

func TimePicker(name string) *TimePickerField {
	return &TimePickerField{BaseField: BaseField{name: name}}
}

func (f *TimePickerField) Label(l string) *TimePickerField {
	f.BaseField.Label(l)
	return f
}

func (f *TimePickerField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	val := ""
	if v, ok := state[f.name]; ok && v != nil {
		val = fmt.Sprintf("%v", v)
	} else if d := f.resolvedDefault(ctx); d != nil {
		val = fmt.Sprintf("%v", d)
	}
	return fmt.Sprintf(`
<div class="form-group">
  <label class="form-label" for="%s">%s</label>
  <input type="time" id="%s" name="%s" value="%s" class="form-control" />
  %s
</div>`, f.name, html.EscapeString(f.formatLabel()), f.name, f.name, html.EscapeString(val), helperNote(f.helperText)+errorNote(errors, f.name))
}

// ----------------------------------------------------
// MarkdownEditor & RichEditor
// ----------------------------------------------------

type RichEditorField struct {
	BaseField
	toolbarButtons []string
	minHeight      string
}

func RichEditor(name string) *RichEditorField {
	return &RichEditorField{
		BaseField: BaseField{name: name},
		minHeight: "220px",
	}
}

func (f *RichEditorField) ToolbarButtons(buttons ...string) *RichEditorField {
	f.toolbarButtons = buttons
	return f
}

func (f *RichEditorField) MinHeight(h string) *RichEditorField {
	f.minHeight = h
	return f
}

func (f *RichEditorField) Label(l string) *RichEditorField {
	f.BaseField.Label(l)
	return f
}

func (f *RichEditorField) Placeholder(p string) *RichEditorField {
	f.BaseField.Placeholder(p)
	return f
}

func (f *RichEditorField) HelperText(h string) *RichEditorField {
	f.BaseField.HelperText(h)
	return f
}

func (f *RichEditorField) Required(req ...bool) *RichEditorField {
	f.BaseField.Required(req...)
	return f
}

func (f *RichEditorField) Disabled(d ...bool) *RichEditorField {
	f.BaseField.Disabled(d...)
	return f
}

func (f *RichEditorField) ColumnSpan(span int) *RichEditorField {
	f.BaseField.ColumnSpan(span)
	return f
}

func (f *RichEditorField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	val := textValue(state, f.name)
	editorID, label := "rich_editor_"+f.name, html.EscapeString(f.formatLabel())
	return fmt.Sprintf(`
<div class="form-group rich-editor-wrapper" data-rich>
  <label class="form-label" for="%s">%s%s</label>
  <div class="gf-editor">
    <div class="gf-toolbar" role="toolbar">%s</div>
    <div id="%s" class="rich-editor-content" contenteditable="true" role="textbox" aria-multiline="true" aria-label="%s" data-placeholder="%s" data-rich-area
         style="min-height: %s;"></div>
  </div>
  <input type="hidden" id="rich_input_%s" name="%s" value="%s" data-rich-value />
  %s
</div>`,
		editorID, label, requiredMark(f.required), richToolbar,
		editorID, label, html.EscapeString(f.placeholder), html.EscapeString(f.minHeight),
		f.name, f.name, html.EscapeString(val),
		helperNote(f.helperText)+errorNote(errors, f.name))
}

type MarkdownEditorField struct {
	BaseField
	rows           int
	previewable    bool
	toolbarButtons []string
}

func MarkdownEditor(name string) *MarkdownEditorField {
	return &MarkdownEditorField{
		BaseField:   BaseField{name: name},
		rows:        8,
		previewable: true,
	}
}

func (f *MarkdownEditorField) Label(l string) *MarkdownEditorField {
	f.BaseField.Label(l)
	return f
}

func (f *MarkdownEditorField) Placeholder(p string) *MarkdownEditorField {
	f.BaseField.Placeholder(p)
	return f
}

func (f *MarkdownEditorField) HelperText(h string) *MarkdownEditorField {
	f.BaseField.HelperText(h)
	return f
}

func (f *MarkdownEditorField) Rows(r int) *MarkdownEditorField {
	f.rows = r
	return f
}

func (f *MarkdownEditorField) Previewable(p ...bool) *MarkdownEditorField {
	if len(p) > 0 {
		f.previewable = p[0]
	} else {
		f.previewable = true
	}
	return f
}

func (f *MarkdownEditorField) ToolbarButtons(buttons ...string) *MarkdownEditorField {
	f.toolbarButtons = buttons
	return f
}

func (f *MarkdownEditorField) Required(req ...bool) *MarkdownEditorField {
	f.BaseField.Required(req...)
	return f
}

func (f *MarkdownEditorField) Disabled(d ...bool) *MarkdownEditorField {
	f.BaseField.Disabled(d...)
	return f
}

func (f *MarkdownEditorField) ColumnSpan(span int) *MarkdownEditorField {
	f.BaseField.ColumnSpan(span)
	return f
}

func (f *MarkdownEditorField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	id, tabs, preview := "markdown_ta_"+f.name, "", ""
	if f.previewable {
		tabs = `<div class="gf-segment"><button type="button" class="is-current" data-md-tab="write">Write</button><button type="button" data-md-tab="preview">Preview</button></div>`
		preview = fmt.Sprintf(`<div class="gf-markdown" style="min-height: %drem;" data-md-preview hidden></div>`, f.rows*2)
	}
	return fmt.Sprintf(`
<div class="form-group markdown-editor-wrapper" data-md>
  <div class="gf-row-head"><label class="form-label" for="%s">%s%s</label>%s</div>
  <div class="gf-editor">
    <div class="gf-toolbar" role="toolbar" data-md-write>%s</div>
    <textarea id="%s" name="%s" rows="%d" class="form-control" placeholder="%s" data-md-write data-md-text>
%s</textarea>%s
  </div>
  %s
</div>`,
		id, html.EscapeString(f.formatLabel()), requiredMark(f.required), tabs, markdownToolbar,
		id, f.name, f.rows, html.EscapeString(f.placeholder), html.EscapeString(textValue(state, f.name)), preview,
		helperNote(f.helperText)+errorNote(errors, f.name))
}

// ----------------------------------------------------
// KeyValue
// ----------------------------------------------------

type KeyValueField struct {
	BaseField
	keyLabel   string
	valueLabel string
}

func KeyValue(name string) *KeyValueField {
	return &KeyValueField{
		BaseField:  BaseField{name: name},
		keyLabel:   "Key",
		valueLabel: "Value",
	}
}

func (f *KeyValueField) Label(l string) *KeyValueField {
	f.BaseField.Label(l)
	return f
}

func (f *KeyValueField) KeyLabel(l string) *KeyValueField {
	f.keyLabel = l
	return f
}

func (f *KeyValueField) ValueLabel(l string) *KeyValueField {
	f.valueLabel = l
	return f
}

func (f *KeyValueField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	pairs, _ := keyValues(state[f.name])
	row := func(k, v string) string {
		return fmt.Sprintf(`<div class="gf-kv-row" data-kv-row><input type="text" class="form-control" value="%s" placeholder="%s" aria-label="%s" data-kv-key /><input type="text" class="form-control" value="%s" placeholder="%s" aria-label="%s" data-kv-value /><button type="button" class="gf-row-btn" data-kv-remove title="Remove" aria-label="Remove">%s</button></div>`,
			html.EscapeString(k), html.EscapeString(f.keyLabel), html.EscapeString(f.keyLabel),
			html.EscapeString(v), html.EscapeString(f.valueLabel), html.EscapeString(f.valueLabel), icons.SVG("close"))
	}
	var rows strings.Builder
	for _, k := range slices.Sorted(maps.Keys(pairs)) {
		rows.WriteString(row(k, scalarString(pairs[k])))
	}
	raw, _ := json.Marshal(pairs)
	return fmt.Sprintf(`
<div class="form-group" data-kv>
  <label class="form-label">%s%s</label>
  <div data-kv-rows>%s</div>
  <template>%s</template>
  <button type="button" class="btn btn-secondary btn-sm" data-kv-add>+ Add Row</button>
  <input type="hidden" name="%s" value="%s" data-kv-json />
  %s
</div>`, html.EscapeString(f.formatLabel()), requiredMark(f.required), rows.String(), row("", ""),
		f.name, html.EscapeString(string(raw)), helperNote(f.helperText)+errorNote(errors, f.name))
}

// ----------------------------------------------------
// CodeEditor
// ----------------------------------------------------

type CodeEditorField struct {
	BaseField
	language string
}

func CodeEditor(name string) *CodeEditorField {
	return &CodeEditorField{
		BaseField: BaseField{name: name},
		language:  "json",
	}
}

func (f *CodeEditorField) Language(lang string) *CodeEditorField {
	f.language = lang
	return f
}

func (f *CodeEditorField) Label(l string) *CodeEditorField {
	f.BaseField.Label(l)
	return f
}

func (f *CodeEditorField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	val := ""
	if v, ok := state[f.name]; ok && v != nil {
		val = fmt.Sprintf("%v", v)
	}
	return fmt.Sprintf(`
<div class="form-group">
  <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 0.375rem;">
    <label class="form-label" for="%s" style="margin-bottom: 0;">%s</label>
    <span style="font-size: 0.75rem; font-family: monospace; color: var(--gf-muted);">%s</span>
  </div>
  <textarea id="%s" name="%s" rows="6" class="form-control" style="font-family: monospace; font-size: 0.8125rem; background: #0f172a; color: #f8fafc; border-color: #334155;">%s</textarea>
  %s
</div>`, f.name, html.EscapeString(f.formatLabel()), f.language, f.name, f.name, html.EscapeString(val), helperNote(f.helperText)+errorNote(errors, f.name))
}
