package forms

import (
	"fmt"
	"html"
	"path"
	"slices"
	"strings"

	"github.com/golaravel/gofilament/pkg/icons"
	"github.com/hmmdlthf/golaravel/pkg/imaging"

	"context"
)

// BaseField provides common field attributes and fluent setters.
type BaseField struct {
	name             string
	label            string
	placeholder      string
	helperText       string
	defaultValue     any
	defaultFunc      func(ctx context.Context) any
	required         bool
	requiredOnCreate bool
	hiddenOnEdit     bool
	disabled         bool
	columnSpan       int
	live             bool
	liveDebounce     int // in ms
	afterUpdated     func(state any, form *Form)
	visibleFunc      func(get Get) bool
	visibleWhen      *Condition
	gate             func(ctx context.Context) bool
	dehydrateFunc    func(state any) bool
	actions          []FieldAction
}

func (f *BaseField) GetName() string {
	return f.name
}

func (f *BaseField) Label(l string) *BaseField {
	f.label = l
	return f
}

func (f *BaseField) Placeholder(p string) *BaseField {
	f.placeholder = p
	return f
}

func (f *BaseField) HelperText(h string) *BaseField {
	f.helperText = h
	return f
}

func (f *BaseField) Default(val any) *BaseField {
	f.defaultValue = val
	return f
}

// DefaultUsing computes the default of a new record's field per request,
// e.g. the next free code. ctx carries the panel request (filament.FromContext)
// and, in a relation form, the parent id (filament.RelationParentID). It wins
// over Default.
func (f *BaseField) DefaultUsing(fn func(ctx context.Context) any) *BaseField {
	f.defaultFunc = fn
	return f
}

// resolvedDefault returns the field's default for a request.
func (f *BaseField) resolvedDefault(ctx context.Context) any {
	if f.defaultFunc != nil {
		return f.defaultFunc(ctx)
	}
	return f.defaultValue
}

func (f *BaseField) Required(req ...bool) *BaseField {
	if len(req) > 0 {
		f.required = req[0]
	} else {
		f.required = true
	}
	return f
}

func (f *BaseField) RequiredOnCreate() *BaseField {
	f.requiredOnCreate = true
	return f
}

// HiddenOnEdit hides the field on edit forms and drops its value during updates.
func (f *BaseField) HiddenOnEdit(h ...bool) *BaseField {
	f.hiddenOnEdit = len(h) == 0 || h[0]
	return f
}

func (f *BaseField) Disabled(d ...bool) *BaseField {
	if len(d) > 0 {
		f.disabled = d[0]
	} else {
		f.disabled = true
	}
	return f
}

func (f *BaseField) ColumnSpan(span int) *BaseField {
	f.columnSpan = span
	return f
}

func (f *BaseField) Visible(fn func(get Get) bool) *BaseField {
	f.visibleFunc = fn
	return f
}

func (f *BaseField) Dehydrated(fn func(state any) bool) *BaseField {
	f.dehydrateFunc = fn
	return f
}

func (f *BaseField) TriggerAfterUpdated(state any, form *Form) {
	if f.afterUpdated != nil {
		f.afterUpdated(state, form)
	}
}

func (f *BaseField) formatLabel() string {
	if f.label != "" {
		return f.label
	}
	// Auto format name: "first_name" -> "First Name"
	words := strings.Split(f.name, "_")
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// ----------------------------------------------------
// TextInput
// ----------------------------------------------------

type TextInputField struct {
	BaseField
	inputType   string // text, email, password, number, tel, url
	minLength   int
	maxLength   int
	prefix      string
	suffix      string
	hashOnSave  bool
	uniqueTable string
	uniqueCol   string
}

func TextInput(name string) *TextInputField {
	f := &TextInputField{
		BaseField: BaseField{name: name},
		inputType: "text",
	}
	return f
}

func (f *TextInputField) Email() *TextInputField {
	f.inputType = "email"
	return f
}

func (f *TextInputField) Password() *TextInputField {
	f.inputType = "password"
	return f
}

func (f *TextInputField) Numeric() *TextInputField {
	f.inputType = "number"
	return f
}

func (f *TextInputField) Tel() *TextInputField {
	f.inputType = "tel"
	return f
}

func (f *TextInputField) URL() *TextInputField {
	f.inputType = "url"
	return f
}

func (f *TextInputField) MinLength(min int) *TextInputField {
	f.minLength = min
	return f
}

func (f *TextInputField) MaxLength(max int) *TextInputField {
	f.maxLength = max
	return f
}

func (f *TextInputField) Prefix(p string) *TextInputField {
	f.prefix = p
	return f
}

func (f *TextInputField) Suffix(s string) *TextInputField {
	f.suffix = s
	return f
}

func (f *TextInputField) Hash() *TextInputField {
	f.hashOnSave = true
	return f
}

func (f *TextInputField) Unique(table, col string) *TextInputField {
	f.uniqueTable = table
	f.uniqueCol = col
	return f
}

func (f *TextInputField) Label(l string) *TextInputField {
	f.BaseField.Label(l)
	return f
}

func (f *TextInputField) Placeholder(p string) *TextInputField {
	f.BaseField.Placeholder(p)
	return f
}

func (f *TextInputField) HelperText(h string) *TextInputField {
	f.BaseField.HelperText(h)
	return f
}

func (f *TextInputField) Default(val any) *TextInputField {
	f.BaseField.Default(val)
	return f
}

func (f *TextInputField) Required(req ...bool) *TextInputField {
	f.BaseField.Required(req...)
	return f
}

// DefaultUsing computes the field's default per request (see BaseField.DefaultUsing).
func (f *TextInputField) DefaultUsing(fn func(ctx context.Context) any) *TextInputField {
	f.BaseField.DefaultUsing(fn)
	return f
}

func (f *TextInputField) RequiredOnCreate() *TextInputField {
	f.BaseField.RequiredOnCreate()
	return f
}

func (f *TextInputField) HiddenOnEdit(h ...bool) *TextInputField {
	f.BaseField.HiddenOnEdit(h...)
	return f
}

func (f *TextInputField) Disabled(d ...bool) *TextInputField {
	f.BaseField.Disabled(d...)
	return f
}

func (f *TextInputField) ColumnSpan(span int) *TextInputField {
	f.BaseField.ColumnSpan(span)
	return f
}

func (f *TextInputField) Dehydrated(fn func(state any) bool) *TextInputField {
	f.BaseField.Dehydrated(fn)
	return f
}

func (f *TextInputField) Live(opt ...LiveOption) *TextInputField {
	f.live = true
	if len(opt) > 0 {
		f.liveDebounce = int(opt[0].Debounce.Milliseconds())
	} else {
		f.liveDebounce = 300
	}
	return f
}

func (f *TextInputField) AfterStateUpdated(fn func(state any, form *Form)) *TextInputField {
	f.afterUpdated = fn
	return f
}

func (f *TextInputField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	val := ""
	if v, ok := state[f.name]; ok && v != nil {
		val = fmt.Sprintf("%v", v)
	} else if d := f.resolvedDefault(ctx); d != nil {
		val = fmt.Sprintf("%v", d)
	}

	reqAttr := ""
	if f.required {
		reqAttr = "required"
	}
	disAttr := ""
	if f.disabled {
		disAttr = "disabled"
	}

	liveAttr := ""
	if f.live {
		liveAttr = fmt.Sprintf(`oninput="Filament.liveUpdate('filament-form', this.name)" data-live-debounce="%d"`, f.liveDebounce)
	}

	errHTML := ""
	if err, exists := errors[f.name]; exists {
		errHTML = fmt.Sprintf(`<p class="form-error">%s</p>`, html.EscapeString(err))
	}

	helperHTML := ""
	if f.helperText != "" {
		helperHTML = fmt.Sprintf(`<p class="form-helper">%s</p>`, html.EscapeString(f.helperText))
	}

	colClass := ""
	if f.columnSpan > 0 {
		colClass = fmt.Sprintf("col-span-%d", f.columnSpan)
	}

	return fmt.Sprintf(`
<div class="form-group %s">
  <label class="form-label" for="%s">%s %s</label>
  <input type="%s" id="%s" name="%s" value="%s" placeholder="%s" class="form-control" %s %s %s />
  %s
  %s
</div>`,
		colClass,
		f.name, html.EscapeString(f.formatLabel()),
		func() string {
			if f.required {
				return `<span style="color:#ef4444;">*</span>`
			}
			return ""
		}(),
		f.inputType, f.name, f.name, html.EscapeString(val), html.EscapeString(f.placeholder),
		reqAttr, disAttr, liveAttr,
		errHTML, helperHTML,
	)
}

// ----------------------------------------------------
// Textarea
// ----------------------------------------------------

type TextareaField struct {
	BaseField
	rows int
	cols int
}

func Textarea(name string) *TextareaField {
	return &TextareaField{
		BaseField: BaseField{name: name},
		rows:      4,
	}
}

func (f *TextareaField) Rows(r int) *TextareaField {
	f.rows = r
	return f
}

func (f *TextareaField) Label(l string) *TextareaField {
	f.BaseField.Label(l)
	return f
}

func (f *TextareaField) Placeholder(p string) *TextareaField {
	f.BaseField.Placeholder(p)
	return f
}

func (f *TextareaField) Required(req ...bool) *TextareaField {
	f.BaseField.Required(req...)
	return f
}

func (f *TextareaField) ColumnSpan(span int) *TextareaField {
	f.BaseField.ColumnSpan(span)
	return f
}

func (f *TextareaField) Disabled(d ...bool) *TextareaField {
	f.BaseField.Disabled(d...)
	return f
}

// HelperText shows a hint under the field.
func (f *TextareaField) HelperText(h string) *TextareaField {
	f.BaseField.HelperText(h)
	return f
}

func (f *TextareaField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	val := ""
	if v, ok := state[f.name]; ok && v != nil {
		val = fmt.Sprintf("%v", v)
	} else if d := f.resolvedDefault(ctx); d != nil {
		val = fmt.Sprintf("%v", d)
	}
	errHTML := ""
	if err, exists := errors[f.name]; exists {
		errHTML = fmt.Sprintf(`<p class="form-error">%s</p>`, html.EscapeString(err))
	}
	helperHTML := ""
	if f.helperText != "" {
		helperHTML = fmt.Sprintf(`<p class="form-helper">%s</p>`, html.EscapeString(f.helperText))
	}
	colClass := ""
	if f.columnSpan > 0 {
		colClass = fmt.Sprintf("col-span-%d", f.columnSpan)
	}
	return fmt.Sprintf(`
<div class="form-group %s">
  <label class="form-label" for="%s">%s</label>
  <textarea id="%s" name="%s" rows="%d" placeholder="%s" class="form-control">%s</textarea>
  %s
  %s
</div>`,
		colClass, f.name, html.EscapeString(f.formatLabel()),
		f.name, f.name, f.rows, html.EscapeString(f.placeholder), html.EscapeString(val),
		helperHTML, errHTML,
	)
}

// ----------------------------------------------------
// Select
// ----------------------------------------------------

type SelectField struct {
	BaseField
	options    map[string]string
	order      []string
	searchable bool
	multiple   bool

	ordered     bool // options were given in an explicit order (OptionList)
	optionsFunc OptionsFunc
	searchFunc  OptionSearchFunc
	labelFunc   OptionLabelFunc

	createOpt *createOption // CreateOptionFrom / CreateOptionForm
}

func Select(name string) *SelectField {
	return &SelectField{
		BaseField: BaseField{name: name},
		options:   make(map[string]string),
	}
}

func (f *SelectField) Options(opts map[string]string) *SelectField {
	f.options = opts
	f.order = make([]string, 0, len(opts))
	for k := range opts {
		f.order = append(f.order, k)
	}
	return f
}

func (f *SelectField) SetOptions(opts map[string]string) {
	f.options = opts
}

func (f *SelectField) Searchable(s ...bool) *SelectField {
	f.searchable = len(s) == 0 || s[0]
	return f
}

// Multiple lets the user pick several choices. The value is a list. A web
// form shows the choices as a list to tick.
func (f *SelectField) Multiple(m ...bool) *SelectField {
	f.multiple = len(m) == 0 || m[0]
	return f
}

func (f *SelectField) Label(l string) *SelectField {
	f.BaseField.Label(l)
	return f
}

func (f *SelectField) Default(val any) *SelectField {
	f.BaseField.Default(val)
	return f
}

func (f *SelectField) Required(req ...bool) *SelectField {
	f.BaseField.Required(req...)
	return f
}

func (f *SelectField) HiddenOnEdit(h ...bool) *SelectField {
	f.BaseField.HiddenOnEdit(h...)
	return f
}

func (f *SelectField) ColumnSpan(span int) *SelectField {
	f.BaseField.ColumnSpan(span)
	return f
}

func (f *SelectField) Live() *SelectField {
	f.live = true
	return f
}

func (f *SelectField) AfterStateUpdated(fn func(state any, form *Form)) *SelectField {
	f.afterUpdated = fn
	return f
}

func (f *SelectField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	if f.multiple {
		return f.renderMultiple(ctx, state, errors)
	}
	currentVal := ""
	if v, ok := state[f.name]; ok && v != nil {
		currentVal = fmt.Sprintf("%v", v)
	} else if d := f.resolvedDefault(ctx); d != nil {
		currentVal = fmt.Sprintf("%v", d)
	}

	var optHTML strings.Builder
	optHTML.WriteString(`<option value="">Choose an option...</option>`)
	resolved := f.ResolveOptions(ctx)
	if f.searchFunc != nil {
		// remote select: only the current value is rendered server-side
		resolved = nil
		if currentVal != "" {
			resolved = []Option{{Value: currentVal, Label: f.OptionLabel(ctx, currentVal)}}
		}
	}
	for _, o := range resolved {
		selected := ""
		if o.Value == currentVal {
			selected = "selected"
		}
		optHTML.WriteString(fmt.Sprintf(`<option value="%s" %s>%s</option>`, html.EscapeString(o.Value), selected, html.EscapeString(o.Label)))
	}

	liveAttr := ""
	if f.live {
		liveAttr = `onchange="Filament.liveUpdate('filament-form', this.name)"`
	}

	if f.optionsFunc != nil && f.searchFunc == nil {
		// the options may depend on what is entered (Live)
		liveAttr = strings.TrimSpace(liveAttr + " data-options-using")
	}

	colClass := ""
	if f.columnSpan > 0 {
		colClass = fmt.Sprintf("col-span-%d", f.columnSpan)
	}

	return fmt.Sprintf(`
<div class="form-group %s">
  <label class="form-label" for="%s">%s</label>
  <select id="%s" name="%s" class="form-control" %s>
    %s
  </select>
  %s
</div>`,
		colClass, f.name, html.EscapeString(f.formatLabel()),
		f.name, f.name, liveAttr,
		optHTML.String(), helperNote(f.helperText)+errorNote(errors, f.name),
	)
}

// firstMatches is how many choices of SearchUsing a web form lists.
const firstMatches = 50

// renderMultiple is a Select with Multiple on a web form: checkboxes, which
// work with one tap where a browser's own list wants Ctrl held.
func (f *SelectField) renderMultiple(ctx context.Context, state map[string]any, errors map[string]string) string {
	val := state[f.name]
	if val == nil {
		val = f.resolvedDefault(ctx)
	}
	chosen := map[string]bool{}
	var options []Option
	for _, v := range choices(val) {
		if v == "" || chosen[v] {
			continue
		}
		chosen[v] = true
		if f.searchFunc != nil {
			label := f.OptionLabel(ctx, v)
			if label == "" {
				label = v
			}
			options = append(options, Option{Value: v, Label: label})
		}
	}
	record := ""
	if f.searchFunc != nil {
		record = ` data-record=""` // labels from records are not translated
		for _, o := range f.searchFunc(ctx, "", firstMatches) {
			if !chosen[o.Value] {
				options = append(options, o)
			}
		}
	} else {
		options = f.ResolveOptions(ctx)
	}

	attrs := ""
	if f.live {
		attrs += ` onchange="Filament.liveUpdate('filament-form', event.target.name.replace('[]', ''))"`
	}
	if f.optionsFunc != nil && f.searchFunc == nil {
		attrs += " data-options-using"
	}
	disabled := ""
	if f.disabled {
		disabled = "disabled "
	}
	colClass := ""
	if f.columnSpan > 0 {
		colClass = fmt.Sprintf(" col-span-%d", f.columnSpan)
	}

	var b strings.Builder
	label := html.EscapeString(f.formatLabel())
	fmt.Fprintf(&b, `
<div class="form-group%s">
  <span class="form-label">%s</span>
  <div class="gf-choices" role="group" aria-label="%s"%s>`, colClass, label, label, attrs)
	for _, o := range options {
		checked := ""
		if chosen[o.Value] {
			checked = "checked "
		}
		fmt.Fprintf(&b, `
    <label><input type="checkbox" name="%s[]" value="%s" %s%s/><span%s>%s</span></label>`,
			f.name, html.EscapeString(o.Value), checked, disabled, record, html.EscapeString(o.Label))
	}
	b.WriteString(`
  </div>
  ` + helperNote(f.helperText) + errorNote(errors, f.name) + f.offMarker(f.name+"[]") + `
</div>`)
	return b.String()
}

// ----------------------------------------------------
// Toggle & Checkbox
// ----------------------------------------------------

type ToggleField struct {
	BaseField
}

func Toggle(name string) *ToggleField {
	return &ToggleField{
		BaseField: BaseField{name: name},
	}
}

func (f *ToggleField) Label(l string) *ToggleField {
	f.BaseField.Label(l)
	return f
}

// Default sets the initial state of the toggle on create forms.
func (f *ToggleField) Default(on bool) *ToggleField {
	f.defaultValue = on
	return f
}

func (f *ToggleField) HelperText(h string) *ToggleField {
	f.BaseField.HelperText(h)
	return f
}

func (f *ToggleField) Required(r ...bool) *ToggleField {
	f.BaseField.Required(r...)
	return f
}

func (f *ToggleField) Disabled(d ...bool) *ToggleField {
	f.BaseField.Disabled(d...)
	return f
}

func (f *ToggleField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	checked := ""
	v, ok := state[f.name]
	if !ok || v == nil {
		v, ok = f.resolvedDefault(ctx), true
	}
	if ok {
		if b, ok := v.(bool); ok && b {
			checked = "checked"
		} else if s, ok := v.(string); ok && (s == "1" || s == "true" || s == "on") {
			checked = "checked"
		}
	}
	helper := ""
	if f.helperText != "" {
		helper = fmt.Sprintf(`<p class="form-helper" style="font-size: 0.75rem; color: var(--gf-muted); margin-top: 0.25rem; margin-left: 2rem;">%s</p>`, html.EscapeString(f.helperText))
	}
	return fmt.Sprintf(`
<div class="form-group" style="margin-top: 1rem;">
  <div style="display: flex; align-items: center; gap: 0.75rem;">
    <input type="checkbox" id="%s" name="%s" value="1" %s style="width: 1.25rem; height: 1.25rem; accent-color: var(--primary-600); cursor: pointer;" />
    <label for="%s" style="font-size: 0.875rem; font-weight: 500; cursor: pointer; margin-bottom: 0;">%s</label>
  </div>
  %s%s
</div>`,
		f.name, f.name, checked, f.name, html.EscapeString(f.formatLabel()), helper+errorNote(errors, f.name), f.offMarker(f.name),
	)
}

// ----------------------------------------------------
// DatePicker & DateTimePicker
// ----------------------------------------------------

type DatePickerField struct {
	BaseField
	includeTime bool
}

func DatePicker(name string) *DatePickerField {
	return &DatePickerField{
		BaseField: BaseField{name: name},
	}
}

func DateTimePicker(name string) *DatePickerField {
	return &DatePickerField{
		BaseField:   BaseField{name: name},
		includeTime: true,
	}
}

func (f *DatePickerField) Label(l string) *DatePickerField {
	f.BaseField.Label(l)
	return f
}

func (f *DatePickerField) Required(req ...bool) *DatePickerField {
	f.BaseField.Required(req...)
	return f
}

func (f *DatePickerField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	inputType := "date"
	if f.includeTime {
		inputType = "datetime-local"
	}
	val := ""
	if v, ok := state[f.name]; ok && v != nil {
		val = fmt.Sprintf("%v", v)
	} else if d := f.resolvedDefault(ctx); d != nil {
		val = fmt.Sprintf("%v", d)
	}
	return fmt.Sprintf(`
<div class="form-group">
  <label class="form-label" for="%s">%s</label>
  <input type="%s" id="%s" name="%s" value="%s" class="form-control" />
  %s
</div>`,
		f.name, html.EscapeString(f.formatLabel()), inputType, f.name, f.name, html.EscapeString(val),
		helperNote(f.helperText)+errorNote(errors, f.name),
	)
}

// ----------------------------------------------------
// FileUpload & ImageUpload
// ----------------------------------------------------

type FileUploadField struct {
	BaseField
	disk              string
	directory         string
	maxSize           int64 // in KB
	accepted          []string
	isImage           bool
	isAvatar          bool
	multiple          bool
	maxFiles          int
	imagePreview      bool
	preserveFilenames bool

	diskSet         bool
	minSize         int64 // in KB
	minFiles        int
	fileNamesIn     string
	fileNameUsing   func(original string) string
	downloadable    bool
	openable        bool
	reorderable     bool
	appendFiles     bool
	keepReplaced    bool
	resizeWidth     int
	resizeHeight    int
	resizeMode      string
	cropAspectRatio string
	cropAspectFloat float64
	sizes           imaging.Sizes
	allowURL        bool
	directoryUsing  func(ctx context.Context) string
}

func FileUpload(name string) *FileUploadField {
	return &FileUploadField{
		BaseField:    BaseField{name: name},
		disk:         "public",
		directory:    "uploads",
		imagePreview: true,
	}
}

func ImageUpload(name string) *FileUploadField {
	return &FileUploadField{
		BaseField:    BaseField{name: name},
		disk:         "public",
		directory:    "images",
		isImage:      true,
		imagePreview: true,
		accepted:     []string{"image/png", "image/jpeg", "image/webp", "image/gif", "image/svg+xml"},
	}
}

func (f *FileUploadField) Disk(d string) *FileUploadField {
	f.disk = d
	f.diskSet = true
	return f
}

func (f *FileUploadField) Directory(dir string) *FileUploadField {
	f.directory = dir
	return f
}

func (f *FileUploadField) AcceptedFileTypes(types ...string) *FileUploadField {
	f.accepted = types
	return f
}

func (f *FileUploadField) Image(enabled ...bool) *FileUploadField {
	if len(enabled) > 0 {
		f.isImage = enabled[0]
	} else {
		f.isImage = true
	}
	if f.isImage && len(f.accepted) == 0 {
		f.accepted = []string{"image/png", "image/jpeg", "image/webp", "image/gif", "image/svg+xml"}
	}
	return f
}

func (f *FileUploadField) Avatar(enabled ...bool) *FileUploadField {
	if len(enabled) > 0 {
		f.isAvatar = enabled[0]
	} else {
		f.isAvatar = true
	}
	if f.isAvatar {
		f.isImage = true
		if len(f.accepted) == 0 {
			f.accepted = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}
		}
	}
	return f
}

func (f *FileUploadField) Multiple(enabled ...bool) *FileUploadField {
	if len(enabled) > 0 {
		f.multiple = enabled[0]
	} else {
		f.multiple = true
	}
	return f
}

func (f *FileUploadField) MaxFiles(n int) *FileUploadField {
	f.maxFiles = n
	return f
}

func (f *FileUploadField) MaxSize(kb int64) *FileUploadField {
	f.maxSize = kb
	return f
}

func (f *FileUploadField) ImagePreview(enabled ...bool) *FileUploadField {
	if len(enabled) > 0 {
		f.imagePreview = enabled[0]
	} else {
		f.imagePreview = true
	}
	return f
}

func (f *FileUploadField) PreserveFilenames(enabled ...bool) *FileUploadField {
	if len(enabled) > 0 {
		f.preserveFilenames = enabled[0]
	} else {
		f.preserveFilenames = true
	}
	return f
}

func (f *FileUploadField) Label(l string) *FileUploadField {
	f.BaseField.Label(l)
	return f
}

func (f *FileUploadField) Placeholder(p string) *FileUploadField {
	f.BaseField.Placeholder(p)
	return f
}

func (f *FileUploadField) HelperText(h string) *FileUploadField {
	f.BaseField.HelperText(h)
	return f
}

func (f *FileUploadField) Required(req ...bool) *FileUploadField {
	f.BaseField.Required(req...)
	return f
}

func (f *FileUploadField) Disabled(d ...bool) *FileUploadField {
	f.BaseField.Disabled(d...)
	return f
}

func (f *FileUploadField) ColumnSpan(span int) *FileUploadField {
	f.BaseField.ColumnSpan(span)
	return f
}

func (f *FileUploadField) IsImage() bool {
	return f.isImage
}

func (f *FileUploadField) IsAvatar() bool {
	return f.isAvatar
}

func (f *FileUploadField) IsMultiple() bool {
	return f.multiple
}

func (f *FileUploadField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	attrs := ""
	if len(f.accepted) > 0 {
		attrs += fmt.Sprintf(` accept="%s"`, html.EscapeString(strings.Join(f.accepted, ",")))
	}
	base := strings.TrimSuffix(f.name, "[]")
	inputName, keptName := base, base+"_existing"
	if f.multiple {
		attrs += " multiple"
		inputName, keptName = inputName+"[]", keptName+"[]"
	}
	kept := storedFiles(state[f.name])
	// The kept files are sent back as <name>_existing; the empty one says
	// the field was on the form, so removing the last file clears it.
	marker := fmt.Sprintf(`<input type="hidden" name="%s" value="" />`, keptName)
	label := fmt.Sprintf(`<label class="form-label" for="%s_input">%s%s</label>`, base, html.EscapeString(f.formatLabel()), requiredMark(f.required))
	notes := helperNote(f.helperText) + errorNote(errors, f.name)
	input := fmt.Sprintf(`<input type="file" id="%s_input" name="%s"%s class="sr-only" data-upload-input />`, base, inputName, attrs)

	if f.isAvatar {
		src, value := "", ""
		if len(kept) > 0 {
			value = kept[0]
			src = f.previewURL(value)
		}
		img, none, remove := " hidden", "", " hidden"
		if src != "" {
			img, none = "", " hidden"
		}
		if value != "" {
			remove = ""
		}
		return fmt.Sprintf(`
<div class="form-group file-upload-avatar-wrapper" data-upload="avatar">
  %s
  <div class="gf-avatar-row">
    <label for="%s_input" class="gf-avatar" style="border-radius: 9999px;"><img src="%s" alt="" data-upload-image%s /><span data-upload-none%s>%s</span></label>
    <div>%s
      <label for="%s_input" class="btn btn-secondary btn-sm">Choose image</label>
      <button type="button" class="btn btn-secondary btn-sm" data-upload-remove%s>Remove</button>
      <input type="hidden" name="%s" value="%s" data-upload-kept />%s
    </div>
  </div>%s
</div>`, label, base, html.EscapeString(src), img, none, icons.SVG("person"), input, base, remove, keptName, html.EscapeString(value), marker, notes)
	}

	typeHint, dropIcon := "Any file", "upload_file"
	if f.isImage {
		typeHint, dropIcon = "PNG, JPG, WEBP, GIF, SVG", "add_photo_alternate"
	} else if len(f.accepted) > 0 {
		typeHint = strings.ToUpper(strings.Join(f.accepted, ", "))
	}
	if f.maxSize > 0 {
		typeHint += fmt.Sprintf(" (up to %d KB)", f.maxSize)
	}
	var list strings.Builder
	for _, v := range kept {
		preview := `<span class="gf-file-icon">` + icons.SVG("description") + `</span>`
		link := f.fileURL(v)
		if f.isImage || imageExt[strings.ToLower(path.Ext(v))] {
			if src := f.previewURL(v); src != "" {
				preview = fmt.Sprintf(`<img src="%s" alt="" />`, html.EscapeString(src))
			}
		}
		name := html.EscapeString(f.storedName(v, state))
		if strings.HasPrefix(link, "/") || strings.HasPrefix(link, "https://") || strings.HasPrefix(link, "http://") {
			name = fmt.Sprintf(`<a href="%s" target="_blank" rel="noopener">%s</a>`, html.EscapeString(link), name)
		}
		fmt.Fprintf(&list, `<li class="gf-file" data-upload-kept>%s<span class="gf-file-name" data-record="">%s</span><button type="button" class="gf-row-btn" data-upload-remove title="Remove" aria-label="Remove">%s</button><input type="hidden" name="%s" value="%s" /></li>`,
			preview, name, icons.SVG("close"), keptName, html.EscapeString(v))
	}
	return fmt.Sprintf(`
<div class="form-group file-upload-wrapper" data-upload="files">
  %s
  %s
  <label for="%s_input" class="file-upload-dropzone" data-upload-zone>
    <span class="filament-drop-icon">%s</span>
    <span><strong>Click to upload</strong> or drag and drop</span>
    <span class="gf-hint">%s</span>
  </label>
  <ul class="gf-files" data-upload-list>%s</ul>
  <template data-upload-row><li class="gf-file"><span class="gf-file-icon">%s</span><span class="gf-file-name"></span><button type="button" class="gf-row-btn" data-upload-remove title="Remove" aria-label="Remove">%s</button></li></template>
  %s%s
</div>`, label, input, base, icons.SVG(dropIcon), html.EscapeString(typeHint), list.String(), icons.SVG("description"), icons.SVG("close"), marker, notes)
}

// ----------------------------------------------------
// TagsInput & ColorPicker & Hidden
// ----------------------------------------------------

type TagsInputField struct {
	BaseField
	suggestions []string
	maxTags     int
	separator   string
}

func TagsInput(name string) *TagsInputField {
	return &TagsInputField{
		BaseField: BaseField{name: name},
		separator: ",",
	}
}

func (f *TagsInputField) Suggestions(suggestions ...string) *TagsInputField {
	f.suggestions = suggestions
	return f
}

func (f *TagsInputField) MaxTags(max int) *TagsInputField {
	f.maxTags = max
	return f
}

func (f *TagsInputField) Separator(sep string) *TagsInputField {
	f.separator = sep
	return f
}

func (f *TagsInputField) Label(l string) *TagsInputField {
	f.BaseField.Label(l)
	return f
}

func (f *TagsInputField) Placeholder(p string) *TagsInputField {
	f.BaseField.Placeholder(p)
	return f
}

func (f *TagsInputField) HelperText(h string) *TagsInputField {
	f.BaseField.HelperText(h)
	return f
}

func (f *TagsInputField) Required(req ...bool) *TagsInputField {
	f.BaseField.Required(req...)
	return f
}

func (f *TagsInputField) Disabled(d ...bool) *TagsInputField {
	f.BaseField.Disabled(d...)
	return f
}

func (f *TagsInputField) ColumnSpan(span int) *TagsInputField {
	f.BaseField.ColumnSpan(span)
	return f
}

func (f *TagsInputField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	initialTags := make([]string, 0)
	val, ok := state[f.name]
	if !ok || val == nil {
		val, ok = f.resolvedDefault(ctx), true
	}
	if ok && val != nil {
		switch list := val.(type) {
		case []string:
			initialTags = list
		case []any:
			for _, t := range list {
				initialTags = append(initialTags, fmt.Sprint(t))
			}
		}
		if str, ok := val.(string); ok && str != "" {
			parts := strings.Split(str, f.separator)
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p != "" {
					initialTags = append(initialTags, p)
				}
			}
		}
	}

	placeholder := f.placeholder
	if placeholder == "" {
		placeholder = "Type tag and press Enter..."
	}

	var chips, sugg strings.Builder
	for _, t := range initialTags {
		fmt.Fprintf(&chips, `<span class="gf-tag" data-tag="%s"><span data-record="">%s</span><button type="button" data-tag-remove aria-label="Remove">&times;</button></span>`,
			html.EscapeString(t), html.EscapeString(t))
	}
	if len(f.suggestions) > 0 {
		sugg.WriteString(`<div class="gf-tag-suggestions"><span>Suggested:</span>`)
		for _, t := range f.suggestions {
			hidden := ""
			if slices.Contains(initialTags, t) {
				hidden = " hidden"
			}
			fmt.Fprintf(&sugg, `<button type="button" data-tag-add="%s"%s>+ %s</button>`, html.EscapeString(t), hidden, html.EscapeString(t))
		}
		sugg.WriteString(`</div>`)
	}
	return fmt.Sprintf(`
<div class="form-group tags-input-wrapper" data-tags data-max="%d" data-separator="%s">
  <label class="form-label" for="%s">%s%s</label>
  <div class="gf-tags-box">%s<input type="text" id="%s" placeholder="%s" autocomplete="off" data-tag-input /></div>
  <input type="hidden" name="%s" value="%s" data-tags-value />
  %s%s
</div>`,
		f.maxTags, html.EscapeString(f.separator),
		f.name, html.EscapeString(f.formatLabel()), requiredMark(f.required),
		chips.String(), f.name, html.EscapeString(placeholder),
		f.name, html.EscapeString(strings.Join(initialTags, f.separator)),
		sugg.String(), helperNote(f.helperText)+errorNote(errors, f.name),
	)
}

type ColorPickerField struct {
	BaseField
	presets []string
}

func ColorPicker(name string) *ColorPickerField {
	return &ColorPickerField{
		BaseField: BaseField{name: name},
		presets:   []string{"#6366f1", "#10b981", "#f59e0b", "#ef4444", "#3b82f6", "#8b5cf6", "#ec4899", "#64748b"},
	}
}

func (f *ColorPickerField) Presets(presets ...string) *ColorPickerField {
	f.presets = presets
	return f
}

func (f *ColorPickerField) Label(l string) *ColorPickerField {
	f.BaseField.Label(l)
	return f
}

func (f *ColorPickerField) Placeholder(p string) *ColorPickerField {
	f.BaseField.Placeholder(p)
	return f
}

func (f *ColorPickerField) HelperText(h string) *ColorPickerField {
	f.BaseField.HelperText(h)
	return f
}

func (f *ColorPickerField) Required(req ...bool) *ColorPickerField {
	f.BaseField.Required(req...)
	return f
}

func (f *ColorPickerField) Disabled(d ...bool) *ColorPickerField {
	f.BaseField.Disabled(d...)
	return f
}

func (f *ColorPickerField) ColumnSpan(span int) *ColorPickerField {
	f.BaseField.ColumnSpan(span)
	return f
}

func (f *ColorPickerField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	val := ""
	if v, ok := state[f.name]; ok && v != nil && fmt.Sprintf("%v", v) != "" {
		val = fmt.Sprintf("%v", v)
	} else if d := f.resolvedDefault(ctx); d != nil && fmt.Sprintf("%v", d) != "" {
		val = fmt.Sprintf("%v", d)
	}

	var presets strings.Builder
	for _, p := range f.presets {
		c := html.EscapeString(p)
		fmt.Fprintf(&presets, `<button type="button" class="gf-swatch" data-color-preset="%s" style="background-color: %s" title="%s" aria-label="%s"></button>`, c, c, c, c)
	}
	// a colour input can't be empty; the text beside it is what is saved, so
	// a colour nobody chose stays unset
	c, shown := html.EscapeString(val), html.EscapeString(val)
	if shown == "" {
		shown = "#6366f1"
	}
	return fmt.Sprintf(`
<div class="form-group color-picker-wrapper" data-color>
  <label class="form-label" for="%s">%s%s</label>
  <div class="gf-color-row">
    <input type="color" id="%s" value="%s" data-color-native />
    <input type="text" name="%s" value="%s" maxlength="7" class="form-control" aria-label="Colour code" data-color-text />
    %s
  </div>
  %s
</div>`, f.name, html.EscapeString(f.formatLabel()), requiredMark(f.required), f.name, shown, f.name, c, presets.String(), helperNote(f.helperText)+errorNote(errors, f.name))
}

type HiddenField struct {
	BaseField
}

func Hidden(name string) *HiddenField {
	return &HiddenField{BaseField: BaseField{name: name}}
}

func (f *HiddenField) Default(v any) *HiddenField {
	f.BaseField.Default(v)
	return f
}

func (f *HiddenField) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	val := ""
	if v, ok := state[f.name]; ok && v != nil {
		val = fmt.Sprintf("%v", v)
	} else if d := f.resolvedDefault(ctx); d != nil {
		val = fmt.Sprintf("%v", d)
	}
	return fmt.Sprintf(`<input type="hidden" id="%s" name="%s" value="%s" />`, f.name, f.name, html.EscapeString(val))
}
