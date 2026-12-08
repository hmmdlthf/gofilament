package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/golaravel/pkg/features"
	"github.com/golaravel/golaravel/pkg/privacy"
)

// panelAPI calls the panel's JSON API with a panel sign-in token.
func (e *mcpEnv) panelAPI(user, method, path string, body any) (int, map[string]any) {
	e.t.Helper()
	var rdr *strings.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = strings.NewReader(string(raw))
	} else {
		rdr = strings.NewReader("")
	}
	req, _ := http.NewRequest(method, e.base+path, rdr)
	req.Header.Set("Authorization", "Bearer panel-"+user)
	req.Header.Set("X-Tenant-ID", "acme")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(res.Body).Decode(&m)
	return res.StatusCode, m
}

func (e *mcpEnv) saveRole(r filament.RoleDef) {
	e.t.Helper()
	if err := e.roles.SaveRole(context.Background(), r); err != nil {
		e.t.Fatal(err)
	}
}

// Layer 2: AI access on roles.
func TestAIPermissionsOnRoles(t *testing.T) {
	e := newMCPEnv(t, filament.MCPRateLimit{Disabled: true})
	alice := e.connect(e.browser(), "alice", nil)
	bob := e.connect(e.browser(), "bob", nil)

	if got := strings.Join(e.tools(bob), ","); got != "me,search,items_list,items_get" {
		t.Fatalf("bob (viewer, AI read by default): %s", got)
	}
	// AI read switched off for items on the viewer role: gone on the next
	// call, refused if called, and absent from search.
	e.saveRole(filament.RoleDef{Name: "viewer", Label: "Viewer", Permissions: []string{"items.viewAny", "items.view"},
		AI: &filament.AIAccess{ReadOff: []string{"items.viewAny"}}})
	if got := strings.Join(e.tools(bob), ","); got != "me,search" {
		t.Fatalf("bob without AI read: %s", got)
	}
	if out := e.call(bob, "items_list", nil); !out.Result.IsError || !strings.Contains(out.text(), `may not read "items"`) {
		t.Fatalf("items_list without AI read: %s", out.text())
	}

	// AI change is off by default, also for an owner with "*".
	e.saveRole(filament.RoleDef{Name: "owner", Label: "Owner", Permissions: []string{"*"}})
	if got := strings.Join(e.tools(alice), ","); strings.Contains(got, "items_restock") {
		t.Fatalf("AI change on by default: %s", got)
	}
	if out := e.call(alice, "items_restock", map[string]any{"id": "1"}); !out.Result.IsError || !strings.Contains(out.text(), "AI change is off") {
		t.Fatalf("items_restock without AI change: %s", out.text())
	}
	e.saveRole(filament.RoleDef{Name: "owner", Label: "Owner", Permissions: []string{"*"}, AI: &filament.AIAccess{ChangeOn: []string{"items.update"}}})
	if got := strings.Join(e.tools(alice), ","); !strings.Contains(got, "items_restock") {
		t.Fatalf("AI change switched on: %s", got)
	}

	// "No AI": the user may still be connected, but the AI only gets me.
	e.saveRole(filament.RoleDef{Name: "viewer", Label: "Viewer", Permissions: []string{"items.viewAny", "items.view"}, AI: &filament.AIAccess{Off: true}})
	if got := strings.Join(e.tools(bob), ","); got != "me" {
		t.Fatalf("No AI role: %s", got)
	}
	if me := e.call(bob, "me", nil).text(); !strings.Contains(me, "switched off") {
		t.Fatalf("me without AI: %s", me)
	}
	if out := e.call(bob, "items_list", nil); !out.Result.IsError || !strings.Contains(out.text(), "AI is switched off for this user's role") {
		t.Fatalf("items_list with No AI: %s", out.text())
	}
	// ...and the consent page says so instead of offering areas.
	consent := e.connectConsent("bob")
	if !strings.Contains(consent, "AI is switched off for your role") || strings.Contains(consent, `name="area"`) {
		t.Fatalf("No AI consent: %.800s", consent)
	}
}

// connectConsent signs user in on the consent flow and returns the
// consent page (without allowing).
func (e *mcpEnv) connectConsent(user string) string {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": "TestAI", "redirect_uris": []string{"https://ai.example/cb"}})
	res, _ := http.Post(e.base+"/app/oauth/register", "application/json", strings.NewReader(string(body)))
	var reg map[string]any
	_ = json.NewDecoder(res.Body).Decode(&reg)
	res.Body.Close()
	authURL := e.base + "/app/oauth/authorize?" + url.Values{"client_id": {reg["client_id"].(string)}, "redirect_uri": {"https://ai.example/cb"},
		"response_type": {"code"}, "code_challenge": {strings.Repeat("c", 43)}, "code_challenge_method": {"S256"}}.Encode()
	b := e.browser()
	res, _ = b.Get(authURL)
	page := mcpBody(e.t, res)
	res, _ = b.PostForm(authURL, url.Values{"_token": {match(e.t, reToken, page)}, "mcp_step": {"password"}, "identifier": {user}, "password": {mcpUsers[user]}})
	return mcpBody(e.t, res)
}

// Layer 3: the workspace switches AI off for an area; layer 4: the
// connection's own areas.
func TestAIAreasWorkspaceAndConnection(t *testing.T) {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	mgr, err := features.New(features.Options{DB: db})
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	e := newMCPEnv(t, filament.MCPRateLimit{Disabled: true}, func(p *filament.Panel, _ *filament.BaseResource[*mcpItem]) {
		p.Features(mgr)
	})
	alice := e.connect(e.browser(), "alice", nil)

	// The connection API lists the areas and the connection's own.
	st, m := e.panelAPI("alice", "GET", "/app/api/mcp", nil)
	areas, _ := m["areas"].([]any)
	if st != 200 || len(areas) != 1 || areas[0].(map[string]any)["key"] != "general" {
		t.Fatalf("areas: %d %v", st, m)
	}
	conns := m["connections"].([]any)
	id := conns[0].(map[string]any)["id"].(string)

	// Layer 4: untick General on the connection.
	if st, m := e.panelAPI("alice", "PUT", "/app/api/mcp/connections/"+id, map[string]any{"areas_off": []string{"general", "made-up"}}); st != 200 ||
		len(m["connection"].(map[string]any)["areas_off"].([]any)) != 1 {
		t.Fatalf("set areas: %d %v", st, m)
	}
	if got := strings.Join(e.tools(alice), ","); strings.Contains(got, "items_list") {
		t.Fatalf("unticked area still listed: %s", got)
	}
	if out := e.call(alice, "items_list", nil); !out.Result.IsError || !strings.Contains(out.text(), "not ticked for this connection") {
		t.Fatalf("items_list in an unticked area: %s", out.text())
	}
	if st, _ := e.panelAPI("bob", "PUT", "/app/api/mcp/connections/"+id, map[string]any{"areas_off": []string{}}); st != 404 {
		t.Fatalf("another user changed the connection: %d", st)
	}
	_, _ = e.panelAPI("alice", "PUT", "/app/api/mcp/connections/"+id, map[string]any{"areas_off": []string{}})
	if got := strings.Join(e.tools(alice), ","); !strings.Contains(got, "items_list") {
		t.Fatalf("area ticked again: %s", got)
	}

	// Layer 3: the workspace switches AI off for General.
	ctx := privacy.WithTenantID(context.Background(), "acme")
	if err := mgr.Set(ctx, "ai.app.general", false); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(e.tools(alice), ","); strings.Contains(got, "items_list") || strings.Contains(got, "items_get") {
		t.Fatalf("blocked area listed: %s", got)
	}
	if out := e.call(alice, "items_list", nil); !out.Result.IsError || !strings.Contains(out.text(), "switched off for General in this workspace") {
		t.Fatalf("items_list in a blocked area: %s", out.text())
	}
	if out := e.call(alice, "search", map[string]any{"query": "item"}); strings.Contains(out.text(), "acme item") {
		t.Fatalf("search reached a blocked area: %s", out.text())
	}
	if _, m := e.panelAPI("alice", "GET", "/app/api/mcp", nil); len(m["areas"].([]any)) != 0 {
		t.Fatalf("blocked area offered: %v", m["areas"])
	}

	// A panel built again on the same manager (an app built twice) reuses
	// the switches instead of failing to register them.
	again := newMCPEnv(t, filament.MCPRateLimit{Disabled: true}, func(p *filament.Panel, _ *filament.BaseResource[*mcpItem]) {
		p.Features(mgr)
	})
	if got := strings.Join(again.tools(again.connect(again.browser(), "alice", nil)), ","); strings.Contains(got, "items_list") {
		t.Fatalf("second panel ignores the workspace switch: %s", got)
	}
}

// Hidden fields never reach the AI.
func TestAIHiddenFields(t *testing.T) {
	e := newMCPEnv(t, filament.MCPRateLimit{Disabled: true}, func(_ *filament.Panel, items *filament.BaseResource[*mcpItem]) {
		items.MCP(filament.MCPHidden("status"))
	})
	alice := e.connect(e.browser(), "alice", nil)
	if out := e.call(alice, "items_list", nil).text(); strings.Contains(out, `"status"`) || !strings.Contains(out, `"name"`) {
		t.Fatalf("list: %s", out)
	}
	if out := e.call(alice, "items_get", map[string]any{"id": "1"}).text(); strings.Contains(out, `"status"`) {
		t.Fatalf("get: %s", out)
	}
}

// The role screens' API carries the AI rows and saves AI access.
func TestAIRolesAPI(t *testing.T) {
	e := newMCPEnv(t, filament.MCPRateLimit{Disabled: true})
	_ = e.roles.AddBinding(context.Background(), filament.RoleBinding{UserID: "alice", Role: "owner", Panel: "*", Tenant: "*"})
	st, m := e.panelAPI("alice", "GET", "/app/api/roles", nil)
	rows, _ := m["ai_rows"].([]any)
	if st != 200 || len(rows) != 2 {
		t.Fatalf("ai rows: %d %v", st, m["ai_rows"])
	}
	items := rows[0].(map[string]any)
	if items["key"] != "items" || items["read"].([]any)[0] != "items.viewAny" {
		t.Fatalf("items row: %v", items)
	}
	restock := rows[1].(map[string]any)
	if restock["key"] != "items_restock" || restock["change"].([]any)[0] != "items.update" {
		t.Fatalf("restock row: %v", restock)
	}
	// Saving keeps only permissions the role has.
	st, m = e.panelAPI("alice", "PUT", "/app/api/roles/viewer", map[string]any{"name": "viewer", "label": "Viewer",
		"permissions": []string{"items.viewAny", "items.view"},
		"ai":          map[string]any{"read_off": []string{"items.viewAny"}, "change_on": []string{"items.update"}}})
	if st != 200 {
		t.Fatalf("save: %d %v", st, m)
	}
	roles, _ := e.roles.ListRoles(context.Background())
	for _, r := range roles {
		if r.Name == "viewer" && (r.AI == nil || len(r.AI.ReadOff) != 1 || len(r.AI.ChangeOn) != 0) {
			t.Fatalf("saved AI: %+v", r.AI)
		}
	}
}
