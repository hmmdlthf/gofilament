# Agent desk on Flutter panels (slice 5b)

Date: 2026-12-15. Follows slice 5 (`2026-12-14-agent-desk-design.md`) and its
hand-off note (`docs/superpowers/notes/2026-12-14-slice-5b-handoff.md`).
Builds on GoFilament v1.88.0 and GoLaravel v1.43.0.

## Why

Slice 5 gave web panels an agent desk: My work, Team, Approvals, Developer,
Boundaries, Refusals, and assignment entries on the support ticket screen.
Agents who work from the Flutter admin (phone or desktop) still have to switch
to the web to take and finish desk work. Slice 5b gives them the same desk in
the Flutter admin.

## What recon found (and why the hand-off is not the whole job)

1. **The API sends no infolist.** `GET /api/resources/{slug}/{id}`
   (`pkg/filament/api.go`, "Find") answers `data`, `relations`, `version`,
   `files`. Infolist entries (`pkg/infolists`: text, badge, icon, image,
   repeatable, section, audio, timeline) only implement
   `GetName()` / `Render(record) string` (HTML).
2. **The Flutter admin has no record view page.** "View" opens the edit form
   read-only (`_openForm(readOnly: true)` in
   `flutter/gofilament_admin/lib/src/resource_list.dart`). Serialising the
   infolist is not enough: Flutter needs a view screen.
3. **The Flutter list has no resource tabs at all.** The schema sends `tabs`
   and `tabs_enabled` (`resourceDTO` in `api.go`), but no Dart code reads them.
   The hand-off's "first tab not applied until tapped" understates it: 5b
   builds the tab bar.
4. **The Flutter admin has no route paths.** Its shell switches screens by
   state; there are no named routes. My work's `open` links are web paths
   (`/admin/support-tickets/{id}`), sent in `row_meta[id].links`.
5. **No polling, no run-message notice.** The Flutter list never refetches on
   a timer. `Api.runAction` returns `message` already, and `ApiException`
   has `isConflict` (409), but the list does not treat 409 as a notice.
6. **Desk entries drawn as HTML.** `renderedEntry` in
   `pkg/desk/conversation.go` ("Assigned to", "Assignment history") and the
   "sources" entry of `pkg/desk/approvals.go` have no data form.
7. **Computed column values are web-only.** Desk columns whose text comes
   from `Value(...)` (for example "Waiting since / assigned at") reach the
   client only as the raw Go struct.

## Goals

- A Flutter agent can do everything the web desk offers: see My work (Mine /
  Waiting) refresh itself, take, hand over, reassign, set their status; leads
  use Team; approvers use Approvals (including listening to recordings and the
  history timeline); developers use Developer; everyone sees Boundaries and
  Refusals as allowed.
- The support ticket screen on Flutter shows Assigned to, Assignment history
  and Walks.
- **Every** resource with an infolist gets a real view page on Flutter, not
  only desk resources (approach A).
- Races and run messages show as notices, as on the web.

## Non-goals

- **The support chat and walkthroughs in the Flutter admin** (reusing
  GoLaravel's `clients/flutter` chat and guide overlay). Moved to **slice
  5c**: it adds heavy dependencies (`audioplayers`, `record`, `drift`,
  `flutter_secure_storage`) and needs route paths for the `GuideNavigator`,
  and the desk is useful without it.
- No change to GoLaravel, `support.Store`, or desk assignment rules.
- No change to how the web panel renders anything.

## Anti-goals

- The Flutter client must not grow rights shortcuts: every action still goes
  through the API with the user's own checks (assignment never grants rights).
- No desk-specific Flutter screens. The desk screens are ordinary resources;
  if Flutter needs a desk-specific widget, the API is missing something
  generic.
- No HTML in the API's infolist. Entries send data; the client draws it.

## Approaches considered

- **A. Every infolist entry describes itself to the API (chosen).** An
  optional interface on entries turns a record into data; the Find answer
  gains `infolist`; the desk's HTML entries implement the same interface;
  list rows gain computed column labels. One generic Flutter view screen draws
  entries by type. Gain: every resource gets a Flutter view page; new entry
  types follow one path; matches how lists and forms already reach Flutter
  (server describes, client draws). Cost: the most Go work (about ten entry
  types).
- **B. Desk-only answers.** Desk resources add their own JSON to the record
  answer; Flutter gets hand-built desk screens. Least server work, but other
  resources keep the read-only form, the Flutter code drifts from the web, and
  the next resource with a timeline repeats the work.
- **C. Show the web HTML in a web view.** Needs a web view dependency and a
  cookie or token bridge, feels foreign, and audio and links behave
  differently per platform. Dropped.

The user picked **A**.

## Design

### 1. Infolist in the API (Go)

**Interface** (in `pkg/infolists`):

```go
// APIEntry is an entry that can describe itself, for one record, to API
// clients. ok=false hides the entry for that record (as Render's "" does).
type APIEntry interface {
    Entry
    APIData(ctx context.Context, record any) (data map[string]any, ok bool)
}
```

Every entry map carries `name`, `type`, `label`, plus type-specific fields:

| Type | Go | Fields |
| :--- | :--- | :--- |
| `text` | `TextEntry` | `value` (string, already formatted: date-time and money applied as on the web), `weight`, `copyable` |
| `badge` | `BadgeEntry` | `value`, `color` (resolved from `Colors`) |
| `icon` | `IconEntry` | `value` (bool for `Boolean()`, else icon name), `boolean` |
| `image` | `ImageEntry` | `url` (signed like `RecordFiles` when on a private disk), `circular` |
| `repeatable` | `RepeatableEntry` | `columns`, `items`: list of lists of entry maps |
| `section` | `Section` | `heading`, `columns`, `entries`: list of entry maps |
| `audio` | `AudioEntry` | `url` (the audio endpoint below, never the bytes), `mime` |
| `timeline` | `TimelineEntry` | `items`: `[{at (RFC 3339), title, body, color}]`, newest first, as on the web |
| `assignee` | desk "Assigned to" | `agent` (name) or `waiting: true` |
| `sources` | desk Approvals sources | `items`: `[{words, audio_url, audio_mime}]` (`audio_url` is the audio endpoint with `?index=i`) |

"Assignment history" becomes a `timeline` (it already is one in all but
form). Values are JSON-safe; labels use the same `FormatLabel` and locale as
the web.

**Find answer**: when the resource has an infolist, `GET
/api/resources/{slug}/{id}` adds `"infolist": [ ...entry maps... ]`, built per
record and per user (the `ctx` carries the user, so desk entries cut to what
they may see). Entries that do not implement `APIEntry` (a builder's own
custom entry) fall back to `{"name", "type": "text", "label", "value": <the
record field by name, stringified>}`; if that is empty they are left out.

**Row meta on Find**: the Find answer also adds `"row": <RowMeta for this one
record>` (`update`, `delete`, `actions`, `links`), so the view screen shows
the same row actions the list would. Reuse `RowMeta` with a one-element slice.

**Schema**: each resource in `/api/schema` gains `"has_infolist": true` when
it defines one, so the client knows to open a view screen.

**Audio endpoint** (builder-check answer, my call): today every web player
gets its recording inlined as a base64 `data:` URI (`voiceSource` in
`pkg/support/resource.go`, `recordingSource` in `pkg/desk/approvals.go`), and
there is no route that serves intake recordings. Inlining that in the API would
make every view and polled list carry the audio. Instead:

- New `GET /api/resources/{slug}/{id}/audio/{name}` (optional `?index=i` for
  an entry with several recordings, like `sources`). It loads the record with
  the resource's own `InvokeFind` as the requesting user (so rights are the
  same as Find: a record they may not open is not found), finds the infolist
  audio entry, `sources` entry, or table audio column called `name`, and calls
  its existing `Source(record)`.
  - A `data:` URI is decoded and served as bytes.
  - An `http(s)` URL answers `302` to it.
  - It serves only `audio/*` MIME types (else `application/octet-stream`),
    with `X-Content-Type-Options: nosniff` and `Content-Security-Policy:
    sandbox`, as `/support/audio/:id` does.
- `Source` callbacks and the web players stay as they are.
- The Flutter player fetches the bytes with the client's authenticated HTTP
  client **only when play is pressed**, then plays them from memory. No
  signed URLs are needed, and bearer headers on media requests are avoided.

**Navigation badges** (builder-check answer, my call): the badge is only in
`/api/schema` `navigation[].items[].badge`, keyed by web `url`, and the
Flutter shell shows none today.

- `resourceDTO` gains `badge` (and `badge_color`) for the signed-in user, so
  the shell can show it by slug on load.
- The list answer gains `"badge"` next to `"poll"` (same value). The shell
  updates that resource's badge from each list fetch, polls included, so My
  work's badge refreshes every 15 s without refetching the schema.

**Computed column labels**: `RowMeta` adds `"display": {column: text}` for
each column whose cell text is computed (a `Value(...)` / format function) and
differs from the raw field. The Flutter cell uses `display[column]` when
present. (Columns that are plain fields send nothing extra.)

### 2. Desk entries as data (Go, `pkg/desk`)

- `renderedEntry` gains an `api func(ctx, record) (map[string]any, bool)`
  and implements `APIEntry`. "Assigned to" sends `assignee`; "Assignment
  history" sends `timeline`; Approvals' sources sends `sources` with each
  requester's words and recording URL plus MIME type.
- Recording URLs point at the audio endpoint (section 1). Access is checked
  there through the resource's Find as the requesting user.

### 3. Flutter: record view screen

- New `RecordView` screen (`lib/src/record_view.dart`). Opens when a row is
  tapped and the resource has `has_infolist` and the user may view (the
  `view` action), or from the edit form's toolbar. Otherwise behaviour is as
  today (edit form, or read-only form).
- Draws the `infolist` by `type`: text, badge, icon, image, repeatable and
  section as cards in a responsive grid (`columns`); `audio` as a player;
  `timeline` as a vertical list, newest first, "Nothing yet" when empty;
  `assignee` as "Assigned to: name" or "Waiting"; `sources` as quoted words
  each with a player. Unknown types show their `value` as text.
- App bar: Edit (when `row.update`), the row actions from `row.actions`
  (same form dialog and run path as the list), Delete (when `row.delete`).
  After an action, the record reloads.
- Relations stay as today, below the entries.

### 4. Flutter: audio player

- One `AudioPlayerTile` used by the `audio` entry, `sources` items and the
  table's `audio` column (`tables.AudioColumn`, cell type `"audio"`). Plays
  on demand and downloads nothing until play. Accepts a URL or a `data:` URI
  plus MIME type.
- Library: `audioplayers` (my call: it plays from bytes (`BytesSource`) on
  web, Android, iOS and desktop, and 5c's GoLaravel package already brings
  it). It must play `audio/webm` and `audio/ogg`, the formats voice
  recordings arrive in. Where a platform cannot (for example Safari with
  webm), show "Can't play this recording here" with a Download button.

### 5. Flutter: list changes

- **Tabs**: when the resource has `tabs`, show a tab bar above the list with
  each tab's label and badge. The first tab is active on first load and its
  `query` is sent as `filter_<key>=<value>` from the very first fetch.
  Switching tabs resets to page 1 and keeps search and sort. The active tab is
  kept in the saved list state like other filters.
- **Polling**: when the list answer or table meta has `poll` (e.g. `"15s"`),
  refetch the current list (same tab, search, sort, filters, page) on that
  interval with header `X-Filament-Poll: 1`. Skip a round while the screen is
  not visible (route not current, or app in background) or rows are
  selected. Cancel the timer on dispose.
- **Run messages**: an action's `200 {"message"}` shows as an info notice
  (already returned by `Api.runAction`; make sure the list shows it rather
  than a fixed "Done").
- **Conflicts**: an action that answers `409` shows its `message` as a notice
  (not an error dialog) and refreshes the list (or the view).
- **Computed labels**: cells read `row_meta[id].display[column]` when present.
- **Audio columns**: `RowMeta` adds `"audio": {column: {"url", "mime"}}`
  (the audio endpoint) for `tables.AudioColumn` columns with a source; the
  cell shows the same player. No list uses an audio column today, so this is
  small, but it keeps the column type complete.
- **Navigation badges**: show each resource's `badge` from the schema in the
  side navigation, and update it from the list answer's `badge` (see section 1).

### 6. Flutter: opening web-path links in the app

- A link in `row_meta[id].links` (My work's `open`) that starts with the
  panel's own path (`/admin/`) followed by a known resource slug and an id
  (`/admin/{slug}/{id}`, optionally `/view` or `/edit`) opens that resource's
  record in the app (view screen when `has_infolist`, else the form). Anything
  else opens externally as today.
- The panel path comes from the boot/schema answer the client already uses
  to build its API prefix.

### 7. Docs and examples

- `DOCUMENTATION.md`: "Infolists in the client API" (the entry map table),
  Flutter view page, tabs, polling, notices; the Agent desk section loses
  "web panels only".
- `CHANGELOG.md` entries under Unreleased.
- Update the 5b hand-off note to say it is done, and write a short 5c
  hand-off (chat and walkthroughs; the route-path work it needs).

## Testing

- Go: per-entry `APIData` tests; Find answer includes `infolist`, `row`, and
  is cut per user (desk entries for a user who may not see a pool); schema
  `has_infolist`; `RowMeta.display`; desk `assignee` / `timeline` /
  `sources` data; custom entry fallback; the audio endpoint serves bytes for a
  `data:` source, redirects for a URL, refuses another pool's record as not
  found, and never serves a non-audio MIME; schema and list `badge`;
  `RowMeta.audio`.
- Flutter (widget tests with `test/fake_panel.dart`): view screen draws each
  type and unknown types; row actions from the view; tabs apply the first
  tab's query on first fetch; poll refetches with the header and skips when
  rows are selected; 409 shows a notice and refreshes; run message shown;
  web-path link opens the record in-app; the player fetches nothing until
  play; the nav badge updates from a list poll.
- End to end: `go run ./examples/desk` with the Flutter admin pointed at it;
  walk My work → take → open → hand over, Approvals with a recording, Team
  reassign_all with a partial-move message.

## Left to the builder

- Exact Dart widget structure and file split beyond `record_view.dart`.
- Whether `has_infolist` lives on the resource DTO or the table meta (the
  resource DTO is preferred).
- Order of work, as long as the Go API lands before the Flutter pieces that
  read it.
