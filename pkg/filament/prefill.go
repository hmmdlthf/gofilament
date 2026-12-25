package filament

import (
	"net/url"
	"strings"

	"github.com/golaravel/gofilament/pkg/forms"
)

// CreateLink is a link to a resource's create form with some fields filled
// in, for a row action or a button elsewhere in the panel:
//
//	tables.Action[*Product]("advert").URL(func(p *Product) string {
//		return filament.CreateLink("/admin", "adverts", map[string]string{"product_id": p.ID})
//	})
//
// panel is the panel's path. The user sees the form and saves it. Fields the
// form doesn't have, passwords, files and disabled fields are ignored.
func CreateLink(panel, slug string, fill map[string]string) string {
	q := url.Values{}
	for name, v := range fill {
		q.Set("fill["+name+"]", v)
	}
	link := strings.TrimRight(panel, "/") + "/" + slug + "/create"
	if len(q) > 0 {
		link += "?" + q.Encode()
	}
	return link
}

var fillable = map[string]bool{"text": true, "email": true, "number": true, "tel": true, "url": true, "textarea": true, "select": true,
	"radio": true, "toggle": true, "checkbox": true, "date": true, "datetime": true, "time": true, "color": true}

// linkFill reads the values of a CreateLink that nodes has fields for.
func linkFill(ctx *Context, nodes []forms.Node) map[string]any {
	out := map[string]any{}
	if ctx.Request == nil {
		return out
	}
	query := ctx.Request.URL.Query()
	var walk func(ns []forms.Node)
	walk = func(ns []forms.Node) {
		for _, n := range ns {
			if n.Kind == "repeater" {
				continue // its fields belong to rows
			}
			if key := "fill[" + n.Name + "]"; n.Kind == "field" && !n.Disabled && fillable[n.Type] && query.Has(key) {
				out[n.Name] = query.Get(key)
			}
			walk(n.Children)
		}
	}
	walk(nodes)
	return out
}
