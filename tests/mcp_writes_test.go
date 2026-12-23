package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/filament"
	"github.com/golaravel/gofilament/pkg/forms"
	"github.com/golaravel/gofilament/pkg/tables"
	"github.com/hmmdlthf/golaravel/pkg/auth"
	"github.com/hmmdlthf/golaravel/pkg/features"
	"github.com/hmmdlthf/golaravel/pkg/golaravel"
	"github.com/hmmdlthf/golaravel/pkg/mcp"
	"github.com/hmmdlthf/golaravel/pkg/mcp/oauth"
	"github.com/hmmdlthf/golaravel/pkg/privacy"
	"github.com/hmmdlthf/golaravel/pkg/ratelimit"
)

type cake struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Kind     string           `json:"kind"`
	Price    any              `json:"price"`
	Weight   any              `json:"weight"`
	Cost     any              `json:"cost"`
	Secret   string           `json:"secret"`
	Photo    string           `json:"photo"`
	Shop     string           `json:"shop"`
	Rows     []map[string]any `json:"rows"`
	Featured bool             `json:"featured"`
	Pinned   bool             `json:"pinned"`
}

type cakeSize struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Cost any    `json:"cost"`
}

type cakeStore struct {
	cakes    map[string]*cake
	sizes    map[string][]*cakeSize
	lastSave map[string]any
}

// newCakes is a resource with every kind of change switched on.
func newCakes() (*filament.BaseResource[*cake], *cakeStore) {
	s := &cakeStore{cakes: map[string]*cake{}, sizes: map[string][]*cakeSize{}}
	res := filament.NewResource[*cake]("cakes").ModelName("Cake").PluralModelName("Cakes").NavigationGroup("Bakery").
		RecordID(func(c *cake) string { return c.ID }).
		MCP(filament.MCPCreate(""), filament.MCPUpdate(""), filament.MCPRelations("sizes"),
			filament.MCPActions("", "feature", "import"), filament.MCPHidden("cost", "sizes.cost"))
	res.Form(func(f *forms.Form) *forms.Form {
		return f.Schema(
			forms.Section("Basics").Schema(
				forms.TextInput("name").Label("Name").Required().MaxLength(20),
				forms.Select("kind").Label("Kind").Options(map[string]string{"cup": "Cup", "loose": "Loose"}).Default("cup"),
				forms.TextInput("price").Numeric().Required(),
				forms.TextInput("weight").Label("Weight").VisibleWhen("kind", "loose"),
				forms.TextInput("cost").Label("Cost"),
				forms.TextInput("secret").Password(),
				forms.FileUpload("photo").Label("Photo"),
				forms.TextInput("shop").Disabled(),
			),
			forms.Select("supplier").Label("Supplier").SearchUsing(func(_ context.Context, q string, _ int) []forms.Option {
				return []forms.Option{{Value: "s1", Label: "Found " + q}}
			}, func(_ context.Context, v string) string { return "Supplier " + v }),
			forms.Repeater("rows").Schema(forms.TextInput("text").Required(), forms.TextInput("tone").Default("plain")),
		)
	})
	res.Table(func(tb *tables.Table[*cake]) *tables.Table[*cake] {
		return tb.Columns(tables.TextColumn[*cake]("name"), tables.TextColumn[*cake]("kind"), tables.TextColumn[*cake]("price"), tables.TextColumn[*cake]("cost")).
			HeaderActions(tables.Action[*cake]("import").Handle(func(context.Context, *cake, map[string]any) error { return nil })).
			Actions(
				tables.Action[*cake]("feature").Form(func(f *forms.Form) *forms.Form { return f.Schema(forms.TextInput("until").Required()) }).
					SuccessMessage("Featured").Handle(func(_ context.Context, c *cake, _ map[string]any) error { c.Featured = true; return nil }),
				tables.Action[*cake]("eat").Handle(func(_ context.Context, c *cake, _ map[string]any) error { delete(s.cakes, c.ID); return nil }),
			)
	})
	put := func(c *cake, d map[string]any) {
		s.lastSave = d
		raw, _ := json.Marshal(d)
		_ = json.Unmarshal(raw, c)
	}
	res.OnList(func(ctx *filament.Context, _, _, _ string, _, _ int, _ map[string]string) ([]*cake, int, error) {
		var out []*cake
		for _, c := range s.cakes {
			out = append(out, c)
		}
		return out, len(out), nil
	})
	find := func(ctx *filament.Context, id string) (*cake, error) {
		if c := s.cakes[id]; c != nil && c.Shop == ctx.Tenant() {
			return c, nil
		}
		return nil, errors.New("not found")
	}
	res.OnFind(find)
	res.OnCreate(func(ctx *filament.Context, d map[string]any) error {
		if d["name"] == "Taken" {
			return errors.New("that name is taken")
		}
		c := &cake{ID: fmt.Sprint(len(s.cakes) + 1), Shop: ctx.Tenant()}
		put(c, d)
		s.cakes[c.ID] = c
		filament.SetCreatedID(ctx, c.ID)
		return nil
	})
	res.OnUpdate(func(ctx *filament.Context, id string, d map[string]any) error {
		c, err := find(ctx, id)
		if err != nil {
			return err
		}
		put(c, d)
		return nil
	})
	res.CanEdit(func(_ *filament.Context, c *cake) bool { return !c.Pinned })
	sizes := filament.NewRelationManager[*cakeSize]("sizes", "Sizes").RecordID(func(z *cakeSize) string { return z.ID }).
		Form(func(f *forms.Form) *forms.Form {
			return f.Schema(forms.TextInput("code").Required(), forms.TextInput("cost"))
		}).
		Table(func(tb *tables.Table[*cakeSize]) *tables.Table[*cakeSize] {
			return tb.Columns(tables.TextColumn[*cakeSize]("code"), tables.TextColumn[*cakeSize]("cost"))
		}).
		OnList(func(_ *filament.Context, pid, _, _, _ string, _, _ int) ([]*cakeSize, int, error) {
			return s.sizes[pid], len(s.sizes[pid]), nil
		}).
		OnFind(func(_ *filament.Context, pid, id string) (*cakeSize, error) {
			for _, z := range s.sizes[pid] {
				if z.ID == id {
					return z, nil
				}
			}
			return nil, errors.New("not found")
		}).
		OnCreate(func(_ *filament.Context, pid string, d map[string]any) error {
			s.sizes[pid] = append(s.sizes[pid], &cakeSize{ID: fmt.Sprintf("z%d", len(s.sizes[pid])+1), Code: fmt.Sprint(d["code"]), Cost: "9"})
			return nil
		}).
		OnUpdate(func(_ *filament.Context, pid, id string, d map[string]any) error {
			for _, z := range s.sizes[pid] {
				if z.ID == id {
					z.Code = fmt.Sprint(d["code"])
				}
			}
			return nil
		})
	res.Relations(sizes)
	return res, s
}

var cakeOwner = filament.RoleDef{Name: "owner", Label: "Owner", Permissions: []string{"*"},
	AI: &filament.AIAccess{ChangeOn: []string{"cakes.create", "cakes.update"}}}

func refused(t *testing.T, out mcpOut, want string) {
	t.Helper()
	if !out.Result.IsError || !strings.Contains(out.text(), want) {
		t.Fatalf("want refusal %q, got: %s", want, out.text())
	}
}

func okText(t *testing.T, out mcpOut) string {
	t.Helper()
	if out.Error != nil || out.Result.IsError {
		t.Fatalf("refused: %+v", out)
	}
	return out.text()
}

func values(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func TestMCPResourceChanges(t *testing.T) {
	res, s := newCakes()
	e := newMCPEnv(t, filament.MCPRateLimit{Disabled: true}, func(p *filament.Panel, _ *filament.BaseResource[*mcpItem]) { p.Resources(res) })
	alice := e.connect(e.browser(), "alice", nil)

	// off until AI change is switched on for the role
	if got := strings.Join(e.tools(alice), ","); !strings.Contains(got, "cakes_get") || strings.Contains(got, "cakes_form") || strings.Contains(got, "cakes_create") {
		t.Fatalf("AI change on by default: %s", got)
	}
	refused(t, e.call(alice, "cakes_create", map[string]any{"values": values("name", "x", "price", 1)}), "AI change is off")
	e.saveRole(cakeOwner)
	got := strings.Join(e.tools(alice), ",")
	for _, w := range []string{"cakes_form", "cakes_create", "cakes_update", "cakes_related_list", "cakes_related_save", "cakes_action"} {
		if !strings.Contains(got, w) {
			t.Fatalf("no %s in %s", w, got)
		}
	}
	if strings.Contains(got, "delete") {
		t.Fatalf("a delete tool: %s", got)
	}

	// the form: no hidden, password or cost fields
	form := okText(t, e.call(alice, "cakes_form", nil))
	for _, w := range []string{`"name":"name"`, `"section":"Basics"`, `"required":true`, `"only_when":"kind is loose"`, `"row_fields"`, `"default":"cup"`} {
		if !strings.Contains(form, w) {
			t.Fatalf("form lacks %s: %s", w, form)
		}
	}
	for _, w := range []string{`"cost"`, `"secret"`} {
		if strings.Contains(form, w) {
			t.Fatalf("form shows %s: %s", w, form)
		}
	}
	if o := okText(t, e.call(alice, "cakes_form", map[string]any{"field": "supplier", "search": "abc"})); !strings.Contains(o, "Found abc") {
		t.Fatalf("options: %s", o)
	}
	refused(t, e.call(alice, "cakes_form", map[string]any{"field": "cost"}), "not available")

	// nothing is dropped silently, and nothing is saved
	create := func(v map[string]any) mcpOut { return e.call(alice, "cakes_create", map[string]any{"values": v}) }
	refused(t, create(values("name", "A", "price", 1, "colour", "red")), "colour: there is no such field")
	refused(t, create(values("name", "A", "price", 1, "cost", 5)), "not available to AI apps")
	refused(t, create(values("name", "A", "price", 1, "secret", "pw")), "never set by AI apps")
	refused(t, create(values("name", "A", "price", 1, "shop", "globex")), "cannot be changed")
	refused(t, create(values("name", "A", "price", 1, "photo", "other/file.png")), "uploaded in the panel")
	refused(t, create(values("name", "A", "price", 1, "weight", "2")), "only applies when kind is loose")
	refused(t, create(values("name", "A")), "price")
	refused(t, create(values("name", strings.Repeat("a", 30), "price", 1)), "longer than 20")
	refused(t, create(values("name", "A", "price", 1, "kind", "bowl")), "kind")
	refused(t, create(values("name", "A", "price", 1, "rows", []any{values("txt", "x")})), "rows.0.txt")
	refused(t, create(values("name", "Taken", "price", 1)), "that name is taken")
	if len(s.cakes) != 0 {
		t.Fatalf("saved %d", len(s.cakes))
	}

	out := okText(t, create(values("name", "Tub", "price", 1650, "rows", []any{values("text", "hi")})))
	if !strings.Contains(out, `"id":"1"`) || !strings.Contains(out, `"name":"Tub"`) || strings.Contains(out, "cost") {
		t.Fatalf("create: %s", out)
	}
	c := s.cakes["1"]
	if c.Kind != "cup" || c.Shop != "acme" || c.Rows[0]["tone"] != "plain" || s.lastSave["price"] != float64(1650) {
		t.Fatalf("defaults: %+v %v", c, s.lastSave)
	}

	update := func(id string, v map[string]any) mcpOut {
		return e.call(alice, "cakes_update", map[string]any{"id": id, "values": v})
	}
	refused(t, update("1", values("weight", "2")), "only applies when kind is loose")
	okText(t, update("1", values("kind", "loose")))
	if c.Name != "Tub" || c.Kind != "loose" {
		t.Fatalf("partial update: %+v", c)
	}
	okText(t, update("1", values("weight", "2"))) // the saved kind counts
	if c.Weight != "2" {
		t.Fatalf("weight not saved: %+v", c)
	}
	refused(t, update("1", values("name", "")), "name")
	refused(t, update("9", values("name", "x")), "not found")
	s.cakes["7"] = &cake{ID: "7", Shop: "globex"}
	refused(t, update("7", values("name", "x")), "not found") // another workspace's
	c.Pinned = true
	refused(t, update("1", values("name", "x")), "may not do that")
	refused(t, e.call(alice, "cakes_related_save", map[string]any{"id": "1", "relation": "sizes", "values": values("code", "x")}), "may not do that")
	c.Pinned = false
	if f := okText(t, e.call(alice, "cakes_form", map[string]any{"id": "1"})); !strings.Contains(f, `"value":"Tub"`) || strings.Contains(f, `"cost"`) {
		t.Fatalf("edit form: %s", f)
	}

	// related records
	rel := func(v map[string]any, id string) mcpOut {
		a := map[string]any{"id": "1", "relation": "sizes", "values": v}
		if id != "" {
			a["related_id"] = id
		}
		return e.call(alice, "cakes_related_save", a)
	}
	okText(t, rel(values("code", "80ML"), ""))
	refused(t, rel(values("code", "x", "cost", 1), ""), "not available")
	refused(t, rel(values("code", "x"), "z9"), "not found")
	okText(t, rel(values("code", "90ML"), "z1"))
	l := okText(t, e.call(alice, "cakes_related_list", map[string]any{"id": "1", "relation": "sizes"}))
	if !strings.Contains(l, "90ML") || strings.Contains(l, "cost") {
		t.Fatalf("related list: %s", l)
	}
	refused(t, e.call(alice, "cakes_related_list", map[string]any{"id": "7", "relation": "sizes"}), "not found")
	if f := okText(t, e.call(alice, "cakes_form", map[string]any{"id": "1", "relation": "sizes", "related_id": "z1"})); !strings.Contains(f, `"value":"90ML"`) || strings.Contains(f, "cost") {
		t.Fatalf("related form: %s", f)
	}

	// only the named actions
	act := func(name string, v map[string]any) mcpOut {
		return e.call(alice, "cakes_action", map[string]any{"action": name, "id": "1", "values": v})
	}
	refused(t, act("eat", nil), "unknown action")
	refused(t, act("feature", nil), "until")
	refused(t, act("feature", values("until", "x", "zz", 1)), "no such field")
	if o := okText(t, act("feature", values("until", "Friday"))); !strings.Contains(o, "Featured") || !c.Featured {
		t.Fatalf("action: %s", o)
	}
	okText(t, e.call(alice, "cakes_action", map[string]any{"action": "import"}))
}

// An app that runs each request in a transaction hears of every failed
// change, because the response is HTTP 200, and of nothing else.
func TestMCPChangeFailed(t *testing.T) {
	res, _ := newCakes()
	var failed []string
	mcpEnvChangeFailed = func(ctx *filament.Context) { failed = append(failed, ctx.Tenant()) }
	e := newMCPEnv(t, filament.MCPRateLimit{Disabled: true}, func(p *filament.Panel, _ *filament.BaseResource[*mcpItem]) { p.Resources(res) })
	mcpEnvChangeFailed = nil
	alice := e.connect(e.browser(), "alice", nil)
	e.saveRole(cakeOwner)
	okText(t, e.call(alice, "cakes_create", map[string]any{"values": values("name", "Fine", "price", 1)}))
	refused(t, e.call(alice, "cakes_get", map[string]any{"id": "nope"}), "")
	if len(failed) != 0 {
		t.Fatalf("told of %v", failed)
	}
	refused(t, e.call(alice, "cakes_create", map[string]any{"values": values("name", "Taken", "price", 1)}), "that name is taken")
	if len(failed) != 1 || failed[0] == "" {
		t.Fatalf("told of %v, want one failure with its tenant", failed)
	}
}

func TestMCPSettingsTools(t *testing.T) {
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
	if err := mgr.Register(
		features.Int("orders.limit", 5).Rules(features.Range(1, 10)).Label("Order limit").ManagedBy(features.TenantAdmin),
		features.Bool("plan.extra", false).ManagedBy(features.SuperAdmin)); err != nil {
		t.Fatal(err)
	}
	mcpEnvSettings = filament.PermManageTenantSettings
	e := newMCPEnv(t, filament.MCPRateLimit{Disabled: true}, func(p *filament.Panel, _ *filament.BaseResource[*mcpItem]) { p.Features(mgr) })
	mcpEnvSettings = ""
	alice := e.connect(e.browser(), "alice", nil)
	set := func(k string, v any) mcpOut {
		return e.call(alice, "settings_update", map[string]any{"values": values(k, v)})
	}
	refused(t, set("orders.limit", 6), "AI change is off")
	e.saveRole(filament.RoleDef{Name: "owner", Label: "Owner", Permissions: []string{"*"}, AI: &filament.AIAccess{ChangeOn: []string{filament.PermManageTenantSettings}}})

	got := okText(t, e.call(alice, "settings_get", nil))
	if !strings.Contains(got, `"key":"orders.limit"`) || strings.Contains(got, "plan.extra") || strings.Contains(got, `"ai.`) {
		t.Fatalf("settings_get: %s", got)
	}
	okText(t, set("orders.limit", 6))
	if v, _ := mgr.Get(privacy.WithTenantID(context.Background(), "acme"), "orders.limit"); v != 6 {
		t.Fatalf("not saved: %v", v)
	}
	refused(t, set("orders.limit", 60), "orders.limit")
	refused(t, set("plan.extra", true), "platform operator")
	refused(t, set("ai.app.general", true), "only a person")
	refused(t, set("nope", 1), "nope")
}

// A delegate connector that offers its tools before a workspace exists,
// under its own names, with a rule per delegation.
func TestMCPDelegateSetupAccess(t *testing.T) {
	_ = ratelimit.Clear()
	res, s := newCakes()
	roles := filament.NewMemoryRoleStore()
	_ = roles.SaveRole(context.Background(), cakeOwner)
	secrets := filament.NewResource[*mcpItem]("secrets").MCP()
	secrets.OnList(func(*filament.Context, string, string, string, int, int, map[string]string) ([]*mcpItem, int, error) {
		return nil, 0, nil
	})
	ws := filament.NewPanel("app").Path("/app").Roles(roles).
		Tenancy(&filament.TenantConfig{CanAccessTenant: func(*filament.Context, string) bool { return false }}).
		DelegatedAccess(filament.DelegatedAccess{
			Verify:      func(*filament.Context, string) (*filament.Delegation, error) { return nil, errors.New("no") },
			RefusePaths: []string{"/api/resources/cakes"}, // replaced by Refuse
			Refuse: func(_ *filament.Context, d *filament.Delegation, path string) bool {
				return d.OnBehalfOf != "setup" || !strings.HasPrefix(path, "/api/resources/cakes")
			},
		}).Resources(res, secrets)
	var grants []*filament.Delegation
	user := func(_ *filament.Context, id string) (auth.Authenticatable, error) {
		return &filament.PanelUser{ID: id, Login: id}, nil
	}
	op := filament.NewPanel("platform").Path("/platform").Flutter(t.TempDir()).
		AuthValidator(func(*filament.Context, string, string) (auth.Authenticatable, string, error) {
			return nil, "", errors.New("no")
		})
	op.MCP(filament.MCPOptions{Store: oauth.NewMemoryStore(), SignInSecret: []byte(strings.Repeat("p", 32)), User: user, AllowAIChanges: true,
		Delegate: &filament.MCPDelegate{Target: ws, Prefix: "shop_", ListTool: "shops_list", Label: "Shop",
			Tools:  func(t *mcp.Tool) bool { return strings.HasPrefix(t.Name, "cakes_") },
			Always: func(ctx *filament.Context) bool { return ctx.User().GetAuthIdentifier() == "op" },
			Grants: func(*filament.Context) ([]*filament.Delegation, error) { return grants, nil }}})
	app := golaravel.New()
	for _, p := range []*filament.Panel{ws, op} {
		if err := p.Register(app); err != nil {
			t.Fatal(err)
		}
	}
	hs := httptest.NewServer(app)
	t.Cleanup(hs.Close)
	rpc := func(uid, method string, params any) mcpOut {
		tok, _, err := op.MCPAuth().CreateStaticToken(context.Background(), oauth.StaticToken{Identity: oauth.Identity{UserID: uid}, Audience: hs.URL + "/platform/mcp", Scopes: []string{"read", "write"}})
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		req, _ := http.NewRequest(http.MethodPost, hs.URL+"/platform/mcp", strings.NewReader(string(body)))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var out mcpOut
		_ = json.NewDecoder(r.Body).Decode(&out)
		return out
	}
	list := func(uid string) string {
		var n []string
		for _, tl := range rpc(uid, "tools/list", nil).Result.Tools {
			n = append(n, tl.Name)
		}
		return strings.Join(n, ",")
	}
	if got := list("op"); got != "me,shops_list,shop_cakes_list,shop_cakes_get,shop_cakes_form,shop_cakes_create,shop_cakes_update,shop_cakes_related_list,shop_cakes_related_save,shop_cakes_action" {
		t.Fatalf("op: %s", got)
	}
	if got := list("other"); got != "me" {
		t.Fatalf("other: %s", got)
	}
	call := func(tool string, args map[string]any) mcpOut {
		return rpc("op", "tools/call", map[string]any{"name": tool, "arguments": args})
	}
	add := map[string]any{"workspace": "acme", "values": values("name", "Tub", "price", 5)}
	refused(t, call("shop_cakes_create", add), "no active access")
	grants = []*filament.Delegation{{ID: "1", UserID: "op", OnBehalfOf: "setup", TenantID: "acme", Role: "owner", ExpiresAt: time.Now().Add(time.Hour)},
		{ID: "2", UserID: "op", OnBehalfOf: "partner", TenantID: "globex", Role: "owner", ExpiresAt: time.Now().Add(time.Hour)}}
	okText(t, call("shop_cakes_create", add))
	if s.cakes["1"] == nil || s.cakes["1"].Shop != "acme" {
		t.Fatalf("saved: %+v", s.cakes)
	}
	add["workspace"] = "globex"
	refused(t, call("shop_cakes_create", add), "doesn't cover this")
	if out := call("shop_secrets_list", map[string]any{"workspace": "acme"}); out.Error == nil && !out.Result.IsError {
		t.Fatalf("a tool that is not offered ran: %s", out.text())
	}
	grants[0].ExpiresAt = time.Now().Add(-time.Minute)
	add["workspace"] = "acme"
	refused(t, call("shop_cakes_create", add), "no active access")
}
