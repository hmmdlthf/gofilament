package forms

import (
	"context"
	"fmt"
	"html"
	"strings"
)

// BuilderTypeKey is the key of a Builder row that names its block.
const BuilderTypeKey = "type"

// BuilderBlock is one block type of a Builder: a name stored in each row's
// "type", a label and icon for the Add menu, and the row's fields.
type BuilderBlock struct {
	name     string
	label    string
	icon     string
	schema   []Component
	maxItems int
}

// Block declares a Builder block type.
func Block(name string) *BuilderBlock { return &BuilderBlock{name: name} }

func (b *BuilderBlock) Label(l string) *BuilderBlock { b.label = l; return b }
func (b *BuilderBlock) Icon(i string) *BuilderBlock  { b.icon = i; return b }

// Schema sets the fields of a row of this block.
func (b *BuilderBlock) Schema(components ...Component) *BuilderBlock {
	b.schema = components
	return b
}

// MaxItems limits how many rows of this block the list may hold (0 = any).
func (b *BuilderBlock) MaxItems(n int) *BuilderBlock { b.maxItems = n; return b }

// GetName returns the block's name (the rows' "type").
func (b *BuilderBlock) GetName() string { return b.name }

// GetSchema returns the block's fields.
func (b *BuilderBlock) GetSchema() []Component { return b.schema }

func (b *BuilderBlock) displayLabel() string {
	if b.label != "" {
		return b.label
	}
	return humanizeName(b.name)
}

func humanizeName(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "_", " "), "-", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Builder is a list of rows where each row is one of several block types,
// each with its own fields (like Filament's Builder). Rows are stored as
// objects with the block's name under "type" next to the block's fields:
//
//	[{"type": "hero", "heading": "Hi"}, {"type": "faq", "items": [...]}]
//
// Rows of a block the form no longer declares are kept as they are. A
// Builder is a Repeater underneath, so Label, MinItems, MaxItems,
// Collapsible, Reorderable, Deletable and AddActionLabel apply.
func Builder(name string) *RepeaterComponent {
	r := Repeater(name)
	r.builder = true
	r.reorderable = true
	return r
}

// Blocks sets the block types of a Builder.
func (r *RepeaterComponent) Blocks(blocks ...*BuilderBlock) *RepeaterComponent {
	r.builder = true
	r.blocks = blocks
	return r
}

// IsBuilder reports whether the repeater is a Builder.
func (r *RepeaterComponent) IsBuilder() bool { return r.builder }

// GetBlocks returns a Builder's block types.
func (r *RepeaterComponent) GetBlocks() []*BuilderBlock { return r.blocks }

// SchemaFor returns the fields of one row: the row's block's fields for a
// Builder (nil for an unknown block), else the repeater's schema.
func (r *RepeaterComponent) SchemaFor(item map[string]any) []Component {
	if !r.builder {
		return r.schema
	}
	typ, _ := item[BuilderTypeKey].(string)
	if b := r.block(typ); b != nil {
		return b.schema
	}
	return nil
}

func (r *RepeaterComponent) block(name string) *BuilderBlock {
	for _, b := range r.blocks {
		if b.name == name {
			return b
		}
	}
	return nil
}

// renderBuilder is the server-rendered (HTML) form of a Builder: each row
// shows its block's fields and a hidden type input; Add offers one template
// per block.
func (r *RepeaterComponent) renderBuilder(ctx context.Context, state map[string]any, errors map[string]string) string {
	var items []map[string]any
	switch x := state[r.name].(type) {
	case []map[string]any:
		items = x
	case []any:
		for _, it := range x {
			if m, ok := it.(map[string]any); ok {
				items = append(items, m)
			}
		}
	}
	addLabel := r.addActionLabel
	if addLabel == "" {
		addLabel = "+ Add block"
	}
	row := func(blk *BuilderBlock, data map[string]any, idx string, errs map[string]string, hasErr bool, rowMsg string) string {
		var body strings.Builder
		for _, comp := range blk.schema {
			if !gateAllows(ctx, comp) {
				continue
			}
			body.WriteString(comp.Render(ctx, data, errs))
		}
		scoped := scopeFieldNames(body.String(), r.name, idx)
		hidden := fmt.Sprintf(`<input type="hidden" name="%s[%s][%s]" value="%s">`,
			html.EscapeString(r.name), idx, BuilderTypeKey, html.EscapeString(blk.name))
		controls := ""
		if r.reorderable {
			controls += `<button type="button" title="Move up" onclick="const row=this.closest('.builder-item-row');const p=row.previousElementSibling;if(p&&p.classList.contains('builder-item-row')){row.parentNode.insertBefore(row,p);}">&uarr;</button>` +
				`<button type="button" title="Move down" onclick="const row=this.closest('.builder-item-row');const n=row.nextElementSibling;if(n&&n.classList.contains('builder-item-row')){row.parentNode.insertBefore(n,row);}">&darr;</button>`
		}
		if r.deletable {
			controls += `<button type="button" onclick="this.closest('.builder-item-row').remove();">&times; Remove</button>`
		}
		style := ""
		if hasErr {
			style = ` style="` + rowErrorBox + `"`
		}
		return fmt.Sprintf(`<div class="builder-item-row repeater-item-row" data-block="%s"%s><div class="builder-item-head"><strong>%s</strong><span>%s</span></div>%s<div class="builder-item-body">%s</div>%s</div>`,
			html.EscapeString(blk.name), style, html.EscapeString(blk.displayLabel()), controls, hidden, scoped, rowMsg)
	}
	var rows strings.Builder
	for i, it := range items {
		typ, _ := it[BuilderTypeKey].(string)
		blk := r.block(typ)
		if blk == nil {
			continue
		}
		errs, hasErr := rowErrors(errors, r.name, i)
		rows.WriteString(row(blk, it, fmt.Sprintf("%d", i), errs, hasErr, r.rowError(errors, i)))
	}
	var templates, menu strings.Builder
	for _, blk := range r.blocks {
		fmt.Fprintf(&templates, `<template data-block="%s">%s</template>`, html.EscapeString(blk.name), row(blk, map[string]any{}, "__INDEX__", nil, false, ""))
		fmt.Fprintf(&menu, `<option value="%s">%s</option>`, html.EscapeString(blk.name), html.EscapeString(blk.displayLabel()))
	}
	add := ""
	if r.addable {
		add = fmt.Sprintf(`<div class="builder-add"><select aria-label="Block type">%s</select><button type="button" onclick="const w=this.closest('.builder-field');const t=w.querySelector('template[data-block=&quot;'+this.previousElementSibling.value+'&quot;]');const i=Date.now();w.querySelector('.builder-rows').insertAdjacentHTML('beforeend',t.innerHTML.replaceAll('__INDEX__',i));">%s</button></div>`,
			menu.String(), html.EscapeString(addLabel))
	}
	errHTML := r.ownError(errors)
	return fmt.Sprintf(`<div class="builder-field" data-field="%s"><label>%s%s</label><div class="builder-rows">%s</div>%s%s%s</div>`,
		html.EscapeString(r.name), html.EscapeString(r.BaseField.formatLabel()), r.requiredMark(), rows.String(), templates.String(), add, errHTML)
}

// rowError is row i's own error ("items must be objects").
func (r *RepeaterComponent) rowError(errors map[string]string, i int) string {
	if e := errors[fmt.Sprintf("%s.%d", r.name, i)]; e != "" {
		return fmt.Sprintf(`<p class="form-error">%s</p>`, html.EscapeString(e))
	}
	return ""
}
