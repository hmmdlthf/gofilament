package payments

import (
	"strings"

	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/hmmdlthf/golaravel/pkg/payment"
)

// Fields turns a gateway's fields (its settings, its payout details, an
// application's questions) into form fields named prefix + the field's name.
// check makes the required ones required; leave it off where they are only
// needed in some cases, or already stored.
func Fields(prefix string, fields []payment.Field, check bool) []forms.Component {
	var out []forms.Component
	for _, f := range fields {
		name, req := prefix+f.Name, check && f.Required
		switch f.Type {
		case payment.FieldSelect:
			s := forms.Select(name).Label(f.Label).Options(f.Options)
			if f.Default != "" {
				s.Default(f.Default)
			}
			s.HelperText(f.Help)
			out = append(out, s.Required(req))
		case payment.FieldToggle:
			out = append(out, forms.Toggle(name).Label(f.Label).Default(f.Default == "true").HelperText(f.Help))
		case payment.FieldTextarea:
			t := forms.Textarea(name).Label(f.Label).Placeholder(f.Placeholder).Required(req)
			t.HelperText(f.Help)
			out = append(out, t)
		default:
			t := forms.TextInput(name).Label(f.Label).Placeholder(f.Placeholder).Required(req).HelperText(f.Help)
			if f.Type == payment.FieldSecret {
				t.Password()
			}
			if f.Default != "" {
				t.Default(f.Default)
			}
			out = append(out, t)
		}
	}
	return out
}

// FieldValues reads what was entered in the form fields Fields made.
func FieldValues(prefix string, fields []payment.Field, data map[string]any) map[string]string {
	out := map[string]string{}
	for _, f := range fields {
		v, ok := data[prefix+f.Name]
		if !ok {
			continue
		}
		if f.Type == payment.FieldToggle {
			out[f.Name] = map[bool]string{true: "true", false: "false"}[boolOf(v)]
			continue
		}
		out[f.Name] = strings.TrimSpace(strOf(v))
	}
	return out
}
