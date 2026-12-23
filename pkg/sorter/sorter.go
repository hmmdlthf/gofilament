// Package sorter is a screen that sorts a long list with golaravel's
// pkg/sorting: the user has an AI write the rules or writes them by hand,
// sees every group and label the rules would make, runs them, and can undo
// a run.
//
//	panel.Page(sorter.New(sorter.Config{
//		ID: "sort-products", Label: "Sort products",
//		Sorting: sorting.Sorter{Fields: []sorting.Field{{Name: "category"}, {Name: "brand"}}},
//		Store:   store,
//		CanRun:  func(ctx *filament.Context) bool { ... },
//	}))
//
// The Flutter admin draws it: add SorterPage to the app's pages with the
// same ID. The app's Store reads the list, applies a run and undoes it.
package sorter

import (
	"context"
	"net/http"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/ai"
	"github.com/hmmdlthf/golaravel/pkg/sorting"
)

// Store is the app's list. Every method gets the request's context, so a
// tenant's own list is read and changed.
type Store interface {
	// Items is the whole list, in a steady order.
	Items(ctx *filament.Context) ([]sorting.Item, error)
	// Known is the values each field has now, also the unused ones.
	Known(ctx *filament.Context) (map[string][]string, error)
	// Rules is what was saved last; the zero value when nothing was.
	Rules(ctx *filament.Context) (Saved, error)
	SaveRules(ctx *filament.Context, s Saved) error
	// Run applies the plan in one go and keeps what is needed to undo it.
	Run(ctx *filament.Context, plan Plan) error
	// Runs is the past runs, newest first.
	Runs(ctx *filament.Context) ([]Run, error)
	// Undo puts a run back. The note tells the user what couldn't be, such
	// as items changed by hand since, or is "".
	Undo(ctx *filament.Context, id string) (note string, err error)
}

// Saved is the rules as the user left them.
type Saved struct {
	Rules   sorting.Rules `json:"rules"`
	Summary string        `json:"summary"` // the AI's words about them
	Replace bool          `json:"replace"` // also change fields that hold something
}

// Plan is what a run does.
type Plan struct {
	Saved
	Groups []sorting.Group
	Items  []sorting.Sorted // the ones whose fields change
	Counts sorting.Counts
}

// Run is a past run.
type Run struct {
	ID       string    `json:"id"`
	At       time.Time `json:"at"`
	By       string    `json:"by"`
	Groups   int       `json:"groups"`
	Grouped  int       `json:"grouped"`
	Labelled int       `json:"labelled"`
	CanUndo  bool      `json:"can_undo"`
	UndoneAt string    `json:"undone_at,omitempty"`
}

// UserError is an error whose text is for the user. Store and AI return it
// for what the user can do something about.
type UserError string

func (e UserError) Error() string { return string(e) }

// StatusCode is what the panel's API answers with.
func (e UserError) StatusCode() int { return http.StatusUnprocessableEntity }

// Notice is what the user is told instead of, or beside, a feature.
type Notice struct {
	Text string `json:"text"`
	// Action and Open are a button and the screen it opens, such as
	// "resources/billing".
	Action string `json:"action,omitempty"`
	Open   string `json:"open,omitempty"`
}

// AI is the model for one user's request.
type AI struct {
	Provider ai.Provider // nil: only rules written by hand
	Notice   *Notice     // why there is none, or what it costs
	About    string      // see sorting.Proposer.About
}

// Config of the screen.
type Config struct {
	ID, Label, Icon, Group string
	Sort                   int
	// Item and Items name what is sorted: "product", "products".
	Item, Items string
	// Intro is the first text on the screen.
	Intro string
	// FieldLabels name the fields: "category" is "Category".
	FieldLabels map[string]string

	Sorting sorting.Sorter
	Store   Store

	Visible func(ctx *filament.Context) bool // nil: everyone in the panel
	CanRun  func(ctx *filament.Context) bool // run, undo and save; nil: whoever sees it
	// Locked says why this account can't use the screen, such as an add-on
	// it doesn't have. The user still sees the screen and the notice.
	Locked func(ctx *filament.Context) *Notice
	// AI is asked for each request; nil: no AI at all. Its Provider is used
	// after the request is over, so it must not need the request's context.
	AI func(ctx *filament.Context) (AI, error)
	// Scope is whose list it is, such as the tenant's ID: one proposal runs
	// at a time per scope, and only that scope gets it. Needed with AI.
	Scope func(ctx *filament.Context) string
	// Timeout of a proposal; 0: 10 minutes.
	Timeout time.Duration
}

// Page is the screen, a filament page.
type Page struct {
	*filament.FlutterPageDef
	cfg  Config
	jobs jobs
}

// New makes the screen for panel.Page.
func New(cfg Config) *Page {
	if cfg.Store == nil {
		panic("sorter: Config.Store is needed")
	}
	if cfg.AI != nil && cfg.Scope == nil {
		panic("sorter: Config.Scope is needed with Config.AI")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Minute
	}
	def := filament.FlutterPage(cfg.ID, cfg.Label).Icon(cfg.Icon).Group(cfg.Group).Sort(cfg.Sort)
	if cfg.Visible != nil {
		def.Visible(cfg.Visible)
	}
	return &Page{FlutterPageDef: def, cfg: cfg, jobs: jobs{ctx: context.Background(), m: map[string]*job{}}}
}
