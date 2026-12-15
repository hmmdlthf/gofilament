package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/infolists"
)

type apiRec struct {
	Title   string
	Status  string
	Open    bool
	Avatar  string
	When    time.Time
	Price   int
	Voice   string
	Events  []infolists.TimelineItem
	Sources []apiSource
}

type apiSource struct {
	Words string
	Clip  string
}

func stubAC() infolists.APIContext {
	return infolists.APIContext{
		Ctx:      context.Background(),
		AudioURL: func(name string, i int) string { return fmt.Sprintf("/u/%s/%d", name, i) },
	}
}

func byName(ms []map[string]any, name string) map[string]any {
	for _, m := range ms {
		if m["name"] == name {
			return m
		}
	}
	return nil
}

func TestAPIEntriesTypes(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 14, h, 0, 0, 0, time.UTC) }
	rec := &apiRec{
		Title: "Hello", Status: "open", Open: true, Avatar: "/a.png",
		When: at(9), Voice: "/v.webm",
		Events: []infolists.TimelineItem{
			{At: at(9), Title: "Opened", Color: "gray"},
			{At: at(11), Title: "Resolved", Color: "success"},
			{At: at(10), Title: "Assigned", Color: "nonsense"},
		},
	}
	il := infolists.New().Schema(
		infolists.TextEntry("When").Label("Opened at").DateTime().Weight("bold").Copyable(),
		infolists.BadgeEntry("Status").Colors(map[string]string{"open": "success"}),
		infolists.IconEntry("Open").Boolean(),
		infolists.ImageEntry("Avatar").Circular(),
		infolists.Section("Details").Columns(2).Schema(infolists.TextEntry("Title")),
		infolists.TimelineEntry("Events"),
		infolists.AudioEntry("Voice").Source(func(any) (string, string) { return "data:audio/webm;base64,AAAA", "audio/webm" }),
	)
	got := infolists.APIEntries(stubAC(), il, rec)
	if len(got) != 7 {
		t.Fatalf("want 7 entries, got %d: %v", len(got), got)
	}
	if _, err := json.Marshal(got); err != nil {
		t.Fatalf("not JSON-safe: %v", err)
	}

	text := got[0]
	if text["type"] != "text" || text["label"] != "Opened at" || text["value"] != "2026-12-14 09:00" ||
		text["weight"] != "bold" || text["copyable"] != true {
		t.Errorf("text: %v", text)
	}
	if b := got[1]; b["type"] != "badge" || b["value"] != "open" || b["color"] != "success" {
		t.Errorf("badge: %v", b)
	}
	if i := got[2]; i["type"] != "icon" || i["value"] != true || i["boolean"] != true {
		t.Errorf("icon: %v", i)
	}
	if im := got[3]; im["type"] != "image" || im["url"] != "/a.png" || im["circular"] != true {
		t.Errorf("image: %v", im)
	}
	sec := got[4]
	subs, _ := sec["entries"].([]map[string]any)
	if sec["type"] != "section" || sec["heading"] != "Details" || sec["columns"] != 2 || len(subs) != 1 || subs[0]["value"] != "Hello" {
		t.Errorf("section: %v", sec)
	}

	tl := got[5]
	items, _ := tl["items"].([]map[string]any)
	if tl["type"] != "timeline" || len(items) != 3 {
		t.Fatalf("timeline: %v", tl)
	}
	var titles []string
	for _, it := range items {
		titles = append(titles, it["title"].(string))
		if _, err := time.Parse(time.RFC3339, it["at"].(string)); err != nil {
			t.Errorf("at not RFC 3339: %v", it["at"])
		}
	}
	if strings.Join(titles, ",") != "Resolved,Assigned,Opened" {
		t.Errorf("timeline order: %v", titles)
	}
	if items[0]["color"] != "success" || items[1]["color"] != "gray" {
		t.Errorf("timeline colors: %v", items)
	}

	au := got[6]
	if au["type"] != "audio" || au["url"] != "/u/Voice/-1" || au["mime"] != "audio/webm" {
		t.Errorf("audio: %v", au)
	}
	if b, _ := json.Marshal(au); strings.Contains(string(b), "data:") {
		t.Errorf("audio leaks the source: %s", b)
	}
}

func TestAPIEntriesHidden(t *testing.T) {
	il := infolists.New().Schema(
		infolists.AudioEntry("Voice"),
		infolists.TimelineEntry("x"),
		infolists.TextEntry("Title"),
	)
	got := infolists.APIEntries(stubAC(), il, &apiRec{})
	if len(got) != 1 || got[0]["name"] != "Title" || got[0]["value"] != "" {
		t.Errorf("want only the empty text entry, got %v", got)
	}
}

func TestAPIEntriesEmptyTimelineSent(t *testing.T) {
	il := infolists.New().Schema(
		infolists.TimelineEntry("Events").Items(func(any) []infolists.TimelineItem { return nil }),
	)
	got := infolists.APIEntries(stubAC(), il, &apiRec{})
	if len(got) != 1 || got[0]["type"] != "timeline" {
		t.Fatalf("want the timeline sent, got %v", got)
	}
	b, _ := json.Marshal(got[0])
	if !strings.Contains(string(b), `"items":[]`) {
		t.Errorf("want an empty items array, got %s", b)
	}
}

func TestAPIEntriesRepeatableAudio(t *testing.T) {
	rec := &apiRec{Sources: []apiSource{{"one", "/c/0.webm"}, {"two", "/c/1.webm"}}}
	rep := infolists.RepeatableEntry("Sources").Columns(2).Schema(
		infolists.TextEntry("Words"),
		infolists.AudioEntry("Clip").Source(func(r any) (string, string) { return r.(apiSource).Clip, "audio/webm" }),
	)
	il := infolists.New().Schema(rep)
	got := infolists.APIEntries(stubAC(), il, rec)
	m := byName(got, "Sources")
	items, _ := m["items"].([][]map[string]any)
	if m["type"] != "repeatable" || m["columns"] != 2 || len(items) != 2 {
		t.Fatalf("repeatable: %v", m)
	}
	for i, want := range []string{"/u/Sources/0", "/u/Sources/1"} {
		if a := byName(items[i], "Clip"); a == nil || a["url"] != want {
			t.Errorf("item %d audio: %v", i, a)
		}
	}
	if src, mime := rep.AudioSource(context.Background(), rec, 1); src != "/c/1.webm" || mime != "audio/webm" {
		t.Errorf("AudioSource(1) = %q %q", src, mime)
	}
	if src, _ := rep.AudioSource(context.Background(), rec, 5); src != "" {
		t.Errorf("out-of-range index gave %q", src)
	}
}

type customEntry struct{ name string }

func (c customEntry) GetName() string          { return c.name }
func (c customEntry) Render(record any) string { return "" }

func TestAPIEntriesFallback(t *testing.T) {
	il := infolists.New().Schema(customEntry{"Title"}, customEntry{"Status"})
	got := infolists.APIEntries(stubAC(), il, &apiRec{Title: "Hi"})
	if len(got) != 1 || got[0]["type"] != "text" || got[0]["value"] != "Hi" || got[0]["name"] != "Title" {
		t.Errorf("fallback: %v", got)
	}
}

func TestFindAudio(t *testing.T) {
	il := infolists.New().Schema(
		infolists.TextEntry("Title"),
		infolists.AudioEntry("Voice"),
		infolists.RepeatableEntry("Sources"),
	)
	if _, ok := infolists.FindAudio(il, "Voice"); !ok {
		t.Error("audio entry not found")
	}
	if _, ok := infolists.FindAudio(il, "Sources"); !ok {
		t.Error("repeatable not found")
	}
	nested := infolists.New().Schema(infolists.Section("S").Schema(infolists.AudioEntry("Inner")))
	if _, ok := infolists.FindAudio(nested, "Inner"); !ok {
		t.Error("audio entry inside a section not found")
	}
	if _, ok := infolists.FindAudio(il, "Title"); ok {
		t.Error("text entry must not be found")
	}
	if _, ok := infolists.FindAudio(il, "Nope"); ok {
		t.Error("unknown name must not be found")
	}
}
