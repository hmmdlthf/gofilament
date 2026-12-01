package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/activitylog"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/session"
)

type delegItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func TestDelegatedSessions(t *testing.T) {
	ctx := context.Background()
	roles := filament.NewMemoryRoleStore()
	_ = roles.SaveRole(ctx, filament.RoleDef{Name: "support", Label: "Support", Permissions: []string{"items.viewAny", "items.view", "items.update"}})
	_ = roles.SaveRole(ctx, filament.RoleDef{Name: "owner", Label: "Owner", Permissions: []string{"*"}})

	// grants the app keeps: token → delegation (revocable)
	grants := map[string]*filament.Delegation{
		"tok-support": {ID: "g1", UserID: "u9", UserName: "Pat", UserEmail: "pat@partner.test", OnBehalfOf: "Acme Partners",
			TenantID: "acme", TenantName: "Acme Ltd", Role: "support", ExpiresAt: time.Now().Add(time.Hour)},
		"tok-owner": {ID: "g2", UserID: "u9", UserName: "Pat", OnBehalfOf: "Acme Partners", TenantID: "acme", Role: "owner",
			ExpiresAt: time.Now().Add(time.Hour)},
		"tok-expired": {ID: "g3", UserID: "u9", UserName: "Pat", OnBehalfOf: "Acme Partners", TenantID: "acme", Role: "support",
			ExpiresAt: time.Now().Add(-time.Minute)},
	}
	var started, ended []string
	mgr := session.NewManager(session.Config{Driver: session.NewMemoryDriver(), SecretKey: "k", CookieName: "app_session", Lifetime: time.Hour})
	users := func(*filament.Context, string) (auth.Authenticatable, error) { return nil, errors.New("no users here") }

	audit := activitylog.NewMemoryStore()
	res := filament.NewResource[*delegItem]("items").ModelName("Item").PluralModelName("Items").
		RecordID(func(i *delegItem) string { return i.ID })
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*delegItem, int, error) {
		return []*delegItem{{ID: "1", Name: "In " + ctx.Tenant()}}, 1, nil
	})
	res.OnFind(func(ctx *filament.Context, id string) (*delegItem, error) { return &delegItem{ID: id, Name: "x"}, nil })
	res.OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error { return nil })
	res.OnCreate(func(ctx *filament.Context, data map[string]any) error { return nil })
	activitylog.EnableAuditLog(res, audit)

	p := filament.NewPanel("app").Path("/app").Login().AuthValidator(loginValidator).Sessions(mgr, users).Roles(roles).
		Tenancy(&filament.TenantConfig{CanAccessTenant: func(*filament.Context, string) bool { return false }}).
		DelegatedAccess(filament.DelegatedAccess{
			Verify: func(_ *filament.Context, token string) (*filament.Delegation, error) {
				if d, ok := grants[token]; ok {
					return d, nil
				}
				return nil, errors.New("revoked")
			},
			OnStart:   func(_ *filament.Context, d *filament.Delegation) { started = append(started, d.ID) },
			OnEnd:     func(_ *filament.Context, d *filament.Delegation) { ended = append(ended, d.ID) },
			ReturnURL: "/partner",
		})
	p.Resource(res)
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}

	api := func(method, path, token, tenant string, body any) *httptest.ResponseRecorder {
		var rdr *strings.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = strings.NewReader(string(b))
		} else {
			rdr = strings.NewReader("")
		}
		req := httptest.NewRequest(method, "http://example.com/app/api/resources/"+path, rdr)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set(filament.DelegationHeader, token)
		}
		if tenant != "" {
			req.Header.Set("X-Tenant-ID", tenant)
		}
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		return rec
	}

	// API: the role's permissions, in its tenant only
	if rec := api("GET", "items", "tok-support", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "In acme") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := api("PUT", "items/1", "tok-support", "acme", map[string]any{"name": "y"}); rec.Code != 200 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	if rec := api("POST", "items", "tok-support", "", map[string]any{"name": "z"}); rec.Code != http.StatusForbidden {
		t.Fatalf("create without the permission: %d", rec.Code)
	}
	if rec := api("GET", "items", "tok-support", "globex", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("another tenant: %d", rec.Code)
	}
	if rec := api("GET", "items", "tok-expired", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired: %d", rec.Code)
	}
	if rec := api("GET", "items", "tok-unknown", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown token: %d", rec.Code)
	}
	// "*" never includes role management
	req := httptest.NewRequest("GET", "http://example.com/app/api/roles", nil)
	req.Header.Set(filament.DelegationHeader, "tok-owner")
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	if rec.Code == 200 {
		t.Fatal("a delegate reached role management")
	}
	if rec := api("POST", "items", "tok-owner", "", map[string]any{"name": "z"}); rec.Code >= 300 {
		t.Fatalf("owner creates: %d %s", rec.Code, rec.Body.String())
	}
	// both identities in the audit log
	acts, _ := audit.GetBySubject(ctx, "Item", "1", 10)
	if len(acts) == 0 || acts[0].CauserType != "Delegate" || acts[0].CauserID != "u9" || acts[0].CauserName != "Pat (Acme Partners)" ||
		acts[0].Properties["on_behalf_of"] != "Acme Partners" || acts[0].Properties["delegation"] != "g1" {
		t.Fatalf("audit %+v", acts)
	}

	// web: the link starts a session with a banner; ending it returns
	w := newWebClient(t, app)
	if r := w.do("GET", "/app/delegate?token=tok-bad", nil); r.Code == http.StatusSeeOther {
		t.Fatal("bad token started a session")
	}
	// a link followed from the app itself starts the session at once
	if r := w.do("GET", "/app/delegate?token=tok-support", nil); r.Code != http.StatusSeeOther || r.Header().Get("Location") != "/app" {
		t.Fatalf("start: %d %s", r.Code, r.Body.String())
	}
	home := w.do("GET", "/app", nil)
	if home.Code != 200 || !strings.Contains(home.Body.String(), "filament-delegation-banner") || !strings.Contains(home.Body.String(), "Acme Partners") {
		t.Fatalf("no banner: %d", home.Code)
	}
	// revoking the grant ends the session on the next request
	delete(grants, "tok-support")
	if r := w.do("GET", "/app", nil); r.Code != http.StatusSeeOther {
		t.Fatalf("after revoking: %d", r.Code)
	}
	grants["tok-support"] = &filament.Delegation{ID: "g1", UserID: "u9", UserName: "Pat", OnBehalfOf: "Acme Partners", TenantID: "acme",
		Role: "support", ExpiresAt: time.Now().Add(time.Hour)}
	w.do("GET", "/app/delegate?token=tok-support", nil)
	if r := formPost(w, "/app", "/app/delegate-leave", url.Values{}); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/partner" {
		t.Fatalf("leave: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	if r := w.do("GET", "/app", nil); r.Code != http.StatusSeeOther {
		t.Fatalf("after leaving: %d", r.Code)
	}
	if strings.Join(started, ",") != "g1,g1" || strings.Join(ended, ",") != "g1" {
		t.Fatalf("events %v %v", started, ended)
	}
}
