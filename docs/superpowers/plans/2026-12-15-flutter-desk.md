# Agent Desk on Flutter Panels (slice 5b) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Flutter admin users get the agent desk the web has. To get there, the client API sends infolists as data, and the Flutter admin gains a record view page, resource tabs, list polling, action notices, an audio player and in-app links.

**Architecture:** Infolist entries describe themselves through an optional `infolists.APIEntry` interface. The Find answer carries `infolist` and `row`, the schema carries `has_infolist` and `badge`, and list answers carry `badge` plus `row_meta[id].display` / `.audio`. A new audio endpoint serves recordings on demand through the resource's own Find. The Flutter client draws all of it generically, with no desk-specific screens.

**Tech Stack:** Go (GoFilament `pkg/infolists`, `pkg/tables`, `pkg/filament`, `pkg/desk`), Flutter (`flutter/gofilament_admin`, new dependency `audioplayers`), GoLaravel v1.43.0 (unchanged).

**Spec:** `docs/superpowers/specs/2026-12-15-flutter-desk-design.md`

## Global Constraints

- Builds on GoFilament v1.88.0 and GoLaravel v1.43.0. Changes nothing in GoLaravel, `support.Store`, desk assignment rules or web rendering.
- The API infolist sends no HTML: entries send data and the client draws it.
- No desk-specific Flutter screens or widgets. Everything is generic per entry `type` or column type.
- Every action and fetch goes through the API with the user's own rights. A record the user may not open answers not found (404), the same as an unknown ID, on the audio endpoint too.
- The audio endpoint serves only `audio/*` (anything else as `application/octet-stream`), with `X-Content-Type-Options: nosniff` and `Content-Security-Policy: sandbox`.
- The Flutter player downloads nothing until play is pressed.
- Background list refetches send the header `X-Filament-Poll: 1`.
- Conflict messages arrive as HTTP 409 `{"message"}` and show as a notice, not an error. Run messages arrive as HTTP 200 `{"success": true, "message"}` and show as an info notice.
- Timeline items are newest first. An empty timeline shows "Nothing yet".
- Go tests: `go test ./...` from the repo root with `PATH=$HOME/sdk/go/bin:$PATH`. Flutter tests: `flutter test` in `flutter/gofilament_admin`.
- Commit messages follow the repo style (`feat(scope): …`, `fix(scope): …`) and end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **A stale poll overwrites a newer tab or search.** If the user switches tab while a poll is in flight, the old answer must be dropped. Pinned by `poll answer after a tab switch is dropped` (Task 9).
2. **A poll fires while an action dialog or form is open.** Rows must not rebuild under the dialog, and that round is skipped. Pinned by `poll skips while a dialog is open` (Task 9).
3. **The record disappears or access is lost between list and view** (taken by someone else, moved pool). The view shows "This record is no longer available", returns to the list, and the list refreshes. Pinned by `view of a 404 record returns to the list` (Task 7).
4. **A recording can't be fetched or played** (network error, webm on Safari, 404 after reassignment). The player shows "Can't play this recording here", offers Download when it has a URL, and never throws. Pinned by `player shows a message when the fetch fails` (Task 7).
5. **A resource has an infolist but every entry is hidden for this record.** The view still shows the title and actions, plus a "No details" line, and is not blank. Pinned by `view with no visible entries shows No details` (Task 7).

---

### Task 1: Infolist entries describe themselves (`pkg/infolists`)

**Files:**
- Create: `pkg/infolists/api.go`
- Modify: `pkg/infolists/infolist.go`, `entries.go`, `advanced_entries.go`, `audio_entry.go`, `timeline_entry.go`
- Test: `tests/infolists_api_test.go`

**Interfaces:**
- Produces:
  ```go
  // APIContext is what an entry needs to describe itself to API clients.
  type APIContext struct {
      Ctx context.Context
      // AudioURL is the audio endpoint for a top-level entry name and an
      // item index (-1 for none). Nil: audio entries send no url.
      AudioURL func(name string, index int) string
  }
  type APIEntry interface {
      Entry
      APIData(ac APIContext, record any) (map[string]any, bool) // false hides it
  }
  // AudioSourcer: entries that hold recordings, for the audio endpoint.
  type AudioSourcer interface {
      Entry
      AudioSource(ctx context.Context, record any, index int) (src, mime string)
  }
  func (i *Infolist) Entries() []Entry
  // APIEntries describes il's entries for record; non-APIEntry entries fall
  // back to {"name","type":"text","label","value": field by name, stringified},
  // left out when empty.
  func APIEntries(ac APIContext, il *Infolist, record any) []map[string]any
  // FindAudio returns the top-level entry named name that is an AudioSourcer.
  func FindAudio(il *Infolist, name string) (AudioSourcer, bool)
  ```
- Entry maps: every map has `name`, `type`, `label` (from `FormatLabel`). The type-specific fields are copied from the spec's table: `text` (`value` formatted like `Render`, with date-time and money applied; `weight`, `copyable`), `badge` (`value`, `color`), `icon` (`value`, `boolean`), `image` (`url`, `circular`), `repeatable` (`columns`, `items`: list of lists of maps), `section` (`heading`, `columns`, `entries`), `audio` (`url` from `ac.AudioURL(name, -1)`, `mime`), `timeline` (`items`: `[{at RFC3339, title, body, color}]`, newest first).
- Inside a `repeatable`, child entries get an `APIContext` whose `AudioURL(_, -1)` returns `parent.AudioURL(repeatableName, itemIndex)`. `RepeatableEntryDef.AudioSource(ctx, record, i)` returns the first `AudioEntry` child's source for item `i`.

- [ ] **Step 1: Write the failing tests** in `tests/infolists_api_test.go`:
  - `TestAPIEntriesTypes`: one infolist holding a text entry (`DateTime()`), a badge with `Colors`, a boolean icon, an image, a section with `Columns(2)` holding a text entry, a timeline and an audio entry. Assert the type of each map and its key fields. The timeline's items are ordered newest first and `at` parses as RFC 3339. The audio map has `url == "/u/voice/-1"` from a stub `AudioURL`, has `mime`, and contains no `data:`.
  - `TestAPIEntriesHidden`: an audio entry with an empty source and a timeline with nil `Items` are left out. A text entry whose field is empty still sends `value: ""`.
  - `TestAPIEntriesRepeatableAudio`: a repeatable of two items, each with an audio child. The URLs are `/u/sources/0` and `/u/sources/1`, and `AudioSource(ctx, rec, 1)` returns item 1's source.
  - `TestAPIEntriesFallback`: a custom `Entry` that only implements `GetName` / `Render` gives `{"type":"text","value":<field>}`. With an empty field it is left out.
  - `TestFindAudio`: finds a top-level audio entry and a repeatable by name. A text entry name gives `false`.
- [ ] **Step 2: Run** `go test ./tests -run 'TestAPIEntries|TestFindAudio'`. Expected: FAIL (undefined `infolists.APIContext`).
- [ ] **Step 3: Implement** the interfaces in `pkg/infolists/api.go`, add `APIData` to each entry type, and add `AudioSource` to `AudioEntryDef` (index ignored) and `RepeatableEntryDef`. Reuse the value lookup, formatting and color resolution that `Render` uses, so the web and the API agree.
- [ ] **Step 4: Run** the same command. Expected: PASS. Then run `go test ./...`. Expected: all ok.
- [ ] **Step 5: Commit** `feat(infolists): entries describe themselves to API clients`.

### Task 2: Find answer, schema and list answer carry the new fields (`pkg/filament`)

**Files:**
- Modify: `pkg/filament/api.go` (Find handler around "GET /admin/api/resources/:slug/:id - Find", `resourceDTO`, the list handler near `ListPoll`), `pkg/filament/resource.go`
- Test: `tests/client_api_infolist_test.go`

**Interfaces:**
- Consumes: `infolists.APIEntries`, `infolists.APIContext` (Task 1).
- Produces:
  ```go
  func (r *BaseResource[T]) HasInfolist() bool
  // RecordInfolist builds the infolist for record and describes it.
  func (r *BaseResource[T]) RecordInfolist(ctx *Context, record any, audioURL func(name string, index int) string) []map[string]any
  func (r *BaseResource[T]) NavigationBadgeFor(ctx *Context) string
  ```
  - Find answer gains `"infolist"` (only when `HasInfolist()`) and `"row"`. `row` is `RowMeta(ctx, []T{record})[id]`, or `{"update":false,"delete":false,"actions":[]}` when that is empty.
  - `audioURL(name, i)` is `<apiPrefix>/resources/<slug>/<id>/audio/<name>`, plus `?index=<i>` when `i >= 0`.
  - `resourceDTO` gains `HasInfolist bool \`json:"has_infolist,omitempty"\`` and `Badge string \`json:"badge,omitempty"\``.
  - The list answer gains `"badge"` when `NavigationBadgeFor` is non-empty.
  - The spec's `badge_color` is left out: `NavigationBadge` has no color today (`func(ctx *Context) string`).

- [ ] **Step 1: Write the failing tests** in `tests/client_api_infolist_test.go`, using the client API test setup from `tests/client_api_test.go`:
  - `TestFindSendsInfolist`: a resource with an infolist (text and audio). The Find JSON has `infolist[0].type == "text"`, and the audio entry's `url` ends with `/resources/<slug>/1/audio/voice`.
  - `TestFindSendsRow`: a resource with a runnable row action visible only when `status == "open"`. For an open record, `row.actions` contains it and `row.update` is true. For a closed record, it is absent.
  - `TestFindWithoutInfolist`: the answer has no `infolist` key.
  - `TestSchemaHasInfolistAndBadge`: `has_infolist: true` for the resource with an infolist and absent for the other one. `badge == "3"` from `NavigationBadge`.
  - `TestListSendsBadge`: `GET /api/resources/<slug>` has `"badge": "3"`.
- [ ] **Step 2: Run** `go test ./tests -run 'TestFindSends|TestFindWithout|TestSchemaHasInfolist|TestListSendsBadge'`. Expected: FAIL.
- [ ] **Step 3: Implement** the three methods and the answer fields. Call them through small interfaces in `api.go`, the same way as `RowMeta` and `ListPoll`. Build the infolist with `infolistBuilder` the same way the web view does (`resource.go`, the view handler).
- [ ] **Step 4: Run** the step 2 command and then `go test ./...`. Expected: PASS and all ok.
- [ ] **Step 5: Commit** `feat(filament): client API sends a record's infolist, row actions and nav badge`.

### Task 3: Row meta carries computed labels and audio (`pkg/tables`, `pkg/filament`)

**Files:**
- Modify: `pkg/tables/table.go`, `pkg/tables/audio_column.go`, `pkg/filament/actions_api.go` (`RowMeta`)
- Test: `tests/client_api_rowmeta_test.go`

**Interfaces:**
- Produces:
  ```go
  // DisplayValues: for columns with Value/ValueUsing, the cell's text as the
  // web shows it, when it differs from the record's field by that name.
  func (t *Table[T]) DisplayValues(ctx context.Context, record T) map[string]string
  // AudioColumns: column name -> (src, mime) for audio columns with a source.
  func (t *Table[T]) AudioColumns(record T) map[string][2]string
  ```
  - `RowMeta` adds `"display": DisplayValues(...)` when it is non-empty, and `"audio": {column: {"url": <audio endpoint for column>, "mime"}}` (no `src`) when `AudioColumns` is non-empty.

- [ ] **Step 1: Write the failing tests:**
  - `TestRowMetaDisplay`: one column has `Value(func(r) any { return "Waiting since 10:00" })` and another is a plain field. Only the computed column appears in `row_meta[id].display`.
  - `TestRowMetaAudio`: an `AudioColumn` with a `data:audio/webm;base64,…` source gives `row_meta[id].audio.voice.url` ending `/audio/voice` and `mime == "audio/webm"`. The answer body contains no `base64`.
- [ ] **Step 2: Run** `go test ./tests -run TestRowMeta`. Expected: FAIL.
- [ ] **Step 3: Implement** `DisplayValues` (use the cell-text logic the web table uses for these columns, `EvalContextValue` first) and `AudioColumns`, then the `RowMeta` fields.
- [ ] **Step 4: Run** the step 2 command and then `go test ./...`. Expected: PASS and all ok.
- [ ] **Step 5: Commit** `feat(filament): row meta carries computed labels and audio links`.

### Task 4: Audio endpoint (`pkg/filament`)

**Files:**
- Create: `pkg/filament/api_audio.go`
- Modify: `pkg/filament/api.go` (register the route next to Find), `pkg/filament/resource.go`
- Test: `tests/client_api_audio_test.go`

**Interfaces:**
- Consumes: `infolists.FindAudio` (Task 1), `Table.AudioColumns` (Task 3).
- Produces: `GET <apiPrefix>/resources/:slug/:id/audio/:name[?index=i]`, and
  ```go
  // AudioFor loads id with the user's own Find (rights included) and returns
  // the source of the infolist entry or audio column called name.
  func (r *BaseResource[T]) AudioFor(ctx *Context, id, name string, index int) (src, mime string, err error)
  ```
  Each case answers as follows:
  - An unknown record, a record the user may not open, an unknown name or an empty src: 404.
  - A `data:` src: decode it and send the bytes with the response headers listed in Global Constraints.
  - An `http(s)` src: 302 to it.
  - Any other src: 404.

- [ ] **Step 1: Write the failing tests:**
  - `TestAudioServesDataURI`: 200, the body equals the decoded bytes, `Content-Type: audio/webm`, and both security headers are set.
  - `TestAudioRedirectsURL`: 302 with `Location` set to the URL.
  - `TestAudioIndex`: a repeatable entry with `?index=1` serves item 1's bytes.
  - `TestAudioNotFound`: an unknown id, an unknown name, an empty source, and a record hidden by `canView` / `onFind` refusing all give 404.
  - `TestAudioNeverServesHTML`: a `data:text/html;base64,…` source is served as `application/octet-stream`.
  - `TestAudioColumn`: the name of an audio column (not an infolist entry) also serves.
- [ ] **Step 2: Run** `go test ./tests -run TestAudio`. Expected: FAIL.
- [ ] **Step 3: Implement** `AudioFor` and the handler.
- [ ] **Step 4: Run** the step 2 command and then `go test ./...`. Expected: PASS and all ok.
- [ ] **Step 5: Commit** `feat(filament): audio endpoint serves recordings on demand`.

### Task 5: Desk entries as data (`pkg/desk`)

**Files:**
- Modify: `pkg/desk/conversation.go` (`renderedEntry`, `renderAssignedTo`, `renderHistory`), `pkg/desk/approvals.go` (`renderSources`, `recordingSource`)
- Test: `tests/desk_api_test.go`

**Interfaces:**
- Consumes: `infolists.APIEntry`, `infolists.AudioSourcer`, `infolists.APIContext` (Task 1).
- Produces: `renderedEntry` gains these fields:
  ```go
  api   func(ac infolists.APIContext, record any) (map[string]any, bool)
  audio func(ctx context.Context, record any, index int) (src, mime string) // nil: not an AudioSourcer
  ```
  It implements `APIData` (nil `api` hides the entry) and `AudioSource` (nil `audio` gives `"", ""`).
  - "desk_assigned_to" sends `{"type":"assignee","agent":<name>}`, or `{"type":"assignee","waiting":true}`.
  - "desk_assignment_history" sends a `timeline` with the same items and colors the HTML shows, newest first.
  - "sources" sends `{"type":"sources","label":"Requesters","items":[{"words","audio_url","audio_mime"}]}`. `audio_url` is `ac.AudioURL("sources", i)`, and only when the source `HasRecording`. It is decided from `HasRecording`, without opening the recording. `audio` returns `recordingSource` for item `i`.

- [ ] **Step 1: Write the failing tests**, reusing the fixtures in `tests/desk_conversation_test.go` and `tests/desk_approvals_test.go`:
  - `TestDeskTicketInfolistAPI`: an assigned ticket's Find has `assignee.agent == "ana"`. An unassigned live ticket has `waiting: true`. History has `type == "timeline"` with items newest first.
  - `TestDeskSourcesAPI`: the Approvals Find has a `sources` item with `words`, plus an `audio_url` ending `/audio/sources?index=0` for a source with a recording and none for one without. `GET` on that URL returns the recording's bytes.
  - `TestDeskAudioOtherStageNotFound`: a user at another stage gets 404 from the audio URL.
- [ ] **Step 2: Run** `go test ./tests -run 'TestDesk.*API|TestDeskAudio'`. Expected: FAIL.
- [ ] **Step 3: Implement** the fields and wire `api` / `audio` into the three entries.
- [ ] **Step 4: Run** the step 2 command and then `go test ./...`. Expected: PASS and all ok.
- [ ] **Step 5: Commit** `feat(desk): desk view entries reach API clients as data`.

### Task 6: Flutter API layer

**Files:**
- Modify: `flutter/gofilament_admin/lib/src/api.dart`, `flutter/gofilament_admin/test/fake_panel.dart`
- Test: `flutter/gofilament_admin/test/record_api_test.dart`

**Interfaces:**
- Produces (Dart):
  ```dart
  class RecordAnswer {
    final Map<String, dynamic> data;
    final List<Map<String, dynamic>> infolist; // [] when absent
    final Map<String, dynamic> row;           // update, delete, actions, links
    final List<Map<String, dynamic>> relations;
  }
  Future<RecordAnswer> record(String slug, String id);          // GET /resources/$slug/$id
  Future<Uint8List> fetchAudio(String url);                     // authenticated GET, throws ApiException
  // list(...) gains {bool background = false}: sends X-Filament-Poll: 1
  // ListPage gains: String poll (''), String badge ('')
  ```
- `FakePanel` serves `infolist`, `row`, `poll`, `badge`, `tabs`, `has_infolist`, `row_meta.display` and the audio route for one `tickets` resource. It records request headers so later tests can assert on them.

- [ ] **Step 1: Write the failing tests:** `record parses infolist and row`, `list background sends poll header`, `list reads poll and badge`, `fetchAudio returns bytes and throws on 404`.
- [ ] **Step 2: Run** `flutter test test/record_api_test.dart`. Expected: FAIL.
- [ ] **Step 3: Implement** in `api.dart`, plus the fake panel's additions.
- [ ] **Step 4: Run** the step 2 command and then `flutter test`. Expected: PASS and all pass.
- [ ] **Step 5: Commit** `feat(flutter): client reads record infolists, poll, badge and audio`.

### Task 7: Flutter record view and audio player

**Files:**
- Create: `flutter/gofilament_admin/lib/src/record_view.dart`, `flutter/gofilament_admin/lib/src/infolist_entries.dart`, `flutter/gofilament_admin/lib/src/audio_player.dart`
- Modify: `flutter/gofilament_admin/pubspec.yaml` (add `audioplayers: ^6.1.0`), `lib/gofilament_admin.dart` (export)
- Test: `flutter/gofilament_admin/test/record_view_test.dart`

**Interfaces:**
- Consumes: `Api.record`, `Api.fetchAudio`, `Api.runAction` (Task 6). For the row action form dialog, use the list's existing one: extract it from `resource_list.dart` into a shared function if it is private.
- Produces:
  ```dart
  class RecordView extends StatefulWidget {
    const RecordView({required this.admin, required this.slug, required this.id, this.onEdit, super.key});
  }
  Widget infolistEntry(BuildContext context, Map<String, dynamic> entry, Api api); // by type
  class AudioPlayerTile extends StatefulWidget {
    const AudioPlayerTile({required this.url, this.mime = '', this.label = '', required this.api, super.key});
  }
  // test seam: typedef AudioBackend; AudioPlayerTile.backend (default: audioplayers BytesSource)
  ```
- Each entry type draws like this:
  - text, badge, icon, image, section and repeatable: cards in a grid using `columns`;
  - `audio`: `AudioPlayerTile`;
  - `timeline`: a vertical list, newest first, with "Nothing yet" when there are no items;
  - `assignee`: "Assigned to: {agent}", or "Waiting";
  - `sources`: each item's words quoted, with a player when it has `audio_url`;
  - unknown types: their `value` as text.
- The app bar shows Edit when `row.update` (calls `onEdit`), the `row.actions` (same form and run path as the list), and Delete when `row.delete`. After an action, the view reloads. A 409 answer shows its message as a notice and reloads. A 404 shows "This record is no longer available" and pops.
- Relations render below the entries the same way the form page renders them today.

- [ ] **Step 1: Write the failing tests:** `view draws each entry type`, `timeline shows Nothing yet when empty`, `unknown type shows its value`, `view with no visible entries shows No details`, `row action runs and the view reloads`, `409 shows a notice and reloads`, `view of a 404 record returns to the list`, `player fetches nothing until play` (assert no request to the audio URL before tapping play), `player shows a message when the fetch fails`.
- [ ] **Step 2: Run** `flutter test test/record_view_test.dart`. Expected: FAIL.
- [ ] **Step 3: Implement** the three files, and run `flutter pub get`.
- [ ] **Step 4: Run** the step 2 command and then `flutter test` and `flutter analyze`. Expected: PASS, all pass, and no issues.
- [ ] **Step 5: Commit** `feat(flutter): record view page with infolist entries and audio player`.

### Task 8: Flutter list tabs

**Files:**
- Modify: `flutter/gofilament_admin/lib/src/resource_list.dart`
- Test: `flutter/gofilament_admin/test/list_tabs_test.dart`

**Interfaces:**
- Reads the resource's `tabs` (`[{key, label, query, badge}]`) from the schema. The query is a map of filter name to value and is sent as `filter_<name>=<value>`. Check `ResourceTab`'s JSON in `pkg/filament/resource.go` for the exact field names.
- The active tab is stored in the list's saved state, next to the other filters.

- [ ] **Step 1: Write the failing tests:** `first tab query is sent on the first fetch` (assert the first recorded list request has the first tab's `filter_` parameters), `tapping a tab resets to page 1 and keeps search`, `tab badges show`, `no tab bar without tabs`.
- [ ] **Step 2: Run** `flutter test test/list_tabs_test.dart`. Expected: FAIL.
- [ ] **Step 3: Implement** a tab bar above the list, applying the active tab's query in `_load`.
- [ ] **Step 4: Run** the step 2 command and then `flutter test`. Expected: PASS and all pass.
- [ ] **Step 5: Commit** `feat(flutter): resource tabs on lists`.

### Task 9: Flutter list polling, notices, labels and audio cells

**Files:**
- Modify: `flutter/gofilament_admin/lib/src/resource_list.dart`, `flutter/gofilament_admin/lib/src/cells.dart`
- Test: `flutter/gofilament_admin/test/list_poll_test.dart`

**Interfaces:**
- Consumes: `ListPage.poll`, `ListPage.badge`, `list(background: true)` (Task 6), `AudioPlayerTile` (Task 7).
- Produces: `ResourceListPage` gains `ValueChanged<String>? onBadge`, called with each list answer's `badge` (Task 10 wires it).
- Polling uses a `Timer.periodic` from `poll` (`"15s"`, `"1m"`; an unparseable value means no polling). It refetches the current state with `background: true`. A round is skipped while rows are selected, a dialog, sheet or route is above the list, or the app is not resumed. Each fetch carries a generation number, and an answer older than the latest user-started load is dropped.
- A row action answering 409 shows the message as a notice and reloads. A 200 `message` shows as an info notice.
- Cells read `rowMeta[id]['display'][column]` first. An `audio` column type draws `AudioPlayerTile` from `rowMeta[id]['audio'][column]`.

- [ ] **Step 1: Write the failing tests** (use `fake_async`):
  - `poll refetches with the header` (after 15 s, a second list request carries `X-Filament-Poll: 1`);
  - `poll skips while rows are selected`;
  - `poll skips while a dialog is open`;
  - `poll answer after a tab switch is dropped`;
  - `no poll without poll`;
  - `409 on an action shows a notice and reloads`;
  - `run message shows as info`;
  - `display label replaces the raw cell`;
  - `onBadge receives the list badge`.
- [ ] **Step 2: Run** `flutter test test/list_poll_test.dart`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the step 2 command and then `flutter test`. Expected: PASS and all pass.
- [ ] **Step 5: Commit** `feat(flutter): list polling, action notices and computed labels`.

### Task 10: Flutter shell: badges, view routing, in-app links

**Files:**
- Modify: `flutter/gofilament_admin/lib/src/shell.dart`, `flutter/gofilament_admin/lib/src/resource_list.dart`
- Test: `flutter/gofilament_admin/test/shell_desk_test.dart`

**Interfaces:**
- Consumes: `RecordView` (Task 7), `onBadge` (Task 9), `has_infolist` and `badge` on schema resources.
- Navigation items show each resource's `badge`. `onBadge` updates the badge for that slug.
- Opening a record (a row tap, `_pendingRecord`, or `openUrl` with `<slug>/<id>`) goes to `RecordView` when the resource has `has_infolist` and the row allows view. Otherwise it opens as today (the form, or the read-only form). `<slug>/<id>/edit` always opens the form, and `RecordView`'s Edit opens the form.
- The edit form's toolbar gains a View button when the resource has `has_infolist`, which opens `RecordView`.
- A row link action whose URL starts with `schema['path']` goes to the shell's `openUrl` (through a new `ResourceListPage.onOpenUrl` callback) instead of `openLink`. Other URLs still use `openLink`.

- [ ] **Step 1: Write the failing tests:** `nav shows schema badge`, `list badge updates the nav badge`, `row tap opens RecordView when has_infolist`, `row tap opens the form without infolist`, `panel link opens the record in-app` (`/admin/tickets/1` opens the `tickets` record view), `external link uses openLink`, `edit form has View when has_infolist`.
- [ ] **Step 2: Run** `flutter test test/shell_desk_test.dart`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the step 2 command and then `flutter test` and `flutter analyze`. Expected: PASS, all pass, and no issues.
- [ ] **Step 5: Commit** `feat(flutter): nav badges, record view routing and in-app panel links`.

### Task 11: Docs, changelog, hand-offs, end-to-end check

**Files:**
- Modify: `DOCUMENTATION.md`, `CHANGELOG.md`, `docs/superpowers/notes/2026-12-14-slice-5b-handoff.md`
- Create: `docs/superpowers/notes/2026-12-15-slice-5c-handoff.md`

- [ ] **Step 1: Docs.** In `DOCUMENTATION.md`:
  - add "Infolists in the client API" (the entry map table from the spec, the audio endpoint, `has_infolist`, `row`, `badge`, `row_meta.display` / `.audio`);
  - add the Flutter view page, tabs, polling and notices to the Flutter client section;
  - remove "web panels only" from "Agent desk".
- [ ] **Step 2: Changelog.** Under `## [Unreleased]`, add one entry per feature in the existing style. Under Changed, note that the Flutter row tap now opens the view page for resources with an infolist.
- [ ] **Step 3: Hand-offs.** Mark the 5b note done and point it at this plan. Write the 5c note: reuse GoLaravel v1.43.0's `clients/flutter` chat (`lib/src/support/`) and guide overlay (`lib/src/guide/`); the Flutter admin has no route paths, so a `GuideNavigator` must map paths to shell state (start from `Shell.openUrl` and `_publishLocation`); dependencies `record`, `drift`, `flutter_secure_storage` (`audioplayers` already added).
- [ ] **Step 4: End to end.** Run `go run ./examples/desk` with the Flutter admin (web build) pointed at it, then:
  - On My work, wait 15 s and confirm one background request carries the poll header.
  - Take a waiting conversation and open it: the record view shows Assigned to and history.
  - Hand it over; on a second take, the race shows a notice.
  - On Approvals, play a recording; nothing downloads before play.
  - On Team, run reassign_all with a partial move: the message shows.

  Take a screenshot as proof. If a step fails, fix it in the task that owns it before going on.
- [ ] **Step 5: Run** `go test ./...`, `flutter test` and `flutter analyze`. Expected: all pass with no issues.
- [ ] **Step 6: Commit** `docs(desk): Flutter desk, infolists in the client API, 5c hand-off`.
