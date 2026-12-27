package filament

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/hmmdlthf/golaravel/pkg/guide"
	gosupport "github.com/hmmdlthf/golaravel/pkg/support"
)

func suggestionTexts(h HelpChat) []string {
	var out []string
	for _, s := range h.Suggestions {
		out = append(out, s.Text)
	}
	return out
}

func TestHelpChatDefaults(t *testing.T) {
	p := NewPanel("admin")
	if h := p.helpChatFor("en"); h.Title != "Help" || h.Intro != "" ||
		!reflect.DeepEqual(suggestionTexts(h), []string{"What can I do here?", "Something looks wrong"}) {
		t.Errorf("English = %+v", h)
	}
	p.SupportGuide(&guide.Guide{})
	if h := p.helpChatFor("ar"); h.Title != "المساعدة" || len(h.Suggestions) != 3 || h.Suggestions[0].Text == "What can I do here?" {
		t.Errorf("Arabic = %+v", h)
	}
	// No panel words for the language: the chat's own, not English ones.
	if h := p.helpChatFor("ta"); h.Title != "" || len(h.Suggestions) != 0 {
		t.Errorf("Tamil = %+v", h)
	}
	if h := p.HelpChat(HelpChat{Suggestions: []HelpSuggestion{}}).helpChatFor("en"); len(h.Suggestions) != 0 {
		t.Errorf("an empty list shows %v", h.Suggestions)
	}
}

func TestHelpChatWords(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) {
		withTickets(p)
		p.Locales("en", "ar").Words(fstest.MapFS{"l/ar.json": {Data: []byte(`{"I know every screen.": "أعرف كل شاشة."}`)}}, "l")
		p.HelpChat(HelpChat{Title: "Ask us", Hello: "Good <morning>", Intro: "I know every screen.",
			Suggestions: []HelpSuggestion{{Text: "Who owes money?", Icon: "search"}}})
	}, "admin")

	_, body := webGet(t, app, "/admin/tickets", webCookie(panels["admin"]))
	chat := body[max(0, strings.Index(body, `id="gl-support"`)):]
	for _, want := range []string{"Ask us", "Good &lt;morning&gt;", "I know every screen.", "Who owes money?"} {
		if !strings.Contains(chat, want) {
			t.Errorf("web chat lacks %q", want)
		}
	}
	if _, body := webGet(t, app, "/admin/tickets?lang=ar", webCookie(panels["admin"])); !strings.Contains(body, "أعرف كل شاشة.") {
		t.Error("the Arabic web chat lacks the panel's Arabic words")
	}

	code, out := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/schema?lang=ar", token: "good"})
	support, _ := out["support"].(map[string]any)
	want := map[string]any{"title": "Ask us", "hello": "Good <morning>", "intro": "أعرف كل شاشة.",
		"suggestions": []any{map[string]any{"text": "Who owes money?", "icon": "search"}}}
	if code != http.StatusOK || !reflect.DeepEqual(support["chat"], want) {
		t.Errorf("schema = %d, chat = %v", code, support["chat"])
	}
}
