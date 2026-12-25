// Package printstudio is a screen where users choose what their printed
// documents show, with a preview: golaravel's pkg/printdesign for a panel.
//
//	panel.Page(printstudio.New(printstudio.Config{
//		ID: "print-studio", Label: "Print studio",
//		Documents: []printstudio.Document{{Document: receipt, Preview: previewReceipt}},
//		Store:     store,
//		CanSave:   func(ctx *filament.Context) bool { ... },
//	}))
//
// The Flutter admin draws it: add PrintStudioPage to the app's pages with
// the same ID.
package printstudio

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/printdesign"
)

// Store keeps the designs. Every method gets the request's context, so a
// tenant's own designs are read and changed.
type Store interface {
	// Design is the saved design of a document; false when there is none.
	Design(ctx *filament.Context, document string) (printdesign.Design, bool, error)
	Save(ctx *filament.Context, document string, d printdesign.Design) error
	// Forget goes back to the standard design.
	Forget(ctx *filament.Context, document string) error
}

// Preview is a document drawn with sample data.
type Preview struct {
	HTML string `json:"html"`
	// Width the page is drawn at, in CSS pixels; a narrower screen shows it
	// smaller. A4 paper is 794.
	Width int `json:"width"`
	// Notes tell the user about something the sample can't show.
	Notes []string `json:"notes,omitempty"`
}

// Document is a document of the studio.
type Document struct {
	printdesign.Document
	// Views are ways to look at it, such as paper sizes. The first is shown.
	Views []printdesign.Choice
	// Preview draws a design. The design fits the document; view is one of
	// Views, or empty.
	Preview func(ctx *filament.Context, d printdesign.Design, view string) (Preview, error)
	// Start is the design of an account that saved none; nil: Standard.
	Start func(ctx *filament.Context) printdesign.Design
	// Fit changes the document for the request, such as the words of a field
	// in the account's language; nil: the same for everyone. It must keep the
	// areas, fields and options.
	Fit func(ctx *filament.Context, d printdesign.Document) printdesign.Document
	// Visible hides a document; nil: always shown.
	Visible func(ctx *filament.Context) bool
	// Link is a button to a screen that belongs with it.
	Link *Link
}

// Link opens another screen of the panel, such as "/pages/barcode-labels".
type Link struct {
	Label string `json:"label"`
	Open  string `json:"open"`
}

// Detail is something about the business that documents print, such as its
// tax number.
type Detail struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Help        string `json:"help,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Max         int    `json:"max,omitempty"` // characters
}

// Details are edited above the documents.
type Details struct {
	Label, About string
	Fields       []Detail
	Load         func(ctx *filament.Context) (map[string]string, error)
	Save         func(ctx *filament.Context, values map[string]string) error
	CanSave      func(ctx *filament.Context) bool // nil: who may save designs
}

// Config of the screen.
type Config struct {
	ID, Label, Icon, Group string
	Sort                   int
	Intro                  string
	Documents              []Document
	Store                  Store
	Details                *Details

	Visible func(ctx *filament.Context) bool // nil: everyone in the panel
	CanSave func(ctx *filament.Context) bool // nil: whoever sees it
}

// UserError is an error whose text is for the user.
type UserError string

func (e UserError) Error() string { return string(e) }

// StatusCode is what the panel's API answers with.
func (e UserError) StatusCode() int { return http.StatusUnprocessableEntity }

// Page is the screen, a filament page.
type Page struct {
	*filament.FlutterPageDef
	cfg Config
}

// New makes the screen for panel.Page.
func New(cfg Config) *Page {
	if cfg.Store == nil {
		panic("printstudio: Config.Store is needed")
	}
	for _, d := range cfg.Documents {
		if d.Preview == nil {
			panic("printstudio: the document " + d.Key + " needs a Preview")
		}
	}
	def := filament.FlutterPage(cfg.ID, cfg.Label).Icon(cfg.Icon).Group(cfg.Group).Sort(cfg.Sort)
	if cfg.Visible != nil {
		def.Visible(cfg.Visible)
	}
	return &Page{FlutterPageDef: def, cfg: cfg}
}

// ClientRoutes serves the screen's API under <panel>/api/print-studio/<id>.
func (pg *Page) ClientRoutes() []filament.ClientRoute {
	base := "/print-studio/" + pg.cfg.ID
	saving := func(can func(*filament.Context) bool, fn func(*filament.Context) error) func(*filament.Context) error {
		return func(ctx *filament.Context) error {
			if !can(ctx) {
				return filament.ErrForbidden
			}
			return fn(ctx)
		}
	}
	routes := []filament.ClientRoute{{Method: "GET", Path: base, Handle: pg.state}}
	if pg.cfg.Details != nil {
		routes = append(routes, filament.ClientRoute{Method: "PUT", Path: base + "/details", Handle: saving(pg.canSaveDetails, pg.saveDetails)})
	}
	for _, d := range pg.cfg.Documents {
		at := base + "/documents/" + d.Key
		on := func(fn func(*filament.Context, Document) error) func(*filament.Context) error {
			return func(ctx *filament.Context) error {
				if !d.visible(ctx) {
					return filament.ErrForbidden
				}
				return fn(ctx, d.fit(ctx))
			}
		}
		routes = append(routes,
			filament.ClientRoute{Method: "POST", Path: at + "/preview", Handle: on(pg.preview)},
			filament.ClientRoute{Method: "PUT", Path: at, Handle: saving(pg.canSave, on(pg.save))},
			filament.ClientRoute{Method: "DELETE", Path: at, Handle: saving(pg.canSave, on(pg.forget))})
	}
	return routes
}

func (d Document) visible(ctx *filament.Context) bool { return d.Visible == nil || d.Visible(ctx) }

func (d Document) fit(ctx *filament.Context) Document {
	if d.Fit != nil {
		d.Document = d.Fit(ctx, d.Document)
	}
	return d
}

func (pg *Page) canSave(ctx *filament.Context) bool {
	return pg.cfg.CanSave == nil || pg.cfg.CanSave(ctx)
}

func (pg *Page) canSaveDetails(ctx *filament.Context) bool {
	if can := pg.cfg.Details.CanSave; can != nil {
		return can(ctx)
	}
	return pg.canSave(ctx)
}

func body(ctx *filament.Context, into any) error {
	if ctx.Request.Body == nil || json.NewDecoder(io.LimitReader(ctx.Request.Body, 1<<20)).Decode(into) != nil {
		return UserError("The request can't be read.")
	}
	return nil
}

type documentState struct {
	printdesign.Document
	Views  []printdesign.Choice `json:"views,omitempty"`
	Link   *Link                `json:"link,omitempty"`
	Design printdesign.Design   `json:"design"`
	Saved  bool                 `json:"saved"` // false: the standard design
}

// Design is the design a document prints with: the saved one, or its start.
func (pg *Page) design(ctx *filament.Context, d Document) (printdesign.Design, bool, error) {
	saved, ok, err := pg.cfg.Store.Design(ctx, d.Key)
	if err != nil {
		return saved, false, err
	}
	if !ok {
		if d.Start != nil {
			return d.Complete(d.Start(ctx)), false, nil
		}
		return d.Standard(), false, nil
	}
	return d.Complete(saved), true, nil
}

func (pg *Page) one(ctx *filament.Context, d Document) (documentState, error) {
	design, saved, err := pg.design(ctx, d)
	st := documentState{Document: d.Document, Views: d.Views, Link: d.Link, Design: design, Saved: saved}
	st.Presets = nil
	for _, p := range d.Presets {
		p.Design = d.Complete(p.Design)
		st.Presets = append(st.Presets, p)
	}
	return st, err
}

func (pg *Page) state(ctx *filament.Context) error {
	docs := []documentState{}
	for _, d := range pg.cfg.Documents {
		if !d.visible(ctx) {
			continue
		}
		st, err := pg.one(ctx, d.fit(ctx))
		if err != nil {
			return err
		}
		docs = append(docs, st)
	}
	out := map[string]any{"label": pg.cfg.Label, "intro": pg.cfg.Intro, "documents": docs, "can_save": pg.canSave(ctx),
		"max_text": printdesign.MaxText, "max_caption": printdesign.MaxCaption}
	if pg.cfg.Details != nil {
		d, err := pg.details(ctx)
		if err != nil {
			return err
		}
		out["details"] = d
	}
	return ctx.JSON(http.StatusOK, out)
}

func (pg *Page) details(ctx *filament.Context) (map[string]any, error) {
	d := pg.cfg.Details
	values, err := d.Load(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{"label": d.Label, "about": d.About, "fields": d.Fields, "values": values, "can_save": pg.canSaveDetails(ctx)}, nil
}

func (pg *Page) saveDetails(ctx *filament.Context) error {
	var in struct {
		Values map[string]string `json:"values"`
	}
	if err := body(ctx, &in); err != nil {
		return err
	}
	values := map[string]string{}
	for _, f := range pg.cfg.Details.Fields {
		v, ok := in.Values[f.Key]
		if !ok {
			continue
		}
		if f.Max > 0 && len([]rune(v)) > f.Max {
			return UserError(f.Label + " is too long.")
		}
		values[f.Key] = v
	}
	if err := pg.cfg.Details.Save(ctx, values); err != nil {
		return err
	}
	d, err := pg.details(ctx)
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, map[string]any{"details": d})
}

func (pg *Page) preview(ctx *filament.Context, d Document) error {
	var in struct {
		Design printdesign.Design `json:"design"`
		View   string             `json:"view"`
	}
	if err := body(ctx, &in); err != nil {
		return err
	}
	if err := d.Check(in.Design); err != nil {
		return UserError(sentence(err))
	}
	view := ""
	for i, v := range d.Views {
		if i == 0 || v.Value == in.View {
			view = v.Value
		}
	}
	p, err := d.Preview(ctx, d.Complete(in.Design), view)
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, p)
}

func (pg *Page) save(ctx *filament.Context, d Document) error {
	var in struct {
		Design printdesign.Design `json:"design"`
	}
	if err := body(ctx, &in); err != nil {
		return err
	}
	if err := d.Check(in.Design); err != nil {
		return UserError(sentence(err))
	}
	if err := pg.cfg.Store.Save(ctx, d.Key, d.Complete(in.Design)); err != nil {
		return err
	}
	return pg.replyOne(ctx, d)
}

func (pg *Page) forget(ctx *filament.Context, d Document) error {
	if err := pg.cfg.Store.Forget(ctx, d.Key); err != nil {
		return err
	}
	return pg.replyOne(ctx, d)
}

func (pg *Page) replyOne(ctx *filament.Context, d Document) error {
	st, err := pg.one(ctx, d)
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, map[string]any{"document": st})
}

func sentence(err error) string {
	r := []rune(err.Error())
	if len(r) > 0 && r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 'a' - 'A'
	}
	return string(r) + "."
}
