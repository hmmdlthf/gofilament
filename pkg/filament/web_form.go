package filament

import (
	"errors"
	"fmt"
	"html"
	"log/slog"
	"maps"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"

	"github.com/hmmdlthf/golaravel/pkg/storage"

	"github.com/golaravel/gofilament/pkg/forms"
)

// fileKeyRegex reads the form name of a file or of a kept file:
// "cover", "photos[]", "tracks[0][cover]", "tracks[0][cover_existing][]".
var fileKeyRegex = regexp.MustCompile(`^(?:([\w-]+)\[(\d+)\]\[)?([\w-]+?)(_existing)?\]?(\[\])?$`)

// webFileSlot is one file field of a posted form, or of one repeater row.
type webFileSlot struct {
	repeater, index, name string
	kept                  []string
	sent                  []*multipart.FileHeader
	keptPresent           bool
}

func (s webFileSlot) key() string {
	if s.repeater != "" {
		return fmt.Sprintf("%s[%s][%s]", s.repeater, s.index, s.name)
	}
	return s.name
}

// readWebForm reads a create or edit form posted by the web panel. Files
// sent with it are stored in the temporary area like files picked in the
// client, so data holds "tmp:" values that resolveFiles moves into place
// on save. Rejected files come back as a *forms.ValidationError beside the
// rest of data. stored is false when a field's disk is not set up: data
// then holds file names only, for handlers that read the request themselves.
func (r *BaseResource[T]) readWebForm(ctx *Context) (data map[string]any, stored bool, err error) {
	withSelf(ctx)
	return readFormData(ctx, r.Slug(), r.Slug(), r.formComponents())
}

// readFormData is readWebForm for any form: scope names its temporary
// upload area, as in resolveFormFiles.
func readFormData(ctx *Context, resource, scope string, comps []forms.Component) (data map[string]any, stored bool, err error) {
	if err := ctx.Request.ParseMultipartForm(32 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		msg := "The form could not be read. Try again."
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			msg = "The files are too large to send together."
		}
		return map[string]any{}, true, &forms.ValidationError{Errors: map[string]string{"error": msg}}
	}
	values := maps.Clone(map[string][]string(ctx.Request.PostForm))
	if values == nil {
		values = map[string][]string{}
	}
	slots := map[string]*webFileSlot{}
	slot := func(key string) (*webFileSlot, bool) {
		m := fileKeyRegex.FindStringSubmatch(key)
		if m == nil {
			return nil, false
		}
		s := webFileSlot{repeater: m[1], index: m[2], name: m[3]}
		if slots[s.key()] == nil {
			slots[s.key()] = &s
		}
		return slots[s.key()], m[4] != ""
	}
	for key, vals := range ctx.Request.PostForm {
		if m := fileKeyRegex.FindStringSubmatch(key); m == nil || m[4] == "" {
			continue
		}
		s, _ := slot(key)
		s.keptPresent = true
		for _, v := range vals {
			if v != "" {
				s.kept = append(s.kept, v)
			}
		}
	}
	if ctx.Request.MultipartForm != nil {
		for key, files := range ctx.Request.MultipartForm.File {
			if s, kept := slot(key); s != nil && !kept {
				s.sent = append(s.sent, files...)
			}
		}
	}

	errs := map[string]string{}
	stored = true
	for key, s := range slots {
		field := findFileField(ctx, comps, s)
		out := append([]string{}, s.kept...)
		if field != nil && !field.IsMultiple() && len(s.sent) > 0 {
			out = nil // a new file replaces the old one
		}
		for _, fh := range s.sent {
			if field == nil || !storesUploads(ctx, field) {
				stored = false
				out = append(out, fh.Filename)
				continue
			}
			value, _, err := ctx.Panel().storeUpload(ctx, resource, scope, field, storage.NewUploadedFile(fh))
			if err != nil {
				errs[errorKey(values, s)] = uploadMessage(field, err)
				continue
			}
			out = append(out, value)
		}
		if field == nil && len(s.sent) == 0 {
			continue // a field of the app's own that happens to end in _existing
		}
		if field != nil {
			delete(values, keptKey(s))
			delete(values, keptKey(s)+"[]")
		}
		if field != nil && field.IsMultiple() || len(out) > 1 {
			values[key+"[]"] = out
			delete(values, key)
		} else if len(out) == 1 {
			values[key] = out
		} else {
			values[key] = []string{""}
		}
	}
	data = forms.ParseFormData(values)
	if len(errs) > 0 {
		return data, stored, &forms.ValidationError{Errors: errs}
	}
	return data, stored, nil
}

func keptKey(s *webFileSlot) string {
	k := *s
	k.name += "_existing"
	return k.key()
}

// errorKey is where the form shows an error of the slot's field: rows are
// numbered by their place in the list, not by the index in their names.
func errorKey(values map[string][]string, s *webFileSlot) string {
	if s.repeater == "" {
		return s.name
	}
	own, _ := strconv.Atoi(s.index)
	before := map[int]bool{}
	for key := range values {
		if m := fileKeyRegex.FindStringSubmatch(key); m != nil && m[1] == s.repeater {
			if i, _ := strconv.Atoi(m[2]); i < own {
				before[i] = true
			}
		}
	}
	return fmt.Sprintf("%s.%d.%s", s.repeater, len(before), s.name)
}

func findFileField(ctx *Context, comps []forms.Component, s *webFileSlot) *forms.FileUploadField {
	files, reps := forms.FileScope(ctx.GoContext(), comps)
	if s.repeater != "" {
		for _, rep := range reps {
			if rep.GetName() == s.repeater {
				return findFileField(ctx, rep.GetSchema(), &webFileSlot{name: s.name})
			}
		}
		return nil
	}
	for _, f := range files {
		if f.GetName() == s.name {
			return f
		}
	}
	return nil
}

func storesUploads(ctx *Context, field *forms.FileUploadField) bool {
	return ctx.Panel() != nil && (ctx.Panel().uploadHandler != nil || storage.Disk(field.GetDisk()) != nil)
}

func uploadMessage(field *forms.FileUploadField, err error) string {
	var verr *forms.ValidationError
	if errors.As(err, &verr) {
		return verr.Error()
	}
	slog.Error("filament: could not store an upload", "field", field.GetName(), "error", err)
	return field.GetLabelOrName() + ": the file could not be stored."
}

// renderFormError shows a create or edit form again after a failed save,
// with what the user entered, the errors and the Save button.
func (r *BaseResource[T]) renderFormError(ctx *Context, status int, heading, action, back, save, version string, data map[string]any, err error) error {
	form := forms.New()
	if r.formBuilder != nil {
		form = r.formBuilder(form)
	}
	form.Action(action).Method("POST").LiveUpdates().Fill(data)
	var verr *forms.ValidationError
	if errors.As(err, &verr) {
		form.SetErrors(verr.Errors)
	}
	form.AddError("error", err.Error())
	return r.renderPageStatus(ctx, status, heading, fmt.Sprintf(`
<div class="filament-header"><div><h1 class="filament-title">%s</h1></div></div>
<div class="badge badge-danger mb-4" role="alert">%s</div>
<div class="filament-card filament-form-card">
  %s
  <div class="filament-form-actions">
    <a href="%s" class="btn btn-secondary"%s>Cancel</a>
    <button type="submit" form="filament-form" class="btn btn-primary"%s>%s</button>
  </div>
</div>`, html.EscapeString(heading), html.EscapeString(err.Error()),
		withVersionField(form.Render(r.guideFormContext(ctx)), version),
		back, guideAttr("form."+r.slug+".cancel"), guideAttr("form."+r.slug+".save"), save))
}
