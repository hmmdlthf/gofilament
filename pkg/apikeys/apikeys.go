// Package apikeys is the screen where an account makes and deletes the keys
// of an API it bought (golaravel's pkg/apikeys).
package apikeys

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/apikeys"
	"github.com/hmmdlthf/golaravel/pkg/auth/tokens"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/infolists"
	"github.com/golaravel/gofilament/pkg/tables"
)

// Slug of the screen.
const Slug = "api-keys"

// shownFor is how long a new key can be read on its page.
const shownFor = 10 * time.Minute

// Config configures the screen. Keys and Account are required.
type Config struct {
	Keys *apikeys.Keys
	// Account is the account the signed-in user belongs to ("": none).
	Account func(ctx *filament.Context) string
	// CanManage decides who sees the screen, makes keys and deletes them. A
	// key can read an account's data without a sign-in, so choose carefully.
	// nil: everyone with an account.
	CanManage func(ctx *filament.Context) bool
	// GuideURL is where the API is explained: a button above the list.
	GuideURL string
	// Address is where the account's API is, such as
	// "https://shop.example.com/api/v1", shown with a new key. Optional.
	Address func(ctx *filament.Context) string
	// Group is the menu group ("Settings" when empty).
	Group string
}

// Row is a key on the screen.
type Row struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Allowed  string     `json:"allowed"`
	Status   string     `json:"status"`
	LastUsed *time.Time `json:"last_used"`
	Ends     *time.Time `json:"ends"`
	Made     time.Time  `json:"made"`

	// Only on the page of one key.
	Key     string `json:"key,omitempty"` // empty once it is no longer shown
	Note    string `json:"note,omitempty"`
	Address string `json:"address,omitempty"`
}

// fresh are the keys made a moment ago. They exist nowhere else: a restart
// or a second server only means that the user makes another key.
type fresh struct {
	mu   sync.Mutex
	keys map[string]freshKey
}

type freshKey struct {
	plain, user string
	until       time.Time
}

func (f *fresh) put(id string, k freshKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	for id, old := range f.keys {
		if now.After(old.until) {
			delete(f.keys, id)
		}
	}
	f.keys[id] = k
}

// get returns the key to the user who made it.
func (f *fresh) get(id, user string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	k, ok := f.keys[id]
	if !ok || k.user != user || time.Now().After(k.until) {
		return ""
	}
	return k.plain
}

func (f *fresh) drop(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.keys, id)
}

func userID(ctx *filament.Context) string {
	if u := ctx.User(); u != nil {
		return u.GetAuthIdentifier()
	}
	return ""
}

// lifetimes a key can have, in days ("": it does not end).
var lifetimes = []forms.Option{
	{Value: "never", Label: "Never"}, {Value: "30", Label: "In 30 days"},
	{Value: "90", Label: "In 90 days"}, {Value: "365", Label: "In a year"},
}

// Screen is the API keys screen: a list, a form to make a key, and a page
// that shows a new key to whoever made it for ten minutes. It has no tools
// for AI apps: a key must not pass through a chat.
func Screen(cfg Config) (*filament.BaseResource[*Row], error) {
	if cfg.Keys == nil || cfg.Account == nil {
		return nil, errors.New("apikeys: Config.Keys and Config.Account are required")
	}
	account := func(ctx *filament.Context) string {
		if ctx == nil {
			return ""
		}
		return cfg.Account(ctx)
	}
	manages := func(ctx *filament.Context) bool {
		a := account(ctx)
		return a != "" && (cfg.CanManage == nil || cfg.CanManage(ctx)) && cfg.Keys.Enabled(ctx.GoContext(), a)
	}
	shown := &fresh{keys: map[string]freshKey{}}
	labels := map[string]string{}
	var scopes []forms.Option
	for _, s := range cfg.Keys.Scopes() {
		label := cmp.Or(s.Label, s.Key)
		labels[s.Key] = label
		scopes = append(scopes, forms.Option{Value: s.Key, Label: label, Description: s.Description})
	}
	row := func(r tokens.Record) *Row {
		allowed := make([]string, len(r.Abilities))
		for i, a := range r.Abilities {
			allowed[i] = cmp.Or(labels[a], a)
		}
		status := "Works"
		if apikeys.Expired(r, time.Now()) {
			status = "Ended"
		}
		return &Row{ID: r.ID, Name: r.Name, Allowed: strings.Join(allowed, ", "), Status: status,
			LastUsed: r.LastUsedAt, Ends: r.ExpiresAt, Made: r.CreatedAt}
	}

	res := filament.NewResource[*Row](Slug)
	res.ModelName("API key").PluralModelName("API keys").
		NavigationGroup(cmp.Or(cfg.Group, "Settings")).NavigationIcon("key").
		RecordID(func(r *Row) string { return r.ID }).
		ViewAfterCreate().
		CanViewAny(manages).
		CanView(func(ctx *filament.Context, _ *Row) bool { return manages(ctx) }).
		CanCreate(manages).
		CanEdit(func(*filament.Context, *Row) bool { return false }).
		CanDelete(func(ctx *filament.Context, _ *Row) bool { return manages(ctx) }).
		CanDeleteAny(func(*filament.Context) bool { return false })

	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(forms.Section("New API key").
			Description("A key lets a program of yours, such as your website or accounting, use your data without signing in.").Schema(
			forms.TextInput("name").Label("Name").Required().MaxLength(100).Placeholder("Website").
				HelperText("What the key is for, so that you know which one to delete later"),
			forms.CheckboxList("scopes").Label("What it may do").
				OptionsUsing(func(context.Context) []forms.Option { return scopes }).
				HelperText("Give it only what the program needs").Required(),
			forms.Select("ends").Label("Stops working").OptionList(lifetimes...).Default("never"),
		))
	})
	res.Table(func(t *tables.Table[*Row]) *tables.Table[*Row] {
		t.Columns(
			tables.TextColumn[*Row]("name").Label("Name").Weight("bold"),
			tables.TextColumn[*Row]("allowed").Label("May do"),
			tables.BadgeColumn[*Row]("status").Label("Status").Colors(map[string]string{"Works": "success", "Ended": "danger"}),
			tables.TextColumn[*Row]("last_used").Label("Last used").DateTime(),
			tables.TextColumn[*Row]("ends").Label("Stops working").DateTime(),
			tables.TextColumn[*Row]("made").Label("Made").DateTime(),
		).Actions(tables.ViewAction[*Row](), tables.DeleteAction[*Row]())
		if cfg.GuideURL != "" {
			t.HeaderActions(tables.Action[*Row]("guide").Label("How to use the API").Icon("book-open").
				URL(func(*Row) string { return cfg.GuideURL }))
		}
		return t
	})
	res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
		return il.Schema(
			infolists.Section("The key").Schema(
				infolists.TextEntry("note").Label("Good to know"),
				infolists.TextEntry("key").Label("API key").Copyable(),
				infolists.TextEntry("address").Label("API address").Copyable(),
			),
			infolists.Section("Details").Schema(
				infolists.TextEntry("name").Label("Name"),
				infolists.TextEntry("allowed").Label("May do"),
				infolists.TextEntry("status").Label("Status"),
				infolists.TextEntry("last_used").Label("Last used").DateTime(),
				infolists.TextEntry("ends").Label("Stops working").DateTime(),
			),
		)
	})

	res.OnList(func(ctx *filament.Context, search, _, _ string, page, perPage int, _ map[string]string) ([]*Row, int, error) {
		if !manages(ctx) {
			return nil, 0, nil
		}
		keys, err := cfg.Keys.List(ctx.GoContext(), account(ctx))
		if err != nil {
			return nil, 0, err
		}
		search = strings.ToLower(strings.TrimSpace(search))
		keys = slices.DeleteFunc(keys, func(r tokens.Record) bool { return !strings.Contains(strings.ToLower(r.Name), search) })
		total := len(keys)
		if perPage > 0 {
			from := min((max(page, 1)-1)*perPage, total)
			keys = keys[from:min(from+perPage, total)]
		}
		rows := make([]*Row, len(keys))
		for i, r := range keys {
			rows[i] = row(r)
		}
		return rows, total, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*Row, error) {
		if !manages(ctx) {
			return nil, filament.ErrForbidden
		}
		rec, err := cfg.Keys.Find(ctx.GoContext(), account(ctx), id)
		if errors.Is(err, apikeys.ErrNotFound) {
			return nil, filament.ErrRecordNotFound
		}
		if err != nil {
			return nil, err
		}
		r := row(rec)
		if cfg.Address != nil {
			r.Address = cfg.Address(ctx)
		}
		r.Key = shown.get(id, userID(ctx))
		r.Note = "For safety a key is only shown right after it is made. If you lost it, make a new one and delete this one."
		if r.Key != "" {
			r.Note = "Copy the key now and keep it like a password. You can't see it again after 10 minutes."
		}
		return r, nil
	})
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error {
		if !manages(ctx) {
			return filament.ErrForbidden
		}
		var expires time.Time
		if days := map[string]int{"30": 30, "90": 90, "365": 365}[text(data["ends"])]; days > 0 {
			expires = time.Now().AddDate(0, 0, days)
		}
		plain, rec, err := cfg.Keys.Create(ctx.GoContext(), account(ctx), text(data["name"]), list(data["scopes"]), expires)
		switch {
		case errors.Is(err, apikeys.ErrName), errors.Is(err, apikeys.ErrTooMany):
			return &forms.ValidationError{Errors: map[string]string{"name": err.Error()}}
		case errors.Is(err, apikeys.ErrScopes):
			return &forms.ValidationError{Errors: map[string]string{"scopes": err.Error()}}
		case err != nil:
			return err
		}
		shown.put(rec.ID, freshKey{plain, userID(ctx), time.Now().Add(shownFor)})
		filament.SetCreatedID(ctx, rec.ID)
		return nil
	})
	res.OnDelete(func(ctx *filament.Context, id string) error {
		if !manages(ctx) {
			return filament.ErrForbidden
		}
		shown.drop(id)
		err := cfg.Keys.Delete(ctx.GoContext(), account(ctx), id)
		if errors.Is(err, apikeys.ErrNotFound) {
			return filament.ErrRecordNotFound
		}
		return err
	})
	return res, nil
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

func list(v any) []string {
	switch v := v.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			out = append(out, text(x))
		}
		return out
	}
	return nil
}
