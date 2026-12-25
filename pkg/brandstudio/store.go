package brandstudio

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

// SQLStore keeps designs in SQL (SQLite, MySQL, Postgres). Tables:
// <prefix>brand_designs and <prefix>brand_design_events. Create them with
// Migrate, or with the app's own migration of the same shape. Times are Unix
// microseconds.
type SQLStore struct {
	db              *sql.DB
	d               database.Dialect
	designs, events string
}

var _ Store = (*SQLStore)(nil)

// NewSQLStore uses db; prefix (optional) is prepended to the table names.
func NewSQLStore(db *sql.DB, d database.Dialect, prefix ...string) (*SQLStore, error) {
	p := ""
	if len(prefix) > 0 {
		p = prefix[0]
	}
	s := &SQLStore{db: db, d: d, designs: p + "brand_designs", events: p + "brand_design_events"}
	if !database.ValidIdentifier(s.events) {
		return nil, fmt.Errorf("brandstudio: invalid table name %q", s.events)
	}
	return s, nil
}

// Migrate creates the tables if they do not exist.
func (s *SQLStore) Migrate(ctx context.Context) error {
	k := s.d.KeyType()
	for _, q := range []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (owner %s NOT NULL, id %s NOT NULL, kind %s NOT NULL, name %s NOT NULL,
			design TEXT NOT NULL, created_at BIGINT NOT NULL, updated_at BIGINT NOT NULL, PRIMARY KEY (owner, id))`, s.designs, k, k, k, k),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (owner %s NOT NULL, id %s NOT NULL, design_id %s NOT NULL, kind %s NOT NULL, name %s NOT NULL,
			action %s NOT NULL, detail %s NOT NULL, done_by %s NOT NULL, created_at BIGINT NOT NULL, PRIMARY KEY (owner, id))`, s.events, k, k, k, k, k, k, k, k),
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

func newID() string { return strings.ToLower(rand.Text()) }

func (d *Design) content() any {
	if d.Group == GroupSeal {
		return &d.Seal
	}
	if d.Group == GroupMarketing {
		return &d.Advert
	}
	return &d.Paper
}

const designColumns = `id, name, design, created_at, updated_at`

func scan(row interface{ Scan(dest ...any) error }, owner, group string) (Design, error) {
	d := Design{Owner: owner, Group: group}
	var raw string
	var created, updated int64
	if err := row.Scan(&d.ID, &d.Name, &raw, &created, &updated); err != nil {
		return d, err
	}
	if err := json.Unmarshal([]byte(raw), d.content()); err != nil {
		return d, fmt.Errorf("brandstudio: design %s: %w", d.ID, err)
	}
	d.CreatedAt, d.UpdatedAt = time.UnixMicro(created), time.UnixMicro(updated)
	return d, nil
}

func (s *SQLStore) List(ctx context.Context, owner, group string) ([]Design, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT `+designColumns+` FROM %s WHERE owner = ? AND kind = ? ORDER BY created_at DESC, id`, s.designs), owner, group)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Design
	for rows.Next() {
		d, err := scan(rows, owner, group)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *SQLStore) Find(ctx context.Context, owner, group, id string) (Design, error) {
	d, err := scan(s.db.QueryRowContext(ctx, s.q(`SELECT `+designColumns+` FROM %s WHERE owner = ? AND kind = ? AND id = ?`, s.designs), owner, group, id), owner, group)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLStore) Save(ctx context.Context, d Design, limit int) (Design, error) {
	raw, err := json.Marshal(d.content())
	if err != nil {
		return d, err
	}
	now := time.Now()
	if d.ID == "" || d.UpdatedAt.IsZero() {
		d.UpdatedAt = now
	}
	if d.ID != "" {
		return d, affected(s.db.ExecContext(ctx, s.q(`UPDATE %s SET name = ?, design = ?, updated_at = ? WHERE owner = ? AND kind = ? AND id = ?`, s.designs),
			d.Name, string(raw), d.UpdatedAt.UnixMicro(), d.Owner, d.Group, d.ID))
	}
	var n int
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM %s WHERE owner = ? AND kind = ?`, s.designs), d.Owner, d.Group).Scan(&n); err != nil {
		return d, err
	}
	if limit > 0 && n >= limit {
		return d, ErrTooMany
	}
	d.ID, d.CreatedAt = newID(), now
	_, err = s.db.ExecContext(ctx, s.q(`INSERT INTO %s (owner, id, kind, name, design, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, s.designs),
		d.Owner, d.ID, d.Group, d.Name, string(raw), now.UnixMicro(), now.UnixMicro())
	return d, err
}

func (s *SQLStore) Delete(ctx context.Context, owner, group, id string) error {
	return affected(s.db.ExecContext(ctx, s.q(`DELETE FROM %s WHERE owner = ? AND kind = ? AND id = ?`, s.designs), owner, group, id))
}

func (s *SQLStore) Record(ctx context.Context, e Event) error {
	_, err := s.db.ExecContext(ctx, s.q(`INSERT INTO %s (owner, id, design_id, kind, name, action, detail, done_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, s.events),
		e.Owner, newID(), e.DesignID, e.Group, e.Name, e.Action, e.Detail, e.By, time.Now().UnixMicro())
	return err
}

func (s *SQLStore) Events(ctx context.Context, owner, group, id string, limit int) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT name, action, detail, done_by, created_at FROM %s
		WHERE owner = ? AND kind = ? AND design_id = ? ORDER BY created_at DESC LIMIT ?`, s.events), owner, group, id, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Event
	for rows.Next() {
		e := Event{Owner: owner, Group: group, DesignID: id}
		var at int64
		if err := rows.Scan(&e.Name, &e.Action, &e.Detail, &e.By, &at); err != nil {
			return nil, err
		}
		e.At = time.UnixMicro(at)
		out = append(out, e)
	}
	return out, rows.Err()
}
