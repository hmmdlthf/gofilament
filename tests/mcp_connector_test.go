package tests

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/golaravel/gofilament/pkg/activitylog"
	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/golaravel/golaravel/pkg/auth"
	"github.com/golaravel/golaravel/pkg/golaravel"
	"github.com/golaravel/golaravel/pkg/mcp"
	"github.com/golaravel/golaravel/pkg/mcp/oauth"
	"github.com/golaravel/golaravel/pkg/ratelimit"
)

type mcpItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Secret string `json:"secret"` // not a column: never shown to AI apps
}

type mcpEnv struct {
	t        *testing.T
	base     string
	panel    *filament.Panel
	roles    *filament.MemoryRoleStore
	audit    *activitylog.MemoryStore
	totp     *auth.TOTPManager
	mu       sync.Mutex
	disabled map[string]bool     // users that may no longer sign in
	tenants  map[string][]string // user -> tenants
	totpSec  map[string]string
	recovery map[string][]string
	restocks int
}

var mcpUsers = map[string]string{"alice": "pw-alice", "bob": "pw-bob", "carol": "pw-carol"}

func newMCPEnv(t *testing.T, rl filament.MCPRateLimit) *mcpEnv {
	t.Helper()
	_ = ratelimit.Clear()
	ctx := context.Background()
	e := &mcpEnv{t: t, roles: filament.NewMemoryRoleStore(), audit: activitylog.NewMemoryStore(), totp: auth.NewTOTPManager(),
		disabled: map[string]bool{}, totpSec: map[string]string{}, recovery: map[string][]string{},
		tenants: map[string][]string{"alice": {"acme", "globex"}, "bob": {"acme"}, "carol": {"globex"}}}
	_ = e.roles.SaveRole(ctx, filament.RoleDef{Name: "owner", Label: "Owner", Permissions: []string{"*"}})
	_ = e.roles.SaveRole(ctx, filament.RoleDef{Name: "viewer", Label: "Viewer", Permissions: []string{"items.viewAny", "items.view"}})
	for _, b := range []filament.RoleBinding{
		{UserID: "alice", Role: "owner", Panel: "app", Tenant: "*"},
		{UserID: "bob", Role: "viewer", Panel: "app", Tenant: "acme"},
		{UserID: "carol", Role: "owner", Panel: "app", Tenant: "globex"},
	} {
		_ = e.roles.AddBinding(ctx, b)
	}
	e.totpSec["carol"], _ = e.totp.GenerateSecret()
	codes, hashes, _ := filament.NewRecoveryCodes(2)
	e.recovery["carol"] = hashes
	e.recovery["carol-plain"] = codes

	items := filament.NewResource[*mcpItem]("items").ModelName("Item").PluralModelName("Items").
		RecordID(func(i *mcpItem) string { return i.ID }).MCP()
	items.Table(func(tb *tables.Table[*mcpItem]) *tables.Table[*mcpItem] {
		return tb.Columns(tables.TextColumn[*mcpItem]("name").Sortable(), tables.TextColumn[*mcpItem]("status")).
			Filters(tables.SelectFilter("status").Options(map[string]string{"open": "Open", "done": "Done"}))
	})
	items.OnList(func(ctx *filament.Context, search, sortCol, dir string, page, per int, f map[string]string) ([]*mcpItem, int, error) {
		var all []*mcpItem
		for i := 1; i <= 5; i++ {
			st := "open"
			if i%2 == 0 {
				st = "done"
			}
			if f["status"] != "" && f["status"] != st {
				continue
			}
			all = append(all, &mcpItem{ID: fmt.Sprint(i), Name: fmt.Sprintf("%s item %d", ctx.Tenant(), i), Status: st, Secret: "s3cret"})
		}
		total := len(all)
		from := (page - 1) * per
		if from > total {
			from = total
		}
		to := min(from+per, total)
		return all[from:to], total, nil
	})
	items.OnFind(func(ctx *filament.Context, id string) (*mcpItem, error) {
		if id == "404" {
			return nil, errors.New("not found")
		}
		return &mcpItem{ID: id, Name: ctx.Tenant() + " item " + id, Status: "open", Secret: "s3cret"}, nil
	})
	notes := filament.NewResource[*mcpItem]("notes").RecordID(func(i *mcpItem) string { return i.ID })
	notes.OnList(func(*filament.Context, string, string, string, int, int, map[string]string) ([]*mcpItem, int, error) {
		return nil, 0, nil
	})

	dist := t.TempDir()
	_ = os.WriteFile(filepath.Join(dist, "index.html"), []byte("<html>flutter</html>"), 0o644)

	loadUser := func(_ *filament.Context, id string) (auth.Authenticatable, error) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if _, ok := mcpUsers[id]; !ok || e.disabled[id] {
			return nil, errors.New("no such user")
		}
		return &filament.PanelUser{ID: id, Login: id, Name: strings.ToUpper(id[:1]) + id[1:], Email: id + "@x.test"}, nil
	}
	p := filament.NewPanel("app").Path("/app").Flutter(dist).BrandName("Acme POS").GlobalSearch(true).Roles(e.roles).
		AuthValidator(func(ctx *filament.Context, login, pw string) (auth.Authenticatable, string, error) {
			if mcpUsers[login] == pw && pw != "" {
				u, err := loadUser(ctx, login)
				return u, "panel-" + login, err
			}
			return nil, "", errors.New("bad")
		}).
		TokenValidator(func(ctx *filament.Context, tok string) (auth.Authenticatable, error) {
			if id, ok := strings.CutPrefix(tok, "panel-"); ok {
				return loadUser(ctx, id)
			}
			return nil, errors.New("bad token")
		}).
		Tenancy(&filament.TenantConfig{TenantLoader: func(ctx *filament.Context) ([]filament.Tenant, error) {
			if ctx.User() == nil {
				return nil, nil
			}
			e.mu.Lock()
			defer e.mu.Unlock()
			var out []filament.Tenant
			for _, k := range e.tenants[ctx.User().GetAuthIdentifier()] {
				out = append(out, &filament.TenantItem{Key: k, Name: strings.ToUpper(k)})
			}
			return out, nil
		}}).
		Accounts(filament.Accounts{
			TwoFactorSecret: func(_ *filament.Context, u auth.Authenticatable) (string, error) {
				return e.totpSec[u.GetAuthIdentifier()], nil
			},
			SaveTwoFactorSecret: func(*filament.Context, auth.Authenticatable, string) error { return nil },
			RecoveryCodes: func(_ *filament.Context, u auth.Authenticatable) ([]string, error) {
				return e.recovery[u.GetAuthIdentifier()], nil
			},
			SaveRecoveryCodes: func(_ *filament.Context, u auth.Authenticatable, h []string) error {
				e.recovery[u.GetAuthIdentifier()] = h
				return nil
			},
		})
	p.Resources(items, notes)
	p.MCP(filament.MCPOptions{
		Store: oauth.NewMemoryStore(), SignInSecret: []byte(strings.Repeat("x", 32)), User: loadUser, Resources: true,
		Enabled: func(ctx *filament.Context) error {
			if ctx.Tenant() == "globex" {
				return errors.New("The AI connector is not in your plan.")
			}
			return nil
		},
		Audit:     activitylog.MCPAudit(e.audit),
		RateLimit: rl,
		Providers: []mcp.Provider{mcp.Set{Tools: []mcp.Tool{{
			Name: "items_restock", Description: "Restock an item.", Ability: "items.update", Confirm: mcp.ConfirmInPanel,
			Input:   mcp.Object(map[string]mcp.Schema{"id": mcp.String("")}, "id"),
			Summary: func(a mcp.Args) string { return "Restock item " + a.String("id") },
			Handle: func(ctx context.Context, c *mcp.Caller, a mcp.Args) (mcp.Result, error) {
				fctx := filament.MCPContext(ctx)
				e.mu.Lock()
				e.restocks++
				e.mu.Unlock()
				return mcp.Text("restocked " + a.String("id") + " in " + fctx.Tenant() + " by " + fctx.User().GetAuthIdentifier()), nil
			},
		}}}},
	})
	e.panel = p
	app := golaravel.New()
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(app)
	t.Cleanup(hs.Close)
	e.base = hs.URL
	return e
}

var reToken = regexp.MustCompile(`name="_token" value="([^"]+)"`)
var rePendingField = regexp.MustCompile(`name="pending" value="([^"]+)"`)
var reConsentCSRF = regexp.MustCompile(`name="csrf_token" value="([^"]+)"`)

func mcpBody(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func (e *mcpEnv) browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(req *http.Request, _ []*http.Request) error {
		if !strings.HasPrefix(req.URL.String(), e.base) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

func match(t *testing.T, re *regexp.Regexp, page string) string {
	t.Helper()
	m := re.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("%s not in page: %.500s", re, page)
	}
	return m[1]
}

// connect runs the AI app's OAuth flow for user and returns an access token.
func (e *mcpEnv) connect(b *http.Client, user string, signIn func(page, authURL string) string) string {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": "TestAI", "redirect_uris": []string{"https://ai.example/cb"}})
	res, err := http.Post(e.base+"/app/oauth/register", "application/json", strings.NewReader(string(body)))
	if err != nil {
		e.t.Fatal(err)
	}
	var reg map[string]any
	_ = json.NewDecoder(res.Body).Decode(&reg)
	res.Body.Close()
	cid, _ := reg["client_id"].(string)
	if cid == "" {
		e.t.Fatalf("register: %d %v", res.StatusCode, reg)
	}
	verifier := strings.Repeat("v", 60)
	sum := sha256.Sum256([]byte(verifier))
	authURL := e.base + "/app/oauth/authorize?" + url.Values{"client_id": {cid}, "redirect_uri": {"https://ai.example/cb"}, "response_type": {"code"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "state": {"s"}}.Encode()
	res, _ = b.Get(authURL)
	page := mcpBody(e.t, res)
	if signIn == nil {
		signIn = func(page, authURL string) string {
			res, _ := b.PostForm(authURL, url.Values{"_token": {match(e.t, reToken, page)}, "mcp_step": {"password"}, "identifier": {user}, "password": {mcpUsers[user]}})
			return mcpBody(e.t, res)
		}
	}
	consent := signIn(page, authURL)
	if !strings.Contains(consent, "Connect TestAI?") {
		e.t.Fatalf("no consent page for %s: %.800s", user, consent)
	}
	res, _ = b.PostForm(authURL, url.Values{"csrf_token": {match(e.t, reConsentCSRF, consent)}, "decision": {"allow"}})
	mcpBody(e.t, res)
	loc, _ := url.Parse(res.Header.Get("Location"))
	code := loc.Query().Get("code")
	if code == "" {
		e.t.Fatalf("no code: %s", loc)
	}
	res, _ = http.PostForm(e.base+"/app/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {cid}, "code_verifier": {verifier}})
	var tok map[string]any
	_ = json.NewDecoder(res.Body).Decode(&tok)
	res.Body.Close()
	at, _ := tok["access_token"].(string)
	if at == "" {
		e.t.Fatalf("token: %v", tok)
	}
	return at
}

type mcpOut struct {
	Status int
	Result struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
		ServerInfo map[string]any `json:"serverInfo"`
	} `json:"result"`
	Error *struct{ Message string } `json:"error"`
}

func (o mcpOut) text() string {
	if len(o.Result.Content) == 0 {
		return ""
	}
	return o.Result.Content[0].Text
}

func (e *mcpEnv) rpc(token, method string, params any) mcpOut {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest(http.MethodPost, e.base+"/app/mcp", strings.NewReader(string(body)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	var out mcpOut
	_ = json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	out.Status = res.StatusCode
	return out
}

func (e *mcpEnv) call(token, tool string, args map[string]any) mcpOut {
	e.t.Helper()
	return e.rpc(token, "tools/call", map[string]any{"name": tool, "arguments": args})
}

func (e *mcpEnv) tools(token string) []string {
	var names []string
	for _, t := range e.rpc(token, "tools/list", nil).Result.Tools {
		names = append(names, t.Name)
	}
	return names
}

func TestMCPConnectorEndToEnd(t *testing.T) {
	e := newMCPEnv(t, filament.MCPRateLimit{})

	// Discovery and the challenge point at this panel's connector.
	res, _ := http.Get(e.base + "/.well-known/oauth-protected-resource/app/mcp")
	var prm map[string]any
	_ = json.NewDecoder(res.Body).Decode(&prm)
	res.Body.Close()
	if prm["resource"] != e.base+"/app/mcp" || prm["resource_name"] != "Acme POS" {
		t.Fatalf("prm %v", prm)
	}
	if out := e.rpc("nope", "ping", nil); out.Status != 401 {
		t.Fatalf("anonymous: %d", out.Status)
	}

	// The sign-in page carries the panel's brand; the Flutter app still serves the rest.
	b := e.browser()
	alice := e.connect(b, "alice", nil)
	if res, _ := http.Get(e.base + "/app/products"); !strings.Contains(mcpBody(t, res), "flutter") {
		t.Fatal("Flutter SPA no longer served")
	}

	init := e.rpc(alice, "initialize", map[string]any{"protocolVersion": "2025-06-18"})
	if init.Result.ServerInfo["name"] != "Acme POS" {
		t.Fatalf("server info %v", init.Result.ServerInfo)
	}
	if got := strings.Join(e.tools(alice), ","); got != "me,search,items_list,items_get,items_restock" {
		t.Fatalf("alice tools: %s", got)
	}

	me := e.call(alice, "me", nil).text()
	for _, want := range []string{`"id":"alice"`, `"key":"acme"`, `"name":"ACME"`, `"app":"TestAI"`} {
		if !strings.Contains(me, want) {
			t.Fatalf("me lacks %s: %s", want, me)
		}
	}

	// Lists show the table's columns only, for the token's tenant, paged.
	out := e.call(alice, "items_list", map[string]any{"limit": 2, "filters": map[string]any{"status": "open"}})
	var page struct {
		Items      []map[string]any `json:"items"`
		NextCursor string           `json:"next_cursor"`
		Total      int              `json:"total"`
	}
	_ = json.Unmarshal([]byte(out.text()), &page)
	if page.Total != 3 || len(page.Items) != 2 || page.NextCursor != "2" || page.Items[0]["name"] != "acme item 1" {
		t.Fatalf("list: %s", out.text())
	}
	if _, leaked := page.Items[0]["secret"]; leaked {
		t.Fatal("a field outside the columns was shown")
	}
	if out := e.call(alice, "items_list", map[string]any{"filters": map[string]any{"colour": "red"}}); !out.Result.IsError {
		t.Fatalf("unknown filter: %s", out.text())
	}
	if got := e.call(alice, "items_get", map[string]any{"id": 7}).text(); !strings.Contains(got, `"name":"acme item 7"`) || strings.Contains(got, "s3cret") {
		t.Fatalf("get: %s", got)
	}
	if out := e.call(alice, "items_get", map[string]any{"id": "404"}); !out.Result.IsError {
		t.Fatal("missing record")
	}

	// Bob is a viewer: no write tool, and calling it is refused.
	bob := e.connect(e.browser(), "bob", nil)
	if got := strings.Join(e.tools(bob), ","); got != "me,search,items_list,items_get" {
		t.Fatalf("bob tools: %s", got)
	}
	if out := e.call(bob, "items_restock", map[string]any{"id": "1"}); !out.Result.IsError || !strings.Contains(out.text(), "permission") {
		t.Fatalf("bob restock: %+v", out)
	}

	// Losing the role takes the tools away on the next call, without revoking the token.
	_ = e.roles.RemoveBinding(context.Background(), filament.RoleBinding{UserID: "bob", Role: "viewer", Panel: "app", Tenant: "acme"})
	if out := e.rpc(bob, "tools/list", nil); out.Status != 401 {
		t.Fatalf("bob without access: %d", out.Status)
	}
	// Leaving the workspace, or a disabled account, too.
	e.mu.Lock()
	e.tenants["alice"] = []string{"globex"}
	e.mu.Unlock()
	if out := e.rpc(alice, "tools/list", nil); out.Status != 401 {
		t.Fatalf("alice outside acme: %d", out.Status)
	}
	e.mu.Lock()
	e.tenants["alice"] = []string{"acme", "globex"}
	e.disabled["alice"] = true
	e.mu.Unlock()
	if out := e.rpc(alice, "ping", nil); out.Status != 401 {
		t.Fatalf("disabled alice: %d", out.Status)
	}
	e.mu.Lock()
	e.disabled["alice"] = false
	e.mu.Unlock()

	// Writes that need the panel's approval: link, approve signed in, retry runs once.
	out = e.call(alice, "items_restock", map[string]any{"id": "3"})
	if !out.Result.IsError || !strings.Contains(out.text(), "/app/mcp/approvals/") {
		t.Fatalf("restock: %s", out.text())
	}
	link := regexp.MustCompile(`http://\S+/app/mcp/approvals/\S+`).FindString(out.text())
	res, _ = b.Get(link) // alice's browser is still signed in for connecting
	approval := mcpBody(t, res)
	if !strings.Contains(approval, "Restock item 3") || !strings.Contains(approval, "TestAI") {
		t.Fatalf("approval page: %.600s", approval)
	}
	// A browser that is not signed in as alice cannot see it.
	res, _ = e.browser().Get(link)
	if body := mcpBody(t, res); strings.Contains(body, "Restock item 3") {
		t.Fatal("another user saw the request")
	}
	res, _ = b.PostForm(link, url.Values{"_token": {match(t, reToken, approval)}, "decision": {"approve"}})
	if body := mcpBody(t, res); !strings.Contains(body, "Approved") {
		t.Fatalf("approve: %.400s", body)
	}
	if out := e.call(alice, "items_restock", map[string]any{"id": "3"}); out.text() != "restocked 3 in acme by alice" {
		t.Fatalf("after approval: %+v", out)
	}
	if out := e.call(alice, "items_restock", map[string]any{"id": "3"}); !out.Result.IsError || e.restocks != 1 {
		t.Fatalf("approval reused: %d", e.restocks)
	}

	// Every call is in the activity log as the user, via the AI app.
	acts, _ := e.audit.GetByCauser(context.Background(), "User", "alice")
	found := false
	for _, a := range acts {
		if a.Event == "ai_tool" && strings.Contains(a.Description, "Restock item 3 via TestAI (AI)") && a.CauserID == "alice" && a.Properties["outcome"] == "ok" {
			found = true
		}
	}
	if !found {
		t.Fatalf("audit: %d entries", len(acts))
	}
}

func TestMCPConnectorTwoFactorAndPlan(t *testing.T) {
	e := newMCPEnv(t, filament.MCPRateLimit{})
	body, _ := json.Marshal(map[string]any{"client_name": "TestAI", "redirect_uris": []string{"https://ai.example/cb"}})
	res, _ := http.Post(e.base+"/app/oauth/register", "application/json", strings.NewReader(string(body)))
	var reg map[string]any
	_ = json.NewDecoder(res.Body).Decode(&reg)
	res.Body.Close()
	sum := sha256.Sum256([]byte(strings.Repeat("v", 60)))
	authURL := e.base + "/app/oauth/authorize?" + url.Values{"client_id": {reg["client_id"].(string)}, "redirect_uri": {"https://ai.example/cb"},
		"response_type": {"code"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}.Encode()

	signIn := func(code string) string {
		b := e.browser()
		res, _ := b.Get(authURL)
		page := mcpBody(t, res)
		res, _ = b.PostForm(authURL, url.Values{"_token": {match(t, reToken, page)}, "mcp_step": {"password"}, "identifier": {"carol"}, "password": {"pw-carol"}})
		page = mcpBody(t, res)
		pending := match(t, rePendingField, page)
		if !strings.Contains(page, "recovery codes") {
			t.Fatalf("no code step: %.400s", page)
		}
		res, _ = b.PostForm(authURL, url.Values{"_token": {match(t, reToken, page)}, "mcp_step": {"code"}, "pending": {pending}, "code": {"000000"}})
		if p := mcpBody(t, res); !strings.Contains(p, "Wrong code") {
			t.Fatalf("wrong code accepted: %.300s", p)
		}
		res, _ = b.PostForm(authURL, url.Values{"_token": {match(t, reToken, page)}, "mcp_step": {"code"}, "pending": {pending}, "code": {code}})
		return mcpBody(t, res)
	}

	// A recovery code works once. Carol's workspace has no AI connector in
	// its plan, so the consent page says so and offers no Allow.
	consent := signIn(e.recovery["carol-plain"][0])
	if !strings.Contains(consent, "not in your plan") || strings.Contains(consent, `value="allow"`) {
		t.Fatalf("disabled consent: %.800s", consent)
	}
	if len(e.recovery["carol"]) != 1 {
		t.Fatalf("recovery code not used up: %d left", len(e.recovery["carol"]))
	}
	// An authenticator code works too.
	code, _ := e.totp.GenerateCode(e.totpSec["carol"])
	if consent := signIn(code); !strings.Contains(consent, "Connect TestAI?") {
		t.Fatalf("totp: %.600s", consent)
	}
	// A wrong password never reaches the code step.
	b := e.browser()
	res, _ = b.Get(authURL)
	page := mcpBody(t, res)
	res, _ = b.PostForm(authURL, url.Values{"_token": {match(t, reToken, page)}, "mcp_step": {"password"}, "identifier": {"carol"}, "password": {"nope"}})
	if p := mcpBody(t, res); !strings.Contains(p, "Wrong email") {
		t.Fatalf("bad password: %.300s", p)
	}
}

func TestMCPConnectorRateLimitAndAPI(t *testing.T) {
	e := newMCPEnv(t, filament.MCPRateLimit{PerMinute: 3})
	alice := e.connect(e.browser(), "alice", nil)
	for i := 0; i < 3; i++ {
		if out := e.call(alice, "me", nil); out.Result.IsError {
			t.Fatalf("call %d: %s", i, out.text())
		}
	}
	if out := e.call(alice, "me", nil); !out.Result.IsError || !strings.Contains(out.text(), "Too many calls") {
		t.Fatalf("rate limit: %s", out.text())
	}

	api := func(method, path string, body any) (int, map[string]any) {
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = strings.NewReader(string(raw))
		}
		req, _ := http.NewRequest(method, e.base+path, rdr)
		req.Header.Set("Authorization", "Bearer panel-alice")
		req.Header.Set("X-Tenant-ID", "acme")
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		_ = json.NewDecoder(res.Body).Decode(&m)
		res.Body.Close()
		return res.StatusCode, m
	}
	st, m := api("GET", "/app/api/mcp", nil)
	conns, _ := m["connections"].([]any)
	if st != 200 || m["url"] != e.base+"/app/mcp" || len(conns) != 1 || conns[0].(map[string]any)["app"] != "TestAI" {
		t.Fatalf("api: %d %v", st, m)
	}
	st, m = api("POST", "/app/api/mcp/tokens", map[string]any{"label": "Cursor", "scopes": []string{"read"}, "expires_in_days": 30})
	secret, _ := m["token"].(string)
	if st != 201 || !strings.HasPrefix(secret, "mcps_") {
		t.Fatalf("static token: %d %v", st, m)
	}
	_ = ratelimit.Clear()
	if got := strings.Join(e.tools(secret), ","); got != "me,search,items_list,items_get" {
		t.Fatalf("static token tools (read only): %s", got)
	}
	if st, _ := api("POST", "/app/api/mcp/tokens", map[string]any{"scopes": []string{"admin"}}); st != 422 {
		t.Fatalf("bad scope: %d", st)
	}
	id := m["connection"].(map[string]any)["id"].(string)
	if st, _ := api("DELETE", "/app/api/mcp/connections/"+id, nil); st != 200 {
		t.Fatalf("revoke: %d", st)
	}
	if out := e.rpc(secret, "ping", nil); out.Status != 401 {
		t.Fatalf("revoked static: %d", out.Status)
	}
	if st, m := api("GET", "/app/api/mcp/approvals", nil); st != 200 || m["data"] == nil {
		t.Fatalf("approvals: %d %v", st, m)
	}
}

func TestMCPConnectorOnWebPanelUsesTheWebSession(t *testing.T) {
	_ = ratelimit.Clear()
	app := golaravel.New()
	p := filament.NewPanel("admin").Path("/admin").Login().AuthValidator(loginValidator)
	p.MCP(filament.MCPOptions{Store: oauth.NewMemoryStore(), SignInSecret: []byte(strings.Repeat("y", 32)),
		User: func(_ *filament.Context, id string) (auth.Authenticatable, error) {
			return &filament.PanelUser{ID: "1", Login: id}, nil
		}})
	if err := p.Register(app); err != nil {
		t.Fatal(err)
	}
	w := newWebClient(t, app)
	page := w.do("GET", "/admin/login", nil)
	w.do("POST", "/admin/login", url.Values{"_token": {w.csrfFrom(page.Body.String())}, "email": {"admin@example.com"}, "password": {"secret"}})

	body, _ := json.Marshal(map[string]any{"client_name": "TestAI", "redirect_uris": []string{"https://ai.example/cb"}})
	reg := httptest.NewRecorder()
	regReq := httptest.NewRequest("POST", "/admin/oauth/register", strings.NewReader(string(body)))
	regReq.Header.Set("Content-Type", "application/json")
	app.ServeHTTP(reg, regReq)
	var m map[string]any
	_ = json.Unmarshal(reg.Body.Bytes(), &m)
	sum := sha256.Sum256([]byte(strings.Repeat("v", 60)))
	q := url.Values{"client_id": {fmt.Sprint(m["client_id"])}, "redirect_uri": {"https://ai.example/cb"}, "response_type": {"code"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	rec := w.do("GET", "/admin/oauth/authorize?"+q.Encode(), nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Connect TestAI?") {
		t.Fatalf("signed-in web user should go straight to consent: %d %.400s", rec.Code, rec.Body.String())
	}
}
