package tests

import (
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
