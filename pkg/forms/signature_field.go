package forms

import (
	"context"
	"html"
	"html/template"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/signing"
)

// SignatureComponent is the Flutter component of a Signature field. The admin
// has it built in; an app's own component of that name replaces it.
const SignatureComponent = "signature"

// Signature is a box to sign in with a finger, a pen or the mouse. It works
// in the forms of resources and of actions. Its value is the drawing as a
// data: URL of a PNG, checked on the server; read it with SignatureInk. For a
// document that is read, printed and signed, see pkg/signing.
func Signature(name string) *CustomField {
	return Custom(name, SignatureComponent).Rule(func(_ context.Context, v any) string {
		if _, err := SignatureInk(v); err != nil {
			return err.Error()
		}
		return ""
	})
}

// SignatureInk is the drawing of a Signature field's value: a small PNG of
// only the ink, on nothing. nil when nobody signed.
func SignatureInk(v any) ([]byte, error) {
	s, _ := v.(string)
	if s == "" {
		return nil, nil
	}
	return signing.Ink([]byte(s))
}

// signatureHTML shows a signature on the web, where it can't be drawn.
func signatureHTML(f *CustomField, v any) string {
	img := "Nobody signed yet."
	if s, _ := v.(string); strings.HasPrefix(s, "data:image/png;base64,") {
		img = `<img alt="Signature" style="max-height:5rem;background:#fff" src="` + template.HTMLEscapeString(s) + `">`
	}
	return `<div class="filament-field"><span class="filament-label">` + html.EscapeString(f.displayName()) + `</span><div>` + img +
		`</div><p class="filament-helper">Edited in the app.</p></div>`
}
