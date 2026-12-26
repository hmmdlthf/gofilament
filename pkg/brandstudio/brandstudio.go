// Package brandstudio lets the accounts of an app make what they put their
// name on: seals and stamps, business cards, letterheads, envelopes, email
// signatures, and leaflets, posters and online posts for what they sell.
// They fill in a form, see the result, and download files for a stamp maker
// or a print shop.
//
//	store, _ := brandstudio.NewSQLStore(db, database.Postgres, "app_")
//	studio, _ := brandstudio.New(brandstudio.Config{
//		Store: store, Account: tenantOf, Details: details,
//		Key: []byte(secret), FilesURL: "/brand-files",
//	})
//	panel.Resources(studio.Seals(), studio.Papers(), studio.Details())
//	mux.Handle("GET /brand-files", studio) // the downloads
//
// The drawings are golaravel's pkg/brandkit.
package brandstudio

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/auth/signed"
	"github.com/hmmdlthf/golaravel/pkg/brandkit"

	"github.com/golaravel/gofilament/pkg/filament"
)

// The groups of designs.
const (
	GroupSeal      = "seal"
	GroupPaper     = "paper"
	GroupMarketing = "marketing"
)

// MaxDesigns is how many seals, and how many papers, an account can keep.
const MaxDesigns = 100

type problem struct {
	status int
	msg    string
}

func (p *problem) Error() string   { return p.msg }
func (p *problem) StatusCode() int { return p.status }

// Problems the user can be shown.
var (
	ErrNotFound error = &problem{http.StatusNotFound, "This design no longer exists"}
	ErrTooMany  error = &problem{http.StatusConflict, "You have reached the most designs you can keep. Delete one first"}
)

// Design is a saved seal, paper or advert.
type Design struct {
	ID    string
	Owner string
	Group string
	Name  string
	// Seal, Paper or Advert is set, by Group.
	Seal      brandkit.Seal
	Paper     brandkit.Paper
	Advert    Advert
	CreatedAt time.Time
	UpdatedAt time.Time

	// what an advert shows besides its own words, read by load
	item     brandkit.Item
	gone     bool // the item no longer exists
	finished []byte
}

// What an Event says happened.
const (
	Created    = "created"
	Changed    = "updated"
	Deleted    = "deleted"
	Downloaded = "downloaded"
)

// Event is something done with a design. They are kept after the design is
// deleted: a seal is worth knowing about.
type Event struct {
	Owner, Group, DesignID string
	// Name is the design's name at the time.
	Name   string
	Action string
	// Detail is the file that was downloaded.
	Detail string
	// By is who did it.
	By string
	At time.Time
}

// Store keeps designs and events. Every call names the owner; a design of
// another one is ErrNotFound.
type Store interface {
	List(ctx context.Context, owner, group string) ([]Design, error)
	Find(ctx context.Context, owner, group, id string) (Design, error)
	// Save adds a design without an ID (ErrTooMany from limit on) and
	// changes one with an ID, which was last changed at UpdatedAt (now
	// when it is zero).
	Save(ctx context.Context, d Design, limit int) (Design, error)
	Delete(ctx context.Context, owner, group, id string) error
	Record(ctx context.Context, e Event) error
	// Events are the newest events of a design.
	Events(ctx context.Context, owner, group, id string, limit int) ([]Event, error)
}

// Access says who may do what on a screen. Someone who sees a design can
// download it.
type Access struct {
	// CanView and CanManage decide who sees the screen and who changes
	// things (nil: everyone with an account).
	CanView, CanManage func(ctx *filament.Context) bool
}

// Config configures the studio. Store, Account, Business, Key and FilesURL
// are required.
type Config struct {
	Store Store
	// Account is the account the signed-in user belongs to ("": none).
	Account func(ctx *filament.Context) string
	// Business is an account's details with its logo. Downloads ask for it
	// too, without a signed-in user.
	Business func(ctx context.Context, account string) (brandkit.Business, error)
	// SaveBusiness stores what was typed on the business details screen:
	// everything but the logo and the colour. nil: no such screen.
	SaveBusiness func(ctx *filament.Context, account string, b brandkit.Business) error

	// Seals should be only for people the owner trusts.
	Seals, Papers, Marketing, BusinessDetails Access

	// Items are what leaflets, posters and online posts are about. Needed
	// for the Marketing screen.
	Items Items

	// UserName names the signed-in user in the history. Optional.
	UserName func(ctx *filament.Context) string

	// Key signs the download links, which work for LinkTTL (an hour when 0).
	Key     []byte
	LinkTTL time.Duration
	// FilesURL is where the app serves the Studio, such as "/brand-files".
	FilesURL string

	// Group is the menu group ("Brand studio" when empty).
	Group string
}

// Studio is the screens and the downloads.
type Studio struct {
	cfg  Config
	sign *signed.Signer

	mu       sync.Mutex
	previews map[[sha256.Size]byte]string // the latest pictures, for lists
}

// New checks the configuration.
func New(cfg Config) (*Studio, error) {
	if cfg.Store == nil || cfg.Account == nil || cfg.Business == nil || len(cfg.Key) == 0 || cfg.FilesURL == "" {
		return nil, errors.New("brandstudio: Config needs Store, Account, Business, Key and FilesURL")
	}
	cfg.LinkTTL = cmp.Or(cfg.LinkTTL, time.Hour)
	cfg.Group = cmp.Or(cfg.Group, "Brand studio")
	return &Studio{cfg: cfg, sign: signed.New(cfg.Key)}, nil
}

func (s *Studio) account(ctx *filament.Context) string {
	if ctx == nil {
		return ""
	}
	return s.cfg.Account(ctx)
}

func (s *Studio) sees(a Access) func(*filament.Context) bool {
	return func(ctx *filament.Context) bool {
		return s.account(ctx) != "" && (a.CanView == nil || a.CanView(ctx))
	}
}

func (s *Studio) manages(a Access) func(*filament.Context) bool {
	return func(ctx *filament.Context) bool {
		return s.sees(a)(ctx) && (a.CanManage == nil || a.CanManage(ctx))
	}
}

func (s *Studio) userName(ctx *filament.Context) string {
	if s.cfg.UserName != nil {
		return s.cfg.UserName(ctx)
	}
	if u := ctx.User(); u != nil {
		return u.GetAuthIdentifier()
	}
	return ""
}

// check draws the design to find what is wrong with it, and fills in its
// defaults.
func check(d *Design, b brandkit.Business) error {
	var err error
	if d.Group == GroupSeal {
		if d.Seal, err = d.Seal.Clean(b); err == nil {
			_, err = d.Seal.Draw(b)
		}
		return err
	}
	if d.Group == GroupMarketing {
		if d.Advert.Ad, err = d.Advert.Clean(b); err == nil {
			_, err = pages(*d, b)
		}
		return err
	}
	if d.Paper, err = d.Paper.Clean(b); err == nil && d.Paper.Kind != brandkit.Signature {
		_, err = d.Paper.Draw(b)
	}
	return err
}
