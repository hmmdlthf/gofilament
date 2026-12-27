package filament

import (
	gosupport "github.com/hmmdlthf/golaravel/pkg/support"
)

// HelpChat is what the panel's help chat says before anyone wrote: see
// Panel.HelpChat. Write it in English; it is shown in the user's language
// when the panel has the words for it (Panel.Words).
type HelpChat struct {
	Title string // the header; default "Help"
	Hello string // default: the chat's own, "What are you looking for?"
	Intro string // the line below Hello; default: the chat's own

	// Suggestions are questions to press; three or four read best. Nil shows
	// a few that fit every panel, an empty list none.
	Suggestions []HelpSuggestion
}

// HelpSuggestion is a question a new help chat offers. Pressing it asks Text.
type HelpSuggestion struct {
	Text string
	Icon string // "search", "way", "flag", "book" or "chat" (the default)
}

// HelpChat sets the words of a new help chat (EnableSupport), in the web
// panel and in the Flutter admin:
//
//	panel.HelpChat(filament.HelpChat{
//		Intro: "I can explain a figure, find a screen, or show you the way.",
//		Suggestions: []filament.HelpSuggestion{
//			{Text: "Which customers still owe money?", Icon: "search"},
//			{Text: "Show me how to close a month", Icon: "way"},
//		},
//	})
func (p *Panel) HelpChat(h HelpChat) *Panel {
	p.helpChat = h
	return p
}

// helpChatFor is the help chat's wording in locale. What stays empty is the
// chat's own wording, which it has in more languages than the panel.
func (p *Panel) helpChatFor(locale string) HelpChat {
	h := p.helpChat
	given := func(text string) string {
		if text == "" {
			return ""
		}
		return p.Word(locale, text)
	}
	// The panel's defaults appear only where they are not English by accident.
	own := func(text string) string {
		if to := p.Word(locale, text); to != text || locale == "" || locale == "en" {
			return to
		}
		return ""
	}
	out := HelpChat{Title: given(h.Title), Hello: given(h.Hello), Intro: given(h.Intro)}
	if out.Title == "" {
		out.Title = own("Help")
	}
	suggestions, say := h.Suggestions, given
	if suggestions == nil {
		say = own
		suggestions = []HelpSuggestion{{Text: "What can I do here?", Icon: "search"}}
		if p.supportGuide != nil {
			suggestions = append(suggestions, HelpSuggestion{Text: "Show me how to add something", Icon: "way"})
		}
		suggestions = append(suggestions, HelpSuggestion{Text: "Something looks wrong", Icon: "flag"})
	}
	for _, s := range suggestions {
		if text := say(s.Text); text != "" {
			out.Suggestions = append(out.Suggestions, HelpSuggestion{Text: text, Icon: s.Icon})
		}
	}
	return out
}

// widgetProps are the words for GoLaravel's chat widget.
func (h HelpChat) widgetProps() gosupport.WidgetProps {
	w := gosupport.WidgetProps{Title: h.Title, Hello: h.Hello, Intro: h.Intro}
	for _, s := range h.Suggestions {
		w.Suggestions = append(w.Suggestions, gosupport.Suggestion{Text: s.Text, Icon: s.Icon})
	}
	return w
}

// schema is the words for the Flutter admin (schema support.chat).
func (h HelpChat) schema() map[string]any {
	out := map[string]any{}
	for key, text := range map[string]string{"title": h.Title, "hello": h.Hello, "intro": h.Intro} {
		if text != "" {
			out[key] = text
		}
	}
	list := make([]map[string]any, 0, len(h.Suggestions))
	for _, s := range h.Suggestions {
		list = append(list, map[string]any{"text": s.Text, "icon": s.Icon})
	}
	out["suggestions"] = list
	return out
}
