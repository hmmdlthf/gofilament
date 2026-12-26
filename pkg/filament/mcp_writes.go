package filament

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/hmmdlthf/golaravel/pkg/mcp"
)

// AI tools that change data. They are off unless the resource names them
// (MCPCreate, MCPUpdate, MCPRelations, MCPActions), and need AI change on
// the permission. They go through the same handlers as the panel's own
// forms: CanCreate / CanEdit, feature gates, form rules, file checks and
// hooks. Nothing here deletes.

// aiOptionLimit is how many choices of a field <slug>_form lists; more are
// found with its search argument.
const aiOptionLimit = 50

// MCPCreate adds <slug>_create (and <slug>_form, which describes the
// fields). permission is what AI change stands for; "" is "<slug>.create".
func MCPCreate(permission string) MCPResourceOption {
	return func(c *mcpResourceConfig) { c.create, c.createPermission = true, permission }
}

// MCPUpdate adds <slug>_update (and <slug>_form). Only the fields sent are
// changed. permission is what AI change stands for; "" is "<slug>.update".
func MCPUpdate(permission string) MCPResourceOption {
	return func(c *mcpResourceConfig) { c.update, c.updatePermission = true, permission }
}

// MCPRelations lets AI apps list, add and change the related records of
// the named relation managers (<slug>_related_list, <slug>_related_save).
// It needs MCPUpdate: related records follow the right to edit their parent.
// MCPHidden("variants.cost_price") hides a field of a relation.
func MCPRelations(relationships ...string) MCPResourceOption {
	return func(c *mcpResourceConfig) { c.relations = append(c.relations, relationships...) }
}

// MCPActions adds <slug>_action, limited to the named row and header
// actions of the table (TableAction.Handle). permission is what AI change
// stands for; "" is "<slug>.update".
func MCPActions(permission string, names ...string) MCPResourceOption {
	return func(c *mcpResourceConfig) {
		c.actionPermission = permission
		c.actions = append(c.actions, names...)
	}
}

// aiError is err as an answer the AI app can act on: broken form rules by
// field, else the message the panel's API would give.
func (p *Panel) aiError(err error) mcp.Result {
	var verr *forms.ValidationError
	if errors.As(err, &verr) {
		keys := make([]string, 0, len(verr.Errors))
		for k := range verr.Errors {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		hints := make([]string, len(keys))
		for i, k := range keys {
			hints[i] = k + ": " + verr.Errors[k]
		}
		return mcp.Error("Nothing was saved. Correct these fields:", hints...)
	}
	if errors.Is(err, ErrForbidden) {
		return mcp.Error("Nothing was saved: this user may not do that here.")
	}
	msg := err.Error()
	if p != nil && p.apiErrorMapper != nil {
		if _, m, ok := p.apiErrorMapper(err); ok {
			msg = m
		}
	}
	return mcp.Error("Nothing was saved: " + msg)
}

// ---- form values ----

// aiFormField is a field of a form with the conditions it is shown under.
type aiFormField struct {
	node    forms.Node
	section string
	when    []*forms.Condition // its own and its containers'
}

// aiFormFields flattens a form level. Fields inside repeater rows stay in
// the repeater's node.
func aiFormFields(nodes []forms.Node, section string, when []*forms.Condition, creating bool) []aiFormField {
	var out []aiFormField
	for _, n := range nodes {
		if n.HiddenOnEdit && !creating {
			continue
		}
		w := when
		if n.VisibleWhen != nil {
			w = append(slices.Clone(when), n.VisibleWhen)
		}
		if n.Kind == "field" || n.Kind == "repeater" {
			if n.Name != "" {
				out = append(out, aiFormField{node: n, section: section, when: w})
			}
			continue
		}
		s := section
		if t := firstNonEmpty(n.Heading, n.Label); t != "" {
			s = t
		}
		out = append(out, aiFormFields(n.Children, s, w, creating)...)
	}
	return out
}

// aiRowNodes are the fields of one repeater or builder row.
func aiRowNodes(n forms.Node, row map[string]any) []forms.Node {
	if n.Type != "builder" {
		return n.Children
	}
	typ := fmt.Sprint(row["type"])
	for _, b := range n.Blocks {
		if b.Name == typ {
			return append([]forms.Node{{Kind: "field", Type: "hidden", Name: "type"}}, b.Children...)
		}
	}
	return nil
}

// aiValues turns the values an AI app sent into a form submission: it
// refuses what the form would silently drop, fills in defaults when
// creating, and adds the saved value of fields that decide whether a sent
// field applies when updating.
type aiValues struct {
	hidden   []string
	prefix   string // of hidden names ("variants.")
	creating bool
	errs     map[string]string
}

func (v *aiValues) isHidden(name string) bool { return slices.Contains(v.hidden, v.prefix+name) }

func (v *aiValues) level(nodes []forms.Node, sent, state map[string]any, key string) map[string]any {
	fields := aiFormFields(nodes, "", nil, v.creating || key != "")
	byName := map[string]aiFormField{}
	var names []string
	for _, f := range fields {
		if _, ok := byName[f.node.Name]; !ok {
			byName[f.node.Name] = f
			if !v.isHidden(f.node.Name) && f.node.Type != "password" && f.node.Type != "hidden" && !f.node.Disabled {
				names = append(names, f.node.Name)
			}
		}
	}
	out := map[string]any{}
	for name, val := range sent {
		f, ok := byName[name]
		switch {
		case !ok:
			v.errs[key+name] = "there is no such field; the fields are " + strings.Join(names, ", ")
		case v.isHidden(name):
			v.errs[key+name] = "is not available to AI apps"
		case f.node.Type == "password":
			v.errs[key+name] = "passwords and secrets are never set by AI apps; a person enters them in the panel"
		case f.node.Disabled:
			v.errs[key+name] = "cannot be changed"
		case (f.node.Type == "file" || f.node.Type == "image") && !f.node.AllowURL && !isEmptyValue(val) && fmt.Sprint(val) != fmt.Sprint(state[name]):
			v.errs[key+name] = "files are uploaded in the panel"
		case f.node.Kind == "repeater":
			out[name] = v.rows(f.node, val, key+name)
		default:
			out[name] = val
		}
	}
	if v.creating || key != "" {
		for _, f := range fields {
			if _, ok := out[f.node.Name]; !ok && f.node.Default != nil && !f.node.Disabled {
				out[f.node.Name] = f.node.Default
			}
		}
	} else {
		// a partial update: the form rules only see what is sent
		var need func(f aiFormField)
		need = func(f aiFormField) {
			for _, c := range f.when {
				if _, ok := out[c.Field]; ok {
					continue
				}
				if cur, ok := state[c.Field]; ok {
					out[c.Field] = cur
					if dep, ok := byName[c.Field]; ok {
						need(dep)
					}
				}
			}
		}
		for name := range sent {
			if f, ok := byName[name]; ok {
				need(f)
			}
		}
	}
	get := func(k string) any { return out[k] }
	for name := range sent {
		f, ok := byName[name]
		if !ok || v.errs[key+name] != "" {
			continue
		}
		for _, c := range f.when {
			if !c.Matches(get) {
				v.errs[key+name] = "only applies when " + c.Field + " is " + strings.Join(c.Values, " or ") + "; send " + c.Field + " too"
				break
			}
		}
	}
	return out
}

func (v *aiValues) rows(n forms.Node, val any, key string) any {
	list, ok := val.([]any)
	if !ok {
		if val == nil {
			return []any{}
		}
		v.errs[key] = "must be a list of rows"
		return val
	}
	out := make([]any, len(list))
	for i, e := range list {
		k := fmt.Sprintf("%s.%d", key, i)
		row, ok := e.(map[string]any)
		if !ok {
			v.errs[k] = "must be an object"
			continue
		}
		nodes := aiRowNodes(n, row)
		if nodes == nil {
			var types []string
			for _, b := range n.Blocks {
				types = append(types, b.Name)
			}
			v.errs[k+".type"] = "must be one of " + strings.Join(types, ", ")
			continue
		}
		sub := aiValues{hidden: v.hidden, prefix: v.prefix + n.Name + ".", creating: v.creating, errs: v.errs}
		out[i] = sub.level(nodes, row, nil, k+".")
	}
	return out
}

func isEmptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// plainNumbers makes numbers float64, as in a request body, so handlers
// need no other case for AI apps.
func plainNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		f, _ := x.Float64()
		return f
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = plainNumbers(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plainNumbers(e)
		}
		return out
	}
	return v
}

// aiSubmission checks values against a form. validated is false for forms
// whose handlers take the data as sent (AcceptUnvalidatedInput).
func aiSubmission(ctx *Context, comps []forms.Component, hidden []string, prefix string, values, state map[string]any, creating, validated bool) (map[string]any, error) {
	v := &aiValues{hidden: hidden, prefix: prefix, creating: creating, errs: map[string]string{}}
	withSelf(ctx)
	out := v.level(forms.Describe(ctx.GoContext(), comps), values, state, "")
	if len(v.errs) > 0 {
		return nil, &forms.ValidationError{Errors: v.errs}
	}
	if validated {
		kept, err := forms.Validate(ctx.GoContext(), comps, out, creating)
		if err != nil {
			return nil, err
		}
		for name := range values {
			if _, ok := kept[name]; !ok {
				v.errs[name] = "does not apply to this record with these values"
			}
		}
		if len(v.errs) > 0 {
			return nil, &forms.ValidationError{Errors: v.errs}
		}
	}
	return out, nil
}

// ---- describing forms ----

func aiDescribeFields(ctx *Context, comps []forms.Component, nodes []forms.Node, hidden []string, prefix string, state map[string]any, creating bool) []map[string]any {
	out := []map[string]any{}
	for _, f := range aiFormFields(nodes, "", nil, creating) {
		n := f.node
		if slices.Contains(hidden, prefix+n.Name) || n.Type == "password" || n.Type == "hidden" {
			continue
		}
		typ := n.Type
		if n.Kind == "repeater" {
			typ = "rows"
		}
		m := map[string]any{"name": n.Name, "type": typ}
		set := func(k string, v any, on bool) {
			if on {
				m[k] = v
			}
		}
		set("label", n.Label, n.Label != "")
		set("section", f.section, f.section != "")
		set("help", n.HelperText, n.HelperText != "")
		set("required", true, n.Required || (creating && n.RequiredOnCreate))
		set("read_only", true, n.Disabled)
		set("multiple", true, n.Multiple)
		set("max_length", n.MaxLength, n.MaxLength > 0)
		set("unit", strings.TrimSpace(n.Prefix+" "+n.Suffix), n.Prefix+n.Suffix != "")
		if creating {
			set("default", n.Default, n.Default != nil)
		}
		if n.Type == "file" || n.Type == "image" {
			if n.AllowURL {
				m["accepts"] = "a link (https://...)"
			} else {
				m["read_only"] = true
				m["help"] = strings.TrimSpace(n.HelperText + " Files are uploaded in the panel.")
			}
		}
		if n.Remote {
			m["options"] = "call this tool with field and search to find the values"
		} else if len(n.Options) > 0 {
			m["options"] = aiOptions(n.Options)
			set("more_options", "call this tool with field and search to find the others", len(n.Options) > aiOptionLimit)
		}
		if len(f.when) > 0 {
			var w []string
			for _, c := range f.when {
				w = append(w, c.Field+" is "+strings.Join(c.Values, " or "))
			}
			m["only_when"] = strings.Join(w, ", and ")
		}
		if n.Kind == "repeater" {
			p := prefix + n.Name + "."
			if n.Type == "builder" {
				blocks := map[string]any{}
				for _, b := range n.Blocks {
					blocks[b.Name] = aiDescribeFields(ctx, comps, b.Children, hidden, p, nil, true)
				}
				m["row_types"] = blocks
			} else {
				m["row_fields"] = aiDescribeFields(ctx, comps, n.Children, hidden, p, nil, true)
			}
			set("max_rows", n.MaxItems, n.MaxItems > 0)
		}
		if v, ok := state[n.Name]; ok {
			m["value"] = aiHideRows(n, v, hidden, prefix)
			if n.Remote && !isEmptyValue(v) {
				if sel, ok := forms.FindFieldFor(ctx.GoContext(), comps, n.Name).(*forms.SelectField); ok {
					set("value_label", sel.OptionLabel(ctx.GoContext(), formatScalar(v)), true)
				}
			}
		}
		out = append(out, m)
	}
	return out
}

// aiHideRows removes hidden and password fields from saved repeater rows.
func aiHideRows(n forms.Node, v any, hidden []string, prefix string) any {
	if n.Kind != "repeater" {
		return v
	}
	rows := rowMaps(v)
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		clean := map[string]any{}
		for _, f := range aiFormFields(aiRowNodes(n, row), "", nil, true) {
			name := f.node.Name
			if x, ok := row[name]; ok && f.node.Type != "password" && !slices.Contains(hidden, prefix+n.Name+"."+name) {
				clean[name] = aiHideRows(f.node, x, hidden, prefix+n.Name+".")
			}
		}
		out = append(out, clean)
	}
	return out
}

func aiOptions(opts []forms.Option) []map[string]string {
	if len(opts) > aiOptionLimit {
		opts = opts[:aiOptionLimit]
	}
	out := make([]map[string]string, len(opts))
	for i, o := range opts {
		out[i] = map[string]string{"value": o.Value, "label": o.Label}
	}
	return out
}

// aiFieldOptions searches the choices of one field. Hidden fields are not
// found.
func aiFieldOptions(ctx *Context, comps []forms.Component, hidden []string, prefix, field, q string) mcp.Result {
	for _, h := range hidden {
		if h = strings.TrimPrefix(h, prefix); h == field || strings.HasSuffix(h, "."+field) {
			return mcp.Error(fmt.Sprintf("field %q is not available to AI apps", field))
		}
	}
	sel, ok := forms.FindFieldFor(ctx.GoContext(), comps, field).(*forms.SelectField)
	if !ok {
		return mcp.Error(fmt.Sprintf("%q is not a field with choices", field))
	}
	withSelf(ctx)
	return mcp.JSON(map[string]any{"field": field, "options": aiOptions(sel.SearchOptions(ctx.GoContext(), q, aiOptionLimit))})
}

// ---- resource tools ----

func (r *BaseResource[T]) mcpCreatePermission() string {
	return firstNonEmpty(r.mcp.createPermission, r.slug+".create")
}

func (r *BaseResource[T]) mcpUpdatePermission() string {
	return firstNonEmpty(r.mcp.updatePermission, r.slug+".update")
}

func (r *BaseResource[T]) mcpActionPermission() string {
	return firstNonEmpty(r.mcp.actionPermission, r.mcpUpdatePermission())
}

// mcpMayChange reports whether the AI may change data with permission.
func (p *Panel) mcpMayChange(ctx *Context, permission string) bool {
	return p.AIAllowed(ctx, permission, true) && p.mcpAbility(ctx, permission)
}

func (r *BaseResource[T]) mcpMayCreate(ctx *Context) bool {
	return r.onCreate != nil && r.mcpVisible(ctx) && (r.canCreate == nil || r.canCreate(ctx))
}

func aiObject(v any) (map[string]any, bool) {
	if v == nil {
		return map[string]any{}, true
	}
	m, ok := plainNumbers(v).(map[string]any)
	return m, ok
}

const aiValuesText = "Field values by name, as described by "

func (r *BaseResource[T]) mcpWriteTools(p *Panel) []mcp.Tool {
	cfg := r.mcp
	if len(cfg.relations) > 0 && !cfg.update {
		panic("filament: MCPRelations of " + r.slug + " needs MCPUpdate")
	}
	if !cfg.create && !cfg.update && len(cfg.actions) == 0 {
		return nil
	}
	name := mcpToolName(r.slug)
	single := strings.ToLower(r.GetModelName())
	group := r.mcpGroup()
	formTool := name + "_form"
	var tools []mcp.Tool

	formProps := map[string]mcp.Schema{
		"id":     mcp.String("The record to change; leave it out for a new one"),
		"field":  mcp.String("Only list the choices of this field"),
		"search": mcp.String("Text to find choices with (needs field)"),
	}
	if len(cfg.relations) > 0 {
		formProps["relation"] = mcp.Enum("Describe the related records' form of the record id", cfg.relations...)
		formProps["related_id"] = mcp.String("The related record to change; leave it out for a new one")
	}
	if len(cfg.actions) > 0 {
		formProps["action"] = mcp.Enum("Describe the form of this action", cfg.actions...)
	}
	tools = append(tools, mcp.Tool{
		Name:  formTool,
		Title: r.GetModelName() + " fields",
		Description: "The fields to send when creating or changing a " + single + ": names, types, choices, what is required, and with id the current values. " +
			"Call it before " + name + "_create or " + name + "_update. Changes nothing.",
		Annotations: mcp.Annotations{ReadOnly: true, Idempotent: true},
		Group:       group,
		Ability:     r.mcpPermission(),
		Input:       mcp.Object(formProps),
		Allow: func(_ context.Context, c *mcp.Caller) bool {
			ctx := callerCtx(c)
			return r.mcpVisible(ctx) && ((cfg.create && p.mcpMayChange(ctx, r.mcpCreatePermission())) ||
				(cfg.update && p.mcpMayChange(ctx, r.mcpUpdatePermission())) ||
				(len(cfg.actions) > 0 && p.mcpMayChange(ctx, r.mcpActionPermission())))
		},
		Handle: func(ctx context.Context, _ *mcp.Caller, a mcp.Args) (mcp.Result, error) {
			return r.mcpForm(p, FromContext(ctx), a), nil
		},
	})
	if cfg.create {
		tools = append(tools, mcp.Tool{
			Name:        name + "_create",
			Title:       "Create " + single,
			Description: "Create a " + single + " from values (see " + formTool + "). Fields left out get their default. Returns the new record.",
			Group:       group,
			Ability:     r.mcpCreatePermission(),
			Input:       mcp.Object(map[string]mcp.Schema{"values": aiValuesSchema(formTool)}, "values"),
			Allow:       func(_ context.Context, c *mcp.Caller) bool { return r.mcpMayCreate(callerCtx(c)) },
			Summary:     func(a mcp.Args) string { return "Create " + single + aiNamed(a["values"]) },
			Handle: func(ctx context.Context, _ *mcp.Caller, a mcp.Args) (mcp.Result, error) {
				fctx := FromContext(ctx)
				values, ok := aiObject(a["values"])
				if !ok {
					return mcp.Error("values must be an object of field values"), nil
				}
				if !r.mcpMayCreate(fctx) {
					return p.aiError(ErrForbidden), nil
				}
				data, err := aiSubmission(fctx, r.formComponents(), cfg.hidden, "", values, nil, true, !r.acceptUnvalidated)
				if err == nil {
					err = r.InvokeCreate(fctx, data)
				}
				if err != nil {
					return p.aiError(err), nil
				}
				return r.mcpSaved(fctx, CreatedID(fctx)), nil
			},
		})
	}
	if cfg.update {
		tools = append(tools, mcp.Tool{
			Name:        name + "_update",
			Title:       "Change " + single,
			Description: "Change a " + single + ": only the fields in values are changed (see " + formTool + "). Returns the record.",
			Annotations: mcp.Annotations{Idempotent: true},
			Group:       group,
			Ability:     r.mcpUpdatePermission(),
			Input: mcp.Object(map[string]mcp.Schema{
				"id": mcp.String("The record's id"), "values": aiValuesSchema(formTool)}, "id", "values"),
			Allow:   func(_ context.Context, c *mcp.Caller) bool { return r.onUpdate != nil && r.mcpVisible(callerCtx(c)) },
			Summary: func(a mcp.Args) string { return "Change " + single + " " + a.String("id") },
			Handle: func(ctx context.Context, _ *mcp.Caller, a mcp.Args) (mcp.Result, error) {
				fctx := FromContext(ctx)
				id := a.String("id")
				values, ok := aiObject(a["values"])
				if !ok || len(values) == 0 {
					return mcp.Error("values must be an object with at least one field"), nil
				}
				rec, ab, err := r.RecordAbilities(fctx, id)
				if err != nil {
					return mcp.Error(fmt.Sprintf("%s %s not found", single, id)), nil
				}
				if !ab["update"] {
					return p.aiError(ErrForbidden), nil
				}
				data, err := aiSubmission(fctx, r.formComponents(), cfg.hidden, "", values, aiState(rec), false, !r.acceptUnvalidated)
				if err == nil {
					err = r.InvokeUpdate(fctx, id, data)
				}
				if err != nil {
					return p.aiError(err), nil
				}
				return r.mcpSaved(fctx, id), nil
			},
		})
	}
	if len(cfg.relations) > 0 {
		tools = append(tools, r.mcpRelatedTools(p, name, single, group)...)
	}
	if len(cfg.actions) > 0 {
		tools = append(tools, mcp.Tool{
			Name:        name + "_action",
			Title:       r.GetModelName() + " actions",
			Description: "Run an action on a " + single + " (or on the list, for actions without a record): " + strings.Join(cfg.actions, ", ") + ". See " + formTool + " with action for its fields.",
			Group:       group,
			Ability:     r.mcpActionPermission(),
			Input: mcp.Object(map[string]mcp.Schema{
				"action": mcp.Enum("The action", cfg.actions...),
				"id":     mcp.String("The record's id; leave it out for an action of the list"),
				"values": aiValuesSchema(formTool),
			}, "action"),
			Allow: func(_ context.Context, c *mcp.Caller) bool { return r.mcpVisible(callerCtx(c)) },
			Summary: func(a mcp.Args) string {
				return strings.TrimSpace("Run " + a.String("action") + " on " + single + " " + a.String("id"))
			},
			Handle: func(ctx context.Context, _ *mcp.Caller, a mcp.Args) (mcp.Result, error) {
				fctx := FromContext(ctx)
				action, id := a.String("action"), a.String("id")
				if !slices.Contains(cfg.actions, action) {
					return mcp.Error(fmt.Sprintf("unknown action %q", action), "actions: "+strings.Join(cfg.actions, ", ")), nil
				}
				values, ok := aiObject(a["values"])
				if !ok {
					return mcp.Error("values must be an object of field values"), nil
				}
				_, act, err := r.findForAction(fctx, id, action)
				if err == nil {
					if comps := act.FormComponents(); comps != nil || len(values) > 0 {
						values, err = aiSubmission(fctx, comps, cfg.hidden, action+".", values, nil, true, true)
					}
				}
				var msg string
				if err == nil {
					msg, err = r.InvokeAction(fctx, id, action, values)
				}
				if err != nil {
					return p.aiError(err), nil
				}
				return mcp.JSON(map[string]any{"done": true, "message": msg}), nil
			},
		})
	}
	return tools
}

func aiValuesSchema(formTool string) mcp.Schema {
	return mcp.Schema{"type": "object", "description": aiValuesText + formTool, "additionalProperties": true}
}

// aiNamed is ` "Watalappam"` for values with a name, for summaries.
func aiNamed(v any) string {
	m, _ := v.(map[string]any)
	for _, k := range []string{"name", "title", "code", "label"} {
		if s, ok := m[k].(string); ok && s != "" {
			if r := []rune(s); len(r) > 80 {
				s = string(r[:80]) + "…"
			}
			return " " + strconv.Quote(s)
		}
	}
	return ""
}

func aiState(rec any) map[string]any { return recordToMap(rec) }

// mcpSaved answers a create or update with the record as <slug>_get shows it.
func (r *BaseResource[T]) mcpSaved(ctx *Context, id string) mcp.Result {
	out := map[string]any{"saved": true}
	if id == "" {
		return mcp.JSON(out)
	}
	out["id"] = id
	if rec, err := r.InvokeFind(ctx, id); err == nil {
		if t, ok := rec.(T); ok {
			out["record"] = r.mcpRow(ctx, t, r.mcpGetFields(ctx))
		}
	}
	return mcp.JSON(out)
}

// mcpForm answers <slug>_form.
func (r *BaseResource[T]) mcpForm(p *Panel, ctx *Context, a mcp.Args) mcp.Result {
	cfg := r.mcp
	id, field := a.String("id"), a.String("field")
	single := strings.ToLower(r.GetModelName())
	withSelf(ctx)

	if action := a.String("action"); action != "" {
		if !slices.Contains(cfg.actions, action) || !p.mcpMayChange(ctx, r.mcpActionPermission()) {
			return mcp.Error(fmt.Sprintf("unknown action %q", action), "actions: "+strings.Join(cfg.actions, ", "))
		}
		_, act, err := r.findForAction(ctx, id, action)
		if err != nil {
			return mcp.Error(err.Error())
		}
		comps := act.FormComponents()
		if field != "" {
			return aiFieldOptions(ctx, comps, cfg.hidden, action+".", field, a.String("search"))
		}
		return mcp.JSON(map[string]any{"action": action, "about": act.GetModalDescription(),
			"fields": aiDescribeFields(ctx, comps, forms.Describe(ctx.GoContext(), comps), cfg.hidden, action+".", nil, true)})
	}

	if rel := a.String("relation"); rel != "" {
		mgr, err := r.mcpRelation(p, ctx, rel, id, true)
		if err != nil {
			return mcp.Error(err.Error())
		}
		childID := a.String("related_id")
		comps := mgr.formComponents()
		if field != "" {
			return aiFieldOptions(ctx, comps, cfg.hidden, rel+".", field, a.String("search"))
		}
		var state map[string]any
		if childID != "" {
			rec, err := mgr.HandleFind(ctx, id, childID)
			if err != nil {
				return mcp.Error(fmt.Sprintf("%s %s not found", rel, childID))
			}
			state = aiState(rec)
		}
		return mcp.JSON(map[string]any{"relation": rel,
			"fields": aiDescribeFields(ctx, comps, forms.Describe(ctx.GoContext(), comps), cfg.hidden, rel+".", state, childID == "")})
	}

	comps := r.formComponents()
	var state map[string]any
	if id != "" {
		rec, ab, err := r.RecordAbilities(ctx, id)
		if err != nil {
			return mcp.Error(fmt.Sprintf("%s %s not found", single, id))
		}
		if !cfg.update || !ab["update"] || !p.mcpMayChange(ctx, r.mcpUpdatePermission()) {
			return mcp.Error("this " + single + " cannot be changed by this user's AI apps")
		}
		state = aiState(rec)
	} else if field == "" && (!cfg.create || !r.mcpMayCreate(ctx) || !p.mcpMayChange(ctx, r.mcpCreatePermission())) {
		return mcp.Error("new " + strings.ToLower(r.GetPluralModelName()) + " cannot be created here; pass id for the fields of an existing one")
	}
	if field != "" {
		return aiFieldOptions(ctx, comps, cfg.hidden, "", field, a.String("search"))
	}
	return mcp.JSON(map[string]any{
		"fields": aiDescribeFields(ctx, comps, forms.Describe(ctx.GoContext(), comps), cfg.hidden, "", state, id == ""),
	})
}

// ---- related records ----

// aiRelation is a relation manager AI apps can work with (every
// BaseRelationManager).
type aiRelation interface {
	RelationManager
	HandleFind(ctx *Context, parentID, childID string) (any, error)
	formComponents() []forms.Component
	unvalidated() bool
	mcpRows(ctx *Context, records any, hidden []string) []map[string]any
}

func (rm *BaseRelationManager[T]) unvalidated() bool { return rm.acceptUnvalidated }

// mcpRows are related records as their table shows them.
func (rm *BaseRelationManager[T]) mcpRows(ctx *Context, records any, hidden []string) []map[string]any {
	list, _ := records.([]T)
	out := make([]map[string]any, 0, len(list))
	tbl := limitRelationTable(ctx, rm.GetTable())
	if tbl == nil {
		return out
	}
	tbl.WithContext(ctx.GoContext())
	for _, rec := range list {
		row := map[string]any{"id": rm.extractID(rec)}
		ctxVals := tbl.ContextColumnValues(ctx.GoContext(), rec)
		for _, c := range tbl.GetColumnDTOs() {
			if slices.Contains(hidden, rm.relationship+"."+c.Name) {
				continue
			}
			if v, ok := ctxVals[c.Name]; ok {
				row[c.Name] = v
			} else {
				row[c.Name] = tbl.ExtractFieldValue(rec, c.Name)
			}
		}
		out = append(out, row)
	}
	return out
}

// mcpRelation is the named relation of the record parentID, checked as the
// panel checks its tab.
func (r *BaseResource[T]) mcpRelation(p *Panel, ctx *Context, name, parentID string, write bool) (aiRelation, error) {
	if !slices.Contains(r.mcp.relations, name) {
		return nil, fmt.Errorf("unknown relation %q; relations: %s", name, strings.Join(r.mcp.relations, ", "))
	}
	if parentID == "" {
		return nil, errors.New("id (the record the related records belong to) is required")
	}
	for _, rel := range r.GetRelations() {
		if rel.Relationship() != name {
			continue
		}
		mgr, ok := rel.(aiRelation)
		if !ok {
			break
		}
		if err := p.authorizeRelationTab(ctx, r, rel, parentID, write); err != nil {
			if errors.Is(err, ErrForbidden) {
				return nil, errors.New("this user may not do that with this record")
			}
			return nil, fmt.Errorf("%s %s not found", strings.ToLower(r.GetModelName()), parentID)
		}
		withSelf(ctx)
		withRelationParent(ctx, parentID)
		return mgr, nil
	}
	return nil, fmt.Errorf("relation %q is not available here", name)
}

func (r *BaseResource[T]) mcpRelatedTools(p *Panel, name, single, group string) []mcp.Tool {
	cfg := r.mcp
	formTool := name + "_form"
	relation := mcp.Enum("Which related records", cfg.relations...)
	allow := func(_ context.Context, c *mcp.Caller) bool { return r.mcpVisible(callerCtx(c)) }
	return []mcp.Tool{{
		Name:        name + "_related_list",
		Title:       "Related records of a " + single,
		Description: "List the related records (" + strings.Join(cfg.relations, ", ") + ") of a " + single + ". Returns {items, next_cursor, total}. Changes nothing.",
		Annotations: mcp.Annotations{ReadOnly: true, Idempotent: true},
		Group:       group,
		Ability:     r.mcpPermission(),
		Input: mcp.Object(map[string]mcp.Schema{
			"id": mcp.String("The " + single + "'s id"), "relation": relation,
			"search": mcp.String("Text to search for"), "cursor": mcp.String("next_cursor from the previous page"),
		}, "id", "relation"),
		Allow: allow,
		Handle: func(ctx context.Context, _ *mcp.Caller, a mcp.Args) (mcp.Result, error) {
			fctx := FromContext(ctx)
			id := a.String("id")
			mgr, err := r.mcpRelation(p, fctx, a.String("relation"), id, false)
			if err != nil {
				return mcp.Error(err.Error()), nil
			}
			page := 1
			if cur := a.String("cursor"); cur != "" {
				if page, err = strconv.Atoi(cur); err != nil || page < 1 {
					return mcp.Error("invalid cursor; use next_cursor from the previous result"), nil
				}
			}
			const per = 50
			recs, total, err := mgr.HandleList(fctx, id, a.String("search"), "", "asc", page, per)
			if err != nil {
				return mcp.Result{}, err
			}
			next := ""
			if page*per < total {
				next = strconv.Itoa(page + 1)
			}
			return mcp.JSON(map[string]any{"items": mgr.mcpRows(fctx, recs, cfg.hidden), "next_cursor": next, "total": total}), nil
		},
	}, {
		Name:  name + "_related_save",
		Title: "Add or change a related record of a " + single,
		Description: "Add a related record (" + strings.Join(cfg.relations, ", ") + ") to a " + single + ", or with related_id change one: then only the fields in values are changed. " +
			"See " + formTool + " with relation for the fields.",
		Group:   group,
		Ability: r.mcpUpdatePermission(),
		Input: mcp.Object(map[string]mcp.Schema{
			"id": mcp.String("The " + single + "'s id"), "relation": relation,
			"related_id": mcp.String("The related record to change; leave it out to add one"),
			"values":     aiValuesSchema(formTool),
		}, "id", "relation", "values"),
		Allow: allow,
		Summary: func(a mcp.Args) string {
			verb := "Add to "
			if a.String("related_id") != "" {
				verb = "Change " + a.String("related_id") + " in "
			}
			return verb + a.String("relation") + " of " + single + " " + a.String("id") + aiNamed(a["values"])
		},
		Handle: func(ctx context.Context, _ *mcp.Caller, a mcp.Args) (mcp.Result, error) {
			fctx := FromContext(ctx)
			id, rel, childID := a.String("id"), a.String("relation"), a.String("related_id")
			values, ok := aiObject(a["values"])
			if !ok || len(values) == 0 {
				return mcp.Error("values must be an object with at least one field"), nil
			}
			mgr, err := r.mcpRelation(p, fctx, rel, id, true)
			if err != nil {
				return mcp.Error(err.Error()), nil
			}
			var state map[string]any
			if childID != "" {
				rec, err := mgr.HandleFind(fctx, id, childID)
				if err != nil {
					return mcp.Error(fmt.Sprintf("%s %s not found", rel, childID)), nil
				}
				state = aiState(rec)
			}
			data, err := aiSubmission(fctx, mgr.formComponents(), cfg.hidden, rel+".", values, state, childID == "", !mgr.unvalidated())
			if err != nil {
				return p.aiError(err), nil
			}
			if childID == "" {
				err = mgr.HandleCreate(fctx, id, data)
				childID = CreatedID(fctx)
			} else {
				err = mgr.HandleUpdate(fctx, id, childID, data)
			}
			if err != nil {
				return p.aiError(err), nil
			}
			out := map[string]any{"saved": true}
			if childID != "" {
				out["related_id"] = childID
			} else {
				out["note"] = "call " + name + "_related_list for its id"
			}
			return mcp.JSON(out), nil
		},
	}}
}

// ---- workspace settings ----

// mcpSettingsTools are settings_get and settings_update for the tenant
// settings page (MCPOptions.SettingsPermission).
func (p *Panel) mcpSettingsTools() []mcp.Tool {
	perm := p.mcp.o.SettingsPermission
	group := orDefault(p.tenantSettings.Group, "Settings")
	scope := func() featureScope { return featureScope{mgr: p.featureMgr, hide: p.tenantSettings.Hide} }
	allow := func(_ context.Context, c *mcp.Caller) bool {
		ctx := callerCtx(c)
		return ctx != nil && ctx.Tenant() != "" && p.canManageTenantSettings(ctx)
	}
	return []mcp.Tool{{
		Name:        "settings_get",
		Title:       "Workspace settings",
		Description: "The workspace's settings: key, value, type and choices. Changes nothing.",
		Annotations: mcp.Annotations{ReadOnly: true, Idempotent: true},
		Group:       group, Ability: perm, Allow: allow,
		Input: mcp.Object(map[string]mcp.Schema{"search": mcp.String("Only settings whose key, name or group contains this")}),
		Handle: func(ctx context.Context, _ *mcp.Caller, a mcp.Args) (mcp.Result, error) {
			list, err := scope().list(FromContext(ctx).GoContext())
			if err != nil {
				return mcp.Result{}, err
			}
			q := strings.ToLower(a.String("search"))
			items := []map[string]any{}
			for _, s := range list {
				if aiSetting(s.Key) || (q != "" && !strings.Contains(strings.ToLower(s.Key+" "+s.Label+" "+s.Group), q)) {
					continue
				}
				m := map[string]any{"key": s.Key, "name": s.Label, "value": s.Value, "type": s.Type}
				if s.Group != "" {
					m["group"] = s.Group
				}
				if s.Description != "" {
					m["help"] = s.Description
				}
				if len(s.Options) > 0 {
					m["options"] = s.Options
				}
				if s.Min != nil {
					m["min"] = *s.Min
				}
				if s.Max != nil {
					m["max"] = *s.Max
				}
				items = append(items, m)
			}
			return mcp.JSON(map[string]any{"items": items, "total": len(items)}), nil
		},
	}, {
		Name:        "settings_update",
		Title:       "Change workspace settings",
		Description: "Change workspace settings by key (see settings_get). What AI apps may do is not among them: a person changes that in the panel.",
		Annotations: mcp.Annotations{Idempotent: true},
		Group:       group, Ability: perm, Allow: allow,
		Input: mcp.Object(map[string]mcp.Schema{"values": {"type": "object", "description": "New values by setting key", "additionalProperties": true}}, "values"),
		Summary: func(a mcp.Args) string {
			m, _ := a["values"].(map[string]any)
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return "Change settings " + strings.Join(keys, ", ")
		},
		Handle: func(ctx context.Context, _ *mcp.Caller, a mcp.Args) (mcp.Result, error) {
			fctx := FromContext(ctx)
			values, ok := aiObject(a["values"])
			if !ok || len(values) == 0 {
				return mcp.Error("values must be an object with at least one setting"), nil
			}
			for k := range values {
				if aiSetting(k) {
					return mcp.Error(fmt.Sprintf("Nothing was saved: %q decides what AI apps may do, so only a person can change it in the panel.", k)), nil
				}
			}
			s := scope()
			errs, err := s.save(fctx.GoContext(), values)
			if err != nil {
				return p.aiError(err), nil
			}
			now, err := s.list(fctx.GoContext())
			if err != nil {
				return mcp.Result{}, err
			}
			current := map[string]any{}
			for _, r := range now {
				if _, sent := values[r.Key]; sent {
					current[r.Key] = r.Value
				}
			}
			if len(errs) > 0 {
				keys := make([]string, 0, len(errs))
				for k, m := range errs {
					keys = append(keys, k+": "+m)
				}
				sort.Strings(keys)
				if len(errs) < len(values) {
					keys = append(keys, "the other settings were saved")
				}
				return mcp.Error("Some settings were not saved:", keys...), nil
			}
			return mcp.JSON(map[string]any{"saved": true, "values": current}), nil
		},
	}}
}

// tellFailures calls MCPOptions.ChangeFailed when a tool that changes data
// returns an error.
func (p *Panel) tellFailures(tools []mcp.Tool) []mcp.Tool {
	if p.mcp == nil || p.mcp.o.ChangeFailed == nil {
		return tools
	}
	for i := range tools {
		if tools[i].Annotations.ReadOnly || tools[i].Handle == nil {
			continue
		}
		handle := tools[i].Handle
		tools[i].Handle = func(ctx context.Context, c *mcp.Caller, a mcp.Args) (mcp.Result, error) {
			failed := true // also when it panics
			defer func() {
				if failed {
					p.mcp.o.ChangeFailed(FromContext(ctx))
				}
			}()
			res, err := handle(ctx, c, a)
			failed = err != nil || res.IsError
			return res, err
		}
	}
	return tools
}

// aiSetting reports a setting that decides what AI apps may do
// ("ai.<panel>.<area>"): never shown to them or changed by them.
func aiSetting(key string) bool { return strings.HasPrefix(key, "ai.") }
