package tests

import (
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

type recording struct {
	URL  string
	Mime string
}

func TestAudioEntryAndColumn(t *testing.T) {
	src := func(r *recording) (string, string) { return r.URL, r.Mime }
	entry := infolists.AudioEntry("voice").Label("Voice note").Source(func(rec any) (string, string) {
		return src(rec.(*recording))
	})
	column := tables.AudioColumn[*recording]("voice").Label("Voice note").Source(src)
	render := map[string]func(r *recording) string{
		"entry":  func(r *recording) string { return entry.Render(r) },
		"column": func(r *recording) string { return column.RenderCell(r, nil) },
	}

	for name, draw := range render {
		out := draw(&recording{URL: "/files/a.webm?x=1&y=2", Mime: "audio/webm"})
		if !strings.Contains(out, `<audio controls preload="none"`) {
			t.Errorf("%s: no audio player:\n%s", name, out)
		}
		if !strings.Contains(out, `src="/files/a.webm?x=1&amp;y=2"`) || !strings.Contains(out, `type="audio/webm"`) {
			t.Errorf("%s: src or type missing or unescaped:\n%s", name, out)
		}

		if out := draw(&recording{}); strings.Contains(out, "<audio") {
			t.Errorf("%s: an empty source must render no player:\n%s", name, out)
		}

		out = draw(&recording{URL: `x"><script>alert(1)</script>`, Mime: `audio/ogg"><b>`})
		if strings.Contains(out, "<script>") || strings.Contains(out, "<b>") || !strings.Contains(out, `src="x&#34;&gt;&lt;script&gt;`) {
			t.Errorf("%s: src and mime must be escaped:\n%s", name, out)
		}
	}

	if out := entry.Render(&recording{URL: "/a.mp3", Mime: "audio/mpeg"}); !strings.Contains(out, "Voice note") {
		t.Errorf("entry label missing:\n%s", out)
	}
	if column.FormatLabel() != "Voice note" {
		t.Errorf("column label: %q", column.FormatLabel())
	}
}

func TestTimelineEntry(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 14, h, 30, 0, 0, time.UTC) }
	items := []infolists.TimelineItem{
		{At: at(9), Title: "Opened", Body: "By <i>the customer</i>", Color: "gray"},
		{At: at(11), Title: "<b>Resolved</b>", Color: "success"},
		{At: at(10), Title: "Assigned", Body: "To Kamal"},
	}
	entry := infolists.TimelineEntry("history").Label("History").Items(func(record any) []infolists.TimelineItem {
		return items
	})
	out := entry.Render(nil)

	resolved := strings.Index(out, "&lt;b&gt;Resolved&lt;/b&gt;")
	assigned := strings.Index(out, "Assigned")
	opened := strings.Index(out, "Opened")
	if resolved < 0 || assigned < 0 || opened < 0 || !(resolved < assigned && assigned < opened) {
		t.Fatalf("items should be newest first (resolved %d, assigned %d, opened %d):\n%s", resolved, assigned, opened, out)
	}
	if strings.Contains(out, "<b>") || strings.Contains(out, "<i>") {
		t.Errorf("titles and bodies must be escaped:\n%s", out)
	}
	if !strings.Contains(out, "2026-12-14 11:30") || !strings.Contains(out, "History") {
		t.Errorf("time or label missing:\n%s", out)
	}
	if items[0].Title != "Opened" {
		t.Errorf("rendering must not reorder the caller's items")
	}

	empty := infolists.TimelineEntry("history").Items(func(record any) []infolists.TimelineItem { return nil }).Render(nil)
	if !strings.Contains(empty, "Nothing yet") {
		t.Errorf("no items should say so:\n%s", empty)
	}
}
