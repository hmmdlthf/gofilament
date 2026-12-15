package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

const tookIt = "Someone else already took this."

func newConflictApp(t *testing.T) *golaravel.Engine {
	t.Helper()
	res := filament.NewResource[*actDoc]("docs")
	res.ModelName("Doc").PluralModelName("Docs")
	res.RecordID(func(d *actDoc) string { return fmt.Sprint(d.ID) })
	res.Table(func(tb *tables.Table[*actDoc]) *tables.Table[*actDoc] {
		return tb.Columns(tables.TextColumn[*actDoc]("number")).Actions(
			tables.Action[*actDoc]("take").Label("Take").RequiresConfirmation().
				Handle(func(ctx context.Context, d *actDoc, data map[string]any) error {
					if d.ID == 1 {
						return fmt.Errorf("taking %s: %w", d.Number, filament.ActionConflict(tookIt))
					}
					return errors.New("the queue is closed")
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

func TestActionConflictNotice(t *testing.T) {
	var conflict *filament.ActionConflictError
	if err := fmt.Errorf("wrapped: %w", filament.ActionConflict(tookIt)); !errors.As(err, &conflict) || conflict.Message != tookIt {
		t.Fatalf("ActionConflict should be errors.As-able with its message, got %v", err)
	}

	app := newConflictApp(t)
	w := newWebClient(t, app)
	token := w.csrfFrom(w.do("GET", "/admin/docs/1/actions/take", nil).Body.String())

	rec := w.do("POST", "/admin/docs/1/actions/take", url.Values{"_token": {token}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/admin/docs" {
		t.Fatalf("a conflict should send the user back to the list: %d %q\n%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	// A polling fetch of the list neither shows nor uses up the notice.
	if polled := w.doPoll("/admin/docs"); strings.Contains(polled, tookIt) {
		t.Fatalf("a polling fetch must not show the notice:\n%s", polled)
	}
	list := w.do("GET", "/admin/docs", nil).Body.String()
	if !strings.Contains(list, tookIt) {
		t.Fatalf("the list should show the conflict notice:\n%s", list)
	}
	if again := w.do("GET", "/admin/docs", nil).Body.String(); strings.Contains(again, tookIt) {
		t.Errorf("the notice should be shown once")
	}

	// An ordinary error still re-renders the action page with 422.
	rec = w.do("POST", "/admin/docs/2/actions/take", url.Values{"_token": {token}})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "the queue is closed") {
		t.Fatalf("ordinary error: %d\n%s", rec.Code, rec.Body.String())
	}

	code, out := relDo(t, app, "POST", "/admin/api/resources/docs/1/actions/take", "", nil)
	if code != http.StatusConflict || out["message"] != tookIt {
		t.Fatalf("API conflict should be 409 with the message: %d %v", code, out)
	}
}

// doPoll fetches path the way a polling table does (X-Filament-Poll: 1),
// keeping the client's cookies in step.
func (w *webClient) doPoll(path string) string {
	w.t.Helper()
	req := httptest.NewRequest("GET", "http://example.com"+path, nil)
	req.Header.Set("X-Filament-Poll", "1")
	for _, c := range w.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	w.app.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(w.cookies, c.Name)
		} else {
			w.cookies[c.Name] = c
		}
	}
	return rec.Body.String()
}
