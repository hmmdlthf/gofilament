package filament

import (
	"errors"
	"net/http"

	"github.com/golaravel/gofilament/pkg/forms"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

// Buttons under form fields (forms.FieldAction):
//
//	POST .../resources/{slug}/form/field-action?field=<name>&action=<name>[&id=<id>]
//
// The body is the form's current values. It needs the right to create
// records, or to edit record id. The answer is a forms.FieldActionResult.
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
			forms.FieldActionInput{RecordID: id, State: parseRequestData(c)})
		if errors.Is(err, forms.ErrNoFieldAction) {
			return p.apiErrorStatus(c, err, http.StatusNotFound)
		}
		if err != nil {
			return p.apiErrorStatus(c, err, http.StatusBadRequest)
		}
		return c.JSON(http.StatusOK, out)
	})
}
