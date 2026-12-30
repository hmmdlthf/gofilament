package tests

import (
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func loginPageClient(t *testing.T, setup func(p *filament.Panel)) *webClient {
	t.Helper()
	app := golaravel.New()
	p := filament.NewPanel("admin").Path("/admin").BrandName("Acme <Co>").Login().AuthValidator(loginValidator)
	if setup != nil {
		setup(p)
	}
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	return newWebClient(t, app)
}

func wantAll(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("missing %q in\n%s", w, body)
		}
	}
}

func TestLoginPageDefaultStaysACard(t *testing.T) {
	body := loginPageClient(t, nil).do("GET", "/admin/login", nil).Body.String()
	wantAll(t, body, `<body class="filament-auth">`, "filament-auth-card", "Enter your details to continue.", "Remember me", ">Sign In</button>")
	if strings.Contains(body, "filament-auth-art") {
		t.Error("a panel without a LoginPage shows artwork")
	}
}

func TestLoginPageSplit(t *testing.T) {
	w := loginPageClient(t, func(p *filament.Panel) {
		p.LoginPage(filament.LoginPage{
			Layout: filament.LoginSplit, Headline: "Orders & <more>",
			Artwork:    func(*filament.Context) string { return `<svg id="art"></svg>` },
			Background: "#123456", TextColor: "red;}", Subtitle: "-",
			Title: "Welcome", SubmitLabel: "Go", RememberLabel: "Keep me signed in",
			Links: []filament.LoginLink{{Before: "A <customer>?", Label: "Shop", URL: `/shop?a="b`}},
			Font:  "My'Font</style>", FontURL: "/f.woff2",
		})
	})
	body := w.do("GET", "/admin/login", nil).Body.String()
	wantAll(t, body, `class="filament-auth filament-auth-split"`, "Orders &amp; &lt;more&gt;", `<svg id="art"></svg>`, "--gf-auth-art: #123456;",
		">Welcome</h1>", ">Go</button>", "Keep me signed in", `A &lt;customer&gt;? <a href="/shop?a=&#34;b">Shop</a>`, "Acme &lt;Co&gt;", "url('/f.woff2')")
	for _, bad := range []string{"--gf-auth-ink", "red;}", "Enter your details", "My'Font", "filament-auth-sub"} {
		if strings.Contains(body, bad) {
			t.Errorf("found %q", bad)
		}
	}

	// A wrong password keeps the layout, and the right one signs in.
	post := func(password string) (int, string) {
		token := w.csrfFrom(w.do("GET", "/admin/login", nil).Body.String())
		rec := w.do("POST", "/admin/login", url.Values{"_token": {token}, "email": {"admin@example.com"}, "password": {password}})
		return rec.Code, rec.Body.String()
	}
	_, refused := post("wrong")
	wantAll(t, refused, "filament-auth-split", `role="alert"`, `value="admin@example.com"`)
	if code, _ := post("secret"); code != 303 {
		t.Errorf("signing in answered %d", code)
	}
}

// A panel whose people sign in with something other than an email address.
func TestLoginPageIdentifier(t *testing.T) {
	w := loginPageClient(t, func(p *filament.Panel) {
		p.LoginPage(filament.LoginPage{Layout: filament.LoginSplit, IdentifierLabel: "Student <number>", RememberLabel: "-"})
	})
	body := w.do("GET", "/admin/login", nil).Body.String()
	wantAll(t, body, `for="email">Student &lt;number&gt;</label>`, `<input type="text"`)
	for _, bad := range []string{`type="email"`, "admin@example.com", `name="remember"`, "filament-auth-row"} {
		if strings.Contains(body, bad) {
			t.Errorf("found %q", bad)
		}
	}
	rec := w.do("POST", "/admin/login", url.Values{"_token": {w.csrfFrom(body)}, "email": {`NS"1`}})
	if rec.Code != 422 {
		t.Errorf("no password answered %d", rec.Code)
	}
	wantAll(t, rec.Body.String(), "Student &lt;number&gt; and password are required.", `value="NS&#34;1"`)
}

func TestLoginPageCoverShowsTheBrand(t *testing.T) {
	w := loginPageClient(t, func(p *filament.Panel) {
		p.LoginPage(filament.LoginPage{Layout: filament.LoginCover, ImageURL: `/a.jpg"x`})
	})
	body := w.do("GET", "/admin/login", nil).Body.String()
	wantAll(t, body, "filament-auth-cover", `src="/a.jpg&#34;x" alt=""`, `<p class="filament-auth-headline">Acme &lt;Co&gt;</p>`)
}

func TestLoginPageLayoutOnForgottenPassword(t *testing.T) {
	a := newAccountAppWith(t, func(a *accountApp, _ *filament.Accounts) {
		a.panelHook = func(p *filament.Panel) {
			p.LoginPage(filament.LoginPage{Layout: filament.LoginSplit, Title: "Welcome"})
		}
	})
	body := newWebClient(t, a.handler).do("GET", "/admin/forgot-password", nil).Body.String()
	wantAll(t, body, "filament-auth-split", "Back to sign in")
	if strings.Contains(body, "Welcome") {
		t.Error("the sign-in words are on the forgotten password page")
	}
}
