package panelthemes

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hmmdlthf/golaravel/pkg/database"
)

// SQLStore keeps themes in SQL (SQLite, MySQL, Postgres). Tables:
// <prefix>panel_themes and <prefix>panel_theme_choices. Create them with
// Migrate, or with the app's own migration of the same shape. Times are Unix
// microseconds.
type SQLStore struct {
	db              *sql.DB
	d               database.Dialect
	themes, choices string
}

var _ Store = (*SQLStore)(nil)

// NewSQLStore uses db; prefix (optional) is prepended to the table names.
func NewSQLStore(db *sql.DB, d database.Dialect, prefix ...string) (*SQLStore, error) {
	p := ""
	if len(prefix) > 0 {
		p = prefix[0]
	}
	s := &SQLStore{db: db, d: d, themes: p + "panel_themes", choices: p + "panel_theme_choices"}
	for _, n := range []string{s.themes, s.choices} {
		if !database.ValidIdentifier(n) {
			return nil, fmt.Errorf("panelthemes: invalid table name %q", n)
		}
	}
	return s, nil
}

// Migrate creates the tables if they do not exist.
func (s *SQLStore) Migrate(ctx context.Context) error {
	k := s.d.KeyType()
	for _, q := range []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (owner %s NOT NULL, id %s NOT NULL, name %s NOT NULL, theme TEXT NOT NULL,
			created_at BIGINT NOT NULL, updated_at BIGINT NOT NULL, PRIMARY KEY (owner, id))`, s.themes, k, k, k),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (owner %s NOT NULL, target %s NOT NULL, theme %s NOT NULL,
			updated_at BIGINT NOT NULL, PRIMARY KEY (owner, target))`, s.choices, k, k, k),
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLStore) q(format string, args ...any) string {
	return s.d.Rebind(fmt.Sprintf(format, args...))
}

type scanner interface{ Scan(dest ...any) error }

func scanSaved(row scanner, owner string) (Saved, error) {
	t := Saved{Owner: owner}
	var raw string
	var created, updated int64
	if err := row.Scan(&t.ID, &t.Name, &raw, &created, &updated); err != nil {
		return t, err
	}
	if err := json.Unmarshal([]byte(raw), &t.Theme); err != nil {
		return t, fmt.Errorf("panelthemes: theme %s: %w", t.ID, err)
	}
	t.CreatedAt, t.UpdatedAt = time.UnixMicro(created), time.UnixMicro(updated)
	return t, nil
}

func (s *SQLStore) List(ctx context.Context, owner string) ([]Saved, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT id, name, theme, created_at, updated_at FROM %s WHERE owner = ? ORDER BY created_at DESC, id`, s.themes), owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Saved
	for rows.Next() {
		t, err := scanSaved(rows, owner)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *SQLStore) Find(ctx context.Context, owner, id string) (Saved, error) {
	t, err := scanSaved(s.db.QueryRowContext(ctx, s.q(`SELECT id, name, theme, created_at, updated_at FROM %s WHERE owner = ? AND id = ?`, s.themes), owner, id), owner)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

func (s *SQLStore) Save(ctx context.Context, t Saved, limit int) (Saved, error) {
	raw, err := json.Marshal(t.Theme)
	if err != nil {
		return t, err
	}
	now := time.Now()
	t.UpdatedAt = now
	if t.ID != "" {
		res, err := s.db.ExecContext(ctx, s.q(`UPDATE %s SET name = ?, theme = ?, updated_at = ? WHERE owner = ? AND id = ?`, s.themes),
			t.Name, string(raw), now.UnixMicro(), t.Owner, t.ID)
		if err != nil {
			return t, err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNotFound
			}
			return t, err
		}
		return t, nil
	}
	var n int
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM %s WHERE owner = ?`, s.themes), t.Owner).Scan(&n); err != nil {
		return t, err
	}
	if limit > 0 && n >= limit {
		return t, ErrTooMany
	}
	t.ID, t.CreatedAt = savedPrefix+strings.ToLower(rand.Text()), now
	_, err = s.db.ExecContext(ctx, s.q(`INSERT INTO %s (owner, id, name, theme, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, s.themes),
		t.Owner, t.ID, t.Name, string(raw), now.UnixMicro(), now.UnixMicro())
	return t, err
}

func (s *SQLStore) Delete(ctx context.Context, owner, id string) error {
	// in one statement, so a theme chosen meanwhile stays
	res, err := s.db.ExecContext(ctx, s.q(`DELETE FROM %s WHERE owner = ? AND id = ?
		AND NOT EXISTS (SELECT 1 FROM %s c WHERE c.owner = ? AND c.theme = ?)`, s.themes, s.choices), owner, id, owner, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	if _, err := s.Find(ctx, owner, id); err != nil {
		return err
	}
	return ErrInUse
}

func (s *SQLStore) Choice(ctx context.Context, owner, target string) (string, error) {
	var key string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT theme FROM %s WHERE owner = ? AND target = ?`, s.choices), owner, target).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return key, err
}

func (s *SQLStore) Choices(ctx context.Context, owner string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT target, theme FROM %s WHERE owner = ?`, s.choices), owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var target, key string
		if err := rows.Scan(&target, &key); err != nil {
			return nil, err
		}
		out[target] = key
	}
	return out, rows.Err()
}

func (s *SQLStore) Choose(ctx context.Context, owner, target, key string) error {
	if key == "" {
		_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM %s WHERE owner = ? AND target = ?`, s.choices), owner, target)
		return err
	}
	q := `INSERT INTO %s (owner, target, theme, updated_at) VALUES (?, ?, ?, ?) `
	if s.d == database.MySQL {
		q += `ON DUPLICATE KEY UPDATE theme = VALUES(theme), updated_at = VALUES(updated_at)`
	} else {
		q += `ON CONFLICT (owner, target) DO UPDATE SET theme = excluded.theme, updated_at = excluded.updated_at`
	}
	_, err := s.db.ExecContext(ctx, s.q(q, s.choices), owner, target, key, time.Now().UnixMicro())
	return err
}
