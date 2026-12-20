package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/support"
)

func newTestApp(t *testing.T) *exampleApp {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "desk.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel) // runs before db.Close: stops the desk's sweep first
	a, err := newApp(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// browser is a cookie-keeping web client.
type browser struct {
	t       *testing.T
	app     http.Handler
	cookies map[string]*http.Cookie
}

func (b *browser) do(method, path string, form url.Values) *httptest.ResponseRecorder {
	b.t.Helper()
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, "http://example.com"+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, "http://example.com"+path, nil)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	b.app.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		b.cookies[c.Name] = c
	}
	return rec
}

var csrfInput = regexp.MustCompile(`name="_token" value="([^"]+)"`)

// login signs userID in on the web panel and returns the dashboard page.
func login(t *testing.T, a *exampleApp, userID string) string {
	t.Helper()
	b := &browser{t: t, app: a.app, cookies: map[string]*http.Cookie{}}
	m := csrfInput.FindStringSubmatch(b.do("GET", "/admin/login", nil).Body.String())
	if m == nil {
		t.Fatal("no CSRF token on the login page")
	}
	rec := b.do("POST", "/admin/login", url.Values{"_token": {m[1]}, "email": {userID + "@desk.test"}, "password": {"secret"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login %s: %d", userID, rec.Code)
	}
	page := b.do("GET", "/admin", nil)
	if page.Code != http.StatusOK {
		t.Fatalf("dashboard for %s: %d", userID, page.Code)
	}
	return page.Body.String()
}

// myWork lists the titles on userID's My work (Mine) through the API.
func myWork(t *testing.T, a *exampleApp, userID string) []string {
	t.Helper()
	req := httptest.NewRequest("GET", "http://example.com/admin/api/resources/desk-work", nil)
	req.Header.Set("Authorization", "Bearer tok-"+userID)
	rec := httptest.NewRecorder()
	a.app.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("My work for %s: %d %s", userID, rec.Code, rec.Body)
	}
	var out struct {
		Data []struct{ Title string } `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, r := range out.Data {
		titles = append(titles, r.Title)
	}
	return titles
}

func TestDeskGroupShowsForAgents(t *testing.T) {
	a := newTestApp(t)

	page := login(t, a, "ana")
	for _, want := range []string{"Desk", "My work", "/admin/desk-work"} {
		if !strings.Contains(page, want) {
			t.Errorf("agent's navigation lacks %q", want)
		}
	}
	if strings.Contains(page, "/admin/desk-team") {
		t.Error("an agent who leads nothing sees Team")
	}
	if page := login(t, a, "lee"); !strings.Contains(page, "/admin/desk-team") {
		t.Error("the lead's navigation lacks Team")
	}
	// An approver works their stage's pool: My work and Approvals.
	if page := login(t, a, "fin"); !strings.Contains(page, "/admin/desk-work") || !strings.Contains(page, "/admin/desk-approvals") {
		t.Error("the approver's navigation lacks My work or Approvals")
	}
	if strings.Contains(page, "/admin/desk-approvals") {
		t.Error("an agent with no Approver sees Approvals")
	}
}

func TestEscalatedTicketLandsInMyWork(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()

	tk := &support.Ticket{ID: "TCK-1", Subject: "Can't export my invoices", UserName: "Mia", Language: "en",
		Status: support.StatusOpen, Mode: support.ModeAI}
	if err := a.tickets.CreateTicket(ctx, tk); err != nil {
		t.Fatal(err)
	}
	if got := myWork(t, a, "ana"); len(got) != 0 {
		t.Fatalf("before the hand-off ana holds %v", got)
	}
	if err := a.support.EscalateToLive(ctx, tk.ID, "wants a person"); err != nil {
		t.Fatal(err)
	}

	// Ana is the only available agent of the admin panel's conversations.
	if got := myWork(t, a, "ana"); len(got) != 1 || got[0] != tk.Subject {
		t.Fatalf("ana's My work = %v, want [%q]", got, tk.Subject)
	}
	if got := myWork(t, a, "bo"); len(got) != 0 {
		t.Fatalf("bo (not available) holds %v", got)
	}
}

var csrfMeta = regexp.MustCompile(`<meta name="csrf-token" content="([^"]+)">`)

// signIn signs userID in on the web panel at base and returns the browser
// and the dashboard page.
func signIn(t *testing.T, a *exampleApp, base, userID string) (*browser, string) {
	t.Helper()
	b := &browser{t: t, app: a.app, cookies: map[string]*http.Cookie{}}
	m := csrfInput.FindStringSubmatch(b.do("GET", base+"/login", nil).Body.String())
	if m == nil {
		t.Fatalf("no CSRF token on %s/login", base)
	}
	if rec := b.do("POST", base+"/login", url.Values{"_token": {m[1]}, "email": {userID + "@desk.test"}, "password": {"secret"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("login %s on %s: %d", userID, base, rec.Code)
	}
	page := b.do("GET", base, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("dashboard %s for %s: %d", base, userID, page.Code)
	}
	return b, page.Body.String()
}

func TestDeskWebHelpChat(t *testing.T) {
	a := newTestApp(t)
	_, admin := signIn(t, a, "/admin", "ana")
	if !strings.Contains(admin, `id="gl-support"`) || !strings.Contains(admin, `data-guide-endpoint="/admin/help/guide"`) {
		t.Error("the agent desk's web pages lack the help chat with walkthroughs")
	}

	b, shop := signIn(t, a, "/shop", "cara")
	if !strings.Contains(shop, `id="gl-support"`) || !strings.Contains(shop, `data-guide-endpoint="/shop/help/guide"`) {
		t.Fatal("the shop's web pages lack the help chat with walkthroughs")
	}
	m := csrfMeta.FindStringSubmatch(shop)
	if m == nil {
		t.Fatal("no csrf-token meta tag on the shop page")
	}
	req := httptest.NewRequest("POST", "http://example.com/shop/help/tickets", strings.NewReader(`{"message":"Where is my order?"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-XSRF-TOKEN", m[1])
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	a.app.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /shop/help/tickets = %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Ticket struct{ ID string } `json:"ticket"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Ticket.ID == "" {
		t.Fatalf("no ticket in %s", rec.Body.String())
	}
	tk, err := a.tickets.GetTicket(context.Background(), out.Ticket.ID)
	if err != nil || tk.PanelID != shopID {
		t.Fatalf("ticket = %+v (%v), want panel %q", tk, err, shopID)
	}
}
