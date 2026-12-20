package filament

import (
	"context"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	gosupport "github.com/golaravel/golaravel/pkg/support"
)

// A row action's confirm page is where a walk lands after pressing the
// action on the list: its fields, its run button and Cancel carry marks
// action.<slug>.<action>.<field|run|cancel>, so the walk can go on there.
func TestWebMarksActionPage(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) {
		p.Resources(NewResource[guideRow]("tickets").ModelName("Ticket").PluralModelName("Tickets").
			Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("subject")) }).
			OnFind(func(ctx *Context, id string) (guideRow, error) { return guideRow{ID: id}, nil }).
			Table(func(t *tables.Table[guideRow]) *tables.Table[guideRow] {
				return t.Actions(tables.Action[guideRow]("archive").Label("Archive").
					Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("reason")) }).
					Handle(func(context.Context, guideRow, map[string]any) error { return nil }))
			}))
	}, "admin")
	_, body := webGet(t, app, "/admin/tickets/1/actions/archive", webCookie(panels["admin"]))
	for key, tag := range map[string]string{
		"action.tickets.archive.reason": "<input",
		"action.tickets.archive.run":    "<button",
		"action.tickets.archive.cancel": "<a",
	} {
		if got := tagOf(body, `data-guide="`+key+`"`); !strings.HasPrefix(got, tag) {
			t.Errorf("mark %s on %q, want a %s tag", key, got, tag)
		}
	}
}
