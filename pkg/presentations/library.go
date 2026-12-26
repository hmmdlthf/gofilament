package presentations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"
)

// Parse reads one deck from JSON. name is the file name, for messages and
// for the slug when the JSON has none. Unknown fields are refused, so a typo
// fails instead of silently dropping a line from a slide.
func Parse(name string, data []byte) (*Deck, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d Deck
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("presentation %s: %s", name, jsonProblem(data, dec, err))
	}
	if dec.More() {
		return nil, fmt.Errorf("presentation %s: %s: more than one JSON value in the file", name, position(data, dec.InputOffset()))
	}
	if d.Slug == "" {
		d.Slug = strings.TrimSuffix(path.Base(name), path.Ext(name))
	}
	if err := d.Validate(); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			ve.Deck = name
		}
		return nil, err
	}
	return &d, nil
}

func jsonProblem(data []byte, dec *json.Decoder, err error) string {
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syn):
		return fmt.Sprintf("%s: %s", position(data, syn.Offset), syn.Error())
	case errors.As(err, &typ):
		return fmt.Sprintf("%s: %s must be %s, not a JSON %s", position(data, typ.Offset), typ.Field, typ.Type, typ.Value)
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		return fmt.Sprintf("%s: %s (check the spelling; see the slide reference)", position(data, dec.InputOffset()), strings.TrimPrefix(err.Error(), "json: "))
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "the file ends in the middle of the JSON"
	case errors.Is(err, io.EOF):
		return "the file is empty"
	}
	return err.Error()
}

// position turns a byte offset into "line L, column C".
func position(data []byte, off int64) string {
	if off > int64(len(data)) {
		off = int64(len(data))
	}
	line, col := 1, 1
	for _, b := range data[:off] {
		if b == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return fmt.Sprintf("line %d, column %d", line, col)
}

// Library holds decks by slug, and the files of their assets/ folder.
type Library struct {
	mu     sync.RWMutex
	decks  map[string]*Deck
	assets fs.FS
}

// NewLibrary returns an empty library; Add decks to it.
func NewLibrary() *Library { return &Library{decks: map[string]*Deck{}} }

// Load reads every *.json file at the top of fsys as a deck. Pictures the
// decks use go in fsys's assets/ folder and are served next to them. It
// returns every problem in every file at once.
func Load(fsys fs.FS) (*Library, error) {
	lib := NewLibrary()
	if sub, err := fs.Sub(fsys, "assets"); err == nil {
		if _, err := fs.Stat(fsys, "assets"); err == nil {
			lib.assets = sub
		}
	}
	names, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var errs []error
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		d, err := Parse(name, data)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if err := lib.Add(d); err != nil {
			errs = append(errs, fmt.Errorf("presentation %s: %w", name, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return lib, nil
}

// UseAssets serves the pictures of the decks from fsys instead of the assets/
// folder, for pictures an app has somewhere already.
func (l *Library) UseAssets(fsys fs.FS) *Library {
	l.assets = fsys
	return l
}

// Add validates a deck and adds it; a slug in use is an error.
func (l *Library) Add(d *Deck) error {
	if err := d.Validate(); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.decks[d.Slug]; ok {
		return fmt.Errorf("slug %q is used by another deck", d.Slug)
	}
	l.decks[d.Slug] = d
	return nil
}

// Deck returns a deck by slug.
func (l *Library) Deck(slug string) (*Deck, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	d, ok := l.decks[slug]
	return d, ok
}

// Decks returns every deck, by title.
func (l *Library) Decks() []*Deck {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]*Deck, 0, len(l.decks))
	for _, d := range l.decks {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Title != out[j].Title {
			return out[i].Title < out[j].Title
		}
		return out[i].Slug < out[j].Slug
	})
	return out
}

// Link is a deck's address for a sales kit.
type Link struct {
	Slug        string
	Title       string
	Description string
	Product     string
	// URL is base + prefix + "/" + slug.
	URL string
}

// Links returns every deck's address under base (the site, e.g.
// "https://sales.example.com") and prefix (where the library is mounted,
// e.g. "/p"), for an affiliate sales kit or a sitemap: a new JSON file is a
// new link, with nothing to enter.
func (l *Library) Links(base, prefix string) []Link {
	root := strings.TrimRight(base, "/") + "/" + strings.Trim(prefix, "/")
	root = strings.TrimRight(root, "/")
	var out []Link
	for _, d := range l.Decks() {
		out = append(out, Link{Slug: d.Slug, Title: d.Title, Description: d.Description, Product: d.Product, URL: root + "/" + d.Slug})
	}
	return out
}
