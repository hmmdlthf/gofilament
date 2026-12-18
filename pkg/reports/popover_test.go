package reports

import (
	"regexp"
	"strings"
	"testing"
)

var controlsRE = regexp.MustCompile(`aria-controls="([^"]+)"`)

func TestInfoMarkup(t *testing.T) {
	out := string(Info("Collected", HTML("<p>x</p>")))
	for _, want := range []string{`class="rp-info"`, `aria-label="How this is worked out"`, `aria-expanded="false"`, `>Collected<`, `<p>x</p>`, ` hidden`} {
		if !strings.Contains(out, want) {
			t.Errorf("Info lacks %s: %s", want, out)
		}
	}
	m := controlsRE.FindStringSubmatch(out)
	if m == nil || !strings.Contains(out, `id="`+m[1]+`"`) {
		t.Errorf("the panel's id is not the button's aria-controls: %s", out)
	}
	if bad := string(Info("<b>", "")); strings.Contains(bad, "<b>") {
		t.Errorf("Info wrote the title unescaped: %s", bad)
	}
}

func TestPopoverURL(t *testing.T) {
	out := string(PopoverURL("Ann Perera", "Ann", "/x?a=1&b=2"))
	if !strings.Contains(out, `data-rp-pop-src="/x?a=1&amp;b=2"`) {
		t.Errorf("no escaped source: %s", out)
	}
	if !strings.Contains(out, "Ann Perera") || !strings.Contains(out, `class="rp-pop-trigger"`) {
		t.Errorf("no trigger: %s", out)
	}
}

func TestPopoverKeepsLinks(t *testing.T) {
	withLink := string(Popover(HTML(`<a href="/s">Ann</a>`), "Ann", ""))
	if strings.Contains(withLink, `tabindex`) {
		t.Errorf("a trigger holding a link must not take focus itself: %s", withLink)
	}
	if !strings.Contains(withLink, `<a href="/s">Ann</a>`) {
		t.Errorf("the link was lost: %s", withLink)
	}
	plain := string(Popover("Ann", "Ann", ""))
	if !strings.Contains(plain, `tabindex="0"`) {
		t.Errorf("a plain-text trigger must be focusable: %s", plain)
	}
}

func TestTileInfoOutsideLink(t *testing.T) {
	out := Tiles(Tile{Label: "Receivables", Value: "1", URL: "/r", Info: "<p>why</p>"})
	end := strings.Index(out, "</a>")
	info := strings.Index(out, "rp-info")
	if end < 0 || info < end {
		t.Errorf("the explanation button must follow the tile's link: %s", out)
	}
	if !strings.Contains(out, `class="rp-tile rp-tile-info"`) || !strings.Contains(out, `class="rp-tile-link" href="/r"`) {
		t.Errorf("tile markup: %s", out)
	}
	plain := Tiles(Tile{Label: "Students", Value: "2", Info: "<p>why</p>"})
	if strings.Contains(plain, "<a") || !strings.Contains(plain, "rp-info") {
		t.Errorf("tile without a link: %s", plain)
	}
}

func TestTileWithoutInfoUnchanged(t *testing.T) {
	want := `<div class="rp-tiles"><a class="rp-tile" href="/a"><div class="rp-tile-label">A</div><div class="rp-tile-row"><div class="rp-tile-value">1</div></div></a></div>`
	if got := Tiles(Tile{Label: "A", Value: "1", URL: "/a"}); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestPopoverIDsUnique(t *testing.T) {
	a := controlsRE.FindStringSubmatch(string(Info("A", "")))
	b := controlsRE.FindStringSubmatch(string(Info("B", "")))
	if a == nil || b == nil || a[1] == b[1] {
		t.Errorf("ids not unique: %v %v", a, b)
	}
}
