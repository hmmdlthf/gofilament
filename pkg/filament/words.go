package filament

import (
	"embed"
	"io/fs"
	"net/http"
	"slices"
	"strings"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/translation"

	"github.com/golaravel/gofilament/pkg/tables"
)

// Panels are written in English: resource names, labels, headings, messages.
// Their words in other languages are looked up by the English as an answer
// leaves the panel, from its API or as a page, so nothing in a resource has to
// change:
//
//	//go:embed lang/*.json
//	var lang embed.FS // lang/ar.json: {"Customers": "العملاء", "Only {n} left": "..."}
//
//	panel.Locales("en", "ar").Words(lang, "lang")
//
// Only wording is translated (wordKeys below), never what is in records, so
// a customer called "Save" keeps the name. Plugins add the words of their
// own screens for every panel with RegisterWords.

// sharedWords are the words of gofilament itself and of plugins.
var sharedWords = translation.NewPhrases()

// sharedAppWords are the words of plugins' Flutter screens.
var sharedAppWords = translation.NewPhrases()

//go:embed lang/*.json
var ownWords embed.FS

func init() { RegisterWords(ownWords, "lang") }

// RegisterWords adds a package's words, <dir>/<locale>.json files, for the
// panels that offer those languages. Call it from init; it panics on a
// broken file.
func RegisterWords(fsys fs.FS, dir string) {
	if err := sharedWords.AddFS(fsys, dir); err != nil {
		panic(err)
	}
}

// RegisterAppWords adds the words of a package's own Flutter screens, their
// tr('...') texts, from <dir>/<locale>.json files, for every panel. They
// reach the app with gofilament_admin's own (see Panel.UITranslations). Call
// it from init; it panics on a broken file.
func RegisterAppWords(fsys fs.FS, dir string) {
	if err := sharedAppWords.AddFS(fsys, dir); err != nil {
		panic(err)
	}
}

// SharedWords are the words of RegisterWords, for pages, emails and files an
// app makes outside a panel. Read them after every package's init has run.
func SharedWords() *translation.Phrases { return sharedWords }

// Words adds the panel's own words from <dir>/<locale>.json files. They win
// over RegisterWords. It panics on a broken file.
func (p *Panel) Words(fsys fs.FS, dir string) *Panel {
	if p.words == nil {
		p.words = translation.NewPhrases()
	}
	if err := p.words.AddFS(fsys, dir); err != nil {
		panic(err)
	}
	return p
}

// WordKeys names more places in the panel's API whose text is wording, for
// the panel's own endpoints: "caption", or "steps.name" for the "name" of
// what is under "steps". "data.rules" is the column "rules" of the lists: its
// text is shown translated (row_meta display), and the row keeps its value.
// "plans.description" is that of the resource "plans" only.
func (p *Panel) WordKeys(keys ...string) *Panel {
	p.wordKeys = append(p.wordKeys, keys...)
	return p
}

// allWords are the shared words with the panel's own on top, put together
// the first time they are needed (after every Words and RegisterWords).
func (p *Panel) allWords() *translation.Phrases {
	p.wordsOnce.Do(func() {
		all := translation.NewPhrases()
		for _, from := range []*translation.Phrases{sharedWords, p.words} {
			if from == nil {
				continue
			}
			for _, loc := range from.Locales() {
				all.Add(loc, from.Lines(loc))
			}
		}
		p.mergedWords = all
	})
	return p.mergedWords
}

// pageWords are allWords and, under them, the Flutter app's own words
// (UITranslations): the web engine has the same buttons.
func (p *Panel) pageWords() *translation.Phrases {
	p.pageWordsOnce.Do(func() {
		all := translation.NewPhrases()
		for _, loc := range p.locales {
			ui := map[string]string{}
			for en, to := range p.GetUITranslations(loc) {
				if !strings.Contains(en, "{") { // a pattern of the app's is for a place of the app's
					ui[en] = to
				}
			}
			if len(ui) > 0 {
				all.Add(loc, ui)
			}
		}
		for _, loc := range p.allWords().Locales() {
			all.Add(loc, p.allWords().Lines(loc))
		}
		p.mergedPageWords = all
	})
	return p.mergedPageWords
}

// pageWord is a text of a page that is put together before it is translated,
// such as the title in the browser's tab.
func (p *Panel) pageWord(ctx *Context, english string) string {
	return p.pageWords().Translate(ctx.Locale(), english)
}

func (c *Context) pageWord(english string) string {
	if c == nil || c.panel == nil {
		return english
	}
	return c.panel.pageWord(c, english)
}

// Word returns English text in the request's language, for pages and files a
// panel makes itself (the API's answers are translated on their own).
func (c *Context) Word(english string) string {
	if c == nil || c.panel == nil {
		return english
	}
	return c.panel.Word(c.Locale(), english)
}

// Word returns English text in locale: the panel's own word, a plugin's, or
// the English.
func (p *Panel) Word(locale, english string) string {
	return p.allWords().Translate(locale, english)
}

// wordText is where the wording is in the API's answers.
var wordText = translation.JSONText{
	Keys: set(
		"label", "labels", "title", "subtitle", "heading", "subheading", "description", "helper_text", "help",
		"hint", "placeholder", "tooltip", "message", "error", "text", "texts", "note", "notice", "warning", "button", "confirm",
		"modal_heading", "modal_description", "modal_submit", "add_label", "key_label", "value_label", "empty_text", "empty_heading",
		"empty_description", "group", "folder", "model_name", "plural_model_name", "singular", "plural", "change_caption",
		"unit_label", "cta_text", "caption", "suffix_label", "about", "reason_label",
		"navigation.name", "options.name", "stats.value",
		"rows.kind", "rows.last_sold",
	),
	Maps: set("errors", "options", "option_labels", "filters"),
	Skip: set("data", "record", "records", "state", "rows", "values", "translations", "ui_translations", "locale_labels",
		"brand", "features", "tenants", "user", "changes", "old", "new", "messages", "notifications"),
	Only: set("datasets", "labels", "_meta", "resource_meta.*"),
}

// wordColumns are the list columns whose text is wording in every panel.
var wordColumns = set("status", "state", "section", "account_type", "status_label", "type_label", "kind_label", "renews",
	"trial", "active", "enabled", "in_use", "schedule", "everyone", "locked_through", "year_start", "lost", "real",
	"driver_label", "every")

// wordColumn reports whether what a list shows in a column is wording.
func (p *Panel) wordColumn(slug, name string) bool {
	return wordColumns[name] || slices.Contains(p.wordKeys, "data."+name) || slices.Contains(p.wordKeys, slug+"."+name)
}

// columnWords adds to a row's display texts those of its wording columns, in
// the request's language. The row itself keeps its values: forms, colours and
// filters go by them.
func columnWords[T any](ctx *Context, slug string, tbl *tables.Table[T], rec T, display map[string]string) map[string]string {
	p := ctx.Panel()
	if p == nil || !p.allWords().Has(ctx.Locale()) {
		return display
	}
	for _, col := range tbl.GetColumns() {
		name := col.GetName()
		if !p.wordColumn(slug, name) {
			continue
		}
		text, computed := display[name]
		if !computed {
			v, ok := tbl.ExtractFieldValue(rec, name).(string)
			if !ok || v == "" {
				continue
			}
			if o, ok := col.(interface{ ValueLabels() map[string]string }); ok && o.ValueLabels()[v] != "" {
				continue // shown by its label
			}
			text = v
		}
		to := ctx.Word(text)
		if to == text {
			continue
		}
		if display == nil {
			display = map[string]string{}
		}
		display[name] = to
	}
	return display
}

// entryWords puts the badges and the wording entries of a record's view in the
// request's language: a view is only read, so the text itself changes.
func entryWords(ctx *Context, slug string, entries []map[string]any) {
	p := ctx.Panel()
	if p == nil || !p.allWords().Has(ctx.Locale()) {
		return
	}
	for _, e := range entries {
		name, _ := e["name"].(string)
		if v, ok := e["value"].(string); ok && (e["type"] == "badge" || p.wordColumn(slug, name)) {
			e["value"] = ctx.Word(v)
		}
		for _, inner := range []string{"entries", "items"} {
			switch list := e[inner].(type) {
			case []map[string]any:
				entryWords(ctx, slug, list)
			case [][]map[string]any:
				for _, row := range list {
					entryWords(ctx, slug, row)
				}
			}
		}
	}
}

func set(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// wordMiddleware translates the answers of the panel's API, and the pages of
// the web engine (words_html.go), for a request in another language than
// English.
func (p *Panel) wordMiddleware() gcontext.HandlerFunc {
	what := wordText
	if len(p.wordKeys) > 0 {
		what.Keys = set(slices.DeleteFunc(slices.Clone(p.wordKeys), func(k string) bool {
			return strings.HasPrefix(k, "data.") // see columnWords
		})...)
		for k := range wordText.Keys {
			what.Keys[k] = true
		}
	}
	api := strings.TrimRight(p.path, "/") + "/api"
	return func(c *gcontext.Context) error {
		if c.Request == nil || c.Request.URL == nil || c.Request.Method == http.MethodOptions {
			return nil
		}
		path := c.Request.URL.Path
		inAPI := path == api || strings.HasPrefix(path, api+"/")
		if !inAPI && (p.IsFlutter() || !p.webPage(path)) {
			return nil
		}
		ctx := &Context{Context: c, panel: p}
		p.resolveLocale(ctx)
		locale, words := ctx.Locale(), p.allWords()
		if !inAPI {
			words = p.pageWords()
		}
		if !words.Has(locale) {
			return nil
		}
		if !inAPI {
			slug := p.pageSlug(path)
			c.Response.ResponseWriter = &pageWriter{ResponseWriter: c.Response.ResponseWriter, page: func(b []byte) []byte {
				return p.translatePage(words, locale, slug, b)
			}, json: func(b []byte) []byte { return words.TranslateJSON(locale, b, pageAnswers) }}
			return nil
		}
		c.Response.ResponseWriter = &wordWriter{ResponseWriter: c.Response.ResponseWriter, translate: func(b []byte) []byte {
			return words.TranslateJSON(locale, b, what)
		}}
		return nil
	}
}

// wordWriter translates JSON answers. The router writes one with a single
// Write; anything else, such as a stream or a file, passes as it is.
type wordWriter struct {
	http.ResponseWriter
	translate func([]byte) []byte
}

func (w *wordWriter) Write(b []byte) (int, error) {
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || w.Header().Get("Content-Length") != "" {
		return w.ResponseWriter.Write(b)
	}
	if _, err := w.ResponseWriter.Write(w.translate(b)); err != nil {
		return 0, err
	}
	return len(b), nil
}

// Unwrap lets http.NewResponseController reach the connection.
func (w *wordWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush passes on a stream's flush.
func (w *wordWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
