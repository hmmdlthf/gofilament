package filament

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/golaravel/pkg/auth"
	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/privacy"
	gosupport "github.com/golaravel/golaravel/pkg/support"
)

// keepSupportPanels restores the package's support panel registry when the
// test ends, so panels a test registers don't leak into other tests.
func keepSupportPanels(t *testing.T) {
	t.Helper()
	supportPanelsMu.Lock()
	saved := maps.Clone(supportPanels)
	supportPanelsMu.Unlock()
	t.Cleanup(func() {
		supportPanelsMu.Lock()
		supportPanels = saved
		supportPanelsMu.Unlock()
	})
}

// keepHelpMounts restores the package's record of help-chat mounts when the
// test ends.
func keepHelpMounts(t *testing.T) {
	t.Helper()
	helpMountsMu.Lock()
	saved := maps.Clone(helpMounts)
	helpMountsMu.Unlock()
	t.Cleanup(func() {
		helpMountsMu.Lock()
		helpMounts = saved
		helpMountsMu.Unlock()
	})
}

// useSupportService makes svc the default support service for the test.
func useSupportService(t *testing.T, svc *gosupport.Service) {
	t.Helper()
	prev := gosupport.GetDefaultService()
	gosupport.SetDefaultService(svc)
	t.Cleanup(func() { gosupport.SetDefaultService(prev) })
}

// newHelpApp registers support panels at /<id> that accept the bearer token
// "good" (and, outside <panel>/api, the same value as a session cookie).
func newHelpApp(t *testing.T, ids ...string) (*golaravel.Engine, map[string]*Panel) {
	t.Helper()
	keepSupportPanels(t)
	keepHelpMounts(t)
	app := golaravel.New()
	panels := map[string]*Panel{}
	for _, id := range ids {
		p := NewPanel(id).Path("/" + id).EnableSupport().
			Engine(EngineFlutter).Flutter(t.TempDir()).
			TokenValidator(func(ctx *Context, token string) (auth.Authenticatable, error) {
				if token == "good" {
					return &PanelUser{ID: "1", Login: "ann", Name: "Ann"}, nil
				}
				return nil, fmt.Errorf("bad token")
			})
		if err := p.Register(app); err != nil {
			t.Fatal(err)
		}
		panels[id] = p
	}
	return app, panels
}

type helpReq struct {
	method, path, token, cookie, body, origin string
	xsrf                                      string // sent as X-XSRF-TOKEN, as widget.js does
}

func helpDo(t *testing.T, app http.Handler, r helpReq) (int, map[string]any) {
	t.Helper()
	var body *bytes.Reader
	if r.body != "" {
		body = bytes.NewReader([]byte(r.body))
	} else {
		body = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(r.method, r.path, body)
	req = req.WithContext(privacy.WithTenantID(req.Context(), "acme"))
	if r.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	if r.cookie != "" {
		req.Header.Set("Cookie", r.cookie)
	}
	if r.origin != "" {
		req.Header.Set("Origin", r.origin)
	}
	if r.xsrf != "" {
		req.Header.Set("X-XSRF-TOKEN", r.xsrf)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// helpRaw sends a request without a body or cookie and returns the recorder,
// for checks on response headers.
func helpRaw(t *testing.T, app http.Handler, r helpReq) *httptest.ResponseRecorder {
	t.Helper()
	if r.body != "" || r.cookie != "" {
		t.Fatal("helpRaw sends no body or cookie; use helpDo")
	}
	req := httptest.NewRequest(r.method, r.path, nil)
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	if r.origin != "" {
		req.Header.Set("Origin", r.origin)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	return w
}

func TestHelpChatCORS(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newHelpApp(t, "admin")
	const origin = "https://app.example.com"
	panels["admin"].CORSAllowedOrigins(origin)

	for _, path := range []string{"/admin/api/help/tickets", "/admin/api/help/tickets/T1/messages", "/admin/api/help/config"} {
		w := helpRaw(t, app, helpReq{method: "OPTIONS", path: path, origin: origin})
		if w.Code != http.StatusNoContent {
			t.Errorf("OPTIONS %s = %d, want 204", path, w.Code)
		}
		if got := w.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") {
			t.Errorf("OPTIONS %s Allow-Headers = %q, want Authorization", path, got)
		}
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != origin {
			t.Errorf("OPTIONS %s Allow-Origin = %q", path, got)
		}
	}

	w := helpRaw(t, app, helpReq{method: "GET", path: "/admin/api/help/tickets", token: "good", origin: origin})
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != origin ||
		!strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("bearer GET = %d, headers %v", w.Code, w.Header())
	}
	w = helpRaw(t, app, helpReq{method: "GET", path: "/admin/api/help/tickets", origin: origin})
	if w.Code != http.StatusUnauthorized || w.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Errorf("signed-out GET = %d, headers %v; want 401 with CORS headers", w.Code, w.Header())
	}
	w = helpRaw(t, app, helpReq{method: "GET", path: "/admin/api/help/tickets", token: "good", origin: "https://evil.example"})
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("unlisted origin got Allow-Origin %q", got)
	}
}

func TestHelpChatBearerOnly(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	app, panels := newHelpApp(t, "admin")

	code, out := helpDo(t, app, helpReq{method: "POST", path: "/admin/api/help/tickets", token: "good", body: `{"message":"How do I export?"}`})
	if code < 200 || code > 299 {
		t.Fatalf("bearer create = %d %v", code, out)
	}
	list, err := svc.Store().ListTickets(context.Background(), gosupport.TicketFilter{})
	if err != nil || len(list) != 1 {
		t.Fatalf("stored tickets = %d (%v), want 1", len(list), err)
	}
	tk := list[0]
	if tk.UserKey != "admin:ann" || tk.TenantID != "acme" || tk.PanelID != "admin" || tk.UserName != "Ann" {
		t.Errorf("ticket user=%q tenant=%q panel=%q name=%q", tk.UserKey, tk.TenantID, tk.PanelID, tk.UserName)
	}

	cookie := panels["admin"].SessionCookieName() + "=good"
	if code, _ := helpDo(t, app, helpReq{method: "POST", path: "/admin/api/help/tickets", cookie: cookie, body: `{"message":"Hi"}`}); code != http.StatusUnauthorized {
		t.Errorf("cookie-only create = %d, want 401", code)
	}
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/config", cookie: cookie}); code != http.StatusUnauthorized {
		t.Errorf("cookie-only config = %d, want 401", code)
	}
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/config", token: "bad"}); code != http.StatusUnauthorized {
		t.Errorf("bad token config = %d, want 401", code)
	}
}

func TestHelpChatPanelsKeptApart(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	app, _ := newHelpApp(t, "admin", "shop")

	code, out := helpDo(t, app, helpReq{method: "POST", path: "/shop/api/help/tickets", token: "good", body: `{"message":"Where is my order?"}`})
	if code != http.StatusCreated {
		t.Fatalf("shop create = %d %v", code, out)
	}
	ticket, _ := out["ticket"].(map[string]any)
	id, _ := ticket["id"].(string)
	if id == "" {
		t.Fatalf("no ticket id in %v", out)
	}

	code, out = helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/tickets", token: "good"})
	if code != http.StatusOK {
		t.Fatalf("admin list = %d %v", code, out)
	}
	if got, _ := out["tickets"].([]any); len(got) != 0 {
		t.Errorf("admin lists the shop ticket: %v", got)
	}
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/tickets/" + id, token: "good"}); code != http.StatusNotFound {
		t.Errorf("admin open shop ticket = %d, want 404", code)
	}
	code, out = helpDo(t, app, helpReq{method: "GET", path: "/shop/api/help/tickets", token: "good"})
	if got, _ := out["tickets"].([]any); code != http.StatusOK || len(got) != 1 {
		t.Errorf("shop list = %d %v, want its one ticket", code, out)
	}
}

func TestHelpChatNoServiceNoMount(t *testing.T) {
	prev := defaultSupportService
	defaultSupportService = func() *gosupport.Service { return nil }
	t.Cleanup(func() { defaultSupportService = prev })
	app, _ := newHelpApp(t, "admin")

	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/config", token: "good"}); code != http.StatusNotFound {
		t.Errorf("config = %d, want 404", code)
	}
	code, out := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/schema", token: "good"})
	support, _ := out["support"].(map[string]any)
	if code != http.StatusOK || support == nil {
		t.Fatalf("schema = %d %v", code, out)
	}
	if _, ok := support["chat_url"]; ok {
		t.Errorf("schema support has chat_url without a service: %v", support)
	}
}

func TestHelpChatSchemaURL(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, _ := newHelpApp(t, "admin")

	code, out := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/schema", token: "good"})
	support, _ := out["support"].(map[string]any)
	if code != http.StatusOK || support["chat_url"] != "/admin/api/help" {
		t.Errorf("schema = %d, support = %v, want chat_url /admin/api/help", code, support)
	}
}

func TestHelpBroadcastOnce(t *testing.T) {
	keepHelpMounts(t)
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	other := gosupport.NewService(gosupport.NewMemorySupportStore())
	if !firstHelpMount(svc) {
		t.Error("first panel on a service: want true")
	}
	if firstHelpMount(svc) {
		t.Error("second panel on the same service: want false")
	}
	if !firstHelpMount(other) {
		t.Error("first panel on another service: want true")
	}
}

func TestHelpIdentityStoresPanelContext(t *testing.T) {
	_, panels := newHelpApp(t, "admin")
	p := panels["admin"]
	if _, ok := panelContextFrom(context.Background()); ok {
		t.Error("panelContextFrom on a bare context = true, want false")
	}

	call := func(token string) (*gosupport.Identity, error, *gcontext.Context, *httptest.ResponseRecorder) {
		req := httptest.NewRequest("GET", "/admin/api/help/config", nil)
		req = req.WithContext(privacy.WithTenantID(req.Context(), "acme"))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		c := gcontext.NewContext()
		c.Reset(w, req)
		id, err := p.helpIdentity(c)
		return id, err, c, w
	}

	id, err, c, _ := call("good")
	if err != nil || id == nil {
		t.Fatalf("helpIdentity = %v, %v", id, err)
	}
	want := gosupport.Identity{UserKey: "admin:ann", UserName: "Ann", TenantID: "acme", PanelID: "admin"} // PanelUser.Name, not the login
	if *id != want {
		t.Errorf("identity = %+v, want %+v", *id, want)
	}
	pc, ok := panelContextFrom(c.Request.Context())
	if !ok || pc.User() == nil || pc.User().GetAuthIdentifier() != "ann" {
		t.Errorf("panel context = %v, %v", pc, ok)
	}

	id, err, _, w := call("")
	if err == nil || id != nil {
		t.Errorf("signed out: identity = %v, err = %v; want an error", id, err)
	}
	if w.Body.Len() != 0 {
		t.Errorf("signed out: helpIdentity wrote %q, want nothing", w.Body.String())
	}
}

type namedHelpUser struct{ login string }

func (u namedHelpUser) GetAuthIdentifier() string { return u.login }
func (u namedHelpUser) GetName() string           { return "Ann Lee" }
func (u namedHelpUser) GetEmail() string          { return "ann@example.com" }

func TestHelpIdentityNameAndEmail(t *testing.T) {
	keepSupportPanels(t)
	p := NewPanel("admin").Path("/admin").EnableSupport().
		TokenValidator(func(ctx *Context, token string) (auth.Authenticatable, error) {
			return namedHelpUser{login: "ann"}, nil
		})
	req := httptest.NewRequest("GET", "/admin/api/help/config", nil)
	req.Header.Set("Authorization", "Bearer any")
	c := gcontext.NewContext()
	c.Reset(httptest.NewRecorder(), req)
	id, err := p.helpIdentity(c)
	if err != nil || id.UserName != "Ann Lee" || id.UserEmail != "ann@example.com" || id.UserKey != "admin:ann" {
		t.Errorf("identity = %+v, %v", id, err)
	}
}

func TestEscalateToTarget(t *testing.T) {
	keepSupportPanels(t)
	registerSupportPanel(NewPanel("shop").EnableSupport().EscalateTo("owner"))
	registerSupportPanel(NewPanel("owner").TenantAdminSupport("super"))
	registerSupportPanel(NewPanel("plain").EnableSupport())
	ctx := context.Background()

	cases := map[string]string{"shop": "owner", "owner": "super", "plain": "", "ghost": ""}
	for panel, want := range cases {
		got := SupportParent(ctx, &gosupport.Ticket{PanelID: panel, TenantID: "t1"})
		if got != want {
			t.Errorf("SupportParent(%q) = %q, want %q", panel, got, want)
		}
	}
	if got := NewPanel("x").EscalateTo("y").GetEscalationTarget(); got != "y" {
		t.Errorf("GetEscalationTarget = %q", got)
	}
	if got := NewPanel("x").TenantAdminSupport("z").GetSupportSuperAdminPanelID(); got != "z" {
		t.Errorf("GetSupportSuperAdminPanelID = %q", got)
	}
}

func newEscalationService(t *testing.T) (*gosupport.Service, gosupport.Store) {
	t.Helper()
	store := gosupport.NewMemorySupportStore()
	svc := gosupport.NewService(store)
	svc.SetDefaultPanel("super")
	installSupportParent(svc)
	return svc, store
}

func TestEscalationReachesOwnerOfThatShop(t *testing.T) {
	keepSupportPanels(t)
	registerSupportPanel(NewPanel("shop").EnableSupport().EscalateTo("owner"))
	registerSupportPanel(NewPanel("plain").EnableSupport())
	svc, store := newEscalationService(t)
	ctx := context.Background()

	for panel, want := range map[string]string{"shop": "owner", "plain": "super"} {
		tk := &gosupport.Ticket{PanelID: panel, TenantID: "t1", UserKey: "u1", Subject: "help"}
		if err := store.CreateTicket(ctx, tk); err != nil {
			t.Fatal(err)
		}
		if err := svc.EscalateToLive(ctx, tk.ID, "needs a human"); err != nil {
			t.Fatal(err)
		}
		got, err := store.GetTicket(ctx, tk.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.TargetPanel != want || got.TenantID != "t1" {
			t.Errorf("%s: target=%q tenant=%q, want %q/t1", panel, got.TargetPanel, got.TenantID, want)
		}
	}
}

func TestAppParentHookWins(t *testing.T) {
	keepSupportPanels(t)
	registerSupportPanel(NewPanel("shop").EnableSupport().EscalateTo("owner"))
	svc, store := newEscalationService(t)
	svc.SetParent(func(ctx context.Context, t *gosupport.Ticket) string { return "custom" })
	ctx := context.Background()

	tk := &gosupport.Ticket{PanelID: "shop", TenantID: "t1", UserKey: "u1", Subject: "help"}
	if err := store.CreateTicket(ctx, tk); err != nil {
		t.Fatal(err)
	}
	if err := svc.EscalateToLive(ctx, tk.ID, "x"); err != nil {
		t.Fatal(err)
	}
	got, _ := store.GetTicket(ctx, tk.ID)
	if got.TargetPanel != "custom" {
		t.Errorf("target = %q, want custom", got.TargetPanel)
	}
}

// A filament.PanelUser keeps its name and email in ToMap: the chat shows
// them, not the login.
func TestHelpIdentityUsesPanelUserName(t *testing.T) {
	p := NewPanel("shop").Path("/shop").EnableSupport().
		TokenValidator(func(*Context, string) (auth.Authenticatable, error) {
			return &PanelUser{ID: "7", Login: "cara", Name: "Cara Diaz", Email: "cara@example.com"}, nil
		})
	req := httptest.NewRequest("GET", "/shop/api/help/config", nil)
	req.Header.Set("Authorization", "Bearer any")
	c := gcontext.NewContext()
	c.Reset(httptest.NewRecorder(), req)
	id, err := p.helpIdentity(c)
	if err != nil || id.UserName != "Cara Diaz" || id.UserEmail != "cara@example.com" || id.UserKey != "shop:cara" {
		t.Errorf("identity = %+v, %v; want Cara Diaz <cara@example.com>, key shop:cara", id, err)
	}
}
