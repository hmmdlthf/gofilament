package reports

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Popovers explain a figure in place. Info is a small ⓘ button that opens
// a panel on click; Popover and PopoverURL open a panel when the pointer
// rests on any text (a table cell, a name), or on a tap or Enter. The panel
// is in the page (Info, Popover) or fetched from a URL the first time it
// opens (PopoverURL), which must answer an HTML fragment. filament.js does
// the opening, placing and fetching.

var popSeq atomic.Uint64

func popID() string { return fmt.Sprintf("rp-pop-%d", popSeq.Add(1)) }

func popPanel(id, title string, body HTML) string {
	return fmt.Sprintf(`<div class="rp-pop" id="%s" role="dialog" aria-label="%s" hidden><div class="rp-pop-title">%s</div><div class="rp-pop-body">%s</div></div>`,
		id, esc(title), esc(title), body)
}

// Info is an ⓘ button whose panel holds title and body.
func Info(title string, body HTML) HTML {
	id := popID()
	return HTML(fmt.Sprintf(`<button type="button" class="rp-info" aria-label="How this is worked out" aria-expanded="false" aria-controls="%s" data-rp-pop="%s">i</button>`, id, id) +
		popPanel(id, title, body))
}

// Popover opens title and body from trigger: on hover with a mouse, on a
// tap, or on Enter. A trigger holding a link keeps it: a mouse click still
// follows the link, a tap opens the panel.
func Popover(trigger HTML, title string, body HTML) HTML {
	return popover(trigger, title, body, "")
}

// PopoverURL is a Popover whose body is fetched from url (same origin, an
// HTML fragment) the first time it opens.
func PopoverURL(trigger HTML, title, url string) HTML {
	return popover(trigger, title, "", url)
}

func popover(trigger HTML, title string, body HTML, url string) HTML {
	id := popID()
	attrs := fmt.Sprintf(` data-rp-pop="%s" aria-expanded="false" aria-controls="%s"`, id, id)
	t := string(trigger)
	if !strings.Contains(t, "<a ") && !strings.Contains(t, "<button") {
		attrs += ` tabindex="0" role="button"`
	}
	if url != "" {
		attrs += fmt.Sprintf(` data-rp-pop-src="%s"`, esc(url))
	}
	return HTML(fmt.Sprintf(`<span class="rp-pop-trigger"%s>%s</span>`, attrs, t) + popPanel(id, title, body))
}
