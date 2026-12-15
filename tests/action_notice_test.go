package tests

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

const movedSome = "Moved 3 of 4; 1 couldn't move."

// newNoticeApp: "move" on doc 1 answers with an ActionNotice for its run,
// on doc 2 succeeds plainly; the "sweep" header action answers with one.
func newNoticeApp(t *testing.T, ran *int) *golaravel.Engine {
	t.Helper()
	res := filament.NewResource[*actDoc]("docs")
	res.ModelName("Doc").PluralModelName("Docs")
	res.RecordID(func(d *actDoc) string { return fmt.Sprint(d.ID) })
	res.Table(func(tb *tables.Table[*actDoc]) *tables.Table[*actDoc] {
		return tb.Columns(tables.TextColumn[*actDoc]("number")).
			Actions(
				tables.Action[*actDoc]("move").Label("Move").RequiresConfirmation().SuccessMessage("Moved all").
					Handle(func(ctx context.Context, d *actDoc, data map[string]any) error {
						*ran++
						if d.ID == 1 {
							return fmt.Errorf("moving %s: %w", d.Number, filament.ActionNotice(movedSome))
						}
						return nil
					}),
			).
			HeaderActions(
				tables.Action[*actDoc]("sweep").Label("Sweep").RequiresConfirmation().
					Handle(func(ctx context.Context, _ *actDoc, data map[string]any) error {
						*ran++
						return filament.ActionNotice("Nothing to sweep.")
					}),
			)
	})
	docs := map[string]*actDoc{"1": {ID: 1, Number: "PUR-1"}, "2": {ID: 2, Number: "PUR-2"}}
	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*actDoc, int, error) {
		return []*actDoc{docs["1"], docs["2"]}, 2, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*actDoc, error) {
		if d, ok := docs[id]; ok {
			return d, nil
		}
		return nil, filament.ErrRecordNotFound
	})
	app := golaravel.New()
	if err := filament.NewPanel("admin").Path("/admin").Resource(res).Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestActionNotice(t *testing.T) {
	var ran int
	app := newNoticeApp(t, &ran)
	w := newWebClient(t, app)
	token := w.csrfFrom(w.do("GET", "/admin/docs/1/actions/move", nil).Body.String())

	rec := w.do("POST", "/admin/docs/1/actions/move", url.Values{"_token": {token}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/docs" {
		t.Fatalf("a notice is a success: back to the list, got %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if polled := w.doPoll("/admin/docs"); strings.Contains(polled, "Moved 3 of 4") {
		t.Fatalf("a polling fetch must not show the notice:\n%s", polled)
	}
	list := w.do("GET", "/admin/docs", nil).Body.String()
	if !strings.Contains(list, `class="filament-alert filament-alert-info"`) || !strings.Contains(list, "Moved 3 of 4; 1 couldn&#39;t move.") {
		t.Fatalf("the list should show the run's message as an info notice:\n%s", list)
	}
	if strings.Contains(list, "filament-alert-warning") {
		t.Errorf("an action notice is not a warning")
	}
	if again := w.do("GET", "/admin/docs", nil).Body.String(); strings.Contains(again, "Moved 3 of 4") {
		t.Errorf("the notice should be shown once")
	}

	// A plain success leaves no notice.
	if rec := w.do("POST", "/admin/docs/2/actions/move", url.Values{"_token": {token}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("plain move: %d", rec.Code)
	}
	if list := w.do("GET", "/admin/docs", nil).Body.String(); strings.Contains(list, "filament-alert") {
		t.Errorf("a plain success shows no notice:\n%s", list)
	}

	// Header actions too.
	if rec := w.do("POST", "/admin/docs/actions/sweep", url.Values{"_token": {token}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("sweep: %d", rec.Code)
	}
	if list := w.do("GET", "/admin/docs", nil).Body.String(); !strings.Contains(list, "Nothing to sweep.") {
		t.Errorf("the list should show the sweep's message:\n%s", list)
	}

	// The client API answers 200 with the run's message in place of the
	// SuccessMessage.
	for path, want := range map[string]string{
		"/admin/api/resources/docs/1/actions/move": movedSome,
		"/admin/api/resources/docs/2/actions/move": "Moved all",
		"/admin/api/resources/docs/actions/sweep":  "Nothing to sweep.",
	} {
		code, out := relDo(t, app, "POST", path, "", nil)
		if code != http.StatusOK || out["success"] != true || out["message"] != want {
			t.Errorf("API %s: %d %v, want 200 %q", path, code, out, want)
		}
	}
	if ran != 6 {
		t.Errorf("handlers ran %d times, want 6", ran)
	}
}
