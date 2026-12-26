package sqlstore

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	gsupport "github.com/hmmdlthf/golaravel/pkg/support"
)

// Tickets implements golaravel's support.Store, IntakeStore and
// RecordingStore. A ticket and its messages are one JSON document, as is each
// intake and each voice recording; the columns used for filtering are kept
// next to it.
type Tickets struct{ s *Store }

// Tickets returns the support ticket store (support.SetDefaultStore).
func (s *Store) Tickets() *Tickets { return &Tickets{s: s} }

// notFound is an unknown ticket: GoLaravel's ErrTicketNotFound, which the
// support routes and the agent desk test for.
func notFound(id string) error {
	return fmt.Errorf("ticket %s not found: %w", id, gsupport.ErrTicketNotFound)
}

func ticketSearch(t *gsupport.Ticket) string {
	return strings.ToLower(strings.Join([]string{t.Subject, t.UserName, t.UserEmail, t.UserKey, t.ID}, " "))
}

func (k *Tickets) CreateTicket(ctx context.Context, t *gsupport.Ticket) error {
	if t.ID == "" {
		t.ID = gsupport.GenerateTicketID()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now()
	}
	t.UpdatedAt = time.Now()
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	s := k.s
	_, err = s.db.ExecContext(ctx, s.q(`INSERT INTO `+s.table("tickets")+` (id, tenant_id, panel_id, category, mode, status, user_key, department, search, created_at, updated_at, data) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		t.ID, t.TenantID, t.PanelID, t.Category, t.Mode, t.Status, t.UserKey, t.Department, ticketSearch(t), sortableTS(t.CreatedAt), sortableTS(t.UpdatedAt), string(data))
	return err
}

func (k *Tickets) GetTicket(ctx context.Context, id string) (*gsupport.Ticket, error) {
	s := k.s
	var data string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT data FROM `+s.table("tickets")+` WHERE id = ?`), id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound(id)
	}
	if err != nil {
		return nil, err
	}
	var t gsupport.Ticket
	if err := json.Unmarshal([]byte(data), &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// ListTickets filters like the memory store (a ticket without a tenant or
// panel matches every tenant / panel filter), newest activity first.
func (k *Tickets) ListTickets(ctx context.Context, f gsupport.TicketFilter) ([]*gsupport.Ticket, error) {
	s := k.s
	where, args := []string{"1 = 1"}, []any{}
	if f.TenantID != "" {
		where = append(where, "(tenant_id = ? OR tenant_id = '' OR tenant_id IS NULL)")
		args = append(args, f.TenantID)
	}
	if f.PanelID != "" {
		where = append(where, "(panel_id = ? OR panel_id = '' OR panel_id IS NULL)")
		args = append(args, f.PanelID)
	}
	for col, v := range map[string]string{"category": f.Category, "mode": f.Mode, "status": f.Status, "user_key": f.UserKey, "department": f.Department} {
		if v != "" {
			where = append(where, col+" = ?")
			args = append(args, v)
		}
	}
	if q := strings.ToLower(strings.TrimSpace(f.Search)); q != "" {
		where = append(where, "search LIKE ? ESCAPE '!'")
		args = append(args, "%"+likeEscape(q)+"%")
	}
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT data FROM `+s.table("tickets")+` WHERE `+strings.Join(where, " AND ")+` ORDER BY updated_at DESC, id`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*gsupport.Ticket{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var t gsupport.Ticket
		if json.Unmarshal([]byte(data), &t) == nil && (f.TargetPanel == "" || t.TargetPanel == f.TargetPanel || f.IncludeEmptyTarget && t.TargetPanel == "") {
			out = append(out, &t)
		}
	}
	return out, rows.Err()
}

// change loads a ticket, applies fn and writes it back in one transaction.
func (k *Tickets) change(ctx context.Context, id string, fn func(t *gsupport.Ticket)) error {
	return k.changeIf(ctx, id, func(t *gsupport.Ticket) bool {
		fn(t)
		t.UpdatedAt = time.Now()
		return true
	})
}

// changeIf is change with fn deciding whether to write (and setting
// UpdatedAt itself).
func (k *Tickets) changeIf(ctx context.Context, id string, fn func(t *gsupport.Ticket) bool) error {
	s := k.s
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	lock := ""
	if s.dialect != SQLite {
		lock = " FOR UPDATE"
	}
	var data string
	err = tx.QueryRowContext(ctx, s.q(`SELECT data FROM `+s.table("tickets")+` WHERE id = ?`+lock), id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound(id)
	}
	if err != nil {
		return err
	}
	var t gsupport.Ticket
	if err := json.Unmarshal([]byte(data), &t); err != nil {
		return err
	}
	if !fn(&t) {
		return nil
	}
	b, err := json.Marshal(&t)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE `+s.table("tickets")+` SET tenant_id = ?, panel_id = ?, category = ?, mode = ?, status = ?, user_key = ?, department = ?, search = ?, updated_at = ?, data = ? WHERE id = ?`),
		t.TenantID, t.PanelID, t.Category, t.Mode, t.Status, t.UserKey, t.Department, ticketSearch(&t), sortableTS(t.UpdatedAt), string(b), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (k *Tickets) AddMessage(ctx context.Context, ticketID string, msg *gsupport.SupportMessage) error {
	if msg.ID == "" {
		msg.ID = gsupport.GenerateMessageID()
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now()
	}
	msg.TicketID = ticketID
	return k.change(ctx, ticketID, func(t *gsupport.Ticket) { t.Messages = append(t.Messages, *msg) })
}

func (k *Tickets) UpdateTicket(ctx context.Context, t *gsupport.Ticket) error {
	return k.change(ctx, t.ID, func(cur *gsupport.Ticket) {
		created, receipts := cur.CreatedAt, cur.Receipts
		*cur = *t
		cur.CreatedAt, cur.Receipts = created, receipts
	})
}

// MarkReceipt records that side received, or with read saw, the messages up
// to at. It leaves the ticket's place in the list alone and writes nothing
// when it is no news.
func (k *Tickets) MarkReceipt(ctx context.Context, ticketID string, side gsupport.Side, read bool, at time.Time) (bool, error) {
	changed := false
	err := k.changeIf(ctx, ticketID, func(t *gsupport.Ticket) bool {
		changed = t.Receipts.Advance(side, read, at)
		return changed
	})
	return changed && err == nil, err
}

func (k *Tickets) UpdateTicketStatus(ctx context.Context, id, status string) error {
	return k.change(ctx, id, func(t *gsupport.Ticket) { t.Status = status })
}

func (k *Tickets) UpdateTicketMode(ctx context.Context, id, mode string) error {
	return k.change(ctx, id, func(t *gsupport.Ticket) { t.Mode = mode })
}

func (k *Tickets) EscalateTicket(ctx context.Context, id, targetPanel, reason string) error {
	return k.change(ctx, id, func(t *gsupport.Ticket) {
		now := time.Now()
		t.Status = gsupport.StatusEscalated
		t.Mode = gsupport.ModeLive
		t.TargetPanel = targetPanel
		t.EscalatedAt = &now
		t.EscalatedReason = reason
	})
}

// AddIntake stores an intake, filling ID, Status and CreatedAt when empty.
func (k *Tickets) AddIntake(ctx context.Context, in *gsupport.Intake) error {
	if in.ID == "" {
		in.ID = gsupport.GenerateIntakeID()
	}
	if in.Status == "" {
		in.Status = gsupport.IntakeStatusNew
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = time.Now()
	}
	data, err := json.Marshal(in)
	if err != nil {
		return err
	}
	s := k.s
	_, err = s.db.ExecContext(ctx, s.q(`INSERT INTO `+s.table("support_intakes")+` (id, ticket_id, tenant_id, kind, status, created_at, data) VALUES (?, ?, ?, ?, ?, ?, ?)`),
		in.ID, in.TicketID, in.TenantID, in.Kind, in.Status, sortableTS(in.CreatedAt), string(data))
	return err
}

// ListIntakes returns the matching intakes, oldest first.
func (k *Tickets) ListIntakes(ctx context.Context, f gsupport.IntakeFilter) ([]*gsupport.Intake, error) {
	s := k.s
	where, args := []string{"1 = 1"}, []any{}
	for _, c := range []struct{ col, v string }{
		{"ticket_id", f.TicketID}, {"tenant_id", f.TenantID}, {"kind", f.Kind}, {"status", f.Status},
	} {
		if c.v != "" {
			where = append(where, c.col+" = ?")
			args = append(args, c.v)
		}
	}
	if !f.Since.IsZero() {
		where = append(where, "created_at >= ?")
		args = append(args, sortableTS(f.Since))
	}
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT data FROM `+s.table("support_intakes")+` WHERE `+strings.Join(where, " AND ")+` ORDER BY created_at, id`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*gsupport.Intake{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var in gsupport.Intake
		if err := json.Unmarshal([]byte(data), &in); err != nil {
			return nil, err
		}
		out = append(out, &in)
	}
	return out, rows.Err()
}

// storedRecording is a recording as kept in the data column. VoiceRecording
// leaves its disk path out of JSON, so it is kept here.
type storedRecording struct {
	*gsupport.VoiceRecording
	Path string `json:"path,omitempty"`
}

// AddRecording stores a recording against a ticket, replacing one with the
// same ID. Audio is kept only when the recording is not on disk.
func (k *Tickets) AddRecording(ctx context.Context, ticketID string, rec *gsupport.VoiceRecording) error {
	if rec.ID == "" {
		return errors.New("sqlstore: recording has no ID")
	}
	cp := *rec
	cp.AudioBase64 = ""
	if rec.Path != "" {
		cp.AudioData = nil
	} else if len(cp.AudioData) == 0 && rec.AudioBase64 != "" {
		audio, err := base64.StdEncoding.DecodeString(rec.AudioBase64)
		if err != nil {
			return fmt.Errorf("sqlstore: recording audio: %w", err)
		}
		cp.AudioData = audio
	}
	data, err := json.Marshal(storedRecording{VoiceRecording: &cp, Path: rec.Path})
	if err != nil {
		return err
	}
	s := k.s
	q := `INSERT INTO ` + s.table("support_recordings") + ` (id, ticket_id, data) VALUES (?, ?, ?)`
	if s.dialect == MySQL {
		q += ` ON DUPLICATE KEY UPDATE ticket_id = VALUES(ticket_id), data = VALUES(data)`
	} else {
		q += ` ON CONFLICT (id) DO UPDATE SET ticket_id = excluded.ticket_id, data = excluded.data`
	}
	_, err = s.db.ExecContext(ctx, s.q(q), rec.ID, ticketID, string(data))
	return err
}

// GetRecording returns a recording and the ticket that owns it.
func (k *Tickets) GetRecording(ctx context.Context, id string) (string, *gsupport.VoiceRecording, error) {
	s := k.s
	var ticketID, data string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT ticket_id, data FROM `+s.table("support_recordings")+` WHERE id = ?`), id).Scan(&ticketID, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, fmt.Errorf("recording %s not found", id)
	}
	if err != nil {
		return "", nil, err
	}
	var rec gsupport.VoiceRecording
	stored := storedRecording{VoiceRecording: &rec}
	if err := json.Unmarshal([]byte(data), &stored); err != nil {
		return "", nil, err
	}
	rec.Path = stored.Path
	if len(rec.AudioData) > 0 {
		rec.AudioBase64 = base64.StdEncoding.EncodeToString(rec.AudioData)
	}
	return ticketID, &rec, nil
}

var (
	_ gsupport.Store          = (*Tickets)(nil)
	_ gsupport.IntakeStore    = (*Tickets)(nil)
	_ gsupport.RecordingStore = (*Tickets)(nil)
	_ gsupport.ReceiptStore   = (*Tickets)(nil)
)
