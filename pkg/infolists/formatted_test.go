package infolists

import (
	"strings"
	"testing"
	"time"
)

func TestFormattedHTML(t *testing.T) {
	for in, want := range map[string]string{
		"Open **Students**, then <b>Fees</b>.": "<p>Open <strong>Students</strong>, then &lt;b&gt;Fees&lt;/b&gt;.</p>",
		"Two ways:\n- **One**\n- Two\n  more":  "<p>Two ways:</p><ul><li><strong>One</strong></li><li>Two<br>more</li></ul>",
		"1. a\n\n2. b\n\nDone":                 "<ol><li>a</li><li>b</li></ol><p>Done</p>",
		"3) c":                                 `<ol start="3"><li>c</li></ol>`,
		"## Fees **due**\nPay":                 "<p><strong>Fees due</strong></p><p>Pay</p>",
		"2 ** 3 ** 4":                          "<p>2 ** 3 ** 4</p>",
		"":                                     "",
	} {
		if got := formattedHTML(in); got != want {
			t.Errorf("formattedHTML(%q)\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestFormattedTextEntry(t *testing.T) {
	rec := struct {
		Body string `json:"body"`
	}{"# Terms\n**Pay** <b>"}
	e := TextEntry("body").Formatted()
	if out := e.Render(rec); !strings.Contains(out, "<strong>Terms</strong>") || !strings.Contains(out, "<strong>Pay</strong> &lt;b&gt;") {
		t.Errorf("entry = %s", out)
	}
	if m, _ := e.APIData(APIContext{}, rec); m["formatted"] != true {
		t.Errorf("api = %v", m)
	}
}

func TestTimelineFormatsOnlyWhatIsMarked(t *testing.T) {
	tl := TimelineEntry("events").Items(func(any) []TimelineItem {
		return []TimelineItem{
			{At: time.Now(), Title: "Assistant", Body: "Open **Fees**", Formatted: true},
			{At: time.Now(), Title: "Customer", Body: "Is **this** it?"},
		}
	})
	out := tl.Render(nil)
	if !strings.Contains(out, "Open <strong>Fees</strong>") || !strings.Contains(out, "Is **this** it?") {
		t.Errorf("timeline = %s", out)
	}
	m, _ := tl.APIData(APIContext{}, nil)
	for _, it := range m["items"].([]map[string]any) {
		if (it["title"] == "Assistant") != (it["formatted"] == true) {
			t.Errorf("item = %v", it)
		}
	}
}
