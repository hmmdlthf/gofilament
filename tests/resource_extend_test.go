package tests

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

type extNote struct {
	ID, Title, Owner string
}

func TestResourceExtendTableAndInfolist(t *testing.T) {
	notes := map[string]*extNote{"1": {ID: "1", Title: "First note", Owner: "Ann"}}
	var ran []string
	res := filament.NewResource[*extNote]("ext-notes")
	res.RecordID(func(n *extNote) string { return n.ID }).
		OnList(func(*filament.Context, string, string, string, int, int, map[string]string) ([]*extNote, int, error) {
			return []*extNote{notes["1"]}, 1, nil
		}).
		OnFind(func(_ *filament.Context, id string) (*extNote, error) {
			if n := notes[id]; n != nil {
				return n, nil
			}
			return nil, filament.ErrRecordNotFound
		}).
		Table(func(tb *tables.Table[*extNote]) *tables.Table[*extNote] {
			return tb.Columns(tables.TextColumn[*extNote]("title")).
				Actions(tables.Action[*extNote]("own").Handle(func(_ context.Context, n *extNote, _ map[string]any) error {
					ran = append(ran, "own")
					return nil
				}))
		}).
		Infolist(func(il *infolists.Infolist) *infolists.Infolist {
			return il.Schema(infolists.TextEntry("title").Label("Own title"))
		})
	// Extensions add to what the resource built.
	res.ExtendTable(func(tb *tables.Table[*extNote]) *tables.Table[*extNote] {
		return tb.AppendActions(tables.Action[*extNote]("added").Handle(func(_ context.Context, n *extNote, _ map[string]any) error {
			ran = append(ran, "added")
			return nil
		}))
	}).ExtendInfolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Append(infolists.TextEntry("owner").Label("Added owner"))
	})

	p := filament.NewPanel("admin").Path("/admin").Login().
		AuthValidator(func(_ *filament.Context, email, password string) (auth.Authenticatable, string, error) {
			if email == "a@ext.test" && password == "secret" {
				return &filament.PanelUser{ID: "1", Login: "a"}, "good", nil
			}
			return nil, "", errors.New("bad credentials")
		}).
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &filament.PanelUser{ID: "1", Login: "a"}, nil
			}
			return nil, errors.New("bad token")
		})
	p.Resources(res)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"own", "added"} {
		if code, out := relDo(t, app, "POST", "/admin/api/resources/ext-notes/1/actions/"+name, "good", nil); code != http.StatusOK {
			t.Fatalf("action %s: %d %v", name, code, out)
		}
	}
	if strings.Join(ran, ",") != "own,added" {
		t.Errorf("ran %v, want own then added", ran)
	}

	w := newWebClient(t, app)
	token := w.csrfFrom(w.do("GET", "/admin/login", nil).Body.String())
	if rec := w.do("POST", "/admin/login", url.Values{"_token": {token}, "email": {"a@ext.test"}, "password": {"secret"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("login: %d", rec.Code)
	}
	page := w.do("GET", "/admin/ext-notes/1", nil).Body.String()
	if i, j := strings.Index(page, "Own title"), strings.Index(page, "Added owner"); i < 0 || j < i || !strings.Contains(page, "Ann") {
		t.Errorf("the view should show the own entry, then the added one:\n%s", page)
	}
}
