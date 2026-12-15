# Slice 5c: help chat and walkthroughs in the Flutter admin

Status: draft for review. Hand-off: `docs/superpowers/notes/2026-12-15-slice-5c-handoff.md`.
Builds on slice 5b (`2026-12-15-flutter-desk-design.md`) and the follow-ups in PR #111.

## 1. Intent

Someone who gets stuck in a Flutter panel can ask for help without leaving the app. That person might be a shop's staff in a tenant panel, or a customer in a customer panel. The assistant answers first:

- **"Where is it / how do I…" questions:** the assistant runs a walkthrough. It opens the right screen and highlights the control to use, one step at a time.
- **Anything else:** the conversation goes one level up. A customer's question goes to the owner's panel, and an owner's question goes to the super admin panel. There, the agent desk (slice 5) assigns it automatically, and leads can reassign it.

The routing up the chain and the desk's assignment exist already. This slice gives Flutter panel users the chat and the walkthroughs.

## 2. Goals, non-goals, anti-goals

Goals
- A floating help button on every screen of a Flutter panel that has support turned on. It opens the chat: a window anchored to the corner on wide screens, and a full-height sheet on phones.
- The chat is GoLaravel's `SupportChat`. It brings the ticket list, the thread, voice notes, live updates and the six languages, including right-to-left Arabic.
- Walkthroughs run in the admin: the assistant's walks open admin screens by path, highlight admin controls, and fill fields in do-it mode. They stop at "Press it" before anything that saves, sends, pays or deletes.
- While a walk runs, the chat collapses to the button so it doesn't cover what the walk points at.
- Escalations go one level up, following the panel's existing support settings.

Non-goals
- The web panel's chat and walkthroughs. That is a later slice: GoLaravel already serves `widget.js` / `widget.css` from the chat mount and `guide.js` / `guide.css` from the guide mount, so that slice can load them.
- Removing the panel's older chat routes (`<panel>/api/support/tickets`, `/message`, `/voice-feature`, `/audio/:id`, `/escalate`, `/language`, `/knowledge`). This slice marks them deprecated in the docs and leaves them working.
- Any change to GoLaravel, `support.Store`, the desk's assignment rules or the agent-side screens.
- GoLaravel's offline sync and features modules, even though they ship in the same Dart package.

Anti-goals (a failure even if it works)
- A walkthrough that saves, sends, pays or deletes without the user pressing the button themselves.
- A bearer-token route that also accepts the session cookie, which reopens CSRF for browser users (GoLaravel `docs/guide.md`, "App clients").
- A chat or walk that lets a user see or open anything their panel rights don't already allow.
- The chat covering the control a walk is pointing at.

## 3. Approaches considered

- **A. Depend on GoLaravel's Flutter package and mount GoLaravel's chat and guide routes under each panel (chosen).** The admin uses `SupportChat`, `SupportGuide`, `GuideTarget` and the rest as shipped. The server mounts `support.Mount` and `guide.Mount` in each support-enabled panel's bearer API. We write the floating host, a navigator bridge and the control marks. Future GoLaravel fixes arrive with a version bump. Cost: apps built on the admin pull in GoLaravel's package and its plugins, and the panel's older chat routes go unused.
- **B. Copy the chat and overlay into the admin and point them at the panel's older routes.** No new dependency, but it means a fork of about 5,800 lines. The older routes lack live updates, the voice-note flow and walkthrough endpoints, so we would end up with two chat backends.
- A third idea, keeping the package but adapting it to the older routes, amounts to B's server work plus an adapter. Dropped.

The user picked A.

## 4. Decided

### 4.1 Server (pkg/filament)

- **Mounts.** A panel with support turned on (`EnableSupport`, `TenantAdminSupport`, `SuperAdminSupport` or `SupportScope`) mounts:
  - GoLaravel's chat: `support.Mount(r, <panel api>/help, svc, …)`.
  - GoLaravel's guide: `guide.Mount(r, <panel api>/help/guide, g, …)`.

  The prefix is `/help`, because `/support/tickets` and the other `/support/*` paths belong to the older routes and would collide.
- **Wiring.** The panel gets the service from the support default it already uses (`support.SetDefaultService`). The app builds one `*guide.Guide` for the service, as `examples/desk` does today, because the guide's screens, provider, store and `OnEvent` (the desk's `d.GuideEvent`) are fixed when it is built. pkg/filament supplies a helper that returns the guide screens of the given panels, which the app passes to `guide.Config.Screens`, and a panel option that takes the built guide (e.g. `Panel.SupportGuide(g)`) to mount it. Without a guide, only the chat is mounted and the schema says walkthroughs are off. One chat service mounted in several panels broadcasts once: every mount after the first uses `SkipBroadcast`. *(My call, after the builder check: a guide is built once, so panels can't add screens to it later.)*
- **Identity.** The `User` function accepts the panel's bearer token only, never a session cookie. It returns:
  - `UserKey`, `UserName`, `UserEmail`: the panel user.
  - `TenantID`: the active tenant.
  - `PanelID`: the panel.

  These must be the same values a web mount would return for the same person, so a later web slice shares tickets and walks.
- **Escalation target (decided: one setting for every panel).** A new panel setting names the panel its escalations go to (name left to the builder, e.g. `Panel.EscalateTo("owner")`):
  - A customer panel names the owner's panel, and the owner's panel names the super admin panel.
  - `TenantAdminSupport(superAdminPanelID)` keeps working and sets the same target.
  - A panel with no target escalates to the service's default panel, as today.

  The ticket keeps the `TenantID` of the shop it came from, so an owner's desk sees only that shop's customers. The super admin desk sees every tenant, as today. pkg/filament installs the chat service's escalation hook (`SetParent`), choosing the target from the ticket's `PanelID`. If the app sets its own hook, that hook wins and decides. Tests cover a customer's escalation reaching the owner desk of that shop only, an owner's escalation reaching the super admin desk, and a panel with no target.
- **Screens for walks.** The helper builds each panel's screens, so the assistant knows the admin's map:
  - the dashboard
  - each resource's list and its create form
  - custom pages
  - the desk's screens (they are resource lists)

  Record view and edit screens are not registered: the guide matches whole paths from a fixed list, so `/resources/<slug>/<id>` can't be one screen. A walk can still run on a record page as an unregistered page, as GoLaravel allows. *(My call.)*

  Each screen has `Panel` set to the panel's ID, a title and a short "about" taken from the resource's labels. `CanOpen` asks the panel's own rules for that user (the same checks the schema and Find use). A screen the user can't open is never offered.
- **Paths.** `Screen.Path` is the panel path followed by the admin's own location form, the one the shell maps for links and outside pushes:
  - `<panel path>/` for the dashboard
  - `<panel path>/resources/<slug>`
  - `<panel path>/resources/<slug>/new` (the spelling deep links already use)
  - `<panel path>/pages/<id>`

  The panel path keeps two panels' `/resources/orders` apart: the guide returns the first screen whose path matches. `open` strips it the same segment-aware way `openUrl` does. *(My call, after the builder check.)*
- **Schema.** The schema's `support` section gains:
  - `chat_url`: the chat mount's URL, or absent when the chat is off.
  - `guide_url`: the guide mount's URL, or absent when walkthroughs are off.
- **Rights.** The chat and the guide answer as the signed-in user, with the panel's checks. Desk assignment never grants rights.

### 4.2 Flutter admin (flutter/gofilament_admin)

- **Dependency.** Add GoLaravel's package as a git dependency: `hmmdlthf/golaravel`, path `clients/flutter`, ref `v1.43.0`. The chat and guide don't use drift or secure storage, so the web build needs no `sqlite3.wasm`. The build must be checked on web, Android and desktop.
- **Help button.** A floating button in the shell, on every screen, shown when the schema has `support.chat_url`.
  - Wide screens: it opens a chat window anchored bottom-right, about 380×560, which can be minimised and closed.
  - Phones: it opens a full-height sheet.
  - The chat keeps one `SupportChatController` per signed-in session, so reopening it keeps the thread.
  - The chat's language is the admin's locale when the chat supports it, else English.
- **Walkthroughs.**
  - **Overlay.** `SupportGuide` sits in `MaterialApp.builder` with the chat's controller, a `GuideClient` on `guide_url`, and a navigator bridge.
  - **Navigator bridge.** A small `GuideNavigator` over the shell:
    - `path` is the panel path plus the location of whatever is on top. The shell's screen gives `/`, `/resources/<slug>` or `/pages/<id>`. A route pushed above it reports its own location: the create form `/resources/<slug>/new`, a record view `/resources/<slug>/<id>`, and an edit form `/resources/<slug>/<id>/edit`. Those routes get a `RouteSettings` name so the bridge can read it, so a walk sees that it arrived at the create form. A dialog keeps the page's path. The browser hash stays as it is today (list level); only the bridge sees the deeper path. *(My call.)*
    - `changes` fires when the shell moves or a route opens or closes above it.
    - `open(path)` goes through the same mapping as panel links and outside pushes (`openUrl` and the pushed-location handling from PR #111).
  - **Chat during a walk.** When a walk starts, the chat window or sheet collapses to the button. When it ends, the chat reopens where it was.
- **Marked controls.** The admin's own controls get `GuideTarget` marks with stable names, so walks can point at them:
  - side navigation and drawer items (one per resource and page)
  - a list's create button, search field, filters button, tabs, header actions, and the row menu and each row action
  - every form field, by its field name, as `.text`, `.choice` or `.checkbox` to match its kind
  - the form's save and cancel buttons
  - the record view's actions

  Private and obscured fields are marked as such, so walks never read or write them. Mark names are listed in DOCUMENTATION.md so app authors and screen "about" texts can use them.
- **Native apps.** The generated client scaffold (`pkg/flutterclient`) adds the microphone permission entries for Android, iOS and macOS, as GoLaravel's `docs/flutter-multiplatform.md` describes.

### 4.3 Docs and example

- DOCUMENTATION.md:
  - a "Help chat and walkthroughs in the Flutter admin" section covering setup, the `/help` mounts, the schema keys, the mark names and escalation
  - the older chat routes marked deprecated
  - the desk docs' 5c pointer updated
- CHANGELOG Unreleased entries.
- `examples/desk` gains a customer-facing Flutter-ready panel or uses an existing one, so the chat, an escalation to the admin desk and a walk can be tried end to end. The builder picks the smallest change that shows all three.

## 5. Constraints

- Built on `fix/flutter-desk-followups` (PR #111), whose pushed-location mapping the navigator bridge reuses. Rebase onto main once #111 is merged. *(My call.)*

- GoLaravel v1.43.0, the version the server already builds against. No GoLaravel changes.
- Flutter 3.50, with web, Android and desktop builds. The admin's existing `audioplayers` stays at a version compatible with the package's.
- Bearer-only identity on the `/help` mounts (section 2, anti-goals).
- Paths for walks are the admin's location form (section 4.1). One path form for links, outside pushes and walks.

## 6. Left to the builder

- Exact Go API names: the panel option for the guide, and any helpers that build screens.
- How `CanOpen` reuses the panel's existing permission checks.
- The window's exact size, animation and minimised look, within the shell's style.
- Which example panel shows the flow.
- Mark name format, as long as it is stable and documented, for example `nav.<slug>`, `list.<slug>.create`, `form.<slug>.<field>`, `form.save`.
