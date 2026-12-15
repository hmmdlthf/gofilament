package filament

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/golaravel/pkg/auth"
	gcontext "github.com/golaravel/golaravel/pkg/context"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/guide"
	gosupport "github.com/golaravel/golaravel/pkg/support"
)

type guideRow struct{ ID string }

func guideTestPanels() (admin, shop *Panel) {
	tickets := NewResource[guideRow]("tickets").ModelName("Ticket").PluralModelName("Tickets").
		Form(func(f *forms.Form) *forms.Form { return f }).
		OnCreate(func(ctx *Context, data map[string]any) error { return nil })
	admin = NewPanel("admin").Path("/admin").
		Resources(tickets).
		Pages(FlutterPage("reports", "Reports"))
	shop = NewPanel("shop").Path("/shop").
		Resources(NewResource[guideRow]("orders").ModelName("Order").PluralModelName("Orders"))
	return admin, shop
}

func TestGuideScreens(t *testing.T) {
	admin, shop := guideTestPanels()
	got := GuideScreens(admin, shop)
	want := []guide.Screen{
		{Key: "admin.dashboard", Title: "Dashboard", Path: "/admin/", About: "The admin panel's dashboard.", Panel: "admin"},
		{Key: "admin.resources.tickets", Title: "Tickets", Path: "/admin/resources/tickets", About: "The Tickets list.", Panel: "admin"},
		{Key: "admin.resources.tickets.new", Title: "New Ticket", Path: "/admin/resources/tickets/new", About: "The form that creates a Ticket.", Panel: "admin"},
		{Key: "admin.pages.reports", Title: "Reports", Path: "/admin/pages/reports", About: "The Reports page.", Panel: "admin"},
		{Key: "shop.dashboard", Title: "Dashboard", Path: "/shop/", About: "The shop panel's dashboard.", Panel: "shop"},
		{Key: "shop.resources.orders", Title: "Orders", Path: "/shop/resources/orders", About: "The Orders list.", Panel: "shop"},
	}
	if len(got) != len(want) {
		t.Fatalf("GuideScreens = %d screens %+v, want %d", len(got), got, len(want))
	}
	paths := map[string]bool{}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("screen %d = %+v, want %+v", i, got[i], want[i])
		}
		if paths[got[i].Path] {
			t.Errorf("path %q repeated", got[i].Path)
		}
		paths[got[i].Path] = true
	}
	// the guide accepts them as its configured screens
	if _, err := guide.New(guide.Config{Support: gosupport.NewService(gosupport.NewMemorySupportStore()), Screens: got}); err != nil {
		t.Errorf("guide.New with the screens: %v", err)
	}
}

// guideCtx is a panel context for p in a context.Context, as helpIdentity
// stores it.
func guideCtx(p *Panel) context.Context {
	c := gcontext.NewContext()
	c.Reset(httptest.NewRecorder(), httptest.NewRequest("GET", p.path+"/api/help/guide/walk", nil))
	return context.WithValue(context.Background(), panelContextKey{}, NewContext(c, p))
}

func TestGuideCanOpen(t *testing.T) {
	off := func(context.Context) bool { return false }
	tickets := NewResource[guideRow]("tickets").ModelName("Ticket").PluralModelName("Tickets").
		Form(func(f *forms.Form) *forms.Form { return f }).
		OnCreate(func(ctx *Context, data map[string]any) error { return nil })
	gated := NewResource[guideRow]("gated").RequiresFeature(off).
		Form(func(f *forms.Form) *forms.Form { return f }).
		OnCreate(func(ctx *Context, data map[string]any) error { return nil })
	hidden := NewResource[guideRow]("hidden").CanViewAny(func(*Context) bool { return false })
	readOnly := NewResource[guideRow]("notes").Form(func(f *forms.Form) *forms.Form { return f })
	noCreate := NewResource[guideRow]("logs").
		Form(func(f *forms.Form) *forms.Form { return f }).
		OnCreate(func(ctx *Context, data map[string]any) error { return nil }).
		CanCreate(func(*Context) bool { return false })
	admin := NewPanel("admin").Path("/admin").
		Resources(tickets, gated, hidden, readOnly, noCreate).
		Pages(FlutterPage("reports", "Reports"), FlutterPage("secret", "Secret").Visible(func(*Context) bool { return false }))
	shop := NewPanel("shop").Path("/shop").Resources(NewResource[guideRow]("orders"))

	screens := map[string]guide.Screen{}
	for _, s := range GuideScreens(admin, shop) {
		screens[s.Key] = s
	}
	screen := func(key string) guide.Screen {
		s, ok := screens[key]
		if !ok {
			t.Fatalf("no screen %q", key)
		}
		return s
	}
	viewer := guide.Viewer{Identity: &gosupport.Identity{PanelID: "admin"}}
	ctx := guideCtx(admin)

	for _, tc := range []struct {
		key  string
		want bool
	}{
		{"admin.dashboard", true},
		{"admin.resources.tickets", true},
		{"admin.resources.tickets.new", true},
		{"admin.pages.reports", true},
		{"admin.resources.gated", false},     // feature gate off
		{"admin.resources.gated.new", false}, // and its form
		{"admin.resources.hidden", false},    // NavigationItem(ctx) is nil
		{"admin.resources.notes.new", false}, // no create handler
		{"admin.resources.logs.new", false},  // create refused
		{"admin.resources.logs", true},
		{"admin.pages.secret", false}, // page not visible
		{"shop.dashboard", false},     // another panel
		{"shop.resources.orders", false},
	} {
		if got := GuideCanOpen(ctx, viewer, screen(tc.key)); got != tc.want {
			t.Errorf("with an admin context, %s = %v, want %v", tc.key, got, tc.want)
		}
	}

	// a screen whose path names nothing the panel has
	if GuideCanOpen(ctx, viewer, guide.Screen{Key: "admin.x", Path: "/admin/resources/nope", Panel: "admin"}) {
		t.Error("unknown resource path = true, want false")
	}

	// without a panel context only the viewer's own dashboard
	bare := context.Background()
	for _, tc := range []struct {
		v    guide.Viewer
		key  string
		want bool
	}{
		{viewer, "admin.dashboard", true},
		{viewer, "admin.resources.tickets", false},
		{viewer, "admin.resources.tickets.new", false},
		{viewer, "admin.pages.reports", false},
		{viewer, "shop.dashboard", false},
		{guide.Viewer{Ticket: &gosupport.Ticket{PanelID: "shop"}}, "shop.dashboard", true},
		{guide.Viewer{Ticket: &gosupport.Ticket{PanelID: "shop"}}, "shop.resources.orders", false},
		{guide.Viewer{}, "admin.dashboard", false},
	} {
		if got := GuideCanOpen(bare, tc.v, screen(tc.key)); got != tc.want {
			t.Errorf("without a context, viewer %+v %s = %v, want %v", tc.v, tc.key, got, tc.want)
		}
	}
}

// newGuideApp registers a support panel "admin" with the bearer token "good"
// and, when g is not nil, the guide g.
func newGuideApp(t *testing.T, g *guide.Guide) (*golaravel.Engine, *Panel) {
	t.Helper()
	keepSupportPanels(t)
	keepHelpMounts(t)
	app := golaravel.New()
	p := NewPanel("admin").Path("/admin").EnableSupport().
		Engine(EngineFlutter).Flutter(t.TempDir()).
		TokenValidator(func(ctx *Context, token string) (auth.Authenticatable, error) {
			if token == "good" {
				return &PanelUser{ID: "1", Login: "ann", Name: "Ann"}, nil
			}
			return nil, fmt.Errorf("bad token")
		})
	if g != nil {
		p.SupportGuide(g)
	}
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return app, p
}

func TestHelpGuideMount(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	useSupportService(t, svc)
	g, err := guide.New(guide.Config{Support: svc, CanOpen: GuideCanOpen})
	if err != nil {
		t.Fatal(err)
	}

	app, p := newGuideApp(t, g)
	_, out := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/schema", token: "good"})
	support, _ := out["support"].(map[string]any)
	if support["guide_url"] != "/admin/api/help/guide" {
		t.Errorf("support = %v, want guide_url /admin/api/help/guide", support)
	}
	if code, out := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/guide/walk", token: "good"}); code != http.StatusOK {
		t.Errorf("GET guide walk with a bearer token = %d %v, want 200", code, out)
	}
	// the panel API's CORS: preflight and headers on the guide's responses
	const origin = "https://app.example.com"
	p.CORSAllowedOrigins(origin)
	if w := helpRaw(t, app, helpReq{method: "OPTIONS", path: "/admin/api/help/guide/walks/W1/plan", origin: origin}); w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Errorf("OPTIONS guide plan = %d, Allow-Origin %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w := helpRaw(t, app, helpReq{method: "GET", path: "/admin/api/help/guide/walk", token: "good", origin: origin}); w.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Errorf("GET guide walk Allow-Origin = %q, want %q", w.Header().Get("Access-Control-Allow-Origin"), origin)
	}
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/guide/walk", cookie: p.SessionCookieName() + "=good"}); code != http.StatusUnauthorized {
		t.Errorf("GET guide walk with a cookie only = %d, want 401", code)
	}

	bare, _ := newGuideApp(t, nil)
	_, out = helpDo(t, bare, helpReq{method: "GET", path: "/admin/api/schema", token: "good"})
	support, _ = out["support"].(map[string]any)
	if _, ok := support["guide_url"]; ok {
		t.Errorf("support without a guide = %v, want no guide_url", support)
	}
	if code, _ := helpDo(t, bare, helpReq{method: "GET", path: "/admin/api/help/guide/walk", token: "good"}); code != http.StatusNotFound {
		t.Errorf("GET guide walk without a guide = %d, want 404", code)
	}
}

func TestHelpGuideNoServiceNoMount(t *testing.T) {
	svc := gosupport.NewService(gosupport.NewMemorySupportStore())
	g, err := guide.New(guide.Config{Support: svc})
	if err != nil {
		t.Fatal(err)
	}
	prev := defaultSupportService
	defaultSupportService = func() *gosupport.Service { return nil }
	t.Cleanup(func() { defaultSupportService = prev })

	app, _ := newGuideApp(t, g)
	_, out := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/schema", token: "good"})
	support, _ := out["support"].(map[string]any)
	if _, ok := support["guide_url"]; ok {
		t.Errorf("support with no chat service = %v, want no guide_url", support)
	}
	if code, _ := helpDo(t, app, helpReq{method: "GET", path: "/admin/api/help/guide/walk", token: "good"}); code != http.StatusNotFound {
		t.Errorf("GET guide walk with no chat service = %d, want 404", code)
	}
}
