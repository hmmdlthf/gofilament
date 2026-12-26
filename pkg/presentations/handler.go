package presentations

import (
	"bytes"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

// Options configure the served decks.
type Options struct {
	// Index lists every deck at the prefix itself; off by default, so decks
	// are only found by their link.
	Index bool
	// IndexTitle heads the list; default "Presentations".
	IndexTitle string
	// Robots is the robots meta directive of every deck page. Default:
	// "noindex" when Index is off (decks are only meant to be found by
	// their link), nothing when it is on. "-" sends no tag.
	Robots string
	// RefParam is the query parameter that carries a referral code into the
	// deck's action links; default "ref".
	RefParam string
	// Brand, when set, returns the branding for one request (a tenant's or
	// an affiliate's own name, logo, colours and contact), or nil for the
	// deck's own.
	Brand func(r *http.Request, d *Deck) *Branding
	// Prepare, when set, returns the deck to show for one request, such as
	// one with today's prices of the seller who shares it, or nil for "not
	// found". It must not change d, which everyone shares: start from
	// d.Map(nil), a copy.
	Prepare func(r *http.Request, d *Deck) *Deck
}

// Handler serves a library under prefix: prefix + "/<slug>" is a deck,
// prefix + "/<slug>/assets/<file>" its pictures, and prefix itself the list
// when Options.Index is on. Use it with net/http; Mount puts it on a
// golaravel router.
func Handler(lib *Library, prefix string, o Options) http.Handler {
	prefix = "/" + strings.Trim(prefix, "/")
	if prefix == "/" {
		prefix = ""
	}
	if o.RefParam == "" {
		o.RefParam = "ref"
	}
	if o.IndexTitle == "" {
		o.IndexTitle = "Presentations"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rest, ok := strings.CutPrefix(r.URL.Path, prefix)
		if !ok {
			http.NotFound(w, r)
			return
		}
		rest = strings.Trim(rest, "/")
		if rest == "" {
			if !o.Index {
				http.NotFound(w, r)
				return
			}
			serveIndex(w, lib, prefix, o)
			return
		}
		slug, file, _ := strings.Cut(rest, "/")
		d, ok := lib.Deck(slug)
		if !ok {
			http.NotFound(w, r)
			return
		}
		if file != "" {
			serveAsset(w, r, lib, file)
			return
		}
		// A trailing slash would break the relative assets/ links.
		if strings.HasSuffix(r.URL.Path, "/") {
			u := *r.URL
			u.Path = strings.TrimRight(u.Path, "/")
			http.Redirect(w, r, u.String(), http.StatusMovedPermanently)
			return
		}
		if o.Prepare != nil {
			if d = o.Prepare(r, d); d == nil {
				http.NotFound(w, r)
				return
			}
		}
		ro := RenderOptions{RefParam: o.RefParam, AssetBase: slug + "/assets/", URL: pageURL(r), Robots: o.Robots}
		if ro.Robots == "" && !o.Index {
			ro.Robots = "noindex"
		}
		if ref := r.URL.Query().Get(o.RefParam); ValidRef(ref) {
			ro.Ref = ref
		}
		if o.Brand != nil {
			ro.Branding = o.Brand(r, d)
		}
		page, err := Render(d, ro)
		if err != nil {
			http.Error(w, "the presentation could not be drawn", http.StatusInternalServerError)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' https: http: data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
		_, _ = w.Write(page)
	})
}

func serveAsset(w http.ResponseWriter, r *http.Request, lib *Library, file string) {
	name, ok := strings.CutPrefix(file, "assets/")
	if !ok || lib.assets == nil || name == "" || strings.Contains(name, "..") || !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(lib.assets, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if path.Ext(name) == ".svg" {
		// SVG can carry scripts: serve it as a download-safe image only.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func serveIndex(w http.ResponseWriter, lib *Library, prefix string, o Options) {
	type row struct {
		Href, Title, Description, Product string
		Brand                             template.CSS
	}
	var rows []row
	for _, d := range lib.Decks() {
		b := d.Theme.Brand
		if b == "" {
			b = "#0f9d6b"
		}
		rows = append(rows, row{Href: prefix + "/" + d.Slug, Title: d.Title, Description: d.Description, Product: d.Product, Brand: template.CSS(b)})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = indexTmpl.Execute(w, struct {
		Title string
		Decks []row
	}{o.IndexTitle, rows})
}

// Mount serves the library on a golaravel router at prefix (e.g. "/p"):
// see Handler.
func Mount(r *router.Router, prefix string, lib *Library, o Options) {
	h := Handler(lib, prefix, o)
	serve := func(c *gcontext.Context) error {
		h.ServeHTTP(&c.Response, c.Request)
		return nil
	}
	p := "/" + strings.Trim(prefix, "/")
	if o.Index {
		r.GET(p, serve)
	}
	r.GET(strings.TrimRight(p, "/")+"/:slug", serve)
	r.GET(strings.TrimRight(p, "/")+"/:slug/assets/*file", serve)
}

// pageURL is the absolute address of this request without its query, for the
// canonical link and link previews. It follows X-Forwarded-Proto when a proxy
// terminates TLS.
func pageURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	if r.Host == "" {
		return ""
	}
	return scheme + "://" + r.Host + strings.TrimRight(r.URL.Path, "/")
}
