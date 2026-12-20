# Web Panel Help Chat Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give web-engine panels GoLaravel's help chat and walkthroughs, sharing tickets with the Flutter admin.

**Architecture:** A second, cookie-signed mount of the same support service at `<panel>/help` (and the guide at `<panel>/help/guide`) behind a CSRF and same-origin guard. Signed-in web pages render the CSRF meta tag and GoLaravel's `support.Widget`. The web panel also answers the Flutter-style screen addresses, and its own controls carry the Flutter admin's `data-guide` names.

**Tech Stack:** Go 1.27 (`$HOME/sdk/go/bin`, not on PATH by default), GoLaravel v1.43.0 (`pkg/support`, `pkg/guide`; source at `~/Apps/projects/invent/golaravel`, read with `git show v1.43.0:<path>`), templ components.

**Spec:** `docs/superpowers/specs/2026-12-20-web-help-chat-design.md`

## Global Constraints

- No change to GoLaravel, `support.Store`, the guide planner or desk assignment rules.
- Same identity as `<panel>/api/help`: reuse `(*Panel).helpIdentity` (it already reads the session cookie outside `<panel>/api`). `UserKey` stays `<panelID>:<user>`.
- The web mount exists only for web-engine panels (`!p.IsFlutter()`) with support enabled and a default service; it never sets CORS headers and always mounts with `SkipBroadcast: true`.
- Mark names, verbatim from `flutter/gofilament_admin/lib/src/help/marks.dart`: `nav.dashboard`, `nav.resources.<slug>`, `nav.pages.<id>`; `list.<slug>.create`, `.search`, `.tab.<key>`, `.header.<action>`, `.row.<action>`; `form.<slug>.<field>`, `form.<slug>.save`, `form.<slug>.cancel`; `view.<slug>.<action>`.
- A key is used only if it matches `^[A-Za-z0-9_.:-]{1,64}$` (guide.js `KEY_RE`); otherwise the control is left unmarked.
- Safe: navigation, search, filters, tabs, cancel. Everything that saves, sends or deletes stays a commit (never `data-guide-safe`). Password fields get `data-guide-private`.
- Run Go with: `export PATH=$HOME/sdk/go/bin:$PATH`.
- Every commit message ends with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- No `<base>/pages/<id>` alias: every `FlutterPager` page is Flutter-only (`FlutterPageDef`), so none has a web page to alias (the spec allowed for one "that also renders on the web").

## Review Focus

1. A POST to `<panel>/help/...` with a valid session but no or wrong `X-XSRF-TOKEN` must be refused (403) and create nothing. → Task 1 test.
2. A POST from another origin with a valid token must be refused (same-origin check, as on login). → Task 1 test.
3. Signed-out pages (login, forgot password) must not render the widget or the CSRF meta tag. → Task 2 test.
4. A panel with a resource or page whose slug is `resources` must still register (no route clash); the aliases are skipped for it. → Task 3 test.
5. A form field whose name is not a valid key (repeater `items[0][name]`) must render unmarked and the form must still render the same otherwise. → Task 4 test.

Known limit, accepted (not a task): a walk to a Flutter-only page (`FlutterPage(...)`, screen `<base>/pages/<id>`) started from the web panel lands on a 404 after "Take me there". The sidebar link of a resource (`<base>/<slug>`) does not match the screen address (`<base>/resources/<slug>`), so the guide offers "Take me there" instead of highlighting it. Both go in the docs section of Task 6.

---

### Task 1: Cookie-signed help mount at `<panel>/help`

**Files:**
- Create: `pkg/filament/support_web.go`
- Modify: `pkg/filament/support_help.go` (call the web mount from `mountHelp`), `pkg/filament/panel.go` (fields), `pkg/filament/web_session.go` (`VerifyCSRF`)
- Test: `pkg/filament/support_web_test.go`, `pkg/filament/support_help_test.go` (helper field)

**Interfaces:**
- Produces: Panel fields `helpWebURL string` (`p.path + "/help"`) and `helpWebGuideURL string` (`helpWebURL + "/guide"`, only with a guide); `func (p *Panel) mountWebHelp(r *router.Router, svc *gosupport.Service)`; `func (p *Panel) webHelpGuard(c *gcontext.Context) error`; test helper `newWebHelpApp(t, ids ...string) (*golaravel.Engine, map[string]*Panel)` (as `newHelpApp`, without `Engine(EngineFlutter)`, with `Login()`), and `helpReq.xsrf string` sent as header `X-XSRF-TOKEN`.

- [ ] **Step 1: Write the failing tests** in `support_web_test.go`. Sign in with `cookie: p.SessionCookieName()+"=good; "+p.csrfCookieName()+"=tok"`, `xsrf: "tok"`.

```go
func TestWebHelpCreateWithCookieAndToken(t *testing.T)
// POST /admin/help/tickets {"message":"How do I export?"} → 201;
// stored ticket UserKey "admin:ann", PanelID "admin", TenantID "acme";
// response has no Access-Control-Allow-Origin header.
func TestWebHelpRefusesMissingOrWrongToken(t *testing.T)
// same POST with xsrf "" → 403, with xsrf "nope" → 403; store has 0 tickets.
// GET /admin/help/config with the cookie and no token → 200.
func TestWebHelpRefusesCrossOrigin(t *testing.T)
// valid cookie+token, origin "https://evil.example" → 403, 0 tickets.
func TestWebHelpSignedOut(t *testing.T)
// GET /admin/help/config with no cookie → 401.
func TestWebHelpSharesTicketWithAPI(t *testing.T)
// create on /admin/help with the cookie, then GET /admin/api/help/tickets
// with token "good" → tickets has 1 entry with the same id.
func TestWebHelpNotOnFlutterPanels(t *testing.T)
// newHelpApp (Flutter engine): GET /admin/help/config with the cookie → 404.
func TestWebHelpGuideMount(t *testing.T)
// web panel with SupportGuide(g): GET /admin/help/guide/walk with the cookie → 200;
// p.helpWebGuideURL == "/admin/help/guide". Without a guide → 404 and "".
func TestWebHelpBroadcastsOnce(t *testing.T)
// after registering one web panel, helpMounts[svc] is true and the web mount
// did not count as a first mount (the API mount did).
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./pkg/filament/ -run TestWebHelp -count=1`
Expected: FAIL (404s; `newWebHelpApp`/`xsrf` undefined until added).

- [ ] **Step 3: Implement**
  - `VerifyCSRF`: also read header `X-XSRF-TOKEN` when `X-CSRF-TOKEN` is empty (before the `_token` form field). Update its doc comment.
  - `webHelpGuard`: for methods other than GET, HEAD and OPTIONS, if `!p.checkCrossOrigin(c) || !p.VerifyCSRF(c)`, write `403` JSON `{"error":"csrf"}` and return `ErrAccessDenied`; otherwise return nil.
  - `mountWebHelp`: `p.helpWebURL = p.path + "/help"`; `api := r.Group("", p.webHelpGuard)`; `gosupport.Mount(api, p.helpWebURL, svc, gosupport.Options{User: p.helpIdentity, SkipBroadcast: true})`; with `p.supportGuide != nil`, `p.helpWebGuideURL = p.helpWebURL + "/guide"` and `guide.Mount(api, p.helpWebGuideURL, p.supportGuide, guide.Options{User: p.helpIdentity})`.
  - `mountHelp`: after the API mount, `if !p.IsFlutter() { p.mountWebHelp(r, svc) }`.

- [ ] **Step 4: Run the tests**

Run: `go test ./pkg/filament/ -run 'TestWebHelp|TestHelp|TestGuide' -count=1`
Expected: PASS, including the existing bearer-only tests.

- [ ] **Step 5: Commit**

```bash
git add pkg/filament/support_web.go pkg/filament/support_web_test.go pkg/filament/support_help.go pkg/filament/support_help_test.go pkg/filament/panel.go pkg/filament/web_session.go
git commit -m "feat(support): cookie-signed help chat mount for web panels"
```

### Task 2: The widget on signed-in web pages

**Files:**
- Modify: `pkg/filament/support_web.go`, `pkg/filament/theme.go` (`RenderHeadHTML`, `RenderBodyEndHTML`)
- Test: `pkg/filament/support_web_test.go`

**Interfaces:**
- Consumes: `helpWebURL`, `helpWebGuideURL` (Task 1).
- Produces: `func (p *Panel) helpWidgetOn(ctx *Context) bool` (`p.helpWebURL != "" && ctx.User() != nil`); `func (p *Panel) helpHeadHTML(ctx *Context) string` (the meta tag); `func (p *Panel) helpWidgetHTML(ctx *Context) string`.

- [ ] **Step 1: Write the failing tests**

```go
func TestWebHelpWidgetOnSignedInPages(t *testing.T)
// web panel with a resource "tickets"; GET /admin/tickets with the session cookie →
// body contains `<meta name="csrf-token" content="` and the same token value as the
// panel's CSRF cookie, `id="gl-support"`, `data-endpoint="/admin/help"`,
// `/admin/help/widget.js`; no `data-guide-endpoint` without a guide.
func TestWebHelpWidgetGuideEndpoint(t *testing.T)
// with SupportGuide(g): body contains `data-guide-endpoint="/admin/help/guide"`.
func TestWebHelpWidgetLanguage(t *testing.T)
// panel Locales("en","ar"), request in "ar" → `data-lang="ar"` and `dir="rtl"`.
func TestWebHelpNoWidgetSignedOut(t *testing.T)
// GET /admin/login → no `gl-support`, no `name="csrf-token"`.
func TestWebHelpNoWidgetWithoutSupport(t *testing.T)
// panel without EnableSupport, and a support panel with no default service →
// signed-in page has no `gl-support`.
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./pkg/filament/ -run TestWebHelp.*Widget -count=1`
Expected: FAIL (no widget in the page).

- [ ] **Step 3: Implement**
  - `helpHeadHTML`: `<meta name="csrf-token" content="<p.CSRFToken(ctx.Context), HTML-escaped>">` when `helpWidgetOn`, else "". `RenderHeadHTML` writes it.
  - `helpWidgetHTML`: render `gosupport.Widget(gosupport.WidgetProps{Endpoint: p.helpWebURL, Lang: ctx.Locale(), Guide: p.helpWebGuideURL})` to a string with `Render(ctx.GoContext(), &buf)`; "" when off or on render error. `RenderBodyEndHTML` writes it before the body-end render hook.

- [ ] **Step 4: Run the tests**

Run: `go test ./pkg/filament/ -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add pkg/filament/support_web.go pkg/filament/support_web_test.go pkg/filament/theme.go
git commit -m "feat(support): help chat widget on signed-in web pages"
```

### Task 3: The Flutter-style screen addresses on the web panel

**Files:**
- Modify: `pkg/filament/resource.go` (`RegisterRoutes`)
- Test: `pkg/filament/support_web_test.go`

**Interfaces:**
- Consumes: the screen paths `GuideScreens` produces: `<base>/resources/<slug>` and `<base>/resources/<slug>/new`.
- Produces: GET routes at those paths on web-engine panels, running the same handlers (and the same `AuthorizeAccess` / create checks) as `<base>/<slug>` and `<base>/<slug>/create`. Not redirects.

- [ ] **Step 1: Write the failing tests**

```go
func TestWebScreenAliases(t *testing.T)
// GET /admin/resources/tickets (signed in) → 200, same <h1> as GET /admin/tickets;
// GET /admin/resources/tickets/new → 200 with `action="/admin/tickets/create"`;
// a resource whose create is denied → /resources/<slug>/new is 403 as /<slug>/create is;
// signed out → the same response as the original route (redirect to login).
func TestWebScreenAliasesSkipSlugResources(t *testing.T)
// a panel with a resource slugged "resources" registers without panic and
// GET /admin/resources still lists that resource.
func TestGuideScreenPathsServedOnWeb(t *testing.T)
// for every guide.Screen from GuideScreens(p) whose key is not a ".pages." screen,
// GET Screen.Path signed in → 200.
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./pkg/filament/ -run 'TestWebScreen|TestGuideScreenPaths' -count=1`
Expected: FAIL (404).

- [ ] **Step 3: Implement** in `RegisterRoutes`: keep the list and create-view handlers in local variables and register them also at `p.GetPath()+"/resources/"+r.slug` and `.../new`, only when `!p.IsFlutter()` and no resource or page of the panel has the slug `resources`.

- [ ] **Step 4: Run the tests**

Run: `go test ./pkg/filament/ -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add pkg/filament/resource.go pkg/filament/support_web_test.go
git commit -m "feat(support): web panels answer the walkthrough screen addresses"
```

### Task 4: Marks on navigation and forms

**Files:**
- Create: `pkg/forms/guide.go`, `pkg/forms/guide_test.go`
- Modify: `pkg/forms/conditions.go` (`renderChild`), `pkg/filament/navigation.go` (`NavigationItem`), `pkg/filament/panel.go` (`BuildNavigation`, `renderSidebarHTML`), `pkg/filament/resource.go` (`handleCreateView`, `handleEditView`, and the form re-render on a failed store/update)
- Test: `pkg/filament/support_web_test.go`

**Interfaces:**
- Produces:
  - `func ValidGuideKey(key string) bool` in `pkg/forms` (the `KEY_RE` rule); used by Task 5.
  - `func WithGuidePrefix(ctx context.Context, prefix string) context.Context` and `func guidePrefix(ctx context.Context) string` in `pkg/forms`.
  - `func markField(out, name, key string, private bool) string` in `pkg/forms`: adds `data-guide="<key>"` (and `data-guide-private` when private) to the first `<input`, `<select` or `<textarea` tag whose `name` attribute is `name` or `name[]`; returns `out` unchanged when there is none.
  - `NavigationItem.GuideKey string`, set by `BuildNavigation`: `nav.dashboard`, `nav.resources.<slug>`, and `nav.pages.<FlutterPage().ID>` for `FlutterPager` pages else `nav.pages.<slug>`.

- [ ] **Step 1: Write the failing tests**

```go
// pkg/forms/guide_test.go
func TestValidGuideKey(t *testing.T)
// "form.tickets.subject" true; "" false; 65 chars false; "form.t.items[0][x]" false.
func TestRenderChildMarksFields(t *testing.T)
// Form with TextInput("subject"), TextInput("secret").Password(), Select("status"),
// Textarea("body") inside a Section, rendered with WithGuidePrefix(ctx, "form.tickets") →
// `data-guide="form.tickets.subject"` on the subject <input>, on the <select>, on the
// <textarea>; the password input has `data-guide="form.tickets.secret"` and `data-guide-private`.
func TestRenderChildNoPrefixNoMarks(t *testing.T)
// same form with context.Background() → no "data-guide" in the output.
func TestRenderChildSkipsInvalidKeys(t *testing.T)
// a Repeater("items") with TextInput("name") → output equals the no-prefix output
// except for marks on valid keys; no `data-guide="form.tickets.items[`.
```

```go
// pkg/filament/support_web_test.go
func TestWebMarksNavigation(t *testing.T)
// signed-in page: sidebar has `data-guide="nav.resources.tickets"` on the
// /admin/tickets link and `data-guide="nav.dashboard"` on the dashboard link;
// none carries data-guide-safe or data-guide-commit.
func TestWebMarksCreateForm(t *testing.T)
// GET /admin/tickets/create → `data-guide="form.tickets.subject"`,
// `data-guide="form.tickets.save"` on the submit button (no data-guide-safe),
// `data-guide="form.tickets.cancel"` on the Cancel link.
// GET /admin/tickets/1/edit → the same three marks.
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./pkg/forms/ ./pkg/filament/ -run 'Guide|TestWebMarks' -count=1`
Expected: FAIL.

- [ ] **Step 3: Implement**
  - `renderChild`: when `guidePrefix(ctx) != ""` and the component has a name, key = prefix + "." + name; if `ValidGuideKey(key)`, `out = markField(out, name, key, isPassword)` where `isPassword` is the component being a `*TextInputField` with `Password()` set.
  - Resource create/edit pages: render the form with `forms.WithGuidePrefix(ctx.GoContext(), "form."+r.slug)`; add `data-guide="form.<slug>.save"` to the submit button and `data-guide="form.<slug>.cancel"` to the Cancel link (a link is already safe).
  - Sidebar: `renderSidebarHTML` writes ` data-guide="<GuideKey>"` on the `<a>` when `forms.ValidGuideKey(item.GuideKey)`.

- [ ] **Step 4: Run the tests**

Run: `go test ./pkg/forms/ ./pkg/filament/ -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add pkg/forms/guide.go pkg/forms/guide_test.go pkg/forms/conditions.go pkg/filament/navigation.go pkg/filament/panel.go pkg/filament/resource.go pkg/filament/support_web_test.go
git commit -m "feat(support): walkthrough marks on web navigation and forms"
```

### Task 5: Marks on lists and record views

**Files:**
- Modify: `pkg/tables/table.go` (`Render`, row actions), `pkg/filament/resource_tabs.go` (`renderTabBar`), `pkg/filament/resource.go` (`handleList`, `handleView`)
- Create: `pkg/tables/guide_test.go`
- Test: `pkg/filament/support_web_test.go`

**Interfaces:**
- Consumes: `forms.ValidGuideKey` (Task 4).
- Produces: `func (t *Table[T]) GuidePrefix(prefix string) *Table[T]` (unset: no marks). With prefix `list.<slug>`: search input `list.<slug>.search`; header action `create` → `list.<slug>.create`, other header actions → `list.<slug>.header.<name>`; row actions on the first row only → `list.<slug>.row.<name>`; each filter's control → `list.<slug>.filter.<name>` (my call: the web list has inline filters, not the Flutter admin's single filters button). `renderTabBar` gains a `guidePrefix string` parameter and marks each tab link `list.<slug>.tab.<key>`.

- [ ] **Step 1: Write the failing tests**

```go
// pkg/tables/guide_test.go
func TestTableGuideMarks(t *testing.T)
// table with header actions "create" and "import", row action "edit", a select filter
// "status", two records, GuidePrefix("list.tickets") → output contains
// `data-guide="list.tickets.search"` once, `data-guide="list.tickets.create"`,
// `data-guide="list.tickets.header.import"`, `data-guide="list.tickets.filter.status"`,
// and `data-guide="list.tickets.row.edit"` exactly once (first row).
func TestTableNoPrefixNoMarks(t *testing.T)
// same table without GuidePrefix → no "data-guide".
func TestTableRowActionButtonsStayCommits(t *testing.T)
// a row action rendered as a <button> (e.g. delete) carries its mark and no data-guide-safe.
```

```go
// pkg/filament/support_web_test.go
func TestWebMarksList(t *testing.T)
// GET /admin/tickets signed in → `data-guide="list.tickets.create"`,
// `data-guide="list.tickets.search"`; with resource tabs "open" and "closed",
// `data-guide="list.tickets.tab.open"`.
func TestWebMarksView(t *testing.T)
// GET /admin/tickets/1 → each header action link/button of the view page has
// `data-guide="view.tickets.<action>"`.
```

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./pkg/tables/ ./pkg/filament/ -run 'Guide|TestWebMarks' -count=1`
Expected: FAIL.

- [ ] **Step 3: Implement** the marks where `Render` writes the search input, header action links, filter controls (with `markField`-style injection on the filter's rendered HTML, or the filter's own render if it takes attributes) and the first row's action controls; `handleList` calls `tbl.GuidePrefix("list."+r.slug)` and passes the same prefix to `renderTabBar`; `handleView` marks its header actions `view.<slug>.<name>`. Skip any key that fails `forms.ValidGuideKey`.

- [ ] **Step 4: Run the tests**

Run: `go test ./... -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add pkg/tables/table.go pkg/tables/guide_test.go pkg/filament/resource_tabs.go pkg/filament/resource.go pkg/filament/support_web_test.go
git commit -m "feat(support): walkthrough marks on web lists and record views"
```

### Task 6: Example, documentation and changelog

**Files:**
- Modify: `examples/desk/main.go` (comments on `EnableSupport()` now name both mounts), `examples/desk/desk_test.go`, `DOCUMENTATION.md`, `CHANGELOG.md`

- [ ] **Step 1: Write the failing test** `TestDeskWebHelpChat` in `examples/desk/desk_test.go`: a signed-in GET of `/admin` and of `/shop` contains `id="gl-support"` and `data-guide-endpoint`; a POST to `/shop/help/tickets` with session cookie and token creates a ticket whose `PanelID` is the shop panel's ID.

- [ ] **Step 2: Run it and see it fail if anything is missing**

Run: `go test ./examples/desk/ -run TestDeskWebHelpChat -count=1`
Expected: PASS once Tasks 1–5 are in (it fails only if the example needs wiring); fix the example until it passes.

- [ ] **Step 3: Write the docs.** `DOCUMENTATION.md`: a section "Help chat and walkthroughs in the web panel" next to the Flutter one: the `<panel>/help` and `<panel>/help/guide` mounts (session cookie, CSRF via `X-XSRF-TOKEN` or `X-CSRF-TOKEN`, same-origin, no CORS, web engine only), shared tickets with `<panel>/api/help`, the widget on signed-in pages, the `/resources/<slug>` and `/resources/<slug>/new` addresses, the mark names with safe/commit/private rules, `GuidePrefix`/`WithGuidePrefix` for custom pages, and the two known limits from this plan's Review Focus. `CHANGELOG.md` `[Unreleased]`: Added (web help chat, guide, widget, addresses, marks, `Table.GuidePrefix`, `forms.WithGuidePrefix`, `forms.ValidGuideKey`, `NavigationItem.GuideKey`) and Changed (`VerifyCSRF` also accepts `X-XSRF-TOKEN`).

- [ ] **Step 4: Run everything**

Run: `go vet ./... && go test ./... -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add examples/desk DOCUMENTATION.md CHANGELOG.md
git commit -m "docs: help chat and walkthroughs in the web panel"
```
