package filament

import "strings"

// RelationAction is a button in the header of a relation manager's tab
// (beside "Add"). It runs on the parent record, not on a related row, e.g.
// "Generate barcodes" on a product's Barcodes tab. The client asks for
// confirmation when RequiresConfirmation is set, posts to
// .../relations/{relation}/actions/{name} and reloads the tab.
type RelationAction struct {
	name        string
	label       string
	icon        string
	color       string
	confirm     bool
	heading     string
	description string
	success     string
	authorize   func(ctx *Context, parentID string) bool
	handler     func(ctx *Context, parentID string) (string, error)
}

// NewRelationAction creates a relation header action.
func NewRelationAction(name string) *RelationAction {
	return &RelationAction{name: name}
}

// Label sets the button text (defaults to the humanized name).
func (a *RelationAction) Label(s string) *RelationAction { a.label = s; return a }

// Icon sets the button icon.
func (a *RelationAction) Icon(s string) *RelationAction { a.icon = s; return a }

// Color sets the button colour (primary, danger, warning...).
func (a *RelationAction) Color(s string) *RelationAction { a.color = s; return a }

// RequiresConfirmation asks the user before the action runs.
func (a *RelationAction) RequiresConfirmation(req ...bool) *RelationAction {
	a.confirm = len(req) == 0 || req[0]
	return a
}

// ModalHeading sets the confirmation dialog's title.
func (a *RelationAction) ModalHeading(s string) *RelationAction { a.heading = s; return a }

// ModalDescription sets the confirmation dialog's text.
func (a *RelationAction) ModalDescription(s string) *RelationAction { a.description = s; return a }

// SuccessMessage is shown after the action ran when the handler returns no
// message of its own.
func (a *RelationAction) SuccessMessage(s string) *RelationAction { a.success = s; return a }

// Authorize hides the action (and refuses to run it) when fn returns false.
// Without it the action follows the parent's edit permission only.
func (a *RelationAction) Authorize(fn func(ctx *Context, parentID string) bool) *RelationAction {
	a.authorize = fn
	return a
}

// Handle sets what the action does. The returned message, when not empty,
// is shown to the user instead of SuccessMessage.
func (a *RelationAction) Handle(fn func(ctx *Context, parentID string) (string, error)) *RelationAction {
	a.handler = fn
	return a
}

// GetName returns the action's name.
func (a *RelationAction) GetName() string { return a.name }

func (a *RelationAction) allowed(ctx *Context, parentID string) bool {
	return a.handler != nil && (a.authorize == nil || a.authorize(ctx, parentID))
}

// text is the button's label.
func (a *RelationAction) text() string {
	if a.label == "" {
		return humanizeField(strings.ReplaceAll(a.name, "-", "_"))
	}
	return a.label
}

func (a *RelationAction) describe() map[string]any {
	out := map[string]any{"name": a.name, "label": a.text()}
	if a.icon != "" {
		out["icon"] = a.icon
	}
	if a.color != "" {
		out["color"] = a.color
	}
	if a.confirm {
		out["requires_confirmation"] = true
	}
	if a.heading != "" {
		out["modal_heading"] = a.heading
	}
	if a.description != "" {
		out["modal_description"] = a.description
	}
	return out
}

// HeaderActions sets the relation tab's header actions.
func (rm *BaseRelationManager[T]) HeaderActions(actions ...*RelationAction) *BaseRelationManager[T] {
	rm.headerActions = actions
	return rm
}

// HeaderActionsFor describes the header actions the user may run on the
// parent record.
func (rm *BaseRelationManager[T]) HeaderActionsFor(ctx *Context, parentID string) []map[string]any {
	out := []map[string]any{}
	if ctx != nil {
		withSelf(ctx)
		withRelationParent(ctx, parentID)
	}
	for _, a := range rm.headerActions {
		if a.allowed(ctx, parentID) {
			out = append(out, a.describe())
		}
	}
	return out
}

// InvokeHeaderAction runs a header action on the parent record and returns
// the message to show.
func (rm *BaseRelationManager[T]) InvokeHeaderAction(ctx *Context, parentID, name string) (string, error) {
	withSelf(ctx)
	withRelationParent(ctx, parentID)
	for _, a := range rm.headerActions {
		if a.name != name {
			continue
		}
		if !a.allowed(ctx, parentID) {
			return "", ErrActionUnavailable
		}
		msg, err := a.handler(ctx, parentID)
		if err != nil {
			return "", err
		}
		if msg == "" {
			msg = a.success
		}
		if msg == "" {
			msg = a.describe()["label"].(string) + " done"
		}
		return msg, nil
	}
	return "", ErrActionUnavailable
}

// relationHeaderActions is implemented by relation managers with header
// actions (BaseRelationManager).
type relationHeaderActions interface {
	HeaderActionsFor(ctx *Context, parentID string) []map[string]any
	InvokeHeaderAction(ctx *Context, parentID, name string) (string, error)
}

var _ relationHeaderActions = (*BaseRelationManager[any])(nil)

// relationRowActions is implemented by relation managers with per-row actions
// (BaseRelationManager).
type relationRowActions interface {
	DescribeRowActionForm(ctx *Context, parentID, childID, name string) (map[string]any, error)
	InvokeRowAction(ctx *Context, parentID, childID, name string, data map[string]any) (string, error)
}

var _ relationRowActions = (*BaseRelationManager[any])(nil)
