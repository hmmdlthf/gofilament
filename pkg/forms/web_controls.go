package forms

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"path"
	"reflect"
	"strings"
	"time"

	"github.com/golaravel/gofilament/pkg/icons"
	"github.com/hmmdlthf/golaravel/pkg/storage"
)

// The web form's interactive fields. The server renders their starting
// state, values go only into text and attributes, and filament.js ("Form
// controls") finds the parts by their data- attributes.

func requiredMark(required bool) string {
	if !required {
		return ""
	}
	return ` <span style="color: #ef4444;">*</span>`
}

func errorNote(errors map[string]string, name string) string {
	if errors[name] == "" {
		return ""
	}
	return fmt.Sprintf(`<span style="display: block; font-size: 0.75rem; color: #ef4444; margin-top: 0.25rem;">%s</span>`, html.EscapeString(errors[name]))
}

func helperNote(text string) string {
	if text == "" {
		return ""
	}
	return fmt.Sprintf(`<span class="gf-hint">%s</span>`, html.EscapeString(text))
}

// offField is the hidden input that names the checkboxes on a web form. A
// browser sends nothing for an unticked one, which would read as "not
// changed"; ParseFormData turns it off (or into an empty list for "name[]").
// It is a name of its own, so a handler that reads the request itself finds
// what it always found.
const offField = "_checkboxes"

func (f *BaseField) offMarker(name string) string {
	if f.disabled {
		return "" // its value is not taken from the form
	}
	if f.required && !strings.HasSuffix(name, "[]") {
		name += "!" // has to be on: nothing, so that Validate asks for it
	}
	return fmt.Sprintf(`<input type="hidden" name="%s" value="%s" />`, offField, html.EscapeString(name))
}

// setUnticked fills in the checkboxes of a posted form, or of one repeater
// row, that were on it and not ticked.
func setUnticked(data map[string]any) {
	marked, ok := data[offField]
	if !ok {
		return
	}
	delete(data, offField)
	names, _ := toStrings(marked)
	for _, name := range names {
		base, list := strings.CutSuffix(name, "[]")
		base, required := strings.CutSuffix(base, "!")
		if _, ticked := data[base]; ticked || base == "" {
			continue
		}
		switch {
		case list:
			data[base] = []string{}
		case required:
			data[base] = ""
		default:
			data[base] = false
		}
	}
}

// choices is a list field's value as text: a posted list, or one read from a
// record as JSON or as a slice of the app's own type.
func choices(v any) []string {
	if list, ok := toStrings(v); ok {
		return list
	}
	r := reflect.ValueOf(v)
	if r.Kind() != reflect.Slice {
		return nil
	}
	out := make([]string, r.Len())
	for i := range out {
		out[i] = scalarString(r.Index(i).Interface())
	}
	return out
}

// Hint puts a hint under any field and returns the field, for the ones whose
// HelperText returns a *BaseField, which a Schema does not take:
//
//	forms.Hint(forms.DatePicker("due").Label("Due"), "The last day to pay.")
func Hint[F interface {
	Component
	basic() *BaseField
}](field F, text string) F {
	field.basic().helperText = text
	return field
}

func textValue(state map[string]any, name string) string {
	if v := state[name]; v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

// hasErrorIn reports whether a field of components, or a row of a repeater
// in it, has an error. Layout containers are looked into.
func hasErrorIn(components []Component, errors map[string]string) bool {
	for _, c := range components {
		if name := c.GetName(); name != "" {
			for key, msg := range errors {
				if msg != "" && (key == name || strings.HasPrefix(key, name+".")) {
					return true
				}
			}
		}
		switch f := c.(type) {
		case *SectionComponent:
			if hasErrorIn(f.schema, errors) {
				return true
			}
		case *GridComponent:
			if hasErrorIn(f.schema, errors) {
				return true
			}
		case *FieldsetComponent:
			if hasErrorIn(f.schema, errors) {
				return true
			}
		case *SplitComponent:
			if hasErrorIn(f.schema, errors) {
				return true
			}
		case *TabsComponent:
			for _, t := range f.tabs {
				if hasErrorIn(t.schema, errors) {
					return true
				}
			}
		case *WizardComponent:
			for _, s := range f.steps {
				if hasErrorIn(s.schema, errors) {
					return true
				}
			}
		}
	}
	return false
}

// keyValues reads a KeyValue field's value: a map, or the JSON text the web
// form sends.
func keyValues(v any) (map[string]any, bool) {
	out := map[string]any{}
	switch x := v.(type) {
	case nil:
		return out, true
	case map[string]any:
		return x, true
	case map[string]string:
		for k, s := range x {
			out[k] = s
		}
		return out, true
	case string:
		if strings.TrimSpace(x) == "" {
			return out, true
		}
		if json.Unmarshal([]byte(x), &out) != nil || out == nil {
			return map[string]any{}, false
		}
		return out, true
	}
	return out, false
}

var imageExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".svg": true, ".avif": true}

const pendingFile = "tmp:" // a file sent but not saved yet: "tmp:<key>/<name>"

func storedFiles(v any) []string {
	list, _ := toStrings(v)
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// fileURL is where a stored file opens; empty when it can't.
func (f *FileUploadField) fileURL(v string) string {
	switch {
	case strings.HasPrefix(v, pendingFile):
		return ""
	case strings.HasPrefix(v, "http://"), strings.HasPrefix(v, "https://"), strings.HasPrefix(v, "/"):
		return v
	}
	u, err := storage.DisplayURL(v, 30*time.Minute, f.disk)
	if err != nil {
		return ""
	}
	return u
}

// previewURL is fileURL of an image's first size when it has sizes.
func (f *FileUploadField) previewURL(v string) string {
	if d := storage.Disk(f.disk); d != nil && len(f.sizes) > 0 && !strings.HasPrefix(v, pendingFile) && !strings.Contains(v, "://") && !strings.HasPrefix(v, "/") {
		if p := storage.ImageSizePath(v, f.sizes[0].Name); d.Exists(p) {
			return f.fileURL(p)
		}
	}
	return f.fileURL(v)
}

// storedName is the name to show for a file: the original one when known.
func (f *FileUploadField) storedName(v string, state map[string]any) string {
	if rest, ok := strings.CutPrefix(v, pendingFile); ok {
		_, name, _ := strings.Cut(rest, "/")
		if n, err := url.PathUnescape(name); err == nil && n != "" {
			return n
		}
	}
	if f.fileNamesIn != "" {
		switch names := state[f.fileNamesIn].(type) {
		case map[string]any:
			if n, ok := names[v].(string); ok && n != "" {
				return n
			}
		case string:
			if names != "" && !f.multiple {
				return names
			}
		}
	}
	return path.Base(v)
}

var richToolbar = func() string {
	var b strings.Builder
	for _, t := range [][3]string{
		{"cmd", "bold", "Bold"}, {"cmd", "italic", "Italic"}, {"cmd", "underline", "Underline"}, {"cmd", "strikeThrough", "Strikethrough"}, {},
		{"block", "h1", "Heading 1"}, {"block", "h2", "Heading 2"}, {"block", "h3", "Heading 3"}, {"block", "p", "Paragraph"}, {},
		{"cmd", "insertUnorderedList", "Bullet List"}, {"cmd", "insertOrderedList", "Numbered List"}, {"block", "blockquote", "Quote"}, {"block", "pre", "Code Block"}, {},
		{"link", "", "Insert Link"}, {"cmd", "removeFormat", "Clear Formatting"}, {},
		{"cmd", "undo", "Undo"}, {"cmd", "redo", "Redo"},
	} {
		if t[0] == "" {
			b.WriteString(`<span class="gf-toolbar-gap"></span>`)
			continue
		}
		fmt.Fprintf(&b, `<button type="button" data-rich-%s="%s" title="%s" aria-label="%s">%s</button>`, t[0], t[1], t[2], t[2], toolbarFace[t[2]])
	}
	return b.String()
}()

var markdownToolbar = func() string {
	var b strings.Builder
	for _, t := range [][4]string{ // name, before, after, put at the start of each line
		{"Bold", "**", "**"}, {"Italic", "*", "*"}, {"Strikethrough", "~~", "~~"}, {"Heading", "### ", "", "line"},
		{"Inline Code", "`", "`"}, {"Link", "[", "](https://)"}, {"Quote", "> ", "", "line"}, {"Bullet List", "- ", "", "line"},
	} {
		fmt.Fprintf(&b, `<button type="button" data-md-before="%s" data-md-after="%s" data-md-each="%s" title="%s" aria-label="%s">%s</button>`,
			html.EscapeString(t[1]), t[2], t[3], t[0], t[0], toolbarFace[t[0]])
	}
	return b.String()
}()

var toolbarFace = map[string]string{
	"Bold": "<b>B</b>", "Italic": "<i>I</i>", "Underline": "<u>U</u>", "Strikethrough": "<s>S</s>",
	"Heading": "<b>H</b>", "Heading 1": "H1", "Heading 2": "H2", "Heading 3": "H3", "Paragraph": "&para;",
	"Bullet List":   icons.SVG("format_list_bulleted"),
	"Numbered List": toolbarIcon("M2 17h2v.5H3v1h1v.5H2v1h3v-4H2v1zm1-9h1V4H2v1h1v3zm-1 3h1.8L2 13.1v.9h3v-1H3.2L5 10.9V10H2v1zm5-6v2h14V5H7zm0 14h14v-2H7v2zm0-6h14v-2H7v2z"),
	"Quote":         toolbarIcon("M6 17h3l2-4V7H5v6h3zm8 0h3l2-4V7h-6v6h3z"),
	"Code Block":    "&lt;/&gt;", "Inline Code": "&lt;/&gt;",
	"Insert Link": icons.SVG("link"), "Link": icons.SVG("link"), "Clear Formatting": toolbarIcon("M3.27 5L2 6.27l6.97 6.97L6.5 19h3l1.57-3.66L16.73 21 18 19.73 3.55 5.27 3.27 5zM6 5v.18L8.82 8h2.4l-.72 1.68 2.1 2.1L14.21 8H20V5H6z"), "Undo": icons.SVG("undo"), "Redo": icons.SVG("redo"),
}

func toolbarIcon(path string) string {
	return icons.SVG(`<svg class="gf-icon" viewBox="0 0 24 24" width="20" height="20" fill="currentColor" aria-hidden="true"><path d="` + path + `"/></svg>`)
}
