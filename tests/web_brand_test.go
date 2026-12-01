package tests

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/golaravel"
)

func TestWebPagesUseTheResolvedBrand(t *testing.T) {
	p := filament.NewPanel("admin").Path("/admin").Login().AuthValidator(loginValidator).BrandName("Platform").
		BrandUsing(func(ctx *filament.Context) *filament.Brand {
			if ctx.Request != nil && strings.HasPrefix(ctx.Request.Host, "portal.partner.test") {
				return &filament.Brand{Name: "Partner <Co>", LogoURL: "https://cdn.test/logo.png", FaviconURL: "https://cdn.test/fav.ico",
					PrimaryColor: "#E11D48", FontFamily: "Inter</style><script>"}
			}
			return nil
		})
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	get := func(host string) string {
		req := httptest.NewRequest("GET", "http://"+host+"/admin/login", nil)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec.Body.String()
	}
	page := get("portal.partner.test")
	for _, want := range []string{"Partner &lt;Co&gt;", `<link rel="icon" href="https://cdn.test/fav.ico">`, "--primary-500:"} {
		if !strings.Contains(page, want) {
			t.Fatalf("partner host: missing %q in\n%s", want, page)
		}
	}
	if strings.Contains(page, "Partner <Co>") || strings.Contains(page, "</style><script>") {
		t.Fatal("brand values not escaped")
	}
	if other := get("app.test"); !strings.Contains(other, "Platform") || strings.Contains(other, "Partner") || strings.Contains(other, "fav.ico") {
		t.Fatal("the platform host shows the partner brand")
	}
}
