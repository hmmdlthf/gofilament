package filament

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/forms"

	"github.com/golaravel/golaravel/pkg/auth"
	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/guide"
	"github.com/golaravel/golaravel/pkg/privacy"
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

// webGet fetches a web page with the given cookie and returns the status and
// body.
func webGet(t *testing.T, app http.Handler, path, cookie string) (int, string) {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req = req.WithContext(privacy.WithTenantID(req.Context(), "acme"))
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

// withTickets adds a "tickets" resource with a form to a test panel.
func withTickets(p *Panel) {
	p.Resources(NewResource[guideRow]("tickets").ModelName("Ticket").PluralModelName("Tickets").
		Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("subject")) }).
		OnCreate(func(ctx *Context, data map[string]any) error { return nil }))
}

func TestWebHelpWidgetOnSignedInPages(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, withTickets, "admin")

	code, body := webGet(t, app, "/admin/tickets", webCookie(panels["admin"]))
	if code != http.StatusOK {
		t.Fatalf("GET /admin/tickets = %d", code)
	}
	for _, want := range []string{`<meta name="csrf-token" content="tok">`, `id="gl-support"`, `data-endpoint="/admin/help"`, `/admin/help/widget.js`} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if strings.Contains(body, "data-guide-endpoint") {
		t.Error("page has data-guide-endpoint without a guide")
	}
}

func TestWebHelpWidgetGuideEndpoint(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	g, err := guide.New(guide.Config{Support: svc, CanOpen: GuideCanOpen})
	if err != nil {
		t.Fatal(err)
	}
	app, panels := newWebHelpApp(t, func(p *Panel) { withTickets(p); p.SupportGuide(g) }, "admin")
	_, body := webGet(t, app, "/admin/tickets", webCookie(panels["admin"]))
	if !strings.Contains(body, `data-guide-endpoint="/admin/help/guide"`) {
		t.Error(`page lacks data-guide-endpoint="/admin/help/guide"`)
	}
}

func TestWebHelpWidgetLanguage(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) { withTickets(p); p.Locales("en", "ar") }, "admin")
	_, body := webGet(t, app, "/admin/tickets?lang=ar", webCookie(panels["admin"]))
	i := strings.Index(body, `id="gl-support"`)
	if i < 0 {
		t.Fatal("no widget")
	}
	tag := body[i:min(len(body), i+400)]
	if !strings.Contains(tag, `data-lang="ar"`) || !strings.Contains(tag, `dir="rtl"`) {
		t.Errorf("widget tag = %s, want data-lang ar and dir rtl", tag)
	}
}

func TestWebHelpNoWidgetSignedOut(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, _ := newWebHelpApp(t, withTickets, "admin")
	code, body := webGet(t, app, "/admin/login", "")
	if code != http.StatusOK {
		t.Fatalf("GET /admin/login = %d", code)
	}
	if strings.Contains(body, "gl-support") || strings.Contains(body, `name="csrf-token"`) {
		t.Error("login page has the widget or the csrf-token meta tag")
	}
}

func TestWebHelpNoWidgetWithoutSupport(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) { withTickets(p); p.EnableSupport(false) }, "admin")
	if _, body := webGet(t, app, "/admin/tickets", webCookie(panels["admin"])); strings.Contains(body, "gl-support") {
		t.Error("panel without support has the widget")
	}

	prev := defaultSupportService
	defaultSupportService = func() *gosupport.Service { return nil }
	t.Cleanup(func() { defaultSupportService = prev })
	app, panels = newWebHelpApp(t, withTickets, "admin")
	if _, body := webGet(t, app, "/admin/tickets", webCookie(panels["admin"])); strings.Contains(body, "gl-support") {
		t.Error("support panel without a service has the widget")
	}
}

// h1 returns the page's first <h1> element.
func h1(body string) string {
	i := strings.Index(body, "<h1")
	if i < 0 {
		return ""
	}
	j := strings.Index(body[i:], "</h1>")
	if j < 0 {
		return body[i:]
	}
	return body[i : i+j]
}

func TestWebScreenAliases(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) {
		withTickets(p)
		p.Resources(NewResource[guideRow]("locked").ModelName("Lock").PluralModelName("Locks").
			Form(func(f *forms.Form) *forms.Form { return f }).
			CanCreate(func(ctx *Context) bool { return false }))
	}, "admin")
	cookie := webCookie(panels["admin"])

	code, alias := webGet(t, app, "/admin/resources/tickets", cookie)
	_, orig := webGet(t, app, "/admin/tickets", cookie)
	if code != http.StatusOK || h1(alias) == "" || h1(alias) != h1(orig) {
		t.Errorf("GET /admin/resources/tickets = %d, h1 %q, want 200 and %q", code, h1(alias), h1(orig))
	}
	code, body := webGet(t, app, "/admin/resources/tickets/new", cookie)
	if code != http.StatusOK || !strings.Contains(body, `action="/admin/tickets/create"`) {
		t.Errorf("GET /admin/resources/tickets/new = %d, want 200 with the create form", code)
	}
	origCode, _ := webGet(t, app, "/admin/locked/create", cookie)
	if code, _ := webGet(t, app, "/admin/resources/locked/new", cookie); code != origCode || code == http.StatusOK {
		t.Errorf("denied create: alias = %d, original = %d", code, origCode)
	}
	origCode, _ = webGet(t, app, "/admin/tickets", "")
	if code, _ := webGet(t, app, "/admin/resources/tickets", ""); code != origCode || code == http.StatusOK {
		t.Errorf("signed out: alias = %d, original = %d", code, origCode)
	}
}

func TestWebScreenAliasesSkipSlugResources(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) {
		withTickets(p)
		p.Resources(NewResource[guideRow]("resources").ModelName("Asset").PluralModelName("Assets"))
	}, "admin")
	code, body := webGet(t, app, "/admin/resources", webCookie(panels["admin"]))
	if code != http.StatusOK || !strings.Contains(h1(body), "Assets") {
		t.Errorf("GET /admin/resources = %d, h1 %q, want the Assets list", code, h1(body))
	}
}

func TestGuideScreenPathsServedOnWeb(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, withTickets, "admin")
	p := panels["admin"]
	for _, s := range GuideScreens(p) {
		if strings.Contains(s.Key, ".pages.") {
			continue
		}
		path := s.Path
		if s.Key == "admin.dashboard" {
			path = strings.TrimRight(path, "/") // guide.js ignores a trailing slash; /admin/ redirects to /admin
		}
		if code, _ := webGet(t, app, path, webCookie(p)); code != http.StatusOK {
			t.Errorf("screen %s: GET %s = %d, want 200", s.Key, path, code)
		}
	}
}

// webPost posts a form with the session and CSRF cookies and token.
func webPost(t *testing.T, app http.Handler, p *Panel, path, form string) (int, string) {
	t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(form))
	req = req.WithContext(privacy.WithTenantID(req.Context(), "acme"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", webCookie(p))
	req.Header.Set("X-CSRF-TOKEN", "tok")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

// withEditableTickets is withTickets with a record 1 to edit and a store
// that fails when the subject is "fail".
func withEditableTickets(p *Panel) {
	p.Resources(NewResource[guideRow]("tickets").ModelName("Ticket").PluralModelName("Tickets").
		Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("subject")) }).
		OnFind(func(ctx *Context, id string) (guideRow, error) { return guideRow{ID: id}, nil }).
		OnCreate(func(ctx *Context, data map[string]any) error {
			if data["subject"] == "fail" {
				return fmt.Errorf("could not save")
			}
			return nil
		}).
		OnUpdate(func(ctx *Context, id string, data map[string]any) error { return nil }))
}

func TestWebMarksNavigation(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, withTickets, "admin")
	_, body := webGet(t, app, "/admin/tickets", webCookie(panels["admin"]))
	for key, href := range map[string]string{"nav.resources.tickets": `href="/admin/tickets"`, "nav.dashboard": `href="/admin"`} {
		tag := tagOf(body, `data-guide="`+key+`"`)
		if !strings.HasPrefix(tag, "<a") || !strings.Contains(tag, href) {
			t.Errorf("mark %s on %q, want the sidebar link with %s", key, tag, href)
		}
		if strings.Contains(tag, "data-guide-safe") || strings.Contains(tag, "data-guide-commit") {
			t.Errorf("nav link %q carries safe/commit", tag)
		}
	}
}

func TestWebMarksCreateForm(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, withEditableTickets, "admin")
	p := panels["admin"]
	check := func(what, body string) {
		t.Helper()
		if tag := tagOf(body, `data-guide="form.tickets.subject"`); !strings.HasPrefix(tag, "<input") {
			t.Errorf("%s: subject mark on %q", what, tag)
		}
		if tag := tagOf(body, `data-guide="form.tickets.save"`); !strings.HasPrefix(tag, "<button") || !strings.Contains(tag, `type="submit"`) || strings.Contains(tag, "data-guide-safe") {
			t.Errorf("%s: save mark on %q, want the submit button, not safe", what, tag)
		}
		if tag := tagOf(body, `data-guide="form.tickets.cancel"`); !strings.HasPrefix(tag, "<a") {
			t.Errorf("%s: cancel mark on %q, want the Cancel link", what, tag)
		}
	}
	_, body := webGet(t, app, "/admin/tickets/create", webCookie(p))
	check("create", body)
	_, body = webGet(t, app, "/admin/tickets/1/edit", webCookie(p))
	check("edit", body)

	_, body = webPost(t, app, p, "/admin/tickets/create", "subject=fail")
	if tag := tagOf(body, `data-guide="form.tickets.subject"`); !strings.HasPrefix(tag, "<input") {
		t.Errorf("failed store re-render: subject mark on %q", tag)
	}
	_, body = webPost(t, app, p, "/admin/tickets/live", "subject=x&_live_field=subject")
	if tag := tagOf(body, `data-guide="form.tickets.subject"`); !strings.HasPrefix(tag, "<input") {
		t.Errorf("live re-render: subject mark on %q", tag)
	}
}

// tagOf returns the first HTML tag of body that contains attr.
func tagOf(body, attr string) string {
	i := strings.Index(body, attr)
	if i < 0 {
		return ""
	}
	start := strings.LastIndex(body[:i], "<")
	end := strings.Index(body[i:], ">")
	return body[start : i+end+1]
}

func TestWebMarksList(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) {
		p.Resources(NewResource[guideRow]("tickets").ModelName("Ticket").PluralModelName("Tickets").
			Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("subject")) }).
			Tabs(Tab("Open"), Tab("Closed")))
	}, "admin")
	_, body := webGet(t, app, "/admin/tickets", webCookie(panels["admin"]))
	for key, tag := range map[string]string{
		"list.tickets.create":   "<a",
		"list.tickets.search":   "<input",
		"list.tickets.tab.open": "<a",
	} {
		if got := tagOf(body, `data-guide="`+key+`"`); !strings.HasPrefix(got, tag) {
			t.Errorf("mark %s on %q, want a %s tag", key, got, tag)
		}
	}
}

func TestWebMarksView(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, withEditableTickets, "admin")
	_, body := webGet(t, app, "/admin/tickets/1", webCookie(panels["admin"]))
	if tag := tagOf(body, `data-guide="view.tickets.edit"`); !strings.HasPrefix(tag, "<a") || !strings.Contains(tag, `href="/admin/tickets/1/edit"`) {
		t.Errorf("view edit mark on %q, want the Edit link", tag)
	}
}

func TestWebHelpNoWidgetWhenChatRefuses(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) {
		withTickets(p)
		p.Accounts(Accounts{
			Verification:         VerifyRequired,
			Profile:              func(*Context, auth.Authenticatable) (string, string, error) { return "Ann", "ann@example.com", nil },
			EmailVerified:        func(*Context, auth.Authenticatable) (bool, error) { return false, nil },
			MarkEmailVerified:    func(*Context, auth.Authenticatable) error { return nil },
			SendVerificationLink: func(*Context, auth.Authenticatable, string, string) error { return nil },
		})
	}, "admin")
	cookie := webCookie(panels["admin"])
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/help/config", cookie: cookie}); code != http.StatusUnauthorized {
		t.Fatalf("chat for an unverified user = %d, want 401", code)
	}
	code, body := webGet(t, app, "/admin/email/verify", cookie)
	if code != http.StatusOK {
		t.Fatalf("GET /admin/email/verify = %d", code)
	}
	if strings.Contains(body, "gl-support") || strings.Contains(body, `name="csrf-token"`) {
		t.Error("the verify-email page shows a chat that refuses this user")
	}
}

func TestWebHelpRootPanel(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	keepSupportPanels(t)
	keepHelpMounts(t)
	app := golaravel.New()
	p := NewPanel("root").Path("/").EnableSupport().Login().
		TokenValidator(func(ctx *Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &PanelUser{ID: "1", Login: "ann"}, nil
			}
			return nil, fmt.Errorf("bad token")
		})
	withTickets(p)
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	if p.helpWebURL != "/help" {
		t.Errorf("root panel helpWebURL = %q, want /help", p.helpWebURL)
	}
	_, body := webGet(t, app, "/tickets", webCookie(p))
	if strings.Contains(body, `"//help`) {
		t.Error("root panel page loads the widget from a protocol-relative //help URL")
	}
}

func TestWebScreenAliasesOnlyWithSupport(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) { withTickets(p); p.EnableSupport(false) }, "admin")
	if code, _ := webGet(t, app, "/admin/resources/tickets", webCookie(panels["admin"])); code == http.StatusOK {
		t.Error("a panel without support answers the walkthrough address /admin/resources/tickets")
	}
}

func TestWebScreenAliasesSkipPageSlugResources(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) {
		withTickets(p)
		p.Pages(NewPage("resources", "Library"))
	}, "admin")
	if panels["admin"].webScreenAliases() {
		t.Error("aliases on with a page slugged resources")
	}
	if code, body := webGet(t, app, "/admin/resources", webCookie(panels["admin"])); code != http.StatusOK || !strings.Contains(body, "Library") {
		t.Errorf("GET /admin/resources = %d, want the Library page", code)
	}
}

func TestWebAliasHighlightsSidebar(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, withTickets, "admin")
	_, body := webGet(t, app, "/admin/resources/tickets", webCookie(panels["admin"]))
	if tag := tagOf(body, `data-guide="nav.resources.tickets"`); !strings.Contains(tag, "nav-link active") {
		t.Errorf("sidebar link on the alias page = %q, want it active", tag)
	}
}

func TestWebHelpSkippedOnHelpSlug(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	app, panels := newWebHelpApp(t, func(p *Panel) {
		withTickets(p)
		p.Resources(NewResource[guideRow]("help").ModelName("Article").PluralModelName("Articles"))
	}, "admin")
	p := panels["admin"]
	if p.helpWebURL != "" {
		t.Errorf("helpWebURL = %q with a resource slugged help, want the web chat off", p.helpWebURL)
	}
	code, body := webGet(t, app, "/admin/help", webCookie(p))
	if code != http.StatusOK || !strings.Contains(h1(body), "Articles") {
		t.Errorf("GET /admin/help = %d, h1 %q, want the Articles list", code, h1(body))
	}
	if strings.Contains(body, "gl-support") {
		t.Error("widget shown although the web chat is off")
	}
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/config", token: "good"}); code != http.StatusOK {
		t.Errorf("the Flutter chat /admin/api/help/config = %d, want it kept", code)
	}
}

func TestWebHelpNoWidgetOnAccountPages(t *testing.T) {
	useSupportService(t, gosupport.NewService(gosupport.NewMemorySupportStore()))
	_, panels := newWebHelpApp(t, withTickets, "admin")
	p := panels["admin"]
	for name, render := range map[string]func(*Context) error{
		"forgot password":    func(ctx *Context) error { return p.renderForgotPassword(ctx, http.StatusOK, "", "") },
		"two-step challenge": func(ctx *Context) error { return p.renderTwoFactorChallenge(ctx, http.StatusOK, "") },
	} {
		req := httptest.NewRequest("GET", "/admin/x", nil)
		req.Header.Set("Cookie", webCookie(p)) // even with a signed-in session cookie
		rec := httptest.NewRecorder()
		c := gcontext.NewContext()
		c.Reset(rec, req)
		if err := render(NewContext(c, p)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if body := rec.Body.String(); strings.Contains(body, "gl-support") || strings.Contains(body, `name="csrf-token"`) {
			t.Errorf("%s page carries the help chat", name)
		}
	}
}

func TestWebHelpGuideAndVoiceNeedToken(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	g, err := guide.New(guide.Config{Support: svc, CanOpen: GuideCanOpen})
	if err != nil {
		t.Fatal(err)
	}
	app, panels := newWebHelpApp(t, func(p *Panel) { p.SupportGuide(g) }, "admin")
	cookie := webCookie(panels["admin"])
	code, out := helpDo(t, app, helpReq{method: "POST", path: "/admin/help/tickets", cookie: cookie, xsrf: "tok", body: `{"message":"hi"}`})
	if code != http.StatusCreated {
		t.Fatalf("create = %d %v", code, out)
	}
	id := out["ticket"].(map[string]any)["id"].(string)
	before := len(storedTickets(t, svc)[0].Messages)
	for _, path := range []string{
		"/admin/help/tickets/" + id + "/voice",
		"/admin/help/guide/walks/w1/plan", "/admin/help/guide/walks/w1/actions",
		"/admin/help/guide/walks/w1/mode", "/admin/help/guide/walks/w1/end",
	} {
		if code, _ := helpDo(t, app, helpReq{method: "POST", path: path, cookie: cookie, body: `{}`}); code != http.StatusForbidden {
			t.Errorf("POST %s without a token = %d, want 403", path, code)
		}
	}
	if after := len(storedTickets(t, svc)[0].Messages); after != before {
		t.Errorf("messages %d → %d after refused posts", before, after)
	}
}
