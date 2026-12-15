# Slice 5c hand-off: support chat and walkthroughs in the Flutter admin

**Done.** Built as specified in [`2026-12-15-flutter-support-chat-design.md`](../specs/2026-12-15-flutter-support-chat-design.md); this note is the original hand-off.

Slice 5b ([`2026-12-15-flutter-desk-design.md`](../specs/2026-12-15-flutter-desk-design.md)) gave the Flutter admin the agent
desk, a record view page, tabs, polling, notices and an audio player. The
support chat and the walkthrough overlay were left out. 5c adds them.

## 1. What to reuse

Both come from GoLaravel v1.43.0 (`clients/flutter`), the version the branch
builds against. Read them at that tag.

- **Support chat**: `lib/src/support/` (`chat.dart`, `chat_list.dart`,
  `chat_thread.dart`, `chat_voice.dart`, with `controller.dart` and
  `client.dart`). It talks to GoLaravel's own `/api/support/*` routes, which
  stay as they are.
- **Guide overlay**: `lib/src/guide/` (`overlay.dart`, `runner.dart`,
  `navigator.dart`, `target.dart`, `support_guide.dart`), so the AI's
  walkthroughs run in the Flutter admin.

## 2. Route paths for the GuideNavigator

The Flutter admin has no route paths: its shell switches screens by state.
The guide's `GuideNavigator` goes to paths (`/admin/support-tickets/12`), so 5c
has to give it a `GuideNavigator` that maps a path to shell state.

- Start from `Shell.openUrl` (it already maps `/admin/{slug}/{id}` with an
  optional `/view` or `/edit` to a record, the way My work's `open` link
  does) and from `_publishLocation`, which says where the shell is now.
- Extend the mapping to the paths a walkthrough uses (resource lists, a
  record, the dashboard, pages), and report the current location back to the
  guide in the same form.
- `target.dart` finds widgets by key: the admin's own widgets need those keys
  where a walkthrough points at them.

## 3. Dependencies

`audioplayers` is already in `pubspec.yaml` (added by 5b for the recording
player). 5c adds `record` (voice messages), `drift` (the chat's local store)
and `flutter_secure_storage`. Check each builds for web and mobile.

## 4. Things that stay as they are

- Rights: the chat and the guide go through the same API and the user's own
  checks. The desk's assignment never grants rights.
- No change to GoLaravel, `support.Store` or desk assignment rules.
