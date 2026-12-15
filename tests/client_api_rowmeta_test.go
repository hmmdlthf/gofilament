package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

type metaTicket struct {
	ID    int
	Title string
	Voice string `json:"-"` // kept out of the list answer, like a stored recording
}

func newRowMetaApp(t *testing.T) *golaravel.Engine {
	t.Helper()
	rec := &metaTicket{ID: 1, Title: "Broken clasp", Voice: "data:audio/webm;base64,AAAA"}

	res := filament.NewResource[*metaTicket]("tickets")
	res.ModelName("Ticket").PluralModelName("Tickets")
	res.RecordID(func(r *metaTicket) string { return fmt.Sprint(r.ID) })
	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*metaTicket, int, error) {
		return []*metaTicket{rec}, 1, nil
	})
	res.Table(func(tb *tables.Table[*metaTicket]) *tables.Table[*metaTicket] {
		return tb.Columns(
			tables.TextColumn[*metaTicket]("title"),
			tables.TextColumn[*metaTicket]("waiting").Value(func(r *metaTicket) any { return "Waiting since 10:00" }),
			// computed, but the text equals the record's own field
			tables.TextColumn[*metaTicket]("same").Value(func(r *metaTicket) any { return "" }),
			tables.AudioColumn[*metaTicket]("voice").Source(func(r *metaTicket) (string, string) { return r.Voice, "audio/webm" }),
		)
	})

	p := filament.NewPanel("admin").Path("/admin").
		Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &filament.PanelUser{ID: "1", Login: "admin", Name: "Admin"}, nil
			}
			return nil, fmt.Errorf("bad token")
		}).
		Resource(res)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestRowMetaDisplay(t *testing.T) {
	app := newRowMetaApp(t)
	code, out := clientGet(t, app, "example.com", "/admin/api/resources/tickets", "good")
	if code != 200 {
		t.Fatalf("list: %d %v", code, out)
	}
	meta := out["row_meta"].(map[string]any)["1"].(map[string]any)
	display, ok := meta["display"].(map[string]any)
	if !ok {
		t.Fatalf("display missing: %v", meta)
	}
	if len(display) != 1 || display["waiting"] != "Waiting since 10:00" {
		t.Errorf("only the computed column belongs in display: %v", display)
	}
}

func TestRowMetaAudio(t *testing.T) {
	app := newRowMetaApp(t)
	code, out := clientGet(t, app, "example.com", "/admin/api/resources/tickets", "good")
	if code != 200 {
		t.Fatalf("list: %d %v", code, out)
	}
	meta := out["row_meta"].(map[string]any)["1"].(map[string]any)
	voice, ok := meta["audio"].(map[string]any)["voice"].(map[string]any)
	if !ok {
		t.Fatalf("audio missing: %v", meta)
	}
	if url, _ := voice["url"].(string); !strings.HasSuffix(url, "/resources/tickets/1/audio/voice") {
		t.Errorf("audio url: %v", voice["url"])
	}
	if voice["mime"] != "audio/webm" {
		t.Errorf("mime: %v", voice["mime"])
	}
	if _, has := voice["src"]; has {
		t.Errorf("src must not be sent: %v", voice)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "base64") {
		t.Errorf("list answer carries the recording: %s", raw)
	}
}

// wrapped is a row type whose JSON keys are Go field names, and whose id
// lives in a nested struct, like the desk's rows.
type wrapped struct {
	Inner  *struct{ ID string }
	Title  string
	Count  int
	Stage  string
	Secret string `json:"-"`
}

// tagged already answers with the keys the client reads.
type tagged struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Note  string `json:"note,omitempty"`
}

func newClientRowsApp(t *testing.T) *golaravel.Engine {
	t.Helper()
	w := &wrapped{Inner: &struct{ ID string }{ID: "w-1"}, Title: "Wrapped row", Stage: "draft", Secret: "s3cret"}
	wres := filament.NewResource[*wrapped]("wrapped")
	wres.RecordID(func(r *wrapped) string { return r.Inner.ID })
	wres.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*wrapped, int, error) {
		return []*wrapped{w}, 1, nil
	})
	wres.Table(func(tb *tables.Table[*wrapped]) *tables.Table[*wrapped] {
		return tb.Columns(
			tables.TextColumn[*wrapped]("title"),
			tables.TextColumn[*wrapped]("count"), // zero: nothing to add
			// computed, text equal to the field: the client needs the field
			tables.TextColumn[*wrapped]("stage").Value(func(r *wrapped) any { return r.Stage }),
			// computed, text in row_meta display: the field is never copied
			tables.TextColumn[*wrapped]("secret").Value(func(r *wrapped) any { return "hidden" }),
		)
	})

	tg := &tagged{ID: 7, Title: "Tagged row"}
	tres := filament.NewResource[*tagged]("tagged")
	tres.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*tagged, int, error) {
		return []*tagged{tg}, 1, nil
	})
	tres.Table(func(tb *tables.Table[*tagged]) *tables.Table[*tagged] {
		return tb.Columns(tables.TextColumn[*tagged]("title"), tables.TextColumn[*tagged]("note"))
	})

	p := filament.NewPanel("admin").Path("/admin").
		Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &filament.PanelUser{ID: "1", Login: "admin", Name: "Admin"}, nil
			}
			return nil, fmt.Errorf("bad token")
		}).
		Resource(wres).Resource(tres)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app
}

// A list row whose JSON has no "id" or column keys still reaches the client
// with the row_meta id under "id" and each column's value under its name.
func TestListRowsCarryClientKeys(t *testing.T) {
	app := newClientRowsApp(t)
	code, out := clientGet(t, app, "example.com", "/admin/api/resources/wrapped", "good")
	if code != 200 {
		t.Fatalf("list: %d %v", code, out)
	}
	row := out["data"].([]any)[0].(map[string]any)
	if row["id"] != "w-1" {
		t.Errorf("id = %v, want w-1: %v", row["id"], row)
	}
	if _, ok := out["row_meta"].(map[string]any)["w-1"]; !ok {
		t.Errorf("row_meta not keyed by w-1: %v", out["row_meta"])
	}
	if row["title"] != "Wrapped row" {
		t.Errorf("title = %v, want Wrapped row: %v", row["title"], row)
	}
	if _, has := row["count"]; has {
		t.Errorf("a zero value needs no copy: %v", row)
	}
	if row["stage"] != "draft" {
		t.Errorf("stage = %v, want draft: %v", row["stage"], row)
	}
	if _, has := row["secret"]; has {
		t.Errorf("a column shown through display must not copy its field: %v", row)
	}
	if row["Title"] != "Wrapped row" {
		t.Errorf("the record's own keys stay: %v", row)
	}
}

// Rows that already carry the client's keys answer exactly as before.
func TestListRowsWithClientKeysUnchanged(t *testing.T) {
	app := newClientRowsApp(t)
	code, out := clientGet(t, app, "example.com", "/admin/api/resources/tagged", "good")
	if code != 200 {
		t.Fatalf("list: %d %v", code, out)
	}
	row := out["data"].([]any)[0].(map[string]any)
	if len(row) != 2 || row["id"] != float64(7) || row["title"] != "Tagged row" {
		t.Errorf("tagged row changed: %v", row)
	}
}

// A feature-gated-off ValueUsing column never reaches the client: not on
// the first row of a list page (evaluated before anything else applies the
// table's gates) nor on any other.
func TestListRowsLeaveOutGatedContextColumns(t *testing.T) {
	rows := []*tagged{{ID: 1, Title: "One"}, {ID: 2, Title: "Two"}}
	res := filament.NewResource[*tagged]("gated")
	res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*tagged, int, error) {
		return rows, len(rows), nil
	})
	res.Table(func(tb *tables.Table[*tagged]) *tables.Table[*tagged] {
		return tb.Columns(
			tables.TextColumn[*tagged]("title"),
			tables.TextColumn[*tagged]("margin").
				ValueUsing(func(ctx context.Context, r *tagged) any { return "secret-margin" }).
				RequiresFeature(func(ctx context.Context) bool { return false }),
		)
	})
	p := filament.NewPanel("admin").Path("/admin").
		Engine(filament.EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *filament.Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &filament.PanelUser{ID: "1", Login: "admin", Name: "Admin"}, nil
			}
			return nil, fmt.Errorf("bad token")
		}).
		Resource(res)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}

	code, out := clientGet(t, app, "example.com", "/admin/api/resources/gated", "good")
	if code != 200 {
		t.Fatalf("list: %d %v", code, out)
	}
	for i, r := range out["data"].([]any) {
		row := r.(map[string]any)
		if _, has := row["margin"]; has {
			t.Errorf("row %d carries the gated-off column: %v", i, row)
		}
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "secret-margin") {
		t.Errorf("list answer carries a gated-off value: %s", raw)
	}
}
