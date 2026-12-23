package filament

import (
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"strconv"

	"github.com/golaravel/gofilament/pkg/forms"
)

// liveHeader marks the browser script's requests for a form as it looks
// after a Live field changed. They go to the form's save address, so the
// same rights apply, and must never save.
const liveHeader = "X-Filament-Live"

// liveFieldParam names the changed fields.
const liveFieldParam = "_live_field"

func isLiveRequest(ctx *Context) bool {
	return ctx.Request != nil && ctx.Request.Header.Get(liveHeader) != ""
}

// readLiveForm reads the form a live request posts, the fields that changed
// and the record version. Files are not read: they are sent on save.
func readLiveForm(ctx *Context, comps []forms.Component) (data map[string]any, changed []string, version string) {
	_ = ctx.Request.ParseMultipartForm(32 << 20)
	if m := ctx.Request.MultipartForm; m != nil {
		_ = m.RemoveAll()
		m.File = nil
	}
	changed = livePlaces(ctx.Request.PostForm, ctx.Request.PostForm[liveFieldParam])
	data, _, _ = readFormData(ctx, "", "", comps)
	version, _ = data[VersionField].(string)
	for _, k := range []string{VersionField, CSRFFormField, liveFieldParam} {
		delete(data, k)
	}
	return data, changed, version
}

// livePlaces renames changed fields in repeater rows to their row's place in
// the posted data: after rows were moved or removed, the numbers in the
// names have gaps, which the data does not.
func livePlaces(values map[string][]string, changed []string) []string {
	out := make([]string, 0, len(changed))
	for _, name := range changed {
		if m := rowFieldRegex.FindStringSubmatch(name); m != nil {
			at, _ := strconv.Atoi(m[2])
			before := map[int]bool{}
			for key := range values {
				if k := rowFieldRegex.FindStringSubmatch(key); k != nil && k[1] == m[1] {
					if n, _ := strconv.Atoi(k[2]); n < at {
						before[n] = true
					}
				}
			}
			name = fmt.Sprintf("%s[%d]%s", m[1], len(before), m[3])
		}
		out = append(out, name)
	}
	return out
}

// rowFieldRegex takes "lines[3][price]" apart: list, number, "[price]".
var rowFieldRegex = regexp.MustCompile(`^([a-zA-Z0-9_\-]+)\[([0-9]+)\](\[.+)$`)

// applyLive fills form with the posted values and runs AfterStateUpdated of
// the changed fields.
func applyLive(form *forms.Form, data map[string]any, changed []string) {
	data = maps.Clone(data) // hooks write to the form, not to data
	for k, v := range data {
		if rows, ok := v.([]map[string]any); ok {
			own := make([]map[string]any, len(rows))
			for i, row := range rows {
				own[i] = maps.Clone(row)
			}
			data[k] = own
		}
	}
	form.Fill(data)
	for _, name := range changed {
		form.FieldUpdated(name)
	}
}

// renderLive answers a live request with the form for action. Nothing is
// saved.
func (r *BaseResource[T]) renderLive(ctx *Context, action string) error {
	withSelf(ctx)
	data, changed, version := readLiveForm(ctx, r.formComponents())
	return liveAnswer(ctx, changed, func(changed []string) string {
		form := forms.New()
		if r.formBuilder != nil {
			form = r.formBuilder(form)
		}
		form.Action(action).Method("POST").LiveUpdates()
		applyLive(form, data, changed)
		return withVersionField(form.Render(r.guideFormContext(ctx)), version)
	})
}

// liveAnswer sends the form with the hooks of the changed fields applied
// and, in a template, without them. The script takes over what differs
// between the two: every request builds the form anew, so what an earlier
// hook did, such as filling a select's options, is in neither.
func liveAnswer(ctx *Context, changed []string, render func(changed []string) string) error {
	before := render(nil)
	return ctx.HTML(http.StatusOK, render(changed)+`<template data-live-before>`+before+`</template>`)
}
