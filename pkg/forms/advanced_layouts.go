package forms

import (
	"context"
	"fmt"
	"github.com/golaravel/gofilament/pkg/icons"
	"html"
	"regexp"
	"strings"
)

// ----------------------------------------------------
// Fieldset
// ----------------------------------------------------

type FieldsetComponent struct {
	legend string
	schema []Component
}

func Fieldset(legend string) *FieldsetComponent {
	return &FieldsetComponent{
		legend: legend,
		schema: make([]Component, 0),
	}
}

func (f *FieldsetComponent) GetName() string {
	return ""
}

func (f *FieldsetComponent) Schema(components ...Component) *FieldsetComponent {
	f.schema = components
	return f
}

func (f *FieldsetComponent) GetSchema() []Component {
	return f.schema
}

func (f *FieldsetComponent) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	var body strings.Builder
	for _, comp := range f.schema {
		body.WriteString(renderChild(ctx, comp, state, errors))
	}
	return fmt.Sprintf(`
<fieldset style="border: 1px solid var(--gf-line); border-radius: 0.5rem; padding: 1.25rem; margin-bottom: 1.25rem;">
  <legend style="padding: 0 0.5rem; font-weight: 600; font-size: 0.875rem; color: var(--gf-text);">%s</legend>
  %s
</fieldset>`, html.EscapeString(f.legend), body.String())
}

// ----------------------------------------------------
// Split
// ----------------------------------------------------

type SplitComponent struct {
	schema []Component
}

func Split(components ...Component) *SplitComponent {
	return &SplitComponent{schema: components}
}

func (s *SplitComponent) GetName() string {
	return ""
}

func (s *SplitComponent) GetSchema() []Component {
	return s.schema
}

func (s *SplitComponent) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	var body strings.Builder
	body.WriteString(`<div style="display: flex; gap: 1.25rem; flex-wrap: wrap;">`)
	for _, comp := range s.schema {
		if !gateAllows(ctx, comp) {
			continue
		}
		body.WriteString(fmt.Sprintf(`<div style="flex: 1; min-width: 16rem;">%s</div>`, comp.Render(ctx, state, errors)))
	}
	body.WriteString(`</div>`)
	return body.String()
}

// ----------------------------------------------------
// Wizard & WizardStep
// ----------------------------------------------------

type WizardStepComponent struct {
	title       string
	description string
	icon        string
	badge       string
	badgeColor  string
	schema      []Component
}

func WizardStep(title string) *WizardStepComponent {
	return &WizardStepComponent{
		title:      title,
		badgeColor: "primary",
		schema:     make([]Component, 0),
	}
}

func (w *WizardStepComponent) Description(desc string) *WizardStepComponent {
	w.description = desc
	return w
}

func (w *WizardStepComponent) Icon(icon string) *WizardStepComponent {
	w.icon = icon
	return w
}

func (w *WizardStepComponent) Badge(badge string) *WizardStepComponent {
	w.badge = badge
	return w
}

func (w *WizardStepComponent) BadgeColor(color string) *WizardStepComponent {
	w.badgeColor = color
	return w
}

func (w *WizardStepComponent) Schema(components ...Component) *WizardStepComponent {
	w.schema = components
	return w
}

func (w *WizardStepComponent) GetSchema() []Component {
	return w.schema
}

func (w *WizardStepComponent) GetTitle() string {
	return w.title
}

func (w *WizardStepComponent) GetDescription() string {
	return w.description
}

func (w *WizardStepComponent) GetIcon() string {
	return w.icon
}

func (w *WizardStepComponent) GetBadge() string {
	return w.badge
}

func (w *WizardStepComponent) GetBadgeColor() string {
	return w.badgeColor
}

type WizardComponent struct {
	steps               []*WizardStepComponent
	submitAction        string
	previousActionLabel string
	nextActionLabel     string
	cancelUrl           string
	cancelLabel         string
	startStep           int
	skippable           bool
	hasProgressBar      bool
}

func Wizard(steps ...*WizardStepComponent) *WizardComponent {
	return &WizardComponent{
		steps:               steps,
		submitAction:        "Submit",
		previousActionLabel: "← Previous",
		nextActionLabel:     "Next →",
		cancelLabel:         "Cancel",
		startStep:           1,
		skippable:           false,
		hasProgressBar:      true,
	}
}

func (w *WizardComponent) GetName() string {
	return ""
}

func (w *WizardComponent) SubmitAction(label string) *WizardComponent {
	w.submitAction = label
	return w
}

func (w *WizardComponent) PreviousActionLabel(label string) *WizardComponent {
	w.previousActionLabel = label
	return w
}

func (w *WizardComponent) NextActionLabel(label string) *WizardComponent {
	w.nextActionLabel = label
	return w
}

func (w *WizardComponent) CancelAction(url string, label ...string) *WizardComponent {
	w.cancelUrl = url
	if len(label) > 0 && label[0] != "" {
		w.cancelLabel = label[0]
	}
	return w
}

func (w *WizardComponent) StartStep(step int) *WizardComponent {
	w.startStep = step
	return w
}

func (w *WizardComponent) Skippable(enabled ...bool) *WizardComponent {
	if len(enabled) > 0 {
		w.skippable = enabled[0]
	} else {
		w.skippable = true
	}
	return w
}

func (w *WizardComponent) ProgressBar(enabled ...bool) *WizardComponent {
	if len(enabled) > 0 {
		w.hasProgressBar = enabled[0]
	} else {
		w.hasProgressBar = true
	}
	return w
}

func (w *WizardComponent) GetSteps() []*WizardStepComponent {
	return w.steps
}

func (w *WizardComponent) GetSubmitAction() string {
	return w.submitAction
}

func (w *WizardComponent) GetPreviousActionLabel() string {
	return w.previousActionLabel
}

func (w *WizardComponent) GetNextActionLabel() string {
	return w.nextActionLabel
}

func (w *WizardComponent) GetCancelUrl() string {
	return w.cancelUrl
}

func (w *WizardComponent) GetCancelLabel() string {
	return w.cancelLabel
}

func (w *WizardComponent) GetStartStep() int {
	return w.startStep
}

func (w *WizardComponent) IsSkippable() bool {
	return w.skippable
}

func (w *WizardComponent) HasProgressBar() bool {
	return w.hasProgressBar
}

func (w *WizardComponent) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	if len(w.steps) == 0 {
		return ""
	}

	// Detect if any step has validation errors to auto-activate that step
	activeStep := w.startStep
	if activeStep < 1 || activeStep > len(w.steps) {
		activeStep = 1
	}
	for i, step := range w.steps {
		if hasErrorIn(step.schema, errors) {
			activeStep = i + 1
			break
		}
	}

	totalSteps := len(w.steps)

	show := func(on bool) string {
		if on {
			return ""
		}
		return " hidden"
	}

	// Optional Progress Bar
	var progressBarHTML string
	if w.hasProgressBar {
		progressBarHTML = fmt.Sprintf(`
<div class="wizard-progress-bar-container"><div class="wizard-progress-bar" style="width: %d%%"></div></div>`, activeStep*100/totalSteps)
	}

	// Phones show the step's number and name instead of every step
	mobileHeader := fmt.Sprintf(`
<div class="wizard-mobile-header"><span>Step <span data-step-count>%d</span> of %d</span><span data-step-title>%s</span></div>`,
		activeStep, totalSteps, html.EscapeString(w.steps[activeStep-1].title))

	// Build Step Header Bar
	var header strings.Builder
	header.WriteString(`<div class="wizard-header">`)

	for i, step := range w.steps {
		stepNum := i + 1

		// Badge styling
		var badgeHTML string
		if step.badge != "" {
			var badgeBg, badgeColor string
			switch step.badgeColor {
			case "success":
				badgeBg = "#d1fae5"
				badgeColor = "#065f46"
			case "warning":
				badgeBg = "#fef3c7"
				badgeColor = "#92400e"
			case "danger":
				badgeBg = "#fee2e2"
				badgeColor = "#991b1b"
			case "info":
				badgeBg = "#e0f2fe"
				badgeColor = "#075985"
			default:
				badgeBg = "var(--primary-100, #e0e7ff)"
				badgeColor = "var(--primary-800, #3730a3)"
			}
			badgeHTML = fmt.Sprintf(`<span class="wizard-step-badge" style="font-size: 0.6875rem; font-weight: 600; padding: 0.125rem 0.375rem; border-radius: 9999px; background-color: %s; color: %s; margin-left: 0.375rem;">%s</span>`, badgeBg, badgeColor, html.EscapeString(step.badge))
		}

		// Icon / Indicator inside circle
		indicatorHTML := fmt.Sprintf(`<span>%d</span>`, stepNum)
		if step.icon != "" {
			if strings.HasPrefix(strings.TrimSpace(step.icon), "<svg") {
				indicatorHTML = fmt.Sprintf(`<span class="wizard-step-icon" style="display: inline-flex; align-items: center; justify-content: center; width: 1.125rem; height: 1.125rem;">%s</span>`, step.icon)
			} else if icons.Has(step.icon) {
				indicatorHTML = fmt.Sprintf(`<span class="wizard-step-icon" data-icon="%s">%s</span>`, html.EscapeString(step.icon), icons.SVG(step.icon))
			} else {
				indicatorHTML = fmt.Sprintf(`<i class="%s wizard-step-icon"></i>`, html.EscapeString(step.icon))
			}
		}

		state := ""
		if stepNum == activeStep {
			state = " is-current"
		} else if stepNum < activeStep {
			state = " is-done"
		}
		description := ""
		if step.description != "" {
			description = fmt.Sprintf(`<span class="wizard-step-description">%s</span>`, html.EscapeString(step.description))
		}
		current := ""
		if stepNum == activeStep {
			current = ` aria-current="step"`
		}
		fmt.Fprintf(&header, `
<button type="button" class="wizard-step-pill%s" data-step-go="%d" data-title="%s"%s>
  <span class="wizard-step-num"><span class="wizard-step-mark">%s</span><span class="wizard-step-check">%s</span></span>
  <span class="wizard-step-text"><span class="wizard-step-title">%s%s</span>%s</span>
</button>`,
			state, stepNum, html.EscapeString(step.title), current,
			indicatorHTML, icons.SVG("check"), html.EscapeString(step.title), badgeHTML, description)
	}
	header.WriteString(`</div>`)

	// Build Step Panes
	var content strings.Builder
	for i, step := range w.steps {
		stepNum := i + 1
		var stepBody strings.Builder
		for _, comp := range step.schema {
			stepBody.WriteString(renderChild(ctx, comp, state, errors))
		}

		display := "none"
		if stepNum == activeStep {
			display = "block"
		}
		fmt.Fprintf(&content, `
<div id="wizard_step_%d" class="wizard-step-pane" data-step-pane="%d" style="display: %s;">
  %s
</div>`, stepNum, stepNum, display, stepBody.String())
	}

	// Cancel button if configured
	var cancelBtnHTML string
	if w.cancelUrl != "" {
		cancelBtnHTML = fmt.Sprintf(`<a href="%s" class="btn btn-secondary wizard-btn-cancel" style="text-decoration: none;">%s</a>`, html.EscapeString(w.cancelUrl), html.EscapeString(w.cancelLabel))
	}

	// Build Navigation Footer
	footer := fmt.Sprintf(`
<div class="wizard-footer">
  <div>%s<button type="button" class="btn btn-secondary wizard-btn-prev" data-step-by="-1"%s>%s</button></div>
  <div><button type="button" class="btn btn-primary wizard-btn-next" data-step-by="1"%s>%s</button>
    <button type="submit" class="btn btn-primary wizard-btn-submit"%s>%s</button></div>
</div>`, cancelBtnHTML, show(activeStep > 1), html.EscapeString(w.previousActionLabel),
		show(activeStep < totalSteps), html.EscapeString(w.nextActionLabel), show(activeStep == totalSteps), html.EscapeString(w.submitAction))

	return fmt.Sprintf(`
<div class="filament-card wizard-container" data-steps="wizard" data-step="%d" data-max-step="%d" data-total="%d" data-skippable="%t">
  %s
  %s
  %s
  %s
  %s
</div>`, activeStep, activeStep, totalSteps, w.skippable, progressBarHTML, mobileHeader, header.String(), content.String(), footer)
}

// ----------------------------------------------------
// Repeater
// ----------------------------------------------------

type RepeaterComponent struct {
	BaseField
	schema         []Component
	minItems       int
	maxItems       int
	collapsible    bool
	collapsed      bool
	reorderable    bool
	addable        bool
	deletable      bool
	gridColumns    int
	addActionLabel string
	itemLabel      string
	itemLabelFunc  func(item map[string]any, index int) string
	// builder: each item picks one of blocks by its "type" key.
	builder bool
	blocks  []*BuilderBlock
}

func Repeater(name string) *RepeaterComponent {
	return &RepeaterComponent{
		BaseField: BaseField{name: name},
		schema:    make([]Component, 0),
		addable:   true,
		deletable: true,
	}
}

func (r *RepeaterComponent) Label(l string) *RepeaterComponent {
	r.BaseField.Label(l)
	return r
}

func (r *RepeaterComponent) Schema(components ...Component) *RepeaterComponent {
	r.schema = components
	return r
}

func (r *RepeaterComponent) MinItems(min int) *RepeaterComponent {
	r.minItems = min
	return r
}

func (r *RepeaterComponent) MaxItems(max int) *RepeaterComponent {
	r.maxItems = max
	return r
}

func (r *RepeaterComponent) Collapsible(enabled ...bool) *RepeaterComponent {
	if len(enabled) > 0 {
		r.collapsible = enabled[0]
	} else {
		r.collapsible = true
	}
	return r
}

func (r *RepeaterComponent) Collapsed(enabled ...bool) *RepeaterComponent {
	if len(enabled) > 0 {
		r.collapsed = enabled[0]
	} else {
		r.collapsed = true
	}
	if r.collapsed {
		r.collapsible = true
	}
	return r
}

func (r *RepeaterComponent) Reorderable(enabled ...bool) *RepeaterComponent {
	if len(enabled) > 0 {
		r.reorderable = enabled[0]
	} else {
		r.reorderable = true
	}
	return r
}

func (r *RepeaterComponent) Addable(enabled ...bool) *RepeaterComponent {
	if len(enabled) > 0 {
		r.addable = enabled[0]
	} else {
		r.addable = true
	}
	return r
}

func (r *RepeaterComponent) Deletable(enabled ...bool) *RepeaterComponent {
	if len(enabled) > 0 {
		r.deletable = enabled[0]
	} else {
		r.deletable = true
	}
	return r
}

func (r *RepeaterComponent) Grid(columns int) *RepeaterComponent {
	r.gridColumns = columns
	return r
}

func (r *RepeaterComponent) AddActionLabel(label string) *RepeaterComponent {
	r.addActionLabel = label
	return r
}

func (r *RepeaterComponent) ItemLabel(label string) *RepeaterComponent {
	r.itemLabel = label
	return r
}

func (r *RepeaterComponent) ItemLabelCallback(fn func(item map[string]any, index int) string) *RepeaterComponent {
	r.itemLabelFunc = fn
	return r
}

// GetSchema returns the fields of the rows. For a Builder it is every
// block's fields together (the first block wins when two blocks share a
// field name), which upload handling and field lookups walk; use SchemaFor
// for the fields of one row.
func (r *RepeaterComponent) GetSchema() []Component {
	if !r.builder {
		return r.schema
	}
	seen := map[string]bool{}
	var out []Component
	for _, b := range r.blocks {
		for _, c := range b.schema {
			if n := c.GetName(); n != "" {
				if seen[n] {
					continue
				}
				seen[n] = true
			}
			out = append(out, c)
		}
	}
	return out
}

var (
	nameAttrRegex = regexp.MustCompile(`(\s)name="([^"\[\]]+)(\[\])?"`)
	idAttrRegex   = regexp.MustCompile(`(\s)(id|for)="([^"\[\]]+)"`)
)

// rowErrors picks the errors of row i of the list name ("items.0.name") and
// keys them by the row's own field names ("name"), so the row's fields show
// them. ok reports whether the row has any.
func rowErrors(errors map[string]string, name string, i int) (out map[string]string, ok bool) {
	prefix := fmt.Sprintf("%s.%d.", name, i)
	for k, v := range errors {
		if rest, found := strings.CutPrefix(k, prefix); found {
			if out == nil {
				out = map[string]string{}
			}
			out[rest] = v
		}
	}
	if e := errors[fmt.Sprintf("%s.%d", name, i)]; e != "" {
		ok = true
	}
	return out, ok || len(out) > 0
}

// rowErrorBox is the red border of a row with errors.
const rowErrorBox = "border-color: #ef4444; box-shadow: 0 0 0 1px #ef4444;"

func scopeFieldNames(content, parentName, indexStr string) string {
	res := nameAttrRegex.ReplaceAllString(content, fmt.Sprintf(`${1}name="%s[%s][$2]$3"`, parentName, indexStr))
	res = idAttrRegex.ReplaceAllString(res, fmt.Sprintf(`${1}$2="%s_%s_$3"`, parentName, indexStr))
	return res
}

func (r *RepeaterComponent) Render(ctx context.Context, state map[string]any, errors map[string]string) string {
	if r.builder {
		return r.renderBuilder(ctx, state, errors)
	}
	// Extract existing items from state
	var items []map[string]any
	if raw, exists := state[r.name]; exists && raw != nil {
		if sliceMap, ok := raw.([]map[string]any); ok {
			items = sliceMap
		} else if sliceAny, ok := raw.([]any); ok {
			for _, it := range sliceAny {
				if m, ok := it.(map[string]any); ok {
					items = append(items, m)
				}
			}
		}
	}

	// Ensure minItems are present
	if len(items) < r.minItems {
		for len(items) < r.minItems {
			items = append(items, make(map[string]any))
		}
	}

	addLabel := r.addActionLabel
	if addLabel == "" {
		addLabel = "+ Add Item"
	}

	gridStyle := ""
	if r.gridColumns > 1 {
		gridStyle = fmt.Sprintf(`style="display: grid; grid-template-columns: repeat(%d, minmax(0, 1fr)); gap: 1rem;"`, r.gridColumns)
	}

	itemPrefix := ""
	if r.itemLabel != "" {
		itemPrefix = r.itemLabel + " "
	}
	row := func(data map[string]any, idx, title string, numbered, collapsed bool, errs map[string]string, hasErr bool, msg string) string {
		var body strings.Builder
		for _, comp := range r.schema {
			body.WriteString(renderRowChild(ctx, comp, data, errs))
		}
		boxStyle, number, collapseButton, bodyHidden := "", "", "", ""
		if hasErr {
			boxStyle, collapsed = ` style="`+rowErrorBox+`"`, false
		}
		if numbered {
			number = fmt.Sprintf(` data-repeater-number="%s"`, html.EscapeString(itemPrefix))
		}
		if r.collapsible {
			if collapsed {
				bodyHidden = " hidden"
			}
			collapseButton = fmt.Sprintf(`<button type="button" class="gf-row-btn gf-row-collapse" data-repeater-collapse aria-expanded="%t" title="Show or hide" aria-label="Show or hide">%s</button>`, !collapsed, icons.SVG("expand_more"))
		}
		return fmt.Sprintf(`
<div class="repeater-item-row"%s>
  <div class="gf-row-head"><div>%s<span class="gf-row-title"%s>%s</span></div>%s</div>
  <div class="repeater-item-body"%s><div %s>%s</div></div>%s
</div>`, boxStyle, collapseButton, number, html.EscapeString(title), r.rowControls(), bodyHidden, gridStyle, scopeFieldNames(body.String(), r.name, idx), msg)
	}

	var rowsHTML strings.Builder
	for i, itemData := range items {
		rowErrs, hasErr := rowErrors(errors, r.name, i)
		title, numbered := fmt.Sprintf("%s#%d", itemPrefix, i+1), true
		if r.itemLabelFunc != nil {
			title, numbered = r.itemLabelFunc(itemData, i), false
		}
		rowsHTML.WriteString(row(itemData, fmt.Sprintf("%d", i), title, numbered, r.collapsed, rowErrs, hasErr, r.rowError(errors, i)))
	}
	tmplRow := row(map[string]any{}, "__INDEX__", itemPrefix+"#", true, false, nil, false, "")

	addButtonHTML := ""
	if r.addable {
		hidden := ""
		if r.maxItems > 0 && len(items) >= r.maxItems {
			hidden = " hidden"
		}
		addButtonHTML = fmt.Sprintf(`<button type="button" class="btn btn-secondary btn-sm repeater-btn-add" data-repeater-add%s>%s</button>`, hidden, html.EscapeString(addLabel))
	}

	return fmt.Sprintf(`
<div id="repeater_%s" class="form-group repeater-wrapper" %s>
  <div class="gf-row-head"><label class="form-label">%s%s</label>%s</div>
  <div id="list_%s" class="repeater-list" data-repeater-list>%s</div>%s
  <template id="tmpl_%s">%s</template>
</div>`,
		r.name, r.listAttrs(len(items)),
		html.EscapeString(r.formatLabel()), r.requiredMark(), addButtonHTML,
		r.name, rowsHTML.String(), r.ownError(errors),
		r.name, tmplRow)
}

// listAttrs are what filament.js needs to add, remove and move rows.
func (r *RepeaterComponent) listAttrs(rows int) string {
	return fmt.Sprintf(`data-repeater="%s" data-next="%d" data-min="%d" data-max="%d"`, html.EscapeString(r.name), rows, r.minItems, r.maxItems)
}

// rowControls are a row's move and remove buttons.
func (r *RepeaterComponent) rowControls() string {
	out := ""
	if r.reorderable {
		out += `<button type="button" class="gf-row-btn" data-repeater-move="-1" title="Move Up" aria-label="Move up">` + icons.SVG("arrow_upward") + `</button>` +
			`<button type="button" class="gf-row-btn" data-repeater-move="1" title="Move Down" aria-label="Move down">` + icons.SVG("arrow_downward") + `</button>`
	}
	if r.deletable {
		out += `<button type="button" class="gf-row-btn repeater-btn-remove" data-repeater-remove title="Remove" aria-label="Remove">` + icons.SVG("close") + `</button>`
	}
	return `<div class="gf-row-controls">` + out + `</div>`
}

// requiredMark is the red * of a required list; MinItems(1+) makes it
// required too.
func (r *RepeaterComponent) requiredMark() string {
	if r.required || r.minItems > 0 {
		return ` <span style="color:#ef4444;">*</span>`
	}
	return ""
}

// ownError is the list's own error ("add at least one item").
func (r *RepeaterComponent) ownError(errors map[string]string) string {
	if e := errors[r.name]; e != "" {
		return fmt.Sprintf(`<p class="form-error">%s</p>`, html.EscapeString(e))
	}
	return ""
}
