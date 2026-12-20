# Help chat and walkthroughs in the web panel

Date: 2026-12-20. Follows slice 5c (`2026-12-15-flutter-support-chat-design.md`), which named this as "a later slice".

## Intent

Slice 5c gave the Flutter admin GoLaravel's help chat and the assistant's walkthroughs. The web admin, which most admins use, has neither. This slice gives the web panel the same thing: a help button that opens the chat, escalation to a person, and walkthroughs that lead the user through the panel's own screens and stop before anything that saves, sends or deletes. A ticket is the same ticket whichever admin the user opens it from.

## Goals

- A floating help button on every signed-in web panel page of a support-enabled panel, opening GoLaravel's chat widget (`pkg/support` `widget.js` / `widget.css`) in the panel's language and direction.
- Walkthroughs on the web panel when the panel has `SupportGuide(g)`, using GoLaravel's `guide.js` / `guide.css`.
- One ticket per user, tenant and panel across web and Flutter.

## Non-goals

- No change to GoLaravel, `support.Store`, the guide's planner or desk assignment rules.
- No new screens for walkthroughs beyond what `GuideScreens` lists today (dashboard, resource lists, create forms, Flutter pages). Record view and edit screens stay out, as in 5c.
- The deprecated `<panel>/api/support/*` routes are untouched.

## Anti-goals

- The chat or a walk must never grant a right the user lacks in the panel. Same identity, same `accessRefusal`, same `GuideCanOpen`.
- A walk must never press a save, send or delete for the user without the guide's own "Press it" confirmation; web controls that commit must not be marked safe.
- No values from fields marked private (passwords, one-time codes) may reach the guide.

## Constraints found

- `<panel>/api/help` takes bearer tokens only and ignores cookies (`helpIdentity`, `pkg/filament/support_help.go`). `widget.js` and `guide.js` call with `credentials: "same-origin"` and the CSRF token from `<meta name="csrf-token">`, which the web pages do not render today.
- A support service has one guide, and the guide's screens are fixed when it is built. `GuideScreens` uses the Flutter admin's locations (`<base>/resources/<slug>`, `<base>/resources/<slug>/new`, `<base>/pages/<id>`); the web panel serves `<base>/<slug>`, `<base>/<slug>/create` and `<base>/<page slug>`.
- `guide.js` checks `location.pathname` against the screen's path and goes there with `location.assign`; a redirect lands on a different pathname and never matches.
- `guide.js` sees only elements with `data-guide="<key>"`. Buttons are commits unless `data-guide-safe`; links are safe unless `data-guide-commit`; `data-guide-private` hides a field.
- Only the first mount of a service broadcasts (`firstHelpMount` / `SkipBroadcast`).

## Approaches

1. **Web panel answers the Flutter-style locations (chosen).** Keep `GuideScreens` as is. The web panel also serves `<base>/resources/<slug>` and `<base>/resources/<slug>/new` (and `<base>/pages/<id>` for a Flutter page that has a web page) by rendering the same page as its own route, not by redirecting. One screen list serves both admins; Flutter's deep links and bridge are untouched.
2. **Switch the canonical locations to the web form** and teach the Flutter bridge and deep links the web form. Touches the shipped Flutter mapping and its tests, and a web page slug can collide with Flutter's `pages/` prefix.
3. **Separate screens per surface** with surface-specific keys. Not possible without GoLaravel changes: a ticket is shared across surfaces and does not know which one the user is on.

## The design

- **Mount.** For a support-enabled panel with a default service, mount the chat a second time at `<panel>/help` with session-cookie sign-in and the panel's CSRF check, beside `<panel>/api/help`. The web identity function resolves the user the way web pages do (`AuthorizeAccess` / the session) and returns the same `Identity` as `helpIdentity` (`UserKey` `<panelID>:<user>`, tenant, panel ID, name, email), and stores the panel context so `GuideCanOpen` works. No CORS headers on this mount. It passes `SkipBroadcast: true` unless it is the service's first mount. With `SupportGuide(g)`, mount the guide at `<panel>/help/guide` with the same identity.
- **Page.** Every signed-in web page of such a panel renders `<meta name="csrf-token">` with the panel's CSRF token, the widget stylesheet and script from the mount, and the widget root (`id="gl-support"`, `data-endpoint`, `data-lang`, `data-labels`, and `data-guide-endpoint` when the guide is mounted), using GoLaravel's `WidgetProps` / widget component where it fits. Sign-in, password reset and other signed-out pages get no widget.
- **Locations.** Add the web routes for `<base>/resources/<slug>` and `<base>/resources/<slug>/new` that run the same handlers as `<base>/<slug>` and `<base>/<slug>/create`, and `<base>/pages/<id>` for Flutter pages that also render on the web. Same authorization as the originals.
- **Marks.** Use the Flutter names from `flutter/gofilament_admin/lib/src/help/marks.dart`:
  - `nav.dashboard`, `nav.resources.<slug>`, `nav.pages.<id>` on sidebar links;
  - `list.<slug>.create`, `.search`, `.filters`, `.tab.<key>`, `.header.<action>`, `.row.menu`, `.row.<action>`;
  - `form.<slug>.<field>`, `form.<slug>.save`, `form.<slug>.cancel`;
  - `view.<slug>.<action>`.
  Navigation, search, filters, tabs and cancel are safe (`data-guide-safe` on buttons with `type="button"`); everything else that saves, sends or deletes stays a commit; password fields and one-time-code fields are `data-guide-private`.
- **Example and docs.** `examples/desk` shows the chat and walks on its web panels as well as Flutter. `DOCUMENTATION.md` gets a "Help chat and walkthroughs in the web panel" section; `CHANGELOG.md` an Unreleased entry.

## Left to the builder

- Exactly where in the renderers each mark goes (sidebar, tables, forms packages), and whether marks live in `pkg/forms` / `pkg/tables` or are added by the panel.
- How the web identity shares code with `helpIdentity`.
- Whether the widget root is rendered with GoLaravel's templ component or the panel's own markup, as long as the data attributes match `widget.js`.
- Tests: identity and CSRF on the new mount, ticket shared between `/help` and `/api/help` for one user, the alias routes' authorization, the marks present and safe/commit/private as above, no widget on signed-out pages or panels without support.
