package filament

import (
	"bytes"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"

	"github.com/golaravel/gofilament/pkg/forms"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"
	"github.com/hmmdlthf/golaravel/pkg/storage"
)

// Buttons under form fields (forms.FieldAction):
//
//	POST .../resources/{slug}/form/field-action?field=<name>&action=<name>[&id=<id>][&unlock=1]
//
// The body is the form's current values. It needs the right to create
// records, or to edit record id. The answer is a forms.FieldActionResult,
// with the links of the files it made in "files".
func (p *Panel) registerFieldActionRoute(r *router.Router, res ResourceInterface, resPath string, preflight gcontext.HandlerFunc) {
	path := resPath + "/form/field-action"
	r.OPTIONS(path, preflight)
	r.POST(path, func(c *gcontext.Context) error {
		p.setCorsHeaders(c)
		ctx, err := p.AuthorizeAccess(c)
		if err != nil {
			return err
		}
		form, ok := res.(interface {
			Meta(ctx *Context) ResourceMeta
			RecordAbilities(ctx *Context, id string) (any, map[string]bool, error)
			FormFieldFor(ctx *Context, name string) forms.Component
		})
		if !ok {
			return c.JSON(http.StatusNotImplemented, map[string]string{"error": "Form not available"})
		}
		if !gateAllows(ctx, res) {
			return p.apiErrorStatus(c, forms.ErrNoFieldAction, http.StatusNotFound)
		}
		id := c.Query("id")
		if id == "" {
			if !form.Meta(ctx).Abilities["create"] {
				return p.apiError(c, ErrForbidden)
			}
		} else {
			_, abilities, err := form.RecordAbilities(ctx, id)
			if err != nil {
				return p.apiErrorStatus(c, err, http.StatusNotFound)
			}
			if !abilities["update"] {
				return p.apiError(c, ErrForbidden)
			}
		}
		withSelf(ctx)
		out, err := forms.RunFieldAction(ctx.GoContext(), form.FormFieldFor(ctx, c.Query("field")), c.Query("action"),
			forms.FieldActionInput{RecordID: id, Unlock: c.Query("unlock") == "1", State: parseRequestData(c)})
		if errors.Is(err, forms.ErrNoFieldAction) {
			return p.apiErrorStatus(c, err, http.StatusNotFound)
		}
		if err != nil {
			return p.apiErrorStatus(c, err, http.StatusBadRequest)
		}
		files, err := p.actionFiles(ctx, form.FormFieldFor, res.Slug(), &out)
		if err != nil {
			return p.uploadError(c, err)
		}
		return c.JSON(http.StatusOK, struct {
			forms.FieldActionResult
			Files map[string]FileInfo `json:"files,omitempty"`
		}{out, files})
	})
}

// actionFiles stores the files an action made as if the user had chosen them,
// and adds the fields' new values to out.Set.
func (p *Panel) actionFiles(ctx *Context, find func(*Context, string) forms.Component, slug string, out *forms.FieldActionResult) (map[string]FileInfo, error) {
	files := map[string]FileInfo{}
	for name, made := range out.Files {
		field, ok := find(ctx, name).(*forms.FileUploadField)
		if !ok {
			return nil, fmt.Errorf("filament: a field action made a file for %q, which is not a file field", name)
		}
		f, err := uploadOf(made)
		if err != nil {
			return nil, err
		}
		value, url, err := p.storeUpload(ctx, slug, slug, field, f)
		if err != nil {
			return nil, err
		}
		if out.Set == nil {
			out.Set = map[string]any{}
		}
		out.Set[name] = value
		if field.IsMultiple() {
			out.Set[name] = []string{value}
		}
		files[name] = FileInfo{Value: value, URL: url, Name: f.ClientOriginalName()}
	}
	return files, nil
}

// uploadOf is made as a file that arrived in a request.
func uploadOf(made forms.ActionFile) (*storage.UploadedFile, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", made.Name)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(made.Data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	// all in memory: there is no temporary file to remove
	form, err := multipart.NewReader(&body, w.Boundary()).ReadForm(int64(len(made.Data)) + 1<<20)
	if err != nil {
		return nil, err
	}
	return storage.NewUploadedFile(form.File["file"][0]), nil
}
