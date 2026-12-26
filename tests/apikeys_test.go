package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	screen "github.com/golaravel/gofilament/pkg/apikeys"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/hmmdlthf/golaravel/pkg/apikeys"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/auth/tokens"
	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func TestAPIKeysScreen(t *testing.T) {
	inPlan, manage := true, true
	keys, err := apikeys.New(apikeys.Config{
		Store:   tokens.NewMemoryStore(),
		Scopes:  []apikeys.Scope{{Key: "products:read", Label: "See products"}, {Key: "customers:write", Label: "Add customers"}},
		Owner:   func(c *gcontext.Context) string { return c.Header("X-Account") },
		Enabled: func(context.Context, string) bool { return inPlan },
		MaxKeys: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := screen.Screen(screen.Config{Keys: keys, GuideURL: "https://example.com/developers",
		Account:   func(ctx *filament.Context) string { return ctx.Header("X-Account") },
		CanManage: func(*filament.Context) bool { return manage },
		Address:   func(*filament.Context) string { return "https://shop.example.com/api/v1" },
	})
	if err != nil {
		t.Fatal(err)
	}
	app := golaravel.New()
	panel := filament.NewPanel("admin").Path("/admin").Login(true).
		TokenValidator(func(_ *filament.Context, token string) (auth.Authenticatable, error) {
			return &auth.SimpleUser{ID: token}, nil
		})
	panel.Resource(res)
	panel.Register(app)
	keys.Routes(app.Router, "/v1").GET("/products", "products:read", func(c *gcontext.Context) error { return c.JSON(200, "ok") })

	send := func(method, path, account, bearer string, body any) (int, map[string]any, string) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Account", account)
		req.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out, rec.Body.String()
	}
	const path = "/admin/api/resources/api-keys"
	if _, _, raw := send("GET", "/admin/api/schema", "shop", "ann", nil); !strings.Contains(raw, `"url":"https://example.com/developers"`) {
		t.Fatalf("no button to the guide: %s", raw)
	}
	form := map[string]any{"name": "Website", "scopes": []string{"products:read"}, "ends": "90"}

	code, _, raw := send("POST", path, "shop", "ann", form)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("create: %d %s", code, raw)
	}
	_, out, raw := send("GET", path, "shop", "ann", nil)
	rows, _ := out["data"].([]any)
	if len(rows) != 1 || strings.Contains(raw, "|") {
		t.Fatalf("list: %s", raw)
	}
	id := rows[0].(map[string]any)["id"].(string)

	// whoever made it sees it, a colleague and another account do not
	_, _, raw = send("GET", path+"/"+id, "shop", "ann", nil)
	at := strings.Index(raw, id+"|")
	if at < 0 || !strings.Contains(raw, "shop.example.com") {
		t.Fatalf("the new key is not on its page: %s", raw)
	}
	key := raw[at : at+strings.Index(raw[at:], `"`)]
	if code, _, raw = send("GET", path+"/"+id, "shop", "bob", nil); code != 200 || strings.Contains(raw, id+"|") {
		t.Fatalf("a colleague: %d %s", code, raw)
	}
	if code, _, raw = send("GET", path+"/"+id, "other", "ann", nil); code != 404 {
		t.Fatalf("another account: %d %s", code, raw)
	}
	if code, _, raw = send("GET", "/v1/products", "shop", key, nil); code != 200 {
		t.Fatalf("the key does not work: %d %s", code, raw)
	}

	// what is wrong is said next to its field
	for field, bad := range map[string]map[string]any{
		"name": {"name": "", "scopes": form["scopes"]}, "scopes": {"name": "x", "scopes": []string{}},
	} {
		code, out, raw := send("POST", path, "shop", "ann", bad)
		if errs, _ := out["errors"].(map[string]any); code != 422 || errs[field] == nil {
			t.Fatalf("%s: %d %s", field, code, raw)
		}
	}
	if code, _, raw = send("POST", path, "shop", "ann", map[string]any{"name": "x", "scopes": []string{"everything"}}); code < 400 {
		t.Fatalf("an unknown scope: %d %s", code, raw)
	}
	send("POST", path, "shop", "ann", form)
	if code, _, raw = send("POST", path, "shop", "ann", form); code != 422 || !strings.Contains(raw, "too many keys") {
		t.Fatalf("over the limit: %d %s", code, raw)
	}

	// who may not manage keys, or whose plan has no API, gets nothing
	for _, off := range []*bool{&manage, &inPlan} {
		*off = false
		if code, _, raw = send("GET", path+"/"+id, "shop", "ann", nil); code < 400 {
			t.Fatalf("read without the right: %d %s", code, raw)
		}
		if code, _, raw = send("POST", path, "shop", "ann", form); code < 400 {
			t.Fatalf("made without the right: %d %s", code, raw)
		}
		*off = true
	}

	if code, _, raw = send("DELETE", path+"/"+id, "shop", "ann", nil); code >= 300 {
		t.Fatalf("delete: %d %s", code, raw)
	}
	if code, _, _ = send("GET", "/v1/products", "shop", key, nil); code != 401 {
		t.Fatalf("a deleted key still works: %d", code)
	}
}
