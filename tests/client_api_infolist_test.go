package tests

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

type deskTicket struct {
	ID     int
	Title  string
	Status string
	Voice  string
}

func newInfolistAPIApp(t *testing.T) *golaravel.Engine {
	t.Helper()
	records := map[string]*deskTicket{
		"1": {ID: 1, Title: "Broken clasp", Status: "open", Voice: "data:audio/webm;base64,AAAA"},
		"2": {ID: 2, Title: "Old one", Status: "closed"},
	}

	tickets := filament.NewResource[*deskTicket]("tickets")
	tickets.ModelName("Ticket").PluralModelName("Tickets")
	tickets.RecordID(func(r *deskTicket) string { return fmt.Sprint(r.ID) })
	tickets.OnFind(func(ctx *filament.Context, id string) (*deskTicket, error) {
		if r, ok := records[id]; ok {
			return r, nil
		}
		return nil, fmt.Errorf("not found")
	})
	tickets.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*deskTicket, int, error) {
		return []*deskTicket{records["1"]}, 1, nil
	})
	tickets.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return nil })
	tickets.NavigationBadge(func(ctx *filament.Context) string { return "3" })
	tickets.Table(func(tb *tables.Table[*deskTicket]) *tables.Table[*deskTicket] {
		return tb.
			Columns(tables.TextColumn[*deskTicket]("title")).
			Actions(
				tables.Action[*deskTicket]("take").
					Handle(func(ctx context.Context, r *deskTicket, data map[string]any) error { return nil }).
					Visible(func(r *deskTicket) bool { return r.Status == "open" }),
			)
	})
	tickets.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(
			infolists.TextEntry("title").Label("Title"),
			infolists.AudioEntry("voice").Label("Voice"),
		)
	})

	plain := filament.NewResource[*deskTicket]("plain")
	plain.ModelName("Plain").PluralModelName("Plains")
	plain.RecordID(func(r *deskTicket) string { return fmt.Sprint(r.ID) })
	plain.OnFind(func(ctx *filament.Context, id string) (*deskTicket, error) { return records["1"], nil })
	plain.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*deskTicket, int, error) {
		return []*deskTicket{records["1"]}, 1, nil
	})

	p := filament.NewPanel("admin").Path("/admin").
		Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &filament.PanelUser{ID: "1", Login: "admin", Name: "Admin"}, nil
			}
			return nil, fmt.Errorf("bad token")
		}).
		Resource(tickets).Resource(plain)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestFindSendsInfolist(t *testing.T) {
	app := newInfolistAPIApp(t)
	code, out := clientGet(t, app, "example.com", "/admin/api/resources/tickets/1", "good")
	if code != 200 {
		t.Fatalf("find: %d %v", code, out)
	}
	il, ok := out["infolist"].([]any)
	if !ok || len(il) != 2 {
		t.Fatalf("infolist: %v", out["infolist"])
	}
	if il[0].(map[string]any)["type"] != "text" {
		t.Errorf("first entry: %v", il[0])
	}
	url, _ := il[1].(map[string]any)["url"].(string)
	if !strings.HasSuffix(url, "/resources/tickets/1/audio/voice") {
		t.Errorf("audio url: %q", url)
	}
}

func TestFindSendsRow(t *testing.T) {
	app := newInfolistAPIApp(t)
	hasTake := func(id string) (bool, map[string]any) {
		_, out := clientGet(t, app, "example.com", "/admin/api/resources/tickets/"+id, "good")
		row, ok := out["row"].(map[string]any)
		if !ok {
			t.Fatalf("row missing: %v", out)
		}
		for _, a := range row["actions"].([]any) {
			if a == "take" {
				return true, row
			}
		}
		return false, row
	}
	open, row := hasTake("1")
	if !open || row["update"] != true {
		t.Errorf("open record row: %v", row)
	}
	if closed, _ := hasTake("2"); closed {
		t.Error("take must be absent for a closed record")
	}
}

func TestFindWithoutInfolist(t *testing.T) {
	app := newInfolistAPIApp(t)
	code, out := clientGet(t, app, "example.com", "/admin/api/resources/plain/1", "good")
	if code != 200 {
		t.Fatalf("find: %d", code)
	}
	if _, has := out["infolist"]; has {
		t.Errorf("unexpected infolist: %v", out["infolist"])
	}
	if _, has := out["row"]; !has {
		t.Error("row should still be sent")
	}
}

func TestSchemaHasInfolistAndBadge(t *testing.T) {
	app := newInfolistAPIApp(t)
	_, schema := clientGet(t, app, "example.com", "/admin/api/schema", "good")
	by := map[string]map[string]any{}
	for _, r := range schema["resources"].([]any) {
		m := r.(map[string]any)
		by[m["slug"].(string)] = m
	}
	if by["tickets"]["has_infolist"] != true || by["tickets"]["badge"] != "3" {
		t.Errorf("tickets: %v", by["tickets"])
	}
	if _, has := by["plain"]["has_infolist"]; has {
		t.Error("plain must not have has_infolist")
	}
	if _, has := by["plain"]["badge"]; has {
		t.Error("plain must not have badge")
	}
}

func TestListSendsBadge(t *testing.T) {
	app := newInfolistAPIApp(t)
	_, out := clientGet(t, app, "example.com", "/admin/api/resources/tickets", "good")
	if out["badge"] != "3" {
		t.Errorf("badge: %v", out["badge"])
	}
}
