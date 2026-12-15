# Slice 5b hand-off: the agent desk on Flutter panels

> **Done.** Slice 5b is built: see `docs/superpowers/specs/2026-12-15-flutter-desk-design.md` and `docs/superpowers/plans/2026-12-15-flutter-desk.md`. The chat and walkthrough part of section 1 moved to slice 5c (`2026-12-15-slice-5c-handoff.md`). The rest of this note is kept as the record of what 5b had to close.

Slice 5 built the agent desk (`pkg/desk`) for **web panels only**. This note
lists what slice 5b has to build so Flutter panels get the same desk. Spec:
`docs/superpowers/specs/2026-12-14-agent-desk-design.md` ("Handed to 5b").
User guide: "Agent desk" in `DOCUMENTATION.md`. Running example:
`go run ./examples/desk`.

Every desk screen is an ordinary GoFilament resource. The client API already
serves each one: lists, finds, action forms and action runs, with the same
rights checks as the web. 5b is mostly Flutter work on top of that API, plus
the gaps listed under "Gaps in the API".

## 1. The original 5b scope

- GoFilament's Flutter admin reuses **GoLaravel's Flutter chat screen**
  (`clients/flutter/lib/src/support/`: `chat.dart`, `chat_list.dart`,
  `chat_thread.dart`, `chat_voice.dart`, with `controller.dart` and
  `client.dart`). It replaces a separate GoFilament chat.
- It also reuses GoLaravel's **walkthrough overlay**
  (`clients/flutter/lib/src/guide/`: `overlay.dart`, `runner.dart`,
  `navigator.dart`, `target.dart`, `support_guide.dart`), so the AI's walks
  run in the Flutter admin.
- Read these at the GoLaravel tag the branch builds against (v1.43.0).

## 2. The desk screens

The slugs are the same as on the web. Each screen shows only to its users
(the resource's `CanViewAny`): it is left out of `/api/schema` navigation
for everyone else, and its endpoints answer as forbidden or not found.

| Screen | Slug | Tabs (`filter_tab=`) | Row actions | Header actions | Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| My work | `desk-work` | `mine` (default), `waiting` | `take` (confirm), `hand_over` (holder), `reassign` (lead of the work's pool) (form: colleague, note), `open` (URL) | `status` (form: available, languages, cap) | Polls `15s`. Navigation badge = the user's open work. A row's `Link` is a **web path** (`/admin/support-tickets/{id}`, `/admin/desk-approvals/{id}`, `/admin/desk-developer/{id}`): map it to the Flutter route of that resource and record. |
| Conversation additions | `support-tickets` (extended) | none | `hand_over`, `reassign` (form: colleague, note) | none | View entries "Assigned to", "Assignment history" and "Walks" (only when the desk has a `Guide`). See "Gaps in the API". |
| Approvals / Quotes | `desk-approvals` | `waiting` (default), `decided`, `price` (only when the queue prices features) | `approve`, `reject` (reason), `merge` (into), `quote` (amount or free), `pass_on` (price), `pay`, `decline` | none | Each action is visible only in states that allow it. The view has a history timeline and each requester's words and recording ("sources"). |
| Developer | `desk-developer` | `with_developer` (default), `accepted`, `quoted`, `done`, `rejected`, `failed` (Failed sends) | `accept`, `quote` (pricing on: amount, free), `done`, `reject` (reason), `reopen`, `retry` (Failed sends rows only) | none | Hidden when the queue has a tracker. Failed sends rows carry `Job`, and `Item` / `View` when the developer may open the item. |
| Team | `desk-team` | none | `edit_status` (form), `reassign_all` (form: colleague, note) | none | Leads only. `reassign_all` may answer with a run message (ActionNotice). |
| Boundaries | `desk-boundaries` | none | none | none | One record: the user's level. Edit through the resource's update (`PUT`): allowed, refused, notes. |
| Refusals | `desk-refusals` | none | none | none | Read-only list, newest first. The total is "read so far + one page" because the queue gives no count. |

The tab keys of Developer are `requests.State` values. Check
`pkg/desk/developer.go` (`developerTabs`, `tabFailed`) before hard-coding
them.

## 3. Flutter versions of the GoFilament features made in slice 5

Each feature has its own section in `DOCUMENTATION.md`.

- **Audio column** (`tables.AudioColumn`): the table meta gives the column
  type `"audio"`. The cell value is a URL or a `data:` URI, plus a MIME
  type. Play on demand; download nothing until play.
- **Audio entry** (`infolists.AudioEntry`): the same player on the view
  page. See "Gaps in the API": the API sends no infolist schema yet.
- **Timeline entry** (`infolists.TimelineEntry`): items with `At`, `Title`,
  `Body` and `Color` (`success`, `danger`, `warning`, `info`, `primary`,
  `gray`, or `#hex`), shown newest first. With no items, show "Nothing yet".
  The same infolist gap applies.
- **Table polling** (`Table.Poll`): read `"poll"` (for example `"15s"`)
  from the list answer (`GET /api/resources/{slug}`) or the table meta.
  Refetch the current list (same tab, search, sort, filters, page) on that
  interval. Skip a round while the screen is hidden or rows are selected.
  Send `X-Filament-Poll: 1` on these background fetches, so the server can
  tell them from a user's own load. The web relies on this header so a poll
  never uses up a one-time notice.
- **Action conflict notice** (`filament.ActionConflict`): an action that
  lost a race answers **HTTP 409** with `{"message": ..., "error": ...}`.
  Show `message` as a notice, not an error, and refresh the list. Messages
  in use: "Someone else already took this.", "Someone else already changed
  this.", "Someone else already decided this."
- **ActionNotice** (`filament.ActionNotice`): an action that ran and has a
  message for this run answers **HTTP 200** with
  `{"success": true, "message": ...}`. That message replaces the action's
  static success message. Show it as an info notice. Example: "Moved 3 of 4;
  1 couldn't move."
- **Resource tabs**: already in the API schema (`tabs`, each with `key`,
  `label`, `query`, badge). Selecting a tab sends its `query` as
  `filter_<key>=<value>`. **Known gap:** the Flutter client does not apply
  the first tab's `query` until a tab is tapped. The first load is therefore
  unfiltered, and on My work that means the default tab shows nothing
  useful. Apply the active (first) tab's query on first load.
- **ExtendTable / ExtendInfolist, Table.AppendActions, Infolist.Append**:
  server-side only. Appended row actions reach the API like any other row
  action. Appended infolist entries share the infolist gap.

## 4. Gaps in the API (5b must close these)

- **No infolist in the API.** `GET /api/resources/{slug}/{id}` returns
  `data` (the record as JSON), `relations`, and optionally `version` and
  `files`. It sends no infolist schema. Audio entries, timeline entries and
  appended entries reach only the web. 5b needs an infolist serialisation
  (entry name, type, label, and the value or items per record), or a
  per-resource answer for these screens.
- **HTML-only rendered entries.** The desk draws some entries itself as
  HTML: `renderedEntry` in `pkg/desk/conversation.go` ("Assigned to",
  "Assignment history") and the "sources" entry of Approvals
  (`pkg/desk/approvals.go`: each requester's words plus recording players).
  They implement only `GetName` / `Render(record) string` and have **no
  non-web serialisation**. 5b must give them structured data:
  - "Assigned to": agent name, or "Waiting";
  - "Assignment history": timeline items;
  - sources: original words and a recording URL plus MIME type.
- **Row JSON is the Go struct.** Desk rows serialise their exported fields:
  - `WorkRow`: `Assignment`, `Title`, `Subtitle`, `Link`;
  - `ApprovalRow`: `Item`, `View`, `Assignment`, `Job`;
  - `TeamRow`: `Agent`, `Pools`, `Open`;
  - `BoundariesRow`: `Level`, `Allowed`, `Refused`, `Notes`;
  - Refusals: `requests.Refusal`.

  Column values computed by `Value(...)` (labels such as "Waiting since /
  assigned at") are web-only too, unless the client computes them or the
  list answer gains them.

## 5. API endpoints the desk resources already serve

Paths are under the panel's API prefix (`/admin/api` for a panel at
`/admin`). They need a bearer token, and every answer is cut to the signed-in
user. A record the user may not open answers not found, like an unknown ID.

| Endpoint | Method | Desk use |
| :--- | :--- | :--- |
| `/api/schema` | `GET` | Navigation (the "Desk" group, badges) and each resource's table meta, tabs and actions |
| `/api/resources/{slug}` | `GET` | List (`page`, `per_page`, `search`, `filter_tab=...`). Answer: `data`, `total`, `poll` |
| `/api/resources/{slug}/{id}` | `GET` | One record (`data`, `relations`) |
| `/api/resources/desk-boundaries/{id}` | `PUT` | Save the boundaries (`allowed`, `refused`, `notes`) |
| `/api/resources/{slug}/{id}/actions/{action}/form` | `GET` | Row action form (fields, defaults) |
| `/api/resources/{slug}/{id}/actions/{action}` | `POST` | Run a row action: `200 {"success", "message"}`, `409 {"message"}` on conflict, `422` on validation |
| `/api/resources/{slug}/actions/{action}/form` | `GET` | Header action form (My work `status`) |
| `/api/resources/{slug}/actions/{action}` | `POST` | Run a header action |
| `/api/resources/{slug}/export` | `GET` | CSV export (standard; not used by the desk) |

Row actions by slug:

- `desk-work`: `take`, `hand_over`, `reassign`.
- `support-tickets`: `hand_over`, `reassign`, plus the support resource's
  own actions.
- `desk-team`: `edit_status`, `reassign_all`.
- `desk-approvals`: `approve`, `reject`, `merge`, `quote`, `pass_on`, `pay`,
  `decline`.
- `desk-developer`: `accept`, `quote`, `done`, `reject`, `reopen`, `retry`.

Header action: `desk-work` `status`.

The support chat endpoints (`/api/support/*`, see "Support REST API
Endpoints" in `DOCUMENTATION.md`) stay as they are. The reused GoLaravel
chat screen talks to GoLaravel's own support routes.

## 6. Things that stay as they are

- Assignment never grants rights. Queue actions run with the user's own
  `Approver`; the Flutter side must not add shortcuts around the API.
- `desk.Attach` registers the screens on any panel. Nothing in the desk is
  web-specific apart from the HTML-rendered entries above.
