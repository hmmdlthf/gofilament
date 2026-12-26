package panelthemes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/paneltheme"

	"github.com/golaravel/gofilament/pkg/filament"
)

// MaxSeasonDays is the longest a seasonal look can stay.
const MaxSeasonDays = 92

// Problems of a seasonal look the user can be shown.
var (
	ErrNoSeason error = &problem{http.StatusNotFound, "There is no such seasonal look"}
	errDays     error = &problem{http.StatusUnprocessableEntity, "Give days like 2026-12-01"}
	errPast     error = &problem{http.StatusUnprocessableEntity, "The last day has already passed"}
	errOrder    error = &problem{http.StatusUnprocessableEntity, "The last day comes before the first"}
	errLong     error = &problem{http.StatusUnprocessableEntity, fmt.Sprintf("A seasonal look can stay for %d days at most", MaxSeasonDays)}
)

// Seasons keeps the seasonal looks (golaravel's paneltheme.Season) that
// accounts put on the panels of accounts below them, on top of whatever
// theme those have, and which ones an account doesn't want.
//
// Tables: <prefix>panel_seasons and <prefix>panel_seasons_off. Create them
// with Migrate, or with the app's own migration of the same shape. Days are
// "2006-01-02", in the time zone of the account that wears the look.
type Seasons struct {
	db         *sql.DB
	d          database.Dialect
	looks, off string
}

// NewSeasons uses db (SQLite, MySQL, Postgres); prefix (optional) is
// prepended to the table names.
func NewSeasons(db *sql.DB, d database.Dialect, prefix ...string) (*Seasons, error) {
	p := ""
	if len(prefix) > 0 {
		p = prefix[0]
	}
	s := &Seasons{db: db, d: d, looks: p + "panel_seasons", off: p + "panel_seasons_off"}
	if !database.ValidIdentifier(s.looks) {
		return nil, fmt.Errorf("panelthemes: invalid table name %q", s.looks)
	}
	return s, nil
}

// Migrate creates the tables if they do not exist.
func (s *Seasons) Migrate(ctx context.Context) error {
	k := s.d.KeyType()
	for _, q := range []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (owner %s NOT NULL, target %s NOT NULL, season %s NOT NULL,
			from_day VARCHAR(10) NOT NULL, until_day VARCHAR(10) NOT NULL, updated_at BIGINT NOT NULL, PRIMARY KEY (owner, target))`, s.looks, k, k, k),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (account %s NOT NULL, season %s NOT NULL,
			updated_at BIGINT NOT NULL, PRIMARY KEY (account, season))`, s.off, k, k),
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func (s *Seasons) q(format string, args ...any) string {
	return s.d.Rebind(fmt.Sprintf(format, args...))
}

// Dressing is a seasonal look and its first and last day.
type Dressing struct {
	paneltheme.Season
	From, Until string
	// By is the account that put it on.
	By string
}

// On reports whether the look is worn on a day.
func (d Dressing) On(day string) bool { return d.Key != "" && d.From <= day && day <= d.Until }

// Put sets the look owner gives target, in place of an earlier one of
// owner. Without days it gets the season's usual ones, from today when it
// has begun; a season that follows the moon needs its last day. today is
// the current time where target is. The caller checks that target is below
// owner.
func (s *Seasons) Put(ctx context.Context, owner, target, season, from, until string, today time.Time) (Dressing, error) {
	d := Dressing{From: from, Until: until, By: owner}
	if owner == "" || target == "" {
		return d, errors.New("panelthemes: a seasonal look needs an owner and a target")
	}
	var ok bool
	if d.Season, ok = paneltheme.FindSeason(season); !ok {
		return d, ErrNoSeason
	}
	now := today.Format(time.DateOnly)
	usualFrom, usualUntil, fixed := d.Usual(today)
	if d.Until == "" {
		if !fixed {
			return d, &problem{http.StatusUnprocessableEntity, d.Name + " is on other days every year. Give its last day"}
		}
		d.Until = usualUntil.Format(time.DateOnly)
	}
	if d.From == "" {
		d.From = now
		// the usual first day, unless that is over or after the days given
		if day := usualFrom.Format(time.DateOnly); fixed && day > now && day <= d.Until {
			d.From = day
		}
	}
	first, err1 := time.Parse(time.DateOnly, d.From)
	last, err2 := time.Parse(time.DateOnly, d.Until)
	switch {
	case err1 != nil || err2 != nil:
		return d, errDays
	case d.Until < now:
		return d, errPast
	case last.Before(first):
		return d, errOrder
	case last.Sub(first) >= MaxSeasonDays*24*time.Hour:
		return d, errLong
	}
	q := `INSERT INTO %s (owner, target, season, from_day, until_day, updated_at) VALUES (?, ?, ?, ?, ?, ?) `
	if s.d == database.MySQL {
		q += `ON DUPLICATE KEY UPDATE season = VALUES(season), from_day = VALUES(from_day), until_day = VALUES(until_day), updated_at = VALUES(updated_at)`
	} else {
		q += `ON CONFLICT (owner, target) DO UPDATE SET season = excluded.season, from_day = excluded.from_day, until_day = excluded.until_day, updated_at = excluded.updated_at`
	}
	_, err := s.db.ExecContext(ctx, s.q(q, s.looks), owner, target, d.Key, d.From, d.Until, time.Now().UnixMicro())
	return d, err
}

// Remove takes off the look owner gave target.
func (s *Seasons) Remove(ctx context.Context, owner, target string) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM %s WHERE owner = ? AND target = ?`, s.looks), owner, target)
	return err
}

// given are the looks target got, by owner.
func (s *Seasons) given(ctx context.Context, target string) (map[string]Dressing, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT owner, season, from_day, until_day FROM %s WHERE target = ?`, s.looks), target)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]Dressing{}
	for rows.Next() {
		var d Dressing
		var key string
		if err := rows.Scan(&d.By, &key, &d.From, &d.Until); err != nil {
			return nil, err
		}
		var ok bool
		if d.Season, ok = paneltheme.FindSeason(key); ok {
			out[d.By] = d
		}
	}
	return out, rows.Err()
}

// Given is the look owner gave target; ok is false when there is none.
func (s *Seasons) Given(ctx context.Context, owner, target string) (d Dressing, ok bool, err error) {
	all, err := s.given(ctx, target)
	d, ok = all[owner]
	return d, ok, err
}

// Showing is the look account has on a day; ok is false when there is none.
// above are the accounts that may decorate it, nearest first: the first
// with a look for that day wins. It doesn't ask whether account wants it;
// see Off.
func (s *Seasons) Showing(ctx context.Context, account string, day time.Time, above ...string) (d Dressing, ok bool, err error) {
	all, err := s.given(ctx, account)
	if err != nil {
		return d, false, err
	}
	for _, owner := range above {
		if d, ok := all[owner]; ok && d.On(day.Format(time.DateOnly)) {
			return d, true, nil
		}
	}
	return Dressing{}, false, nil
}

// Off reports whether account turned a season off.
func (s *Seasons) Off(ctx context.Context, account, season string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM %s WHERE account = ? AND season = ?`, s.off), account, season).Scan(&n)
	return n > 0, err
}

// TurnOff turns a season off for everybody in account, also in later years,
// or on again.
func (s *Seasons) TurnOff(ctx context.Context, account, season string, off bool) error {
	if _, ok := paneltheme.FindSeason(season); !ok || account == "" {
		return ErrNoSeason
	}
	// delete first: the same on every database, and pressing twice is fine
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, s.q(`DELETE FROM %s WHERE account = ? AND season = ?`, s.off), account, season); err != nil {
		return err
	}
	if off {
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO %s (account, season, updated_at) VALUES (?, ?, ?)`, s.off), account, season, time.Now().UnixMicro()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Wearer says who wears seasonal looks in a panel.
type Wearer struct {
	// Account is the account the signed-in user belongs to ("": none).
	Account func(ctx *filament.Context) string
	// Above are the accounts that may decorate an account, nearest first.
	Above func(ctx context.Context, account string) []string
	// Now is the current time where the account is (nil: the server's).
	Now func(ctx *filament.Context) time.Time
	// CanTurnOff decides who may turn a look off for the whole account
	// (nil: nobody). Everyone can hide it on their own device.
	CanTurnOff func(ctx *filament.Context) bool
}

// WornBy makes a panel wear the looks its account was given
// (filament.Panel.SeasonalLook).
func (s *Seasons) WornBy(w Wearer) filament.SeasonalLook {
	may := func(ctx *filament.Context) bool { return w.CanTurnOff != nil && w.CanTurnOff(ctx) }
	return filament.SeasonalLook{
		Current: func(ctx *filament.Context) (*filament.Season, error) {
			account := w.Account(ctx)
			if account == "" {
				return nil, nil
			}
			now := time.Now()
			if w.Now != nil {
				now = w.Now(ctx)
			}
			d, ok, err := s.Showing(ctx.GoContext(), account, now, w.Above(ctx.GoContext(), account)...)
			if err != nil || !ok {
				return nil, err
			}
			off, err := s.Off(ctx.GoContext(), account, d.Key)
			return &filament.Season{Season: d.Season, Until: d.Until, Off: off, CanTurnOff: may(ctx)}, err
		},
		TurnOff: func(ctx *filament.Context, season string, off bool) error {
			if !may(ctx) {
				return filament.ErrForbidden
			}
			return s.TurnOff(ctx.GoContext(), w.Account(ctx), season, off)
		},
	}
}
