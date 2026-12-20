package infolists

import (
	"strings"
	"testing"
	"time"
)

// Text entries and timelines take their text colours from filament.css
// classes, which switch in dark mode; an inline dark grey would stay dark
// on the dark background.
func TestEntryTextColoursComeFromClasses(t *testing.T) {
	text := TextEntry("name").Render(map[string]any{"name": "Ana"})
	if !strings.Contains(text, `class="filament-entry-value"`) || strings.Contains(text, "var(--gray-900)") {
		t.Errorf("text entry value: %s", text)
	}
	tl := TimelineEntry("events").Items(func(any) []TimelineItem {
		return []TimelineItem{{At: time.Now(), Title: "Cara · Customer", Body: "Where is my order?"}}
	}).Render(nil)
	for _, class := range []string{"filament-timeline-title", "filament-timeline-body"} {
		if !strings.Contains(tl, `class="`+class+`"`) {
			t.Errorf("timeline lacks %s: %s", class, tl)
		}
	}
	if strings.Contains(tl, "var(--gray-900)") || strings.Contains(tl, "var(--gray-700)") {
		t.Errorf("timeline sets a dark grey inline: %s", tl)
	}
}
