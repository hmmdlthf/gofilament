# Slice 5c: Help chat and walkthroughs in the Flutter admin — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Flutter panel users get a floating help chat, the assistant's walkthroughs run in the admin, and escalations go one panel up.

**Architecture:**
- **Server:** each support-enabled panel mounts GoLaravel's chat (`support.Mount`) and guide (`guide.Mount`) under `<panel path>/api/help`, behind the panel's bearer sign-in. pkg/filament adds three things:
  - an escalation-target setting and the service's parent hook
  - a helper that lists every panel's walkthrough screens
  - a `CanOpen` rule that reuses the panel's own visibility checks
- **App:** the Flutter admin depends on GoLaravel's Flutter package and adds:
  - a help button and chat window in the shell
  - a `GuideNavigator` bridge over the shell and its pushed routes
  - `GuideTarget` marks on its own controls

**Tech Stack:** Go (go1.27.5), GoLaravel v1.43.0 `pkg/support` and `pkg/guide`, Flutter 3.50.3, GoLaravel `clients/flutter` package.

**Spec:** `docs/superpowers/specs/2026-12-15-flutter-support-chat-design.md`

## Global Constraints

**Toolchain and branch**
- Toolchains: `export PATH=$HOME/sdk/go/bin:$HOME/flutter/bin:$PATH`.
- Branch: `feat/flutter-support-chat`, built on `fix/flutter-desk-followups` (PR #111). Do not merge or rebase it.
- Commit messages end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

**GoLaravel**
- Use GoLaravel v1.43.0 only.
- Go module: unchanged.
- Flutter dependency:
  ```yaml
  golaravel:
    git:
      url: https://github.com/hmmdlthf/golaravel.git
      ref: v1.43.0
      path: clients/flutter
  ```
- Do not change GoLaravel, `support.Store`, or the desk's assignment rules.

**Routes**
- Mount prefixes: `<panel path>/api/help` (chat) and `<panel path>/api/help/guide` (guide).
- The `/help` mounts accept the panel's bearer token only, never a session cookie. The panel already ignores cookies under `<panel>/api` (`resolveUser`, pkg/filament/panel.go). Keep it that way and test it.
- Schema keys: `support.chat_url` = `<panel path>/api/help` and `support.guide_url` = `<panel path>/api/help/guide`. Each is absent when that mount is off.
- The older `<panel>/api/support/*` routes keep working unchanged. They are marked deprecated in the docs only.

**Walkthrough screens**
- Screen paths:
  - `<panel path>/` (dashboard)
  - `<panel path>/resources/<slug>`
  - `<panel path>/resources/<slug>/new`
  - `<panel path>/pages/<id>`
- Screen keys:
  - `<panelID>.dashboard`
  - `<panelID>.resources.<slug>`
  - `<panelID>.resources.<slug>.new`
  - `<panelID>.pages.<id>`
- `Screen.Panel` is the panel ID.
- Record view and edit screens are not registered.

**Bridge locations** (what the bridge reports, after the panel path)
- `/` for the dashboard
- `/resources/<slug>`
- `/pages/<id>`
- `/maps/<id>`
- Pushed above the shell:
  - `/resources/<slug>/new` (create form)
  - `/resources/<slug>/<id>` (record view, or read-only form)
  - `/resources/<slug>/<id>/edit` (edit form)
- The browser hash stays list-level, as today.

**Mark names** (stable and documented)
- Navigation:
  - `nav.dashboard`
  - `nav.resources.<slug>`
  - `nav.pages.<id>`
- List:
  - `list.<slug>.create`
  - `list.<slug>.search`
  - `list.<slug>.filters`
  - `list.<slug>.tab.<key>`
  - `list.<slug>.header.<action>`
  - `list.<slug>.row.menu`
  - `list.<slug>.row.<action>`
- Form:
  - `form.<slug>.<field>`
  - `form.<slug>.save`
  - `form.<slug>.cancel`
- Record view: `view.<slug>.<action>`

**Mark rules**
- `safe: true` only on navigation, search, filters, tabs and cancel. Save, row actions, header actions and view actions are not safe.
- Password and obscured fields are marked `private: true`.

**Quality bar**
- `flutter analyze` stays at the 84-info baseline, all deprecations, with nothing new.
- `go vet ./...` and gofmt are clean.

## Review Focus

1. **Switching user or tenant:** a sign-out followed by another user's sign-in, or a tenant switch, must start a fresh chat. The next person must never see the previous thread. *(Task 4 test)*
2. **One person in two panels:** a ticket opened through one panel's `/help` must not be listed or opened through another panel's `/help`. Support identity carries `PanelID`. *(Task 2 test)*
3. **Support turned on, nothing to serve:** a panel with support on but no default support service mounts nothing, sends no `chat_url`, and doesn't panic. *(Task 2 test)*
4. **A walk asks for a screen the admin can't open:** an unknown or forbidden path, or a resource the user lost. `open` completes, changes nothing and doesn't throw. *(Task 5 test)*
5. **Planning without a panel context:** `CanOpen` with no panel context in `ctx` allows only the dashboard. It must never allow a resource or page. *(Task 3 test)*

---

### Task 1: Escalation target and the parent hook

**Files:**
- Create: `pkg/filament/support_help.go`
- Modify: `pkg/filament/panel.go`
  - `TenantAdminSupport` sets the target.
  - Add the escalation-target field.
- Test: `pkg/filament/support_help_test.go`

**Interfaces:**
- Produces:
  - `func (p *Panel) EscalateTo(panelID string) *Panel`
  - `func (p *Panel) GetEscalationTarget() string`
  - `func SupportParent(ctx context.Context, t *gosupport.Ticket) string`: the target panel of the ticket's own panel (`t.PanelID`), or `""` (so the service default applies).
  - `func registerSupportPanel(p *Panel)`: a package registry of support panels by ID, guarded by a mutex. A later registration of the same ID replaces the earlier one.
  - `func installSupportParent(svc *gosupport.Service)`: calls `svc.SetParent(SupportParent)`. Task 2 calls it from the mount.
- `TenantAdminSupport(id)` with a non-empty id sets the same target as `EscalateTo(id)`. `GetSupportSuperAdminPanelID` keeps working.

- [ ] **Step 1: Write the failing tests**
  - `TestEscalateToTarget`:
    - Register `shop` with `EscalateTo("owner")` and `owner` with `TenantAdminSupport("super")`.
    - `SupportParent(ctx, &Ticket{PanelID:"shop", TenantID:"t1"}) == "owner"`.
    - The same for `PanelID:"owner"` gives `"super"`.
    - An unknown panel, and a panel with no target, give `""`.
  - `TestEscalationReachesOwnerOfThatShop`:
    - Set up a support service with `installSupportParent` and default panel `"super"`.
    - Create a ticket as `{PanelID:"shop", TenantID:"t1"}` and call `EscalateToLive`.
    - The stored ticket has `TargetPanel=="owner"` and `TenantID=="t1"`.
    - A ticket from a panel with no target gets `TargetPanel=="super"`.
  - `TestAppParentHookWins`: after `installSupportParent(svc)`, the app calls `svc.SetParent(func(...) string { return "custom" })`. An escalation goes to `"custom"`.
- [ ] **Step 2: Run `go test ./pkg/filament -run 'Escalat|ParentHook'`**: FAIL (undefined).
- [ ] **Step 3: Implement the setting, registry, `SupportParent` and `installSupportParent` in `support_help.go`.**
- [ ] **Step 4: Run the same tests**: PASS. Then run `go test ./pkg/filament`: PASS.
- [ ] **Step 5: Commit** `feat(filament): panels name where their escalations go`

### Task 2: The `/help` chat mount

**Files:**
- Modify:
  - `pkg/filament/support_help.go`
  - `pkg/filament/api.go`: call the mount from `RegisterAPIRoutes`, and add `chat_url` to the schema's `support` map.
- Test: `pkg/filament/support_help_test.go`

**Interfaces:**
- Consumes (Task 1): `registerSupportPanel`, `installSupportParent`.
- Produces:
  - `func (p *Panel) helpIdentity(c *gcontext.Context) (*gosupport.Identity, error)`
    - Resolves the user with `p.AuthorizeAccess(c)`. With no user it returns an error, which the mount treats as not signed in.
    - Returns:
      - `UserKey`: `u.GetAuthIdentifier()`
      - `UserName`: `GetName() string` if the user has it, else the identifier
      - `UserEmail`: `GetEmail() string` if the user has it, else `""`
      - `TenantID`: `ctx.Tenant()`
      - `PanelID`: `p.ID()`
    - Stores the panel `*Context` in the request's `context.Context` under an unexported key. Task 3's `CanOpen` reads it from there.
  - `func panelContextFrom(ctx context.Context) (*Context, bool)`
  - `func (p *Panel) mountHelp(r *router.Router)`
    - Runs when `p.IsSupportEnabled()` and `gosupport.GetDefaultService() != nil`.
    - Calls `registerSupportPanel(p)` and `installSupportParent(svc)` once per service.
    - Calls `support.Mount(r, p.path+"/api/help", svc, support.Options{User: p.helpIdentity, SkipBroadcast: !first})`. `first` is true only for the first mount per `*Service`, from a package map under a mutex.
    - The `Staff` option stays nil.

- [ ] **Step 1: Write the failing tests** (use the panel test helpers the existing `client_api_*_test.go` files use, with a bearer `TokenValidator`)
  - `TestHelpChatBearerOnly`:
    - `POST /admin/api/help/tickets` with `Authorization: Bearer <token>` and a first message gives 2xx. The stored ticket has the user's key, tenant and `PanelID "admin"`.
    - The same request with only the session cookie gives 401.
  - `TestHelpChatPanelsKeptApart`: a ticket opened via `/shop/api/help` is absent from `GET /admin/api/help/tickets` for the same user key. `GET /admin/api/help/tickets/<id>` gives 404.
  - `TestHelpChatNoServiceNoMount`: support on but no default service. `/admin/api/help/config` gives 404, the schema `support` has no `chat_url`, and nothing panics.
  - `TestHelpChatSchemaURL`: support on and a service set gives schema `support.chat_url == "/admin/api/help"`.
  - `TestHelpBroadcastOnce`: the broadcast-once helper returns true for the first panel on a service and false for the second.
- [ ] **Step 2: Run `go test ./pkg/filament -run Help`**: FAIL.
- [ ] **Step 3: Implement the mount, identity and schema key.**
- [ ] **Step 4: Run `go test ./pkg/filament`**: PASS.
- [ ] **Step 5: Commit** `feat(filament): mount the help chat under each support panel`

### Task 3: Walkthrough screens, `CanOpen` and the guide mount

**Files:**
- Modify:
  - `pkg/filament/support_help.go`
  - `pkg/filament/api.go`: add `guide_url`.
- Test: `pkg/filament/support_guide_test.go`

**Interfaces:**
- Consumes (Task 2): `panelContextFrom`, `helpIdentity`, `mountHelp`.
- Produces:
  - `func (p *Panel) SupportGuide(g *guide.Guide) *Panel`. `mountHelp` also calls `guide.Mount(r, p.path+"/api/help/guide", g, guide.Options{User: p.helpIdentity})` when a guide is set.
  - `func GuideScreens(panels ...*Panel) []guide.Screen`. Keys, paths and `Panel` follow Global Constraints. Screens:
    - one dashboard screen per panel
    - per resource that has a navigation item: a list screen, plus a `/new` screen when the resource has a form
    - per page: a page screen
    - `Title` is the navigation label, or the page title.
    - `About` is one sentence built from the labels, e.g. "The Tickets list." or "The form that creates a Ticket."
  - `func GuideCanOpen(ctx context.Context, v guide.Viewer, s guide.Screen) bool`
    - Takes the panel `*Context` from `panelContextFrom(ctx)`.
    - With no context: true only for a dashboard screen whose `Panel` equals the viewer's panel.
    - With a context: false when `s.Panel` isn't that context's panel. Otherwise:
      - list: `res.NavigationItem(ctx) != nil && gateAllows(ctx, res)`
      - `/new`: the same, plus the check the schema uses to list `create` among the resource's actions
      - page: the visibility check the schema or Flutter client uses for pages
      - dashboard: true

- [ ] **Step 1: Write the failing tests**
  - `TestGuideScreens`:
    - Panel `admin` at `/admin` with resource `tickets` (has a form) and page `reports`; panel `shop` at `/shop` with resource `orders`.
    - `GuideScreens(admin, shop)` holds exactly:
      - `{Key:"admin.dashboard", Path:"/admin/", Panel:"admin"}`
      - `admin.resources.tickets` at `/admin/resources/tickets`
      - `admin.resources.tickets.new` at `/admin/resources/tickets/new`
      - `admin.pages.reports` at `/admin/pages/reports`
      - `shop.dashboard` at `/shop/`
      - `shop.resources.orders` at `/shop/resources/orders`, plus its `/new` if it has a form
    - Every path is unique.
  - `TestGuideCanOpen`:
    - With a panel context for a user who may see tickets: tickets list gives true.
    - A resource hidden by a feature gate gives false.
    - A resource whose `NavigationItem(ctx)` is nil gives false.
    - `/new` on a resource without create gives false.
    - A `shop` screen with an `admin` context gives false.
    - With no context: `admin.dashboard` for viewer panel `admin` gives true; `admin.resources.tickets` gives false.
  - `TestHelpGuideMount`:
    - With `SupportGuide(g)`, the schema gives `support.guide_url == "/admin/api/help/guide"`, and `GET /admin/api/help/guide/walk` with a bearer token is not 404.
    - Without a guide: no `guide_url`, and the route gives 404.
- [ ] **Step 2: Run `go test ./pkg/filament -run Guide`**: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `go test ./...` and `go vet ./...`**: PASS.
- [ ] **Step 5: Commit** `feat(filament): walkthrough screens and the help guide mount`

### Task 4: Flutter: the package, the help button and the chat window

**Files:**
- Modify:
  - `flutter/gofilament_admin/pubspec.yaml`: the git dependency from Global Constraints; keep `audioplayers` compatible.
  - `lib/src/controller.dart`: parse `support.chat_url` and `support.guide_url`.
  - `lib/src/shell.dart`: host the button.
- Create: `lib/src/help/help_chat.dart`
- Test: `test/help_chat_test.dart`

**Interfaces:**
- Produces:
  - `AdminController.helpChatUrl` and `AdminController.helpGuideUrl` (`Uri?`). Both are resolved against the server base the API client uses. Null when absent.
  - `class HelpController extends ChangeNotifier`:
    - `HelpController({required AdminController admin, http.Client? httpClient})`
    - `SupportClient? get client`
    - `SupportChatController? get chat`
    - `bool get open`
    - `void show()`
    - `void hide()`
    - `bool get collapsedForWalk`
    - `void collapseForWalk()` hides the chat and remembers that it was open.
    - `void restoreAfterWalk()` reopens it only if it was open.
  - The client and chat controller:
    - They are built when `helpChatUrl` is set and the admin is signed in.
    - Headers come from the API client's `authHeaders`, so tenant and delegation headers travel too.
    - The language is the admin's locale when `supportLanguages` holds it, else `'en'`.
    - They are disposed and rebuilt when the signed-in user or the tenant changes. They are disposed on sign-out.
  - `class HelpButton extends StatelessWidget`: a FAB-style button, bottom-right, in the shell. When open it shows:
    - wide (not phone `AdminFormFactor`): an anchored panel of about 380×560 with minimise and close
    - phone: a full-height modal sheet
    - Both contain `SupportChat(client:…, controller: help.chat)`.

- [ ] **Step 1: Write the failing widget tests.** Use a `MockClient` from `package:http/testing.dart` that answers the chat's `/config` and `/tickets`.
  - `noHelpButtonWithoutChatUrl`: a schema without `support.chat_url` shows no `HelpButton`.
  - `helpOpensWindowOnWide`: at 1280×800, tap the button. A `SupportChat` shows inside a box no larger than 400×600, and the shell stays visible.
  - `helpOpensSheetOnPhone`: at 375×812, tapping opens a sheet that fills the height.
  - `reopenKeepsController`: open, close, open. `help.chat` is the same instance.
  - `freshChatAfterUserOrTenantChange`: sign out and sign in as another user. `help.chat` is a new instance and the old one is disposed. The same holds after a tenant switch. *(Review Focus 1)*
  - `collapseAndRestore`: open, `collapseForWalk()` gives `open == false`, `restoreAfterWalk()` gives `open == true`. When the chat was closed before the walk it stays closed.
- [ ] **Step 2: Run `flutter test test/help_chat_test.dart`**: FAIL.
- [ ] **Step 3: Run `flutter pub get`, then implement.**
- [ ] **Step 4: Run `flutter test`, then `flutter analyze` (84), then `flutter build web --release`, then `flutter build linux --release`.** All pass. No Android SDK is installed here, so note in the report that the Android build is unchecked.
- [ ] **Step 5: Commit** `feat(flutter): help button and chat window`

### Task 5: Flutter: the guide navigator bridge and the overlay

**Files:**
- Create: `lib/src/help/guide_bridge.dart`
- Modify:
  - `lib/src/shell.dart`: expose `ValueListenable<String> location` (the published list-level location), and hand `openLocation` to the bridge.
  - `lib/src/resource_form.dart`: `showResourceForm` passes `RouteSettings(name: …)` to `showDialog`. Its location is `/resources/<slug>/new`, `/resources/<slug>/<id>`, or `/resources/<slug>/<id>/edit` when it is an editable form with an id. A relation or action form gets no name.
  - `lib/src/resource_list.dart`: `_openView` names its `MaterialPageRoute` `/resources/<slug>/<id>`.
  - `lib/src/app.dart`: when `helpGuideUrl` is set, `MaterialApp.builder` wraps the child in `SupportGuide(client: GuideClient(baseUrl: helpGuideUrl, headers: …), chat: help.chat, navigator: bridge, openChat: help.show, closeChat: help.collapseForWalk, chatOpen: help.open …)`. The bridge is also in `navigatorObservers`. All instances are created once in state, not in `builder`.
- Test: `test/guide_bridge_test.dart`

**Interfaces:**
- Consumes:
  - Task 4: `HelpController`, `AdminController.helpGuideUrl`
  - PR #111: `admin.openLocation`, which pops to the first route and maps the path, and returns false for an unknown path
- Produces: `class AdminGuideNavigator extends NavigatorObserver implements GuideNavigator`
  - `path`: the panel path, plus the name of the topmost *named* route if there is one, else the shell's `location`. Unnamed popups keep the page's path.
  - `changes`: notifies after the frame on shell moves and on route push, pop, replace and remove.
  - `open(String path)`: strips the panel path segment-aware (the same rule as `_withoutPanelPath`), calls `openLocation`, and completes in every case.
  - The panel path comes from the same source `_withoutPanelPath` uses.

- [ ] **Step 1: Write the failing tests** (panel path `/admin`)
  - `reportsShellLocation`: on the tickets list, `path == '/admin/resources/tickets'`. On the dashboard, `path == '/admin/'`.
  - `reportsCreateForm`: tap create. `path == '/admin/resources/tickets/new'`, and `changes` fired. Close the form and the path is back to the list.
  - `reportsRecordView`: open record 12's view, then `path == '/admin/resources/tickets/12'`.
  - `dialogKeepsPath`: a confirm dialog from a row action leaves `path` unchanged.
  - `openNavigates`: `open('/admin/pages/reports')` shows the page, and `path == '/admin/pages/reports'`.
  - `openUnknownChangesNothing`: `open('/admin/resources/nope')` and `open('/other/resources/tickets')` complete, leave `path` unchanged and throw nothing. *(Review Focus 4)*
  - `overlayWiredWhenGuideUrl`: with `guide_url` in the schema a `SupportGuide` is in the tree; without it there is none.
- [ ] **Step 2: Run `flutter test test/guide_bridge_test.dart`**: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `flutter test` and `flutter analyze` (84)**: PASS.
- [ ] **Step 5: Commit** `feat(flutter): walkthroughs follow the admin's screens`

### Task 6: Flutter: mark the admin's controls

**Files:**
- Modify:
  - `lib/src/shell.dart`: rail, drawer and bottom-nav items.
  - `lib/src/resource_list.dart`: create, search, filters, tabs, header actions, row menu.
  - `lib/src/row_actions.dart`: each row action.
  - `lib/src/resource_form.dart` and `lib/src/form_editors.dart`: fields, save and cancel.
  - `lib/src/record_view.dart`: view actions.
- Test: `test/guide_marks_test.dart`

**Interfaces:**
- Consumes: `GuideTarget`, `GuideMarks` and `GuideMarksScope` from `package:golaravel/golaravel.dart`.
- Produces: the mark names and rules in Global Constraints.
  - Text-like fields use `GuideTarget.text`, with kind `text`, `number`, `date` or `textarea`.
  - Selects and radios use `.choice`.
  - Toggles and checkboxes use `.checkbox`.
  - Buttons use `.button`. Navigation items use `.link`, with the path from Global Constraints.
  - Editors that fit none of these use `.custom`.
  - With no `GuideMarks` above it, a `GuideTarget` must render its child unchanged, so tests and apps without the overlay work as before. If the package's widget doesn't do this, wrap it in a helper `guideMark(...)` that skips the target.

- [ ] **Step 1: Write the failing tests.** Wrap the app in `GuideMarksScope`, then query the registered marks.
  - `navMarks`: `nav.dashboard`, `nav.resources.tickets` and `nav.pages.reports` are registered on wide and phone layouts. On phone, check them with the drawer open.
  - `listMarks`: `list.tickets.create`, `list.tickets.search`, `list.tickets.row.menu` and `list.tickets.row.resolve` are registered.
  - `formMarks`:
    - Open the create form.
    - `form.tickets.subject` is a text mark, `form.tickets.priority` is a choice, and `form.tickets.save` is a button that is not safe.
    - A password field's mark is private.
  - `viewMarks`: in RecordView, `view.tickets.resolve` is registered.
  - `noScopeNoChange`: with no `GuideMarksScope`, the existing golden-free widget tests still find the same widgets. Run the full suite in step 4.
- [ ] **Step 2: Run `flutter test test/guide_marks_test.dart`**: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run `flutter test` and `flutter analyze` (84)**: PASS.
- [ ] **Step 5: Commit** `feat(flutter): mark the admin's controls for walkthroughs`

### Task 7: Example, docs and changelog

**Files:**
- Modify:
  - `examples/desk/main.go`: add a second panel `shop` at `/shop` with `EnableSupport()`, `EscalateTo(panelID)`, a bearer `TokenValidator`, and user `cara@desk.test`. Its token is `tok-cara`, in the same users map style.
    - Build the guide with `Screens: filament.GuideScreens(p, shop)` and `CanOpen: filament.GuideCanOpen`.
    - Call `p.SupportGuide(g)` and `shop.SupportGuide(g)`.
    - Keep `svc.SetGuide(g)` and `OnEvent: d.GuideEvent`.
  - `DOCUMENTATION.md`:
    - A new section, "Help chat and walkthroughs in the Flutter admin". It covers:
      - setup
      - the `/help` mounts and that they are bearer-only
      - `EscalateTo` and `TenantAdminSupport`
      - `SupportParent`, and that an app's own `SetParent` called after the panels are registered wins and can fall back to `filament.SupportParent`
      - `GuideScreens` and `GuideCanOpen`
      - the schema keys
      - the full mark-name list
      - the microphone permission entries for Android, iOS and macOS (the generated client scaffold creates no native folders, so they are documented, not generated)
      - the Android build not being checked in this slice
    - Mark the `<panel>/api/support/*` routes deprecated.
    - Update the desk section's 5c pointer at line ~2274.
  - `CHANGELOG.md`: Unreleased entries.
  - `docs/superpowers/notes/2026-12-15-slice-5c-handoff.md`: one line saying it is done, pointing at the spec.
- Test: `examples/desk` builds; `go test ./...`.

- [ ] **Step 1: Run `go build ./examples/desk`**: it passes today. After the edits, it must still build.
- [ ] **Step 2: Make the edits.**
- [ ] **Step 3: Run `go build ./...`, `go vet ./...` and `go test ./...`**: PASS.
- [ ] **Step 4: Commit** `docs: help chat and walkthroughs in the Flutter admin`
