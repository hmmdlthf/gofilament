# gofilament_admin

Schema-driven Flutter admin client for GoFilament panels running the Flutter engine
(`panel.Engine(filament.EngineFlutter)`). Everything on screen comes from the panel API:
brand and colours, navigation, lists, forms, permissions and dashboard widgets. There is no
per-resource Dart code.

```dart
import 'package:flutter/material.dart';
import 'package:gofilament_admin/gofilament_admin.dart';

void main() => runApp(const GoFilamentAdmin());
```

Scaffold an app that uses it with `flutterclient.GenerateAdminApp`.

## What it renders

| Area | Source in the panel API |
|---|---|
| Login screen brand and colours | `GET /api/boot` (public) |
| Navigation, groups, permissions | `GET /api/schema` (`resources`, `navigation`, `resource_meta`) |
| Lists: search, sort, filters, paging, typed cells, inline toggles, row and bulk delete | `GET /api/resources/{slug}` + column / filter metadata |
| Forms: sections, grids, text, number, select (local, searchable, server-searched), toggle, date, textarea, checkbox list | `GET /api/resources/{slug}/form`, `.../form/options` |
| Relation managers under a record: list, add, edit, delete | `GET /api/resources/{slug}/{id}/relations` and `.../relations/{rel}/form` |
| Export to CSV and Excel, built in the client | list pages, capped by `export.max_rows` |
| Dashboard | `GET /api/widgets` (stats) |
| Browser-style tabs, with split view (`Panel.BrowserTabs()`) | `GET /api/schema` (`browser_tabs`) |
| Record pages beside the menu (`Panel.PagesInLayout()`) | `GET /api/schema` (`pages_in_layout`) |

One web build serves every panel and every host: the panel path is read from the page URL.
Column names may be dotted paths (`edges.category.name`) to show fields of eager-loaded related records.

Deep links: `#/resources/<slug>`, `#/resources/<slug>/<id>`, `#/resources/<slug>/new`, `#/pages/<id>`.

## Demo account button

A demo or showcase app can offer a one-click "fill in the demo account" button on the sign-in
screen. It is off unless you pass it, the package itself contains no credentials, and by default
the button only appears in debug builds:

```dart
GoFilamentAdmin(
  demoLogin: const DemoLogin(email: 'demo@example.com', password: 'demo-password'),
  // debugOnly: false only for a public demo whose account is meant to be shared.
)
```

## Adding application pages

```dart
GoFilamentAdmin(
  pages: [
    AdminPage(
      id: 'pos',
      label: 'Point of Sale',
      icon: Icons.point_of_sale,
      fullscreen: true, // takes the whole window: no sidebar, no top bar
      builder: (context, admin) => PosScreen(api: admin.api),
    ),
  ],
)
```

`admin.api.get(...)` / `admin.api.send(...)` call custom endpoints of the panel with the signed-in session.

## Generated, typed code

`flutterclient.GenerateFromPanel` (Go) writes `lib/generated/*.g.dart` into an
app: `panelSchema` for `GoFilamentAdmin(initialSchema: ...)`, model classes, a
typed `PanelClient` and `panelPages(...)` for the panel's `filament.FlutterPage`s
(`AdminPage.serverControlled`: shown only when the live schema lists the page).
See the main README, "Typed Dart from the panel".

## Forms, lists and dashboard

- Repeaters (add, remove, reorder items; per-item validation; min / max items),
  key-value fields, tabs and wizard steps (hidden steps keep their values and
  still validate).
- File and image fields upload as soon as a file is chosen
  (`POST /api/resources/<slug>/uploads?field=<name>`), and the form keeps the
  value the server returns. Swap the picker with `adminPickFiles`.
- Soft-deleted rows show Restore and Delete for good when the server allows it.
- A column picker for toggleable columns, remembered per resource.
- Resizable columns: drag the handle at the right of a header; double-tap it
  for automatic width. Widths are remembered per resource.
- Refined filters (`tables.RefinedFilter` or a column's `RefinedFilter()`) open
  a checkbox list with the server's counts and send the values comma-separated
  (`filter_<column>=a,b`).
- Filters in the column headings (`Panel.ColumnFilters` or
  `Table.ColumnFilters`): each heading opens its sorting and its values with
  counts, a range, or a text search. Phones list the columns behind one
  button. The advanced search is then shown only while it has rules.
- Advanced search, when the resource sets `AdvancedSearch(cols...)`: a rule
  builder (field, operator, value; match all or any) sent as the
  `advanced_search` JSON that `tables.GetAdvancedSearch` reads.
- Chart widgets (line, bar, pie, doughnut) with their period filters.
- Global search from the top bar, opening the chosen record or page.
- Exports save through the browser on web and a save dialog elsewhere.

## Not covered yet

File fields in relation and action forms, bulk restore / force delete,
radar and polar-area charts (drawn as doughnuts), notifications.

## Development

```bash
flutter analyze
flutter test
```

Tests run against an in-memory panel (`test/fake_panel.dart`), no server needed.
