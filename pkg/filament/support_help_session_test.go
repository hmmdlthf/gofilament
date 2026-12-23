package filament

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	_ "github.com/mattn/go-sqlite3"

	"github.com/hmmdlthf/golaravel/pkg/database"
	"github.com/hmmdlthf/golaravel/pkg/privacy"
	gosupport "github.com/hmmdlthf/golaravel/pkg/support"
)

// The chat's live updates stay open for as long as the chat does, so they
// must not keep the request's database session; its other routes do, as the
// panel's screens decide what the user may open with it.
func TestHelpEventsEndTheDatabaseSession(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, _ := newHelpApp(t, "shop")
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for path, wantClosed := range map[string]bool{
		"/shop/api/help/events?channel=private-support.ticket.none": true,
		"/shop/api/help/tickets":                                    false,
	} {
		s := database.NewSession(db, nil)
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer good")
		req = req.WithContext(database.WithSession(privacy.WithTenantID(req.Context(), "acme"), s))
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		if rec.Code == http.StatusUnauthorized {
			t.Fatalf("%s: signed out", path)
		}
		_, err := s.Tx(context.Background())
		if closed := errors.Is(err, database.ErrSessionClosed); closed != wantClosed {
			t.Errorf("%s: session closed = %v, want %v", path, closed, wantClosed)
		}
		_ = s.Rollback()
	}
}
