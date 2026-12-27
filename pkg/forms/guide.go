package forms

import (
	"context"
	"html"
	"regexp"
	"strings"
)

// Walkthrough marks: GoLaravel's guide overlay (guide.js) leads the user
// through elements that carry data-guide="<key>". A form rendered with a guide
// prefix marks each named field "<prefix>.<field name>", the names the Flutter
// admin uses (form.<slug>.<field>).

var guideKeyRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)

// ValidGuideKey reports whether key is a key guide.js accepts: 1 to 64 of
// A-Z a-z 0-9 _ . : -. Controls whose key is not valid are left unmarked.
func ValidGuideKey(key string) bool {
	return guideKeyRe.MatchString(key)
}

type guidePrefixKey struct{}

// WithGuidePrefix returns ctx carrying the prefix of the walkthrough marks
// Form.Render puts on fields, e.g. "form.tickets".
func WithGuidePrefix(ctx context.Context, prefix string) context.Context {
	return context.WithValue(ctx, guidePrefixKey{}, prefix)
}

// guidePrefix returns the prefix WithGuidePrefix stored in ctx, or "".
func guidePrefix(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	s, _ := ctx.Value(guidePrefixKey{}).(string)
	return s
}

var fieldTagRe = regexp.MustCompile(`<(input|select|textarea)\b[^>]*>`)

// MarkField adds data-guide="<key>" (and data-guide-private when private) to
// the first input, select or textarea tag of out whose name is name or
// name[], skipping hidden inputs and tags already marked. out is returned
// unchanged when there is none.
func MarkField(out, name, key string, private bool) string {
	for _, loc := range fieldTagRe.FindAllStringSubmatchIndex(out, -1) {
		tag := out[loc[0]:loc[1]]
		if !hasName(tag, name) || strings.Contains(tag, "data-guide") || strings.Contains(tag, `type="hidden"`) {
			continue
		}
		attrs := ` data-guide="` + key + `"`
		if private {
			attrs += " data-guide-private"
		}
		at := loc[3] // end of the tag name
		return out[:at] + attrs + out[at:]
	}
	return out
}

// nameAttrRe finds a tag's name attributes; compiled once, not per field.
var nameAttrRe = regexp.MustCompile(`\sname="([^"]*)"`)

// hasName reports whether tag has name="<name>" or name="<name>[]".
func hasName(tag, name string) bool {
	for _, m := range nameAttrRe.FindAllStringSubmatch(tag, -1) {
		if m[1] == name || m[1] == name+"[]" {
			return true
		}
	}
	return false
}

// markComponent marks c's rendered field when ctx carries a guide prefix.
func markComponent(ctx context.Context, c Component, out string) string {
	prefix := guidePrefix(ctx)
	name := c.GetName()
	if prefix == "" || name == "" {
		return out
	}
	key := prefix + "." + name
	if !ValidGuideKey(key) {
		return out
	}
	switch f := c.(type) {
	case *RadioField:
		// guide.js reads a radio group from a wrapper marked kind "radio"
		// (its choices are the radios inside), not from one radio.
		return markWrapper(out, ` data-guide="`+key+`" data-guide-kind="radio" data-guide-label="`+html.EscapeString(f.formatLabel())+`"`)
	case *CheckboxListField:
		return out // guide.js has no kind for a list of checkboxes
	case *SelectField:
		if f.multiple {
			return out // a list of checkboxes on the web
		}
	case *TextInputField:
		return MarkField(out, name, key, f.inputType == "password")
	}
	return MarkField(out, name, key, false)
}

// markWrapper adds attrs to the first tag of out.
func markWrapper(out, attrs string) string {
	i := strings.Index(out, "<")
	if i < 0 {
		return out
	}
	j := i + 1
	for j < len(out) && (out[j] >= 'a' && out[j] <= 'z' || out[j] >= 'A' && out[j] <= 'Z' || out[j] >= '0' && out[j] <= '9') {
		j++
	}
	return out[:j] + attrs + out[j:]
}
