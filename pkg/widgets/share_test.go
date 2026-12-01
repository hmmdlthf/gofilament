package widgets_test

import (
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/widgets"
)

func TestShareWidget(t *testing.T) {
	w := widgets.NewShareWidget("Your links").Description("Pass them on").Items(func(*filament.Context) []widgets.ShareItem {
		return []widgets.ShareItem{
			{Label: "Main", URL: "https://example.com/r/abc?x=1&y=\"2\"", Message: "Try <Acme>"},
			{Label: "No URL"},
		}
	})
	if w.WidgetType() != "share" {
		t.Fatal(w.WidgetType())
	}
	dto := w.ToWidgetDTO(nil)
	items := dto["items"].([]map[string]any)
	if len(items) != 1 || items[0]["url"] != "https://example.com/r/abc?x=1&y=\"2\"" || items[0]["message"] != "Try <Acme>" {
		t.Fatalf("items: %v", items)
	}
	rows, _ := items[0]["qr"].([]string)
	if len(rows) < 21 || len(rows[0]) != len(rows) || strings.Trim(rows[4], "01") != "" || rows[4][4] != '1' || rows[0][0] != '0' {
		t.Fatalf("qr rows: %v", rows)
	}
	html := w.Render(nil)
	for _, want := range []string{"<svg ", `data-url="https://example.com/r/abc?x=1&amp;y=&#34;2&#34;"`, `data-text="Try &lt;Acme&gt;"`, "Copy link", "navigator.share"} {
		if !strings.Contains(html, want) {
			t.Fatalf("render lacks %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<Acme>") || strings.Contains(html, "No URL") {
		t.Fatal("unescaped or empty item rendered")
	}

	noQR := widgets.NewShareWidget("x").WithoutQR().Items(func(*filament.Context) []widgets.ShareItem {
		return []widgets.ShareItem{{URL: "https://e.com"}}
	})
	if _, ok := noQR.ToWidgetDTO(nil)["items"].([]map[string]any)[0]["qr"]; ok || strings.Contains(noQR.Render(nil), "<svg") {
		t.Fatal("WithoutQR still has a code")
	}
	empty := widgets.NewShareWidget("x").EmptyText("No links yet")
	if !strings.Contains(empty.Render(nil), "No links yet") || len(empty.ToWidgetDTO(nil)["items"].([]map[string]any)) != 0 {
		t.Fatal("empty")
	}
}
