package tests

import (
	"strings"
	"testing"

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
