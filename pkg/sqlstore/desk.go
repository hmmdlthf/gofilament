package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/golaravel/gofilament/pkg/desk"
)

// DeskStore implements desk.Store. An agent is one JSON document, as is each
// log entry; an assignment is kept in columns, since nearly every field is
// filtered or sorted on. Rows read back "in the order added" follow the
// auto-numbered seq column.
//
// An open assignment carries open_key "<kind>:<ref_id>" under a unique index
// (closed ones carry NULL), so the database itself keeps work to one open
// assignment.
type DeskStore struct{ s *Store }

// Desk returns the agent desk store (desk.Config.Store).
func (s *Store) Desk() *DeskStore { return &DeskStore{s: s} }

var _ desk.Store = (*DeskStore)(nil)

func (d *DeskStore) Agent(ctx context.Context, userID string) (*desk.Agent, error) {
	s := d.s
	var data string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT data FROM `+s.table("desk_agents")+` WHERE user_id = ?`), userID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, desk.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var a desk.Agent
	if err := json.Unmarshal([]byte(data), &a); err != nil {
		return nil, err
	}
	return &a, nil
}

func (d *DeskStore) SaveAgent(ctx context.Context, a *desk.Agent) error {
	if a.UserID == "" {
		return errors.New("desk: agent has no user ID")
	}
	c := *a
	c.LastAssignedAt = c.LastAssignedAt.UTC()
	data, err := json.Marshal(&c)
	if err != nil {
		return err
	}
	s := d.s
	q := `INSERT INTO ` + s.table("desk_agents") + ` (user_id, data) VALUES (?, ?)`
	if s.dialect == MySQL {
		q += ` ON DUPLICATE KEY UPDATE data = VALUES(data)`
	} else {
		q += ` ON CONFLICT (user_id) DO UPDATE SET data = excluded.data`
	}
	_, err = s.db.ExecContext(ctx, s.q(q), a.UserID, string(data))
	return err
}

// Agents returns the known agents in the order asked.
func (d *DeskStore) Agents(ctx context.Context, userIDs []string) ([]*desk.Agent, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	s := d.s
	in, args := inList(userIDs)
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT user_id, data FROM `+s.table("desk_agents")+` WHERE user_id IN (`+in+`)`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[string]string{}
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		byID[id] = data
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []*desk.Agent
	for _, id := range userIDs {
		data, ok := byID[id]
		if !ok {
			continue
		}
		var a desk.Agent
		if err := json.Unmarshal([]byte(data), &a); err != nil {
			return nil, err
		}
		out = append(out, &a)
	}
	return out, nil
}

const assignmentCols = `id, kind, ref_id, step, pool_kind, pool_panel, pool_stage, pool_tenant, language, agent_id, open, waiting_since, assigned_at, closed_at, rev`

func scanAssignment(sc interface{ Scan(...any) error }) (*desk.Assignment, error) {
	var (
		a                                  desk.Assignment
		kind, step, poolKind               string
		open                               int
		waitingSince, assignedAt, closedAt string
	)
	if err := sc.Scan(&a.ID, &kind, &a.RefID, &step, &poolKind, &a.Pool.Panel, &a.Pool.Stage, &a.Pool.TenantID,
		&a.Language, &a.AgentID, &open, &waitingSince, &assignedAt, &closedAt, &a.Rev); err != nil {
		return nil, err
	}
	a.Kind, a.Step, a.Pool.Kind = desk.WorkKind(kind), desk.Step(step), desk.PoolKind(poolKind)
	a.Open = open != 0
	a.WaitingSince, a.AssignedAt, a.ClosedAt = parseTS(waitingSince), parseTS(assignedAt), parseTS(closedAt)
	return &a, nil
}

func (d *DeskStore) queryAssignments(ctx context.Context, where string, args ...any) ([]*desk.Assignment, error) {
	s := d.s
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT `+assignmentCols+` FROM `+s.table("desk_assignments")+` WHERE `+where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*desk.Assignment
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// OpenFor returns the open assignment for the work; should there be more
// than one, the newest.
func (d *DeskStore) OpenFor(ctx context.Context, kind desk.WorkKind, refID string) (*desk.Assignment, error) {
	list, err := d.queryAssignments(ctx, `kind = ? AND ref_id = ? AND open = 1 ORDER BY seq DESC`, string(kind), refID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, desk.ErrNotFound
	}
	return list[0], nil
}

func (d *DeskStore) Assignment(ctx context.Context, id string) (*desk.Assignment, error) {
	list, err := d.queryAssignments(ctx, `id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, desk.ErrNotFound
	}
	return list[0], nil
}

// openKey is the open_key column: the work's identity while open, NULL once
// closed.
func openKey(a *desk.Assignment) any {
	if !a.Open {
		return nil
	}
	return string(a.Kind) + ":" + a.RefID
}

// isOpenKeyTaken reports whether err is the unique index on open_key
// refusing a second open assignment for the same work.
func (s *Store) isOpenKeyTaken(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	switch s.dialect {
	case MySQL:
		// Error 1062: Duplicate entry '…' for key '[table.]<index>'
		return strings.Contains(msg, "Duplicate entry") && strings.Contains(msg, s.openKeyIndex()+"'")
	case Postgres:
		// duplicate key value violates unique constraint "<index>"
		return strings.Contains(msg, `unique constraint "`+s.openKeyIndex()+`"`)
	}
	// UNIQUE constraint failed: <table>.open_key
	return strings.Contains(msg, "UNIQUE constraint failed: "+s.table("desk_assignments")+".open_key")
}

func (s *Store) openKeyIndex() string { return s.table("desk_assignments") + "_open_key_idx" }

func (d *DeskStore) CreateAssignment(ctx context.Context, a *desk.Assignment) error {
	if a.ID == "" {
		a.ID = newID("asg-")
	}
	s := d.s
	_, err := s.db.ExecContext(ctx, s.q(`INSERT INTO `+s.table("desk_assignments")+` (`+assignmentCols+`, pool_key, open_key) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		a.ID, string(a.Kind), a.RefID, string(a.Step), string(a.Pool.Kind), a.Pool.Panel, a.Pool.Stage, a.Pool.TenantID,
		a.Language, a.AgentID, boolInt(a.Open), sortableTS(a.WaitingSince), sortableTS(a.AssignedAt), sortableTS(a.ClosedAt), 1,
		a.Pool.Key(), openKey(a))
	if s.isOpenKeyTaken(err) {
		return desk.ErrConflict
	}
	if err != nil {
		return err
	}
	a.Rev = 1
	return nil
}

// UpdateAssignment saves a only when the stored rev still equals rev.
func (d *DeskStore) UpdateAssignment(ctx context.Context, a *desk.Assignment, rev int) error {
	s := d.s
	res, err := s.db.ExecContext(ctx, s.q(`UPDATE `+s.table("desk_assignments")+` SET kind = ?, ref_id = ?, step = ?, pool_kind = ?, pool_panel = ?, pool_stage = ?, pool_tenant = ?, pool_key = ?, language = ?, agent_id = ?, open = ?, open_key = ?, waiting_since = ?, assigned_at = ?, closed_at = ?, rev = ? WHERE id = ? AND rev = ?`),
		string(a.Kind), a.RefID, string(a.Step), string(a.Pool.Kind), a.Pool.Panel, a.Pool.Stage, a.Pool.TenantID, a.Pool.Key(),
		a.Language, a.AgentID, boolInt(a.Open), openKey(a), sortableTS(a.WaitingSince), sortableTS(a.AssignedAt), sortableTS(a.ClosedAt), rev+1,
		a.ID, rev)
	if s.isOpenKeyTaken(err) {
		return desk.ErrConflict
	}
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var one int
		err := s.db.QueryRowContext(ctx, s.q(`SELECT 1 FROM `+s.table("desk_assignments")+` WHERE id = ?`), a.ID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return desk.ErrNotFound
		}
		if err != nil {
			return err
		}
		return desk.ErrConflict
	}
	a.Rev = rev + 1
	return nil
}

// Assignments filters like the memory store, WaitingSince oldest first and
// creation order among equals.
func (d *DeskStore) Assignments(ctx context.Context, f desk.AssignmentFilter) ([]*desk.Assignment, error) {
	where, args := []string{"1 = 1"}, []any{}
	if len(f.Pools) > 0 {
		keys := make([]string, len(f.Pools))
		for i, p := range f.Pools {
			keys[i] = p.Key()
		}
		in, a := inList(keys)
		where = append(where, "pool_key IN ("+in+")")
		args = append(args, a...)
	}
	if f.AgentID != "" {
		where = append(where, "agent_id = ?")
		args = append(args, f.AgentID)
	}
	if f.Waiting {
		where = append(where, "agent_id = '' AND open = 1")
	}
	if f.OpenOnly {
		where = append(where, "open = 1")
	}
	if f.RefID != "" {
		where = append(where, "ref_id = ?")
		args = append(args, f.RefID)
	}
	if f.ClosedOnly {
		where = append(where, "open = 0")
	}
	return d.queryAssignments(ctx, strings.Join(where, " AND ")+" ORDER BY waiting_since, seq", args...)
}

// OpenCounts has an entry for every user asked, 0 when they hold nothing.
func (d *DeskStore) OpenCounts(ctx context.Context, userIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(userIDs))
	for _, id := range userIDs {
		out[id] = 0
	}
	if len(userIDs) == 0 {
		return out, nil
	}
	s := d.s
	in, args := inList(userIDs)
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT agent_id, COUNT(*) FROM `+s.table("desk_assignments")+` WHERE open = 1 AND agent_id IN (`+in+`) GROUP BY agent_id`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func (d *DeskStore) AddLog(ctx context.Context, e *desk.LogEntry) error {
	if e.ID == "" {
		e.ID = newID("log-")
	}
	c := *e
	c.At = c.At.UTC()
	data, err := json.Marshal(&c)
	if err != nil {
		return err
	}
	s := d.s
	_, err = s.db.ExecContext(ctx, s.q(`INSERT INTO `+s.table("desk_log")+` (id, assignment_id, at, data) VALUES (?, ?, ?, ?)`),
		e.ID, e.AssignmentID, sortableTS(e.At), string(data))
	return err
}

// Logs returns the assignment's log, At oldest first and the order added
// among equals.
func (d *DeskStore) Logs(ctx context.Context, assignmentID string) ([]*desk.LogEntry, error) {
	s := d.s
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT data FROM `+s.table("desk_log")+` WHERE assignment_id = ? ORDER BY at, seq`), assignmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*desk.LogEntry
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var e desk.LogEntry
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			return nil, err
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

// AddWalk links a walk to a ticket; a repeat is ignored.
func (d *DeskStore) AddWalk(ctx context.Context, ticketID, walkID string) error {
	s := d.s
	q := `INSERT INTO ` + s.table("desk_walks") + ` (ticket_id, walk_id) VALUES (?, ?) ON CONFLICT DO NOTHING`
	if s.dialect == MySQL {
		q = `INSERT IGNORE INTO ` + s.table("desk_walks") + ` (ticket_id, walk_id) VALUES (?, ?)`
	}
	_, err := s.db.ExecContext(ctx, s.q(q), ticketID, walkID)
	return err
}

// Walks returns the ticket's walk IDs, oldest first.
func (d *DeskStore) Walks(ctx context.Context, ticketID string) ([]string, error) {
	s := d.s
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT walk_id FROM `+s.table("desk_walks")+` WHERE ticket_id = ? ORDER BY seq`), ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// inList returns "?, ?, …" for vals and vals as query arguments.
func inList(vals []string) (string, []any) {
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return strings.TrimSuffix(strings.Repeat("?, ", len(vals)), ", "), args
}
