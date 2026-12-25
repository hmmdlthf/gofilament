// Package panelthemes lets the accounts of a multi-tenant app choose how
// their panel looks: a ready-made theme, one they changed, or one an AI made
// from a description. An account with accounts below it (a reseller with
// customers) can also choose for them, for all or one by one.
//
//	store, _ := panelthemes.NewSQLStore(db, database.Postgres, "app_")
//	themes := panelthemes.New(store)
//
//	screens, _ := panelthemes.NewScreens(panelthemes.Config{Themes: themes, Account: tenantOf, ...})
//	panel.Resources(screens.Themes())           // pick, change and create
//	reseller.Resources(screens.CustomerThemes()) // choose for customers
//
//	panel.BrandUsing(func(ctx *filament.Context) *filament.Brand {
//		look, _ := themes.Resolve(ctx.GoContext(), tenant, reseller)
//		b := brand.WithTheme(look.Theme)
//		return &b
//	})
//
// The looks themselves are golaravel's pkg/paneltheme.
package panelthemes

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/paneltheme"
)

// Everyone is the target of a choice that is for all accounts below the
// owner that have none of their own.
const Everyone = "*"

// Standard is the key of the look without a theme. Chosen for others it
// means exactly that, whatever the owner uses.
const Standard = "standard"

// MaxSaved is how many themes an account can keep.
const MaxSaved = 30

// savedPrefix starts the key of a saved theme, so that it can never be the
// key of a ready-made one.
const savedPrefix = "my-"

type problem struct {
	status int
	msg    string
}

func (p *problem) Error() string   { return p.msg }
func (p *problem) StatusCode() int { return p.status }

// Problems the user can be shown.
var (
	ErrNotFound error = &problem{http.StatusNotFound, "This theme no longer exists"}
	ErrInUse    error = &problem{http.StatusConflict, "This theme is in use. Choose another one first, then delete it"}
	ErrTooMany  error = &problem{http.StatusConflict, "You have reached the most themes you can keep. Delete one first"}
)

// Saved is a theme an account made. ID is empty until it is stored.
type Saved struct {
	ID        string
	Owner     string
	Name      string
	Theme     paneltheme.Theme
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Store keeps saved themes and choices. Every call names the owner; a theme
// of another one is ErrNotFound.
type Store interface {
	List(ctx context.Context, owner string) ([]Saved, error)
	Find(ctx context.Context, owner, id string) (Saved, error)
	// Save adds a theme without an ID (ErrTooMany from limit on) and
	// changes one with an ID.
	Save(ctx context.Context, t Saved, limit int) (Saved, error)
	// Delete removes a theme nobody uses (else ErrInUse).
	Delete(ctx context.Context, owner, id string) error
	// Choice is the key of the theme owner chose for target ("": none).
	Choice(ctx context.Context, owner, target string) (string, error)
	// Choices are owner's choices by target.
	Choices(ctx context.Context, owner string) (map[string]string, error)
	// Choose sets the choice; an empty key removes it.
	Choose(ctx context.Context, owner, target, key string) error
}

// Themes is the themes and choices of all accounts.
type Themes struct{ store Store }

// New uses store.
func New(store Store) *Themes { return &Themes{store} }

// Named is a theme with the name to show for it.
type Named struct {
	Key, Name string
	Theme     paneltheme.Theme
}

// Find returns the theme with a key that owner can use: a ready-made one,
// one of its own, or Standard, which is empty.
func (t *Themes) Find(ctx context.Context, owner, key string) (Named, error) {
	if key == Standard {
		return Named{Key: Standard, Name: "Standard"}, nil
	}
	if p, ok := paneltheme.Find(key); ok {
		return Named{p.Key, p.Name, p.Theme}, nil
	}
	if !strings.HasPrefix(key, savedPrefix) {
		return Named{}, ErrNotFound
	}
	s, err := t.store.Find(ctx, owner, key)
	if err != nil {
		return Named{}, err
	}
	return Named{s.ID, s.Name, s.Theme}, nil
}

// Save stores a theme of its owner. It checks the values (a problem is a
// *paneltheme.FieldError) and keeps the colours readable.
func (t *Themes) Save(ctx context.Context, s Saved) (Saved, error) {
	if s.Owner == "" {
		return s, errors.New("panelthemes: Saved.Owner is required")
	}
	s.Name = strings.Join(strings.Fields(s.Name), " ")
	if s.Name == "" {
		return s, &paneltheme.FieldError{Field: "name", Problem: "Give the theme a name"}
	}
	if len([]rune(s.Name)) > 60 {
		return s, &paneltheme.FieldError{Field: "name", Problem: "Use a name of 60 characters or fewer"}
	}
	clean, err := s.Theme.Clean()
	if err != nil {
		return s, err
	}
	s.Theme = clean.Readable()
	return t.store.Save(ctx, s, MaxSaved)
}

// Delete removes a saved theme that is not in use.
func (t *Themes) Delete(ctx context.Context, owner, id string) error {
	return t.store.Delete(ctx, owner, id)
}

// Use sets the theme of owner's own panel. An empty key or Standard removes
// it, so the panel looks the way the accounts above chose.
func (t *Themes) Use(ctx context.Context, owner, key string) error {
	if key == Standard {
		key = ""
	}
	return t.choose(ctx, owner, owner, key)
}

// UseFor sets the theme owner chose for an account below it, or for
// Everyone. An empty key removes the choice. The caller checks that target
// is below owner.
func (t *Themes) UseFor(ctx context.Context, owner, target, key string) error {
	return t.choose(ctx, owner, target, key)
}

func (t *Themes) choose(ctx context.Context, owner, target, key string) error {
	if owner == "" || target == "" {
		return errors.New("panelthemes: a choice needs an owner and a target")
	}
	if key != "" {
		if _, err := t.Find(ctx, owner, key); err != nil {
			return err
		}
	}
	return t.store.Choose(ctx, owner, target, key)
}

// Look is how a panel looks and who chose it.
type Look struct {
	Named
	// By is the account that chose it: the panel's own, or one above. It is
	// empty when nobody chose, and Theme is then empty too.
	By string
}

// Own reports whether account chose the look itself.
func (l Look) Own(account string) bool { return l.By != "" && l.By == account }

// Resolve returns the look of account's panel. above are the accounts over
// it, nearest first: its reseller, then the reseller's distributor. The
// first choice found wins:
//
//	account's own
//	what the nearest one above chose for this account
//	what it chose for everyone below it
//	what it uses itself
//	and the same for the next one above, for the account below it
//
// Leave out accounts that may not decide the look of others. For an account
// that may not have a theme of its own there is ResolveAbove.
func (t *Themes) Resolve(ctx context.Context, account string, above ...string) (Look, error) {
	if look, ok, err := t.chosen(ctx, account, account); ok || err != nil {
		return look, err
	}
	return t.ResolveAbove(ctx, account, above...)
}

// ResolveAbove is Resolve without the account's own choice, for an account
// that may not choose for itself, such as one on a plan without it.
func (t *Themes) ResolveAbove(ctx context.Context, account string, above ...string) (Look, error) {
	below := account
	for _, owner := range above {
		for _, target := range []string{below, Everyone, owner} {
			if look, ok, err := t.chosen(ctx, owner, target); ok || err != nil {
				return look, err
			}
		}
		below = owner
	}
	return Look{}, nil
}

// chosen is what owner chose for target, if anything.
func (t *Themes) chosen(ctx context.Context, owner, target string) (Look, bool, error) {
	if owner == "" || target == "" {
		return Look{}, false, nil
	}
	key, err := t.store.Choice(ctx, owner, target)
	if err != nil || key == "" {
		return Look{}, false, err
	}
	n, err := t.Find(ctx, owner, key)
	if errors.Is(err, ErrNotFound) {
		return Look{}, false, nil // gone: as if never chosen
	}
	return Look{n, owner}, err == nil, err
}
