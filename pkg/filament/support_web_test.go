package filament

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/guide"
	gosupport "github.com/golaravel/golaravel/pkg/support"
)

// newWebHelpApp registers web-engine support panels at /<id> that accept "good"
// as a session cookie (and as a bearer token under <panel>/api). configure,
// when given, runs on each panel before it is registered.
func newWebHelpApp(t *testing.T, configure func(*Panel), ids ...string) (*golaravel.Engine, map[string]*Panel) {
	t.Helper()
	keepSupportPanels(t)
	keepHelpMounts(t)
	app := golaravel.New()
	panels := map[string]*Panel{}
	for _, id := range ids {
		p := NewPanel(id).Path("/" + id).EnableSupport().Login().
			TokenValidator(func(ctx *Context, token string) (auth.Authenticatable, error) {
				if token == "good" {
					return &PanelUser{ID: "1", Login: "ann", Name: "Ann"}, nil
				}
				return nil, fmt.Errorf("bad token")
			})
		if configure != nil {
			configure(p)
		}
		if err := p.Register(app); err != nil {
			t.Fatal(err)
		}
		panels[id] = p
	}
	return app, panels
}

// webCookie is a signed-in session plus the CSRF cookie whose value is "tok".
func webCookie(p *Panel) string {
	return p.SessionCookieName() + "=good; " + p.csrfCookieName() + "=tok"
}

func storedTickets(t *testing.T, svc *gosupport.Service) []*gosupport.Ticket {
	t.Helper()
	list, err := svc.Store().ListTickets(context.Background(), gosupport.TicketFilter{})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestWebHelpCreateWithCookieAndToken(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	app, panels := newWebHelpApp(t, nil, "admin")
	p := panels["admin"]

	w := helpRaw(t, app, helpReq{method: "GET", path: "/admin/help/config", origin: "https://app.example.com"})
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("web mount sent Allow-Origin %q", got)
	}
	code, out := helpDo(t, app, helpReq{method: "POST", path: "/admin/help/tickets", cookie: webCookie(p), xsrf: "tok", body: `{"message":"How do I export?"}`})
	if code != http.StatusCreated {
		t.Fatalf("create = %d %v, want 201", code, out)
	}
	list := storedTickets(t, svc)
	if len(list) != 1 {
		t.Fatalf("stored tickets = %d, want 1", len(list))
	}
	if tk := list[0]; tk.UserKey != "admin:ann" || tk.PanelID != "admin" || tk.TenantID != "acme" {
		t.Errorf("ticket user=%q panel=%q tenant=%q", tk.UserKey, tk.PanelID, tk.TenantID)
	}
}

func TestWebHelpRefusesMissingOrWrongToken(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	app, panels := newWebHelpApp(t, nil, "admin")
	p := panels["admin"]

	for _, xsrf := range []string{"", "nope"} {
		if code, _ := helpDo(t, app, helpReq{method: "POST", path: "/admin/help/tickets", cookie: webCookie(p), xsrf: xsrf, body: `{"message":"Hi"}`}); code != http.StatusForbidden {
			t.Errorf("create with token %q = %d, want 403", xsrf, code)
		}
	}
	if n := len(storedTickets(t, svc)); n != 0 {
		t.Errorf("stored tickets = %d, want 0", n)
	}
	if code, out := helpDo(t, app, helpReq{method: "GET", path: "/admin/help/config", cookie: webCookie(p)}); code != http.StatusOK {
		t.Errorf("GET config without a token = %d %v, want 200", code, out)
	}
}

func TestWebHelpRefusesCrossOrigin(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	app, panels := newWebHelpApp(t, nil, "admin")

	code, _ := helpDo(t, app, helpReq{method: "POST", path: "/admin/help/tickets", cookie: webCookie(panels["admin"]), xsrf: "tok", origin: "https://evil.example", body: `{"message":"Hi"}`})
	if code != http.StatusForbidden {
		t.Errorf("cross-origin create = %d, want 403", code)
	}
	if n := len(storedTickets(t, svc)); n != 0 {
		t.Errorf("stored tickets = %d, want 0", n)
	}
}

func TestWebHelpSignedOut(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, _ := newWebHelpApp(t, nil, "admin")
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/help/config"}); code != http.StatusUnauthorized {
		t.Errorf("signed-out config = %d, want 401", code)
	}
}

func TestWebHelpSharesTicketWithAPI(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, nil, "admin")

	code, out := helpDo(t, app, helpReq{method: "POST", path: "/admin/help/tickets", cookie: webCookie(panels["admin"]), xsrf: "tok", body: `{"message":"Where are invoices?"}`})
	if code != http.StatusCreated {
		t.Fatalf("web create = %d %v", code, out)
	}
	ticket, _ := out["ticket"].(map[string]any)
	id, _ := ticket["id"].(string)

	code, out = helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/tickets", token: "good"})
	got, _ := out["tickets"].([]any)
	if code != http.StatusOK || len(got) != 1 {
		t.Fatalf("API list = %d %v, want the one web ticket", code, out)
	}
	if first, _ := got[0].(map[string]any); first["id"] != id {
		t.Errorf("API lists ticket %v, want %q", first["id"], id)
	}
}

func TestWebHelpNotOnFlutterPanels(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newHelpApp(t, "admin")
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/help/config", cookie: panels["admin"].SessionCookieName() + "=good"}); code == http.StatusOK {
		t.Errorf("Flutter panel answers /admin/help/config with 200")
	}
	if panels["admin"].helpWebURL != "" {
		t.Errorf("Flutter panel helpWebURL = %q, want empty", panels["admin"].helpWebURL)
	}
}

func TestWebHelpGuideMount(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	g, err := guide.New(guide.Config{Support: svc, CanOpen: GuideCanOpen})
	if err != nil {
		t.Fatal(err)
	}
	app, panels := newWebHelpApp(t, func(p *Panel) { p.SupportGuide(g) }, "admin")
	p := panels["admin"]
	if p.helpWebGuideURL != "/admin/help/guide" {
		t.Errorf("helpWebGuideURL = %q", p.helpWebGuideURL)
	}
	if code, out := helpDo(t, app, helpReq{method: "GET", path: "/admin/help/guide/walk", cookie: webCookie(p)}); code != http.StatusOK {
		t.Errorf("GET guide walk with the cookie = %d %v, want 200", code, out)
	}

	bare, bp := newWebHelpApp(t, nil, "admin")
	if bp["admin"].helpWebGuideURL != "" {
		t.Errorf("no guide: helpWebGuideURL = %q", bp["admin"].helpWebGuideURL)
	}
	if code, _ := helpDo(t, bare, helpReq{method: "GET", path: "/admin/help/guide/walk", cookie: webCookie(bp["admin"])}); code == http.StatusOK {
		t.Errorf("no guide: GET guide walk = 200")
	}
}
