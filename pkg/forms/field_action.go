package forms

import (
	"context"
	"errors"
	"fmt"
)

// FieldAction is a button under a form field that runs on the server with
// what the user has typed so far, saved or not. It answers with values to
// fill into the form, texts to copy, or a message. It saves nothing: the
// user still presses Save. Examples: write a description from the other
// fields, look an address up, build a text to paste elsewhere.
//
// The Flutter admin draws it on fields of a resource's create and edit form
// (not inside repeaters, relation forms or action forms). The HTML engine
// does not draw it.
type FieldAction struct {
	// Name identifies the action on its field.
	Name  string
	Label string
	// Icon is an icon name such as "sparkles". Optional.
	Icon string
	// Tooltip explains the button. Optional.
	Tooltip string
	// Feature shows the action only for requests where it returns true, as
	// RequiresFeature does for fields. Optional.
	Feature func(ctx context.Context) bool
	// Confirm asks the user first, with the text it returns, such as what the
	// action costs ("": don't ask). It is read when the form opens. Optional.
	Confirm func(ctx context.Context) string
	// Lock draws the button grey while it returns something, such as for a
	// feature the account has to ask for, and keeps Run from running. Optional.
	Lock func(ctx context.Context) *ActionLock
	// Run does the work. ctx carries the panel request
	// (filament.FromContext). An error's text is shown to the user; give it
	// a StatusCode() int method to choose the status (400 otherwise).
	Run func(ctx context.Context, in FieldActionInput) (FieldActionResult, error)
}

// ActionLock is a button that is there but can't be used yet. The user sees
// Hint when pointing at it. Pressing it opens Help, with Button when there is
// something the user can do about it.
type ActionLock struct {
	Hint   string `json:"hint"`
	Help   string `json:"help,omitempty"`
	Button string `json:"button,omitempty"`
	// Run is what Button does, such as asking for access. It returns what to
	// tell the user.
	Run func(ctx context.Context) (string, error) `json:"-"`
}

// ErrLocked is the answer to a button that is locked.
type ErrLocked struct{ Lock *ActionLock }

func (e *ErrLocked) Error() string {
	if e.Lock.Help != "" {
		return e.Lock.Help
	}
	return e.Lock.Hint
}

// StatusCode is 403.
func (e *ErrLocked) StatusCode() int { return 403 }

// FieldActionInput is what the form holds when the button is pressed.
type FieldActionInput struct {
	// Field is the name of the field the button is on.
	Field string
	// RecordID is empty on a create form.
	RecordID string
	// Unlock is true when the user pressed the button of the lock.
	Unlock bool
	// State holds the form's current values. They come straight from the
	// client and are NOT validated.
	State map[string]any
}

// Text returns a value of State as text ("" when it is missing).
func (in FieldActionInput) Text(field string) string {
	switch v := in.State[field].(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return scalarString(v)
	default:
		return fmt.Sprint(v)
	}
}

// FieldActionResult tells the client what to do.
type FieldActionResult struct {
	// Set fills form fields, by name. The user can undo it and must save it.
	Set map[string]any `json:"set,omitempty"`
	// Files puts a file into file fields of the form, by name, as if the user
	// had chosen it: the field's rules apply, and it is kept for good when the
	// form is saved. A field in a repeater can't have one.
	Files map[string]ActionFile `json:"-"`
	// Message is shown briefly.
	Message string `json:"message,omitempty"`
	// Copy opens a dialog of texts to copy.
	Copy *CopyTexts `json:"copy,omitempty"`
	// Lock is the button's lock after ActionLock.Run. RunFieldAction sets it.
	Lock *ActionLock `json:"lock,omitempty"`
}

// ActionFile is a file made by an action.
type ActionFile struct {
	Name string // with its extension
	Data []byte
}

// CopyTexts is a dialog with one or more texts to choose from and copy.
type CopyTexts struct {
	Title string `json:"title"`
	// Help says what to do with the text. Optional.
	Help  string     `json:"help,omitempty"`
	Texts []CopyText `json:"texts"`
}

// CopyText is one text of CopyTexts.
type CopyText struct {
	Label string `json:"label"`
	// Description tells the choices apart. Optional.
	Description string `json:"description,omitempty"`
	// Image is the URL of a picture of the choice, with its host. The choices
	// are picture cards when any of them has one. Square pictures fit best.
	Image string `json:"image,omitempty"`
	Text  string `json:"text"`
}

// FieldActionNode describes a FieldAction to clients.
type FieldActionNode struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Icon    string `json:"icon,omitempty"`
	Tooltip string `json:"tooltip,omitempty"`
	Confirm string `json:"confirm,omitempty"`
	// Lock is set while the button can't be used.
	Lock *ActionLock `json:"lock,omitempty"`
}

// ErrNoFieldAction is returned for an action that does not exist or that
// this request may not use.
var ErrNoFieldAction = errors.New("this action is not available")

// Actions adds buttons under the field.
func (f *BaseField) Actions(actions ...FieldAction) *BaseField {
	f.actions = append(f.actions, actions...)
	return f
}

// Actions adds buttons under the text input.
func (f *TextInputField) Actions(actions ...FieldAction) *TextInputField {
	f.BaseField.Actions(actions...)
	return f
}

// Actions adds buttons under the textarea.
func (f *TextareaField) Actions(actions ...FieldAction) *TextareaField {
	f.BaseField.Actions(actions...)
	return f
}

// Actions adds buttons under the file field.
func (f *FileUploadField) Actions(actions ...FieldAction) *FileUploadField {
	f.BaseField.Actions(actions...)
	return f
}

// Actions adds buttons under the rich text editor.
func (f *RichEditorField) Actions(actions ...FieldAction) *RichEditorField {
	f.BaseField.Actions(actions...)
	return f
}

// Actions adds buttons under the markdown editor.
func (f *MarkdownEditorField) Actions(actions ...FieldAction) *MarkdownEditorField {
	f.BaseField.Actions(actions...)
	return f
}

func (a FieldAction) allows(ctx context.Context) bool {
	return a.Run != nil && (a.Feature == nil || (ctx != nil && a.Feature(ctx)))
}

func (a FieldAction) lock(ctx context.Context) *ActionLock {
	if a.Lock == nil {
		return nil
	}
	return a.Lock(ctx)
}

func describeActions(ctx context.Context, f *BaseField) []FieldActionNode {
	var out []FieldActionNode
	for _, a := range f.actions {
		if a.allows(ctx) {
			n := FieldActionNode{Name: a.Name, Label: a.Label, Icon: a.Icon, Tooltip: a.Tooltip}
			if n.Lock = a.lock(ctx); n.Lock == nil && a.Confirm != nil {
				n.Confirm = a.Confirm(ctx)
			}
			out = append(out, n)
		}
	}
	return out
}

// RunFieldAction runs the action called name of field c.
func RunFieldAction(ctx context.Context, c Component, name string, in FieldActionInput) (FieldActionResult, error) {
	bf, ok := c.(basicField)
	if !ok || bf.basic().disabled {
		return FieldActionResult{}, ErrNoFieldAction
	}
	for _, a := range bf.basic().actions {
		if a.Name == name && a.allows(ctx) {
			in.Field = c.GetName()
			if in.State == nil {
				in.State = map[string]any{}
			}
			lock := a.lock(ctx)
			switch {
			case in.Unlock && lock == nil:
				// unlocked since the form was opened: do nothing unasked for
				return FieldActionResult{Message: "You can use this now. Open the form again."}, nil
			case in.Unlock && lock.Run != nil:
				said, err := lock.Run(ctx)
				return FieldActionResult{Message: said, Lock: a.lock(ctx)}, err
			case lock != nil:
				return FieldActionResult{}, &ErrLocked{lock}
			}
			return a.Run(ctx, in)
		}
	}
	return FieldActionResult{}, ErrNoFieldAction
}
