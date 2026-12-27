package filament

import (
	"encoding/json"
	"html"
	"net/http"
	"regexp"
	"strings"

	"github.com/hmmdlthf/golaravel/pkg/translation"

	"github.com/golaravel/gofilament/pkg/assets"
)

// The web engine's pages are written in English too, and translated as they
// leave the panel: their text, and the title, placeholder and aria-label of
// what is on them.
//
// What people typed is not. The renderers mark it with data-record, holding
// the name of the column or entry it is of (empty when it is of none), and it
// stays as it is unless that column is wording (wordColumn). An element with
// translate="no" is left alone, so a page of an app's own can keep a part, or
// with <html translate="no"> the whole, in the language it was written in.

var (
	recordMarkRe = regexp.MustCompile(` data-record="([^"<>]*)"`)
	labelDataRe  = regexp.MustCompile(` (data-label|data-tf|data-repeater-number|data-step-go="\d+" data-title)="([^"<>]+)"`)
	refinedRe    = regexp.MustCompile(` data-adv-fields="([^"]+)"`)
	keptPageRe   = regexp.MustCompile(`(?i)<html\b[^>]*\btranslate="no"`)
)

// translatePage translates a page, or a piece of one, of the web engine. slug
// is the resource it is of, if any.
func (p *Panel) translatePage(words *translation.Phrases, locale, slug string, page []byte) []byte {
	if keptPageRe.Match(page) {
		return page
	}
	page = recordMarkRe.ReplaceAllFunc(page, func(m []byte) []byte {
		name := html.UnescapeString(string(recordMarkRe.FindSubmatch(m)[1]))
		if name != "" && p.wordColumn(slug, name) {
			return m
		}
		return append([]byte(` translate="no"`), m...)
	})
	// labels the stylesheet and the script show: a column's name where a phone
	// has a row as a card, a wizard's step
	page = labelDataRe.ReplaceAllFunc(page, func(m []byte) []byte {
		at := labelDataRe.FindSubmatch(m)
		label := html.UnescapeString(string(at[2]))
		return []byte(" " + string(at[1]) + `="` + html.EscapeString(words.Translate(locale, label)) + `"`)
	})
	page = refinedRe.ReplaceAllFunc(page, func(m []byte) []byte {
		fields := []byte(html.UnescapeString(string(refinedRe.FindSubmatch(m)[1])))
		fields = words.TranslateJSON(locale, fields, refinedText)
		return []byte(` data-adv-fields="` + html.EscapeString(string(fields)) + `"`)
	})
	// what a script adds to the page later, such as a repeater's next row,
	// waits in a <template>, which the translator leaves alone
	page = templateTags.replace(page, "<template", "<gf-template", "</template", "</gf-template")
	page = words.TranslateHTML(locale, page)
	return templateTags.replace(page, "<gf-template", "<template", "</gf-template", "</template")
}

// refinedText is what is wording in the fields of the refined search.
var refinedText = translation.JSONText{Keys: set("label")}

type tagSwap struct{}

var templateTags tagSwap

// pageAnswers is what is wording in the answers the browser script gets:
// why something was not saved.
var pageAnswers = translation.JSONText{Keys: set("error"), Maps: set("errors")}

func (tagSwap) replace(page []byte, pairs ...string) []byte {
	return []byte(strings.NewReplacer(pairs...).Replace(string(page)))
}

// webPage reports whether a path is one of the panel's, other than its assets.
func (p *Panel) webPage(path string) bool {
	base := strings.TrimRight(p.path, "/")
	return (path == base || strings.HasPrefix(path, base+"/")) && !strings.HasPrefix(path, base+"/assets/")
}

// pageSlug is the resource a path of the panel is of: "customers" of
// /admin/customers/7/edit.
func (p *Panel) pageSlug(path string) string {
	rest := strings.TrimPrefix(strings.TrimPrefix(path, strings.TrimRight(p.path, "/")), "/")
	slug, _, _ := strings.Cut(rest, "/")
	return slug
}

// scriptWordsHTML gives the browser script (assets/filament.js) its words in
// the page's language. It is there in English too: moving to a page in
// another language replaces it.
func (p *Panel) scriptWordsHTML(ctx *Context) string {
	if len(p.locales) < 2 {
		return ""
	}
	to := map[string]string{}
	locale, words := ctx.Locale(), p.pageWords()
	if words.Has(locale) {
		ui := p.GetUITranslations(locale)
		for _, w := range assets.ScriptWords() {
			t, ok := "", false
			if p.words != nil {
				t, ok = p.words.Lookup(locale, w)
			}
			if !ok { // what a button of the Flutter app says, then any other place
				t, ok = ui[w]
			}
			if !ok {
				t, ok = words.Lookup(locale, w)
			}
			if ok && t != w {
				to[w] = t
			}
		}
	}
	b, _ := json.Marshal(to)
	return `  <meta name="filament-words" content="` + html.EscapeString(string(b)) + "\">\n"
}

// pageWriter translates the pages of the web engine. A page is written with a
// single Write; anything else, such as a stream or a file, passes as it is.
type pageWriter struct {
	http.ResponseWriter
	page func([]byte) []byte
	json func([]byte) []byte
}

func (w *pageWriter) Write(b []byte) (int, error) {
	kind, to := w.Header().Get("Content-Type"), w.page
	if strings.HasPrefix(kind, "application/json") {
		to = w.json
	} else if !strings.HasPrefix(kind, "text/html") {
		to = nil
	}
	if to == nil || w.Header().Get("Content-Length") != "" || w.Header().Get("Content-Disposition") != "" {
		return w.ResponseWriter.Write(b)
	}
	if _, err := w.ResponseWriter.Write(to(b)); err != nil {
		return 0, err
	}
	return len(b), nil
}

// Unwrap lets http.NewResponseController reach the connection.
func (w *pageWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush passes on a stream's flush.
func (w *pageWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
