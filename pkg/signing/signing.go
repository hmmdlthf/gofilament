// Package signing are the parts a panel needs for documents that people sign,
// such as agreements: choosing how a document may be signed, changing its text
// with AI, and opening the page where it is read, printed and signed
// (golaravel's pkg/signing).
//
// For a box to sign in inside a form, see forms.Signature.
package signing

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/ai/revise"
	"github.com/hmmdlthf/golaravel/pkg/signing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
)

// RuleField is a choice of how a document may be signed (signing.Rule).
func RuleField(name string) *forms.SelectField {
	opts := make([]forms.Option, 0, 4)
	for _, r := range signing.Rules() {
		opts = append(opts, forms.Option{Value: string(r), Label: r.Label()})
	}
	f := forms.Select(name).Label("How to sign").OptionList(opts...).Default(string(signing.Choice))
	f.BaseField.HelperText("On paper: they print the document, sign it by hand and send photos or a scan.")
	return f
}

// Rule reads a RuleField's value; unknown ones are Choice.
func Rule(v any) signing.Rule {
	s, _ := v.(string)
	if r := signing.Rule(s); r != "" && r.Valid() {
		return r
	}
	return signing.Choice
}

// SignFields ask a signed-in user for their signature in an action's form,
// such as a countersignature: full name, position and a box to draw in. Read
// them with Signed.
func SignFields() []forms.Component {
	drawing := forms.Signature("drawing").Label("Your signature")
	drawing.HelperText("Leave it empty to sign with your typed name.")
	return []forms.Component{
		forms.TextInput("name").Label("Your full name").Required().DefaultUsing(func(ctx context.Context) any { return personName(ctx) }),
		forms.TextInput("role").Label("Your position").Placeholder("Director"),
		drawing,
	}
}

// personName is the signed-in user's own name, or "".
func personName(ctx context.Context) string {
	if fc := filament.FromContext(ctx); fc != nil && fc.User() != nil {
		if u, ok := fc.User().(interface{ GetName() string }); ok && !strings.Contains(u.GetName(), "@") {
			return u.GetName()
		}
	}
	return ""
}

// Signed is the signature given with SignFields: drawn, or typed when the
// box was left empty. Its DocHash and At are for the app to fill in.
func Signed(ctx context.Context, data map[string]any) (*signing.Signature, error) {
	text := func(key string) string { s, _ := data[key].(string); return strings.TrimSpace(s) }
	s := &signing.Signature{Way: signing.Typed, Name: text("name"), Role: text("role")}
	ink, err := forms.SignatureInk(data["drawing"])
	if err != nil {
		return nil, &forms.ValidationError{Errors: map[string]string{"drawing": err.Error()}}
	}
	if ink != nil {
		s.Way, s.Image = signing.Drawn, ink
	}
	if fc := filament.FromContext(ctx); fc != nil {
		if u := fc.User(); u != nil {
			s.UserID = u.GetAuthIdentifier()
		}
		if fc.Context != nil && fc.Request != nil {
			s.IP, s.UserAgent = fc.ClientIP(), fc.Request.UserAgent()
		}
	}
	return s, nil
}

// Editor changes a document's text with AI, from a form.
type Editor struct {
	// AI makes the changes. Its errors that say what to do about them (with a
	// StatusCode() int method, or ai.ErrOverBudget) reach the user. Nil: only
	// the prompt for the user's own AI is offered.
	AI ai.Provider
	// Body and Title are the names of the form fields with the text (Markdown)
	// and its title. Default "body" and "title".
	Body, Title string
	// About says what else is true about the document. Optional.
	About func(ctx context.Context, in forms.FieldActionInput) string
	// Marks are the {{names}} the text may use.
	Marks []string
	// Confirm asks before the AI is used, such as with its price. Optional.
	Confirm func(ctx context.Context) string
	// Feature offers the AI only where it returns true. Optional.
	Feature func(ctx context.Context) bool
}

// Field is where the user says what to change, with a button that lets the AI
// do it and one that copies a prompt for an AI app of their own. The changed
// text goes into the Body field: the user reads it, can undo it and has to
// save the form. The field itself needn't be saved.
func (e Editor) Field(name string) *forms.TextareaField {
	if e.Body == "" {
		e.Body = "body"
	}
	if e.Title == "" {
		e.Title = "title"
	}
	f := forms.Textarea(name).Label("Change the text with AI").Rows(3).
		Placeholder("Make the notice period 60 days, and add a part about training.")
	help := "Say in your own words what to change. The new text goes into the field above, for you to read before you save."
	if e.AI == nil {
		help = "Say in your own words what to change, and copy the prompt into an AI app of yours. Paste its answer into the field above."
	}
	f.HelperText(help)
	if e.AI != nil {
		f.Actions(forms.FieldAction{Name: "ai", Label: "Change with AI", Icon: "sparkles", Confirm: e.Confirm, Feature: e.Feature,
			Tooltip: "Changes only what you ask for. It can take a minute or two.",
			Run: func(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
				res, err := revise.Text(ctx, e.AI, e.request(ctx, in))
				if err != nil {
					return forms.FieldActionResult{}, inWords(err)
				}
				msg := res.Summary
				if len(res.Gone) > 0 {
					msg = strings.TrimSpace(msg + " Not in the text any more: {{" + strings.Join(res.Gone, "}}, {{") + "}}.")
				}
				if msg == "" {
					msg = "The text is changed. Please read it before you save."
				}
				return forms.FieldActionResult{Set: map[string]any{e.Body: res.Text}, Message: msg}, nil
			}})
	}
	return f.Actions(forms.FieldAction{Name: "prompt", Label: "Copy a prompt for your own AI", Icon: "clipboard",
		Run: func(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
			return forms.FieldActionResult{Copy: &forms.CopyTexts{Title: "Prompt for your own AI",
				Help:  "Paste it into an AI app such as Claude. Then paste the document it answers with into the text field.",
				Texts: []forms.CopyText{{Label: "Prompt", Text: revise.Prompt(e.request(ctx, in))}}}}, nil
		}})
}

func (e Editor) request(ctx context.Context, in forms.FieldActionInput) revise.Request {
	r := revise.Request{Title: in.Text(e.Title), Text: in.Text(e.Body), Ask: in.Text(in.Field), Marks: e.Marks}
	if e.About != nil {
		r.About = e.About(ctx, in)
	}
	return r
}

// Problem is what went wrong, in words for the user.
type Problem struct {
	Message string
	Status  int
	Err     error
}

func (p *Problem) Error() string   { return p.Message }
func (p *Problem) Unwrap() error   { return p.Err }
func (p *Problem) StatusCode() int { return p.Status }

func inWords(err error) error {
	var said interface {
		error
		StatusCode() int
	}
	switch {
	case errors.Is(err, revise.ErrNoAsk):
		return &Problem{"Write what to change first.", http.StatusUnprocessableEntity, err}
	case errors.Is(err, revise.ErrTooLong):
		return &Problem{"The text is too long for the AI.", http.StatusUnprocessableEntity, err}
	case errors.Is(err, revise.ErrDeclined):
		return &Problem{"The AI would not make this change. Please change the text yourself.", http.StatusUnprocessableEntity, err}
	case errors.Is(err, ai.ErrOverBudget):
		return &Problem{"The AI budget is used up.", http.StatusPaymentRequired, err}
	case errors.As(err, &said) && said.StatusCode() < 500:
		return said
	}
	slog.Error("signing: changing a text with AI", "error", err)
	return &Problem{"The AI could not change the text just now. Nothing was changed. Please try again.", http.StatusBadGateway, err}
}
