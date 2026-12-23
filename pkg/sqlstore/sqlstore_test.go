package sqlstore_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gsupport "github.com/hmmdlthf/golaravel/pkg/support"
	_ "github.com/mattn/go-sqlite3"

	"github.com/golaravel/gofilament/pkg/activitylog"
	"github.com/golaravel/gofilament/pkg/notifications"
	"github.com/golaravel/gofilament/pkg/sqlstore"
)

func open(t *testing.T) (*sqlstore.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := sqlstore.New(db, sqlstore.SQLite)
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate must be repeatable: %v", err)
	}
	return s, path
}

// reopen simulates a restart: a new handle on the same file.
func reopen(t *testing.T, path string) *sqlstore.Store {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return sqlstore.New(db, sqlstore.SQLite)
}

func TestWebSessions(t *testing.T) {
	s, path := open(t)
	ctx := context.Background()
	w := s.WebSessions()
	if err := w.PutSession(ctx, "h1", "u1", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	_ = w.PutSession(ctx, "old", "u1", time.Now().Add(-time.Minute))
	if id, ok, err := reopen(t, path).WebSessions().GetSession(ctx, "h1"); err != nil || !ok || id != "u1" {
		t.Fatalf("sessions survive a restart: %q %v %v", id, ok, err)
	}
	if _, ok, _ := w.GetSession(ctx, "old"); ok {
		t.Fatal("expired sessions are not returned")
	}
	_ = w.DeleteUserSessions(ctx, "u1")
	if _, ok, _ := w.GetSession(ctx, "h1"); ok {
		t.Fatal("DeleteUserSessions signs the user out")
	}
}

func TestNotifications(t *testing.T) {
	s, path := open(t)
	n := s.Notifications()
	old := notifications.Make("Old")
	old.ID, old.CreatedAt = "n1", time.Now().Add(-time.Hour)
	_ = n.Save("ann", old)
	news := notifications.Make("New")
	news.ID = "n2"
	_ = n.Save("ann", news)
	all := notifications.Make("Maintenance tonight")
	all.ID = "b1"
	_ = n.Save("all", all)
	other := notifications.Make("Bob only")
	other.ID = "n3"
	_ = n.Save("bob", other)

	n2 := reopen(t, path).Notifications()
	list, err := n2.List("ann", 0)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, x := range list {
		titles = append(titles, x.Title)
	}
	if strings.Join(titles, ",") != "Maintenance tonight,New,Old" {
		t.Fatalf("ann sees her own and broadcast notifications, newest first: %v", titles)
	}
	if c, _ := n2.CountUnread("ann"); c != 3 {
		t.Fatalf("unread: %d", c)
	}
	if err := n2.MarkAsRead("ann", "b1"); err != nil {
		t.Fatal(err)
	}
	if c, _ := n2.CountUnread("ann"); c != 2 {
		t.Fatalf("a read broadcast counts as read for ann: %d", c)
	}
	if c, _ := n2.CountUnread("bob"); c != 2 {
		t.Fatalf("...but not for bob: %d", c)
	}
	if err := n2.MarkAsRead("ann", "n3"); err == nil {
		t.Fatal("ann cannot mark bob's notification")
	}
	_ = n2.MarkAllAsRead("ann")
	if c, _ := n2.CountUnread("ann"); c != 0 {
		t.Fatalf("mark all: %d", c)
	}
	if got, _ := n2.Get("ann", "n2"); got == nil || !got.Read || got.Title != "New" {
		t.Fatalf("get: %+v", got)
	}
	_ = n2.Clear("ann")
	if list, _ := n2.List("ann", 10); len(list) != 1 || list[0].ID != "b1" {
		t.Fatalf("clear keeps broadcasts: %v", list)
	}
	if list, _ := n2.List("bob", 1); len(list) != 1 {
		t.Fatalf("limit: %v", list)
	}
}

func TestActivities(t *testing.T) {
	s, path := open(t)
	ctx := context.Background()
	a := s.Activities()
	for i, ev := range []string{"created", "updated", "deleted"} {
		_ = a.Log(ctx, &activitylog.Activity{
			LogName: "default", SubjectType: "Order", SubjectID: "7", CauserType: "User", CauserID: "u1",
			CauserName: "Ann Lee", Event: ev, Description: "Order 7 " + ev,
			NewValues: map[string]any{"total": i}, CreatedAt: time.Now().Add(time.Duration(i) * time.Second),
		})
	}
	_ = a.Log(ctx, &activitylog.Activity{SubjectType: "Invoice", SubjectID: "1", Event: "created", Description: "100% paid_in_full"})

	a2 := reopen(t, path).Activities()
	got, _ := a2.GetBySubject(ctx, "order", "7", 2)
	if len(got) != 2 || got[0].Event != "deleted" || got[1].Event != "updated" {
		t.Fatalf("by subject, newest first, limited: %+v", got)
	}
	if got, _ := a2.GetByCauser(ctx, "User", "u1"); len(got) != 3 {
		t.Fatalf("by causer: %d", len(got))
	}
	list, total, err := a2.Query(ctx, activitylog.Filter{SubjectType: "ORDER", Page: 2, PerPage: 2})
	if err != nil || total != 3 || len(list) != 1 || list[0].Event != "created" {
		t.Fatalf("query page 2: %v %d %+v", err, total, list)
	}
	if list, total, _ := a2.Query(ctx, activitylog.Filter{Search: "ann lee"}); total != 3 || len(list) != 3 {
		t.Fatalf("search by causer name: %d", total)
	}
	if _, total, _ := a2.Query(ctx, activitylog.Filter{Search: "0% p"}); total != 1 {
		t.Fatalf("LIKE wildcards in the search are literal: %d", total)
	}
	if _, total, _ := a2.Query(ctx, activitylog.Filter{Search: "_"}); total != 1 {
		t.Fatalf("underscore is literal: %d", total)
	}
	first := got[0]
	if x, err := a2.GetByID(ctx, first.ID); err != nil || x.NewValues["total"] != float64(2) {
		t.Fatalf("get by id keeps values: %v %+v", err, x)
	}
	if _, err := a2.GetByID(ctx, "nope"); err != activitylog.ErrActivityNotFound {
		t.Fatalf("missing: %v", err)
	}
	_ = a2.Clear(ctx)
	if _, total, _ := a2.Query(ctx, activitylog.Filter{}); total != 0 {
		t.Fatal("clear")
	}
}

func TestTickets(t *testing.T) {
	s, path := open(t)
	ctx := context.Background()
	k := s.Tickets()
	t1 := &gsupport.Ticket{TenantID: "acme", PanelID: "client", UserKey: "u1", UserName: "Ann", Subject: "Printer broken", Category: "support", Mode: "ai", Status: "open"}
	if err := k.CreateTicket(ctx, t1); err != nil || t1.ID == "" {
		t.Fatalf("create: %v", err)
	}
	t2 := &gsupport.Ticket{UserKey: "u2", Subject: "Dark mode please", Category: "feature_request", Mode: "ai", Status: "open"}
	_ = k.CreateTicket(ctx, t2)
	_ = k.CreateTicket(ctx, &gsupport.Ticket{TenantID: "other", Subject: "Not mine", Status: "open"})

	k2 := reopen(t, path).Tickets()
	if err := k2.AddMessage(ctx, t1.ID, &gsupport.SupportMessage{SenderType: "user", Content: "It jams"}); err != nil {
		t.Fatal(err)
	}
	if err := k2.EscalateTicket(ctx, t1.ID, "super_admin", "needs a human"); err != nil {
		t.Fatal(err)
	}
	got, err := k2.GetTicket(ctx, t1.ID)
	if err != nil || len(got.Messages) != 1 || got.Messages[0].TicketID != t1.ID || got.Status != gsupport.StatusEscalated || got.Mode != gsupport.ModeLive || got.EscalatedAt == nil {
		t.Fatalf("ticket after message and escalation: %v %+v", err, got)
	}
	list, _ := k2.ListTickets(ctx, gsupport.TicketFilter{TenantID: "acme"})
	if len(list) != 2 || list[0].ID != t1.ID {
		t.Fatalf("tenant filter keeps unscoped tickets, newest activity first: %d", len(list))
	}
	if list, _ := k2.ListTickets(ctx, gsupport.TicketFilter{Status: "escalated"}); len(list) != 1 {
		t.Fatalf("status filter: %d", len(list))
	}
	if list, _ := k2.ListTickets(ctx, gsupport.TicketFilter{Search: "dark"}); len(list) != 1 || list[0].ID != t2.ID {
		t.Fatalf("search: %v", list)
	}
	_ = k2.UpdateTicketStatus(ctx, t2.ID, "resolved")
	_ = k2.UpdateTicketMode(ctx, t2.ID, "live")
	if g, _ := k2.GetTicket(ctx, t2.ID); g.Status != "resolved" || g.Mode != "live" {
		t.Fatalf("status/mode: %+v", g)
	}
	g, _ := k2.GetTicket(ctx, t2.ID)
	g.Priority = "high"
	_ = k2.UpdateTicket(ctx, g)
	if g2, _ := k2.GetTicket(ctx, t2.ID); g2.Priority != "high" || !g2.CreatedAt.Equal(g.CreatedAt) {
		t.Fatalf("update: %+v", g2)
	}
	if err := k2.AddMessage(ctx, "missing", &gsupport.SupportMessage{}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing ticket: %v", err)
	}
	// An unknown ticket is GoLaravel's ErrTicketNotFound, which callers
	// (the support routes, the agent desk) test for.
	if _, err := k2.GetTicket(ctx, "missing"); !errors.Is(err, gsupport.ErrTicketNotFound) {
		t.Fatalf("GetTicket of a missing ticket = %v, want ErrTicketNotFound", err)
	}
	if err := k2.UpdateTicketStatus(ctx, "missing", "open"); !errors.Is(err, gsupport.ErrTicketNotFound) {
		t.Fatalf("UpdateTicketStatus of a missing ticket = %v, want ErrTicketNotFound", err)
	}
}

// TestIntakesIndexedByCreatedAt: the queue's catch-up reads intakes by
// created_at on every run, so the column is indexed.
func TestIntakesIndexedByCreatedAt(t *testing.T) {
	_, path := open(t)
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name LIKE '%support_intakes_created_at_idx'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("support_intakes(created_at) index: %d, %v", n, err)
	}
}

var (
	_ gsupport.IntakeStore    = (*sqlstore.Tickets)(nil)
	_ gsupport.RecordingStore = (*sqlstore.Tickets)(nil)
)

func TestTicketsIntakeStore(t *testing.T) {
	s, path := open(t)
	ctx := context.Background()
	k := s.Tickets()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	newer := &gsupport.Intake{TicketID: "T1", TenantID: "acme", Kind: gsupport.IntakeFeature, Summary: "Dark mode", CreatedAt: base.Add(2 * time.Hour)}
	older := &gsupport.Intake{TicketID: "T1", TenantID: "acme", Kind: gsupport.IntakeBug, Summary: "Printer jams", Level: "high", RecordingID: "REC-1", CreatedAt: base}
	refused := &gsupport.Intake{TicketID: "T2", TenantID: "acme", Kind: gsupport.IntakeBug, Status: gsupport.IntakeStatusRefused, Reason: "out of scope", CreatedAt: base.Add(time.Hour)}
	other := &gsupport.Intake{TicketID: "T3", TenantID: "other", Kind: gsupport.IntakeBug, CreatedAt: base.Add(30 * time.Minute)}
	for _, in := range []*gsupport.Intake{newer, older, refused, other} {
		if err := k.AddIntake(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if newer.ID == "" || newer.Status != gsupport.IntakeStatusNew {
		t.Fatalf("AddIntake fills ID and status: %+v", newer)
	}
	auto := &gsupport.Intake{TicketID: "T4", TenantID: "late"}
	if err := k.AddIntake(ctx, auto); err != nil || auto.CreatedAt.IsZero() {
		t.Fatalf("AddIntake fills CreatedAt: %v %+v", err, auto)
	}

	k2 := reopen(t, path).Tickets()
	got, err := k2.ListIntakes(ctx, gsupport.IntakeFilter{TenantID: "acme", Status: gsupport.IntakeStatusNew})
	if err != nil || len(got) != 2 || got[0].ID != older.ID || got[1].ID != newer.ID {
		t.Fatalf("tenant and status filter, oldest first: %v %v", err, got)
	}
	if g := got[0]; g.Summary != "Printer jams" || g.Level != "high" || g.RecordingID != "REC-1" || g.Kind != gsupport.IntakeBug || !g.CreatedAt.Equal(base) {
		t.Fatalf("intake round-trips: %+v", g)
	}
	if got, _ := k2.ListIntakes(ctx, gsupport.IntakeFilter{Status: gsupport.IntakeStatusRefused}); len(got) != 1 || got[0].Reason != "out of scope" {
		t.Fatalf("refused intakes keep their status and reason: %v", got)
	}
	if got, _ := k2.ListIntakes(ctx, gsupport.IntakeFilter{Kind: gsupport.IntakeBug, TicketID: "T1"}); len(got) != 1 || got[0].ID != older.ID {
		t.Fatalf("kind and ticket filter: %v", got)
	}
	got, _ = k2.ListIntakes(ctx, gsupport.IntakeFilter{TenantID: "acme", Since: base.Add(time.Hour)})
	if len(got) != 2 || got[0].ID != refused.ID || got[1].ID != newer.ID {
		t.Fatalf("Since keeps intakes at or after it: %v", got)
	}
	if got, _ := k2.ListIntakes(ctx, gsupport.IntakeFilter{}); len(got) != 5 || got[len(got)-1].ID != auto.ID {
		t.Fatalf("an empty filter lists every intake, oldest first: %d", len(got))
	}

	inline := &gsupport.VoiceRecording{ID: "REC-1", MimeType: "audio/webm", DurationSeconds: 3.5, Language: "si", AudioData: []byte("sound"), OriginalText: "ayubowan", TranslatedEnglish: "hello", CreatedAt: base}
	if err := k.AddRecording(ctx, "T1", inline); err != nil {
		t.Fatal(err)
	}
	onDisk := &gsupport.VoiceRecording{ID: "REC-2", MimeType: "audio/ogg", Path: "/var/rec/2.ogg", AudioData: []byte("not kept"), CreatedAt: base}
	if err := k.AddRecording(ctx, "T2", onDisk); err != nil {
		t.Fatal(err)
	}
	ticketID, rec, err := k2.GetRecording(ctx, "REC-1")
	if err != nil || ticketID != "T1" || string(rec.AudioData) != "sound" || rec.AudioBase64 == "" || rec.Language != "si" || rec.TranslatedEnglish != "hello" || rec.DurationSeconds != 3.5 || !rec.CreatedAt.Equal(base) {
		t.Fatalf("recording round-trips with its ticket: %q %v %+v", ticketID, err, rec)
	}
	ticketID, rec, err = k2.GetRecording(ctx, "REC-2")
	if err != nil || ticketID != "T2" || rec.Path != "/var/rec/2.ogg" || len(rec.AudioData) != 0 {
		t.Fatalf("a recording on disk keeps its path, not its audio: %q %v %+v", ticketID, err, rec)
	}
	if err := k.AddRecording(ctx, "T1", &gsupport.VoiceRecording{ID: "REC-2", MimeType: "audio/mp4"}); err != nil {
		t.Fatal(err)
	}
	if ticketID, rec, _ := k2.GetRecording(ctx, "REC-2"); ticketID != "T1" || rec.MimeType != "audio/mp4" {
		t.Fatalf("adding a recording again replaces it: %q %+v", ticketID, rec)
	}
	if err := k.AddRecording(ctx, "T1", &gsupport.VoiceRecording{}); err == nil {
		t.Fatal("a recording without an ID is refused")
	}
	if _, _, err := k2.GetRecording(ctx, "missing"); err == nil {
		t.Fatal("an unknown recording is an error")
	}
}

func TestTicketReceipts(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	k := s.Tickets()
	tk := &gsupport.Ticket{ID: "T1", Mode: "live", Status: "open"}
	if err := k.CreateTicket(ctx, tk); err != nil {
		t.Fatal(err)
	}
	before, _ := k.GetTicket(ctx, "T1")
	at := time.Now().Add(-time.Minute)
	if changed, err := k.MarkReceipt(ctx, "T1", gsupport.SideStaff, true, at); err != nil || !changed {
		t.Fatalf("mark: %v %v", changed, err)
	}
	for _, old := range []time.Time{at, at.Add(-time.Hour)} {
		if changed, err := k.MarkReceipt(ctx, "T1", gsupport.SideStaff, false, old); err != nil || changed {
			t.Fatalf("no news: %v %v", changed, err)
		}
	}
	got, _ := k.GetTicket(ctx, "T1")
	if !got.Receipts.StaffReadAt.Equal(at) || !got.Receipts.StaffDeliveredAt.Equal(at) || !got.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("receipts %+v, updated %v (was %v)", got.Receipts, got.UpdatedAt, before.UpdatedAt)
	}
	// A ticket loaded before the receipt must not take it back.
	before.Priority = "high"
	if err := k.UpdateTicket(ctx, before); err != nil {
		t.Fatal(err)
	}
	if got, _ := k.GetTicket(ctx, "T1"); got.Priority != "high" || !got.Receipts.StaffReadAt.Equal(at) {
		t.Fatalf("after an update: %+v", got)
	}
	if _, err := k.MarkReceipt(ctx, "missing", gsupport.SideUser, true, at); err == nil {
		t.Fatal("missing ticket: want an error")
	}
}
