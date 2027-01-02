# GoFilament 🚀 Complete Framework Architecture & Developer Reference

> **The Definitive Guide for Building High-Performance, Type-Safe Full-Stack Admin Panels, Portals, and Multiplatform Applications with GoLaravel & Ent ORM**
> *Current Framework Release: v1.25.0*

---

## Table of Contents

1. [Executive Overview & Philosophy](#1-executive-overview--philosophy)
2. [Dual-Engine Architecture](#2-dual-engine-architecture)
   - [Engine 1: Zero-Node Reactive SSR (Templ + HTMX)](#engine-1-zero-node-reactive-ssr-enginedefault)
   - [Engine 2: Flutter Multiplatform Engine](#engine-2-flutter-multiplatform-engine)
3. [Installation & Project Structure](#3-installation--project-structure)
4. [Panel Builder Architecture (`pkg/filament`)](#4-panel-builder-architecture-pkgfilament)
   - [Panel Initialization & Core Configuration](#panel-initialization--core-configuration)
   - [Dual-Engine Switching](#dual-engine-switching)
   - [Navigation, Groups, Badges & Collapsible Sidebars](#navigation-groups-badges--collapsible-sidebars)
   - [Mobile Navigation & Bottom Navigation Bar](#mobile-navigation--bottom-navigation-bar)
   - [Workflow Maps](#workflow-maps)
   - [App Versioning & Hot Update Detection](#app-versioning--hot-update-detection)
   - [Customizable Pre-Flutter Loading Screen](#customizable-pre-flutter-loading-screen)
   - [Global Search Configuration](#global-search-configuration)
   - [Multi-Tenancy & Privacy Scoping](#multi-tenancy--privacy-scoping)
   - [Authentication & Session Security](#authentication--session-security)
   - [Internationalization (i18n) & RTL Layout](#internationalization-i18n--rtl-layout)
5. [Resource System (`Resource[T]` & `BaseResource[T]`)](#5-resource-system-resourcet--baseresourcet)
   - [Resource Declaration & Model Binding](#resource-declaration--model-binding)
   - [Lifecycle Handlers (`OnList`, `OnFind`, `OnCreate`, `OnUpdate`, `OnDelete`)](#lifecycle-handlers)
   - [Inline Cell Editing & Row Reordering](#inline-cell-editing--row-reordering)
   - [Soft Deletes & Trash Recovery Bin](#soft-deletes--trash-recovery-bin)
   - [Authorization Policies & Gates](#authorization-policies--gates)
   - [Dynamic Resource Status Tabs](#dynamic-resource-status-tabs)
   - [Pagination & Infinite Scroll](#pagination--infinite-scroll)
   - [Column Controls (`DefaultColumns`, `SelectableColumns`, `AdvancedSearch`)](#column-controls)
6. [Form Builder Engine (`pkg/forms`)](#6-form-builder-engine-pkgforms)
   - [Layout Containers (`Section`, `Grid`, `Tabs`, `Fieldset`, `Split`, `Wizard`, `Repeater`)](#layout-containers)
   - [Input Fields Reference](#input-fields-reference)
   - [Live Reactivity & Dynamic Micro-Swaps (`.Live()`)](#live-reactivity--dynamic-micro-swaps)
   - [Form Parsing & Multipart Detection](#form-parsing--multipart-detection)
7. [Table Builder Engine (`pkg/tables`)](#7-table-builder-engine-pkgtables)
   - [Column Types Reference](#column-types-reference)
   - [Column Controls, Resizing, Sorting & Toggling](#column-controls-resizing-sorting--toggling)
   - [Filter Suite (`SelectFilter`, `TernaryFilter`, `TrashedFilter`, Refined Search)](#filter-suite)
   - [Table Actions & Bulk Operations](#table-actions--bulk-operations)
   - [Streaming CSV Data Export & Import](#streaming-csv-data-export--import)
8. [Relationship Managers (`RelationManager`)](#8-relationship-managers-relationmanager)
9. [Infolist Engine (`pkg/infolists`)](#9-infolist-engine-pkginfolists)
10. [Dashboard Studio & Widgets (`pkg/widgets`)](#10-dashboard-studio--widgets-pkgwidgets)
11. [Activity Log & Audit Trail Timeline (`pkg/activitylog`)](#11-activity-log--audit-trail-timeline-pkgactivitylog)
12. [Live Chat & AI Support Concierge (`pkg/support`)](#12-live-chat--ai-support-concierge-pkgsupport)
13. [Flutter Multiplatform Client Architecture (`pkg/flutterclient`)](#13-flutter-multiplatform-client-architecture-pkgflutterclient)
14. [Artisan CLI Generator Reference (`pkg/commands`)](#14-artisan-cli-generator-reference-pkgcommands)
15. [Complete End-to-End Code Blueprint](#15-complete-end-to-end-code-blueprint)
16. [Payment Gateways (`pkg/payments`)](#16-payment-gateways-pkgpayments)
17. [Per-Tenant Features & Settings (`pkg/features`)](#17-per-tenant-features--settings-pkgfeatures)
20. [Agent desk (`pkg/desk`)](#20-agent-desk-pkgdesk)
21. [AI credits and the top bar's meter (`pkg/aicredits`, `Panel.TopbarMeter`)](#21-ai-credits-and-the-top-bars-meter-pkgaicredits-paneltopbarmeter)
22. [Accounting (`pkg/accounting`)](#22-accounting-pkgaccounting)
23. [Panel themes (`pkg/panelthemes`)](#23-panel-themes-pkgpanelthemes)
24. [Website visitors (`pkg/visitors`)](#24-website-visitors-pkgvisitors)
25. [Wallets and payment accounts](#25-wallets-and-payment-accounts)
26. [Brand studio (`pkg/brandstudio`)](#26-brand-studio-pkgbrandstudio)
27. [Salaries (`pkg/payroll`)](#27-salaries-pkgpayroll)
28. [API keys (`pkg/apikeys`)](#28-api-keys-pkgapikeys)
29. [Sales kit (`pkg/saleskit`)](#29-sales-kit-pkgsaleskit)
30. [Training (`pkg/training`)](#30-training-pkgtraining)
31. [Campaigns and messages to leads (`pkg/campaigns`, `pkg/leads`)](#31-campaigns-and-messages-to-leads-pkgcampaigns-pkgleads)

---

## 1. Executive Overview & Philosophy

**GoFilament** is a premier, compile-time type-safe, batteries-included administrative toolkit and rapid application framework built natively on top of the **GoLaravel** kernel and **Ent ORM**.

Inspired by the developer ergonomics of Laravel's Filament, GoFilament is designed for the Go ecosystem with the following core principles:

1. **Compile-Time Type Safety (`Resource[T]`)**: All schemas, forms, tables, filters, and actions are bound to your Go structs and Ent models using generics—eliminating reflection bottlenecks and runtime type crashes.
2. **Sub-Millisecond Performance**: Table rendering occurs under 1ms, form hydration under 0.8ms, and HTTP throughput exceeds 85,000 requests/sec on GoLaravel's zero-allocation radix router.
3. **Zero-Node Reactive Frontend**: In default SSR mode, the UI is powered by compile-time **Templ** components, one plain script (`filament.js`), and targeted **HTMX** DOM morphs. No Node.js, Webpack, or npm runtime dependency is required.
4. **Native Multiplatform Capabilities**: Beyond SSR, GoFilament includes a native multiplatform engine that powers mobile-first **Flutter** clients (iOS, Android, macOS, Linux, Windows, and Web) fed by a uniform JSON REST API.

---

## 2. Dual-Engine Architecture

GoFilament supports two distinct, first-class execution engines configured on the panel level via `.Engine(...)`:

```
┌────────────────────────────────────────────────────────────────────────┐
│                              GoFilament                                │
│   ┌──────────────────────────────────┬─────────────────────────────┐   │
│   │   EngineDefault (SSR Templ)      │   EngineFlutter (REST API)  │   │
│   │   • Templ compile-time SSR       │   • Material 3 Flutter UI   │   │
│   │   • Plain script, no Alpine.js   │   • Mobile-First cards      │   │
│   │   • HTMX dynamic micro-swaps     │   • Desktop Navigation Rail │   │
│   │   • Embedded Tailwind & Icons    │   • iOS/Android/Desktop/Web │   │
│   └──────────────────────────────────┴─────────────────────────────┘   │
├────────────────────────────────────────────────────────────────────────┤
│                    GoFilament Framework Core                           │
│     Panel Builder • Form Builder • Table Builder • Infolists • Actions │
│     Widgets • Activity Log • Soft Deletes • Support Concierge • i18n   │
├────────────────────────────────────────────────────────────────────────┤
│                    GoLaravel Framework & Ent ORM                       │
│     Zero-Alloc Router • Ent Graph Queries • Migrations • Auth • Cache  │
└────────────────────────────────────────────────────────────────────────┘
```

### Engine 1: Zero-Node Reactive SSR (`EngineDefault`)
- **Technology**: Templ + HTMX 1.9.x + one plain script and stylesheet.
- **Delivery**: A single self-contained compiled Go binary with all CSS, JS, and SVG assets embedded via `//go:embed`.
- **Ideal for**: Classic internal tools, enterprise portals, high-throughput desktop web dashboards, and deployments where zero external dependencies are paramount.

### Engine 2: Flutter Multiplatform Engine (`EngineFlutter`)
- **Technology**: Material 3 Flutter multiplatform application served either natively on devices or via a Web SPA shell with full offline/mobile optimizations.
- **API Surface**: GoFilament automatically exposes `/admin/api/schema`, `/admin/api/resources/{slug}`, `/admin/api/locale`, `/admin/api/version`, and `/admin/api/tenants`.
- **UX Features**: 
  - Dynamic bottom navigation with customizable slots.
  - Zero-scroll touch-optimized cards on mobile & tablet viewports.
  - Directionality mirroring (LTR/RTL) across the entire widget tree.
  - Haptic feedback, pull-to-refresh, biometric security diagnostics, and floating account sheets.
- **Ideal for**: Modern field operations, mobile-first admin apps, IoT telemetry terminals, and unified multiplatform software.

---

## 3. Installation & Project Structure

### Installation

```bash
go get github.com/golaravel/gofilament
go get github.com/hmmdlthf/golaravel
```

### Recommended Directory Layout

```
my-app/
├── cmd/
│   └── app/
│       └── main.go                  # Application entrypoint & panel registration
├── app/
│   ├── filament/
│   │   ├── resources/               # Filament resources
│   │   │   ├── product_resource.go
│   │   │   ├── order_resource.go
│   │   │   └── user_resource.go
│   │   ├── widgets/                 # Dashboard widgets
│   │   │   ├── stats_overview.go
│   │   │   └── revenue_chart.go
│   │   └── pages/                   # Custom panel pages
│   │       └── settings_page.go
│   └── models/                      # Ent ORM or domain structs
│       ├── product.go
│       └── order.go
├── go.mod
└── go.sum
```

---

## 4. Panel Builder Architecture (`pkg/filament`)

The Panel Builder is the foundational orchestrator. A single GoLaravel application can register multiple independent panels (e.g. `/admin`, `/partner`, `/portal`, `/app`).

### Boosted navigation

The web panel moves between pages like an app: same-panel links and form submits are fetched in the background and only the page is swapped (no full reload, back/forward and scroll handled). Sign-in/sign-out, `target=_blank`, modifier-clicks, `download` links, exports (`?export=`), non-HTML responses and pages outside the panel stay normal loads, as does anything inside an element with `data-no-boost`. Inline `<script>`s in a page run again after each swap, so avoid top-level `window.addEventListener` without cleanup; `document.addEventListener('filament:navigate', ...)` fires after every swap. Turn it off with `Panel.DisableBoost()`. Try it with `go run ./examples/boost` and `node examples/boost/check.mjs`.

### Browser tabs

A panel can keep the pages people open in tabs, as a browser does. It is off until a panel asks for it, and works with both engines:

```go
panel.BrowserTabs()                               // up to 20 tabs
panel.BrowserTabs(filament.BrowserTabs{Max: 12})
panel.BrowserTabs(filament.BrowserTabs{NoSplit: true}) // without the split view
```

- **Desktops and tablets** have the tabs in the top bar, in one line: the menu button, the tabs, then the tenant, search, dark mode and account buttons. The page's title is not repeated, as the open tab has it. Tabs get narrower as more are open, then they scroll; the buttons stay in place. **Phones** have a button with the number of tabs in the top bar, which opens all of them as cards; a swipe over the top bar goes to the tab beside it.
- A screen chosen in the menu goes to its tab, or opens one. On the web, links inside a page stay in the page's tab. In the Flutter admin a record's view page opens inside its tab (edit forms stay dialogs over the panel, so they are saved or cancelled before changing tabs), and a link to another screen from there gets a tab of its own. `+` opens the home screen in a tab that takes the next screen chosen.
- Ctrl or Cmd opens a menu screen in a tab behind (on the web any link, and the middle button too). Tabs can be dragged into another order. A right-click offers reload, duplicate, pin, close, close others, close the tabs after it, and reopen the last closed one. A middle click closes a tab. With the keyboard: the arrow keys move between tabs and Delete closes one (web).
- A tab that is left keeps what was typed, its filters and where it was scrolled to. After a save in one tab, lists in the others load again when they are opened. On the web a dot marks a tab with a form that is not saved.
- Above `Max`, the tab that was not looked at for the longest time closes; pinned tabs and tabs with unsaved forms (web) stay.
- Tabs are remembered on the device, for each user and tenant: only which screens they were, not what was typed. On the web, signing out forgets them.

The storefront layout has no tabs. These are not the status tabs over a list: see `Panel.Tabs`.

On the web, a page's scripts can use `Filament.tabs.open(url)`. When a tab with a page that is still there comes back, `filament:navigate` fires with `detail.restored` set to `true`: the page's own scripts do not run again then. With `DisableBoost()` tabs work too, but each change of tab loads the page. In Flutter, `AdminTabScope.isActive(context)` tells a page of your own whether its tab is on screen, and the mixin `RefreshOnReturn` loads it again after changes elsewhere. Try it with `TABS=1 go run ./examples/boost` and `node examples/boost/tabs.mjs`.

#### Split view

Two tabs can be shown side by side, on both engines, where the window has room for two pages (340 pixels each, beside the menu). Phones and narrow windows show the chosen one alone, and the pair comes back when there is room.

- **Opening it:** the split button after the tabs lists the open tabs and a new one to put beside the page; a right-click on a tab has "Open in split view"; or drag a tab onto the left or right side of the page. On the web, Ctrl or Cmd with Shift and a click opens a link beside the page.
- The two tabs are joined in the row, and either one brings both back. The split button then swaps the sides, separates them, or closes the left or right page.
- The page that was last clicked or typed in has a coloured edge. A screen chosen in the menu goes to the side that has it, or opens in the chosen side; on the web, if that side has a form that is not saved, it opens in a tab of its own. The address is that of the chosen side.
- The line between the pages is dragged, or moved with the arrow keys; a double click or Enter makes the pages equal. The pair and its widths are remembered with the tabs.
- After a save on one side, the other loads again, unless something is being typed or picked there.

On the web each side is a page of its own, in an iframe with the layout for its width. Its document has the class `gf-in-pane`, for an app's own styles, and its scripts see only their side. Notices from a page's own scripts appear in that side. Apps that send `X-Frame-Options: DENY` or `frame-ancestors 'none'` for the panel need `SAMEORIGIN` or `'self'`, or `NoSplit`; without that a page says that it cannot be shown in split view, and opens in the window. A page's scripts can use `Filament.tabs.split(url)`. In Flutter each side has a `MediaQuery` and theme for its own width, so `AdminFormFactor.of(context)` is that of the side, and `AdminFormFactor.ofWindow(context)` that of the window. `node examples/boost/split.mjs` checks it in a browser.

### Pages beside the menu

In the Flutter admin a record's page opens over the whole window. That suits phones, but on a desktop the menu is gone while it is open. A panel can keep it:

```go
panel.PagesInLayout()
```

- **Desktops** (1024 pixels and wider) open the page in the content area, beside the sidebar and under the top bar. So do pages that an app's own screens push with `Navigator.of(context)`. Choosing a screen in the menu closes the page.
- **Tablets and phones** keep the whole screen for it.
- The address names the open record, so a reload or a shared link opens it again.
- Forms stay dialogs over the panel, so what was typed is saved or cancelled before anything else is opened. A page with `fullscreen: true`, such as a till, keeps the whole window.

It is off until a panel asks for it. `BrowserTabs` includes it: there a record opens in its tab, on tablets too. The web panel always works like this, and the storefront layout never.

### Panel Initialization & Core Configuration

```go
package main

import (
    "time"
    "github.com/golaravel/gofilament/pkg/filament"
    "github.com/golaravel/gofilament/pkg/colors"
    "github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func main() {
    app := golaravel.Default()

    adminPanel := filament.NewPanel("admin").
        Path("/admin").
        BrandName("Pulse Enterprise").
        BrandLogo("/assets/logo.svg").
        Favicon("/assets/favicon.ico").
        HomeURL("/admin").
        DarkMode(true).
        SidebarCollapsibleOnDesktop().
        // Desktop sidebar: full, an icon rail with tooltips, or hidden.
        // A top-bar button switches between them; each device remembers it.
        SidebarCollapseModes(filament.SidebarIcons, filament.SidebarHidden).
        SidebarDefaultMode(filament.SidebarExpanded).
        MaxContentWidth(filament.Width7xl).
        Colors(map[string]any{
            colors.RolePrimary: colors.Amber,
            colors.RoleGray:    colors.Slate,
            colors.RoleSuccess: colors.Emerald,
            colors.RoleDanger:  colors.Rose,
            colors.RoleWarning: colors.Amber,
            colors.RoleInfo:    colors.Sky,
        })

    // Mount resources, widgets, and pages...
    // adminPanel.Resource(myResource)

    if err := adminPanel.Register(app); err != nil {
        panic(err)
    }

    app.Run(":8080")
}
```

### Dual-Engine Switching

To switch a panel to the **Flutter Multiplatform Engine**:

```go
adminPanel.
    Engine(filament.EngineFlutter).
    Flutter("client/build/web") // Points to compiled Flutter web distribution directory
```

When `EngineFlutter` is enabled, the panel serves the interactive multiplatform shell at the root path (`/admin/`) and mounts full REST API endpoints at `/admin/api/*`.

### Navigation, Groups, Badges & Collapsible Sidebars

Panels support hierarchical navigation grouping, custom ordering, and dynamic badge counters:

```go
adminPanel.
    NavigationGroups([]string{
        "Shop Management",
        "Operations & Logistics",
        "System Configuration",
    })
```

Inside individual resources:

```go
resource.
    NavigationGroup("Shop Management").
    NavigationSort(1).
    NavigationIcon(`<svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M16 11V7a4 4 0 00-8 0v4M5 9h14l1 12H4L5 9z"/></svg>`).
    NavigationBadge(func(ctx *filament.Context) string {
        return "12 New"
    })
```

A panel with many screens can arrange the whole sidebar in one place, with groups that open and close and folders inside them:

```go
adminPanel.
    CollapsibleNavigationGroups().
    NavigationLayout(
        filament.NavGroup("Shop",
            "shop-dashboard", // the slug of a resource or page
            filament.NavGroup("Themes", "theme-studio", "my-themes"), // a folder
            "collections",
        ).Icon("shopping-bag"),
        filament.NavGroup("Reports", "sales-report").Icon("chart-bar"),
    )
```

- The layout wins over `NavigationGroup` and `NavigationSort`, so it can also place screens from other packages. Screens it does not name stay in their own group, after the named ones. `NavigationLayoutSlugs()` lists what it names, for a test that catches a misspelt slug.
- Users see only the screens they may open. A folder left with one screen shows as that screen, and an empty group is not shown.
- With `CollapsibleNavigationGroups()`, groups start closed. The group of the current screen is open, and each device remembers what its user left open. A closed group shows the sum of the badges inside it (a dot when they are not all numbers). On the icon rail, each group is one icon.
- Folders open and close with or without `CollapsibleNavigationGroups()`.

`NavigationIcon`, a page's `Icon` and an action's `Icon` also take a name, on both engines: a Heroicons-style name (`heroicon-o-users` or just `users`) or a Material one. The web panel draws them from `pkg/icons`; `icons.Has(name)` says whether it knows a name. An entry without an icon gets a plain table picture.

### The account area

Both engines have the same one. The avatar in the top bar opens the account menu: who is signed in, cards that open the account's pages, the workspace, light or dark, the language, and signing out. On phones it fills the screen. On the web its pages open beside the panel's menu:

| Path | What | When |
|---|---|---|
| `<panel>/profile` | *Your account*: name and email, password, two-factor sign-in, recovery codes | `Panel.Profile()`, and `Accounts` has the functions for each part |
| `<panel>/profile/settings` | *Settings*: appearance, language, sidebar. This device keeps the first and the last | always |

Add your own entries on the web with `Panel.UserMenu`. An icon gets a coloured tile, `Color` is one of `primary`, `info`, `success`, `accent`, `warning` and `danger`:

```go
panel.UserMenu(func(m *filament.UserMenu) {
    m.Item("My signature", "/my-signature").Icon("pencil").Color("info")
})
```

`/profile` and `/logout` have their place in the menu already, so items for them are left out. Try it with `go run ./examples/account`.

### Mobile Navigation & Bottom Navigation Bar

GoFilament provides deep customization for mobile layouts:

```go
adminPanel.
    // Configure default mobile bottom bar navigation slots
    MobileBottomNavItems("dashboard", "products", "orders", "account").
    // Toggle whether labels appear below icons on mobile
    MobileBottomNavShowLabels(true).
    // Mutually exclusive account entrypoint:
    // filament.AccountNavHeader: Circular avatar in top AppBar opening floating sheet
    // filament.AccountNavBottomBar: Dedicated bottom bar tab opening full account hub
    AccountNavPlacement(filament.AccountNavHeader)
```

### Workflow Maps

A workflow map draws an area of the app as **blocks of tasks joined by arrows**, in the order the
work happens: *Create invoices → Receive payments → Record deposits*. Every task opens its
screen. Newcomers see what comes after what; everyone gets one place to start from.

The panel declares the map and its blocks. Resources and pages place themselves in it, the way they
pick a navigation group:

```go
adminPanel.WorkflowMap(filament.NewWorkflowMap("home").
    Label("Workflow").Icon("route").NavigationSort(0).
    OnDashboard().                                    // also at the top of the dashboard
    Block(filament.MapBlock("suppliers", "Suppliers").At(0, 0).Span(3, 1).Icon("truck")).
    Block(filament.MapBlock("customers", "Customers").At(0, 1).Span(3, 1).Icon("users")).
    Block(filament.MapBlock("banking", "Banking").At(3, 0).Span(1, 2).Icon("building-library")).
    // a task no resource owns: a page or a link
    Task(filament.NewMapTask("till", "customers", "Sale at the till").Page("pos").LeadsTo("deposits")).
    Link("statements", "receipts"))                   // an arrow between two declared tasks

invoices.OnMap("home", "customers").
    Label("Create invoices").Icon("document-text").Sort(1).
    Opens(filament.MapCreate).                        // the New form (MapList, the default: the list)
    LeadsTo("receipts", "statements")                 // solid arrows: what comes next

invoices.OnMap("home", "customers").ID("statements").Label("Statements") // a second task, same resource

receipts.OnMap("home", "customers").Label("Receive payments").Cell(3, 0).
    Badge(func(ctx *filament.Context) string { return "2" })

timesheets.OnMap("home", "employees").Feeds("invoices") // dashed arrow: "is used by"
```

| Builder | |
|---|---|
| `NewWorkflowMap(id)` | `Label`, `Icon`, `NavigationGroup` (`""` = top, by the dashboard), `NavigationSort`, `OnDashboard()` |
| `MapBlock(id, label)` | `At(col, row)` and `Span(cols, rows)` on the map's grid; `Icon`, `Color` (a palette role), `TaskColumns(n)`. Blocks without `At` go one per row under the others |
| `res.OnMap(map, block)` | returns the task: `ID` (default: the slug), `Label` (default: plural name), `Icon` (default: menu icon), `Sort`, `Cell(col, row)` inside the block, `Opens(MapList \| MapCreate)`, `LeadsTo(ids...)`, `Feeds(ids...)`, `Badge(fn)`, `Visible(fn)` |
| `NewMapTask(id, block, label)` | the same, opening `Page(id)` or `URL(u)`; add it with `map.Task(...)` |
| `MapScreen(slug, block)` | the same, opening the panel's resource or page with that slug; add it with `map.Task(...)`. For screens from other packages. A slug the panel has no screen for is left out with its arrows, so one map can serve several panels. `map.ScreenSlugs()` lists them, for a test that catches a misspelt slug |
| `map.Link(from, to)` / `map.Feed(from, to)` | arrows between tasks no single declaration owns |

**Each user sees only what they may open.** A resource task shows when the resource's navigation
item does (permissions with `CanViewAny`, `RequiresFeature`). `MapCreate` opens the list instead
for users who may view but not create. A page task follows the page's visibility. Arrows to hidden
tasks and blocks left empty are dropped, and a map with nothing to open is not listed at all.

**Mistakes stop start-up.** `Panel.Register` fails on a task in an unknown block, an arrow to an
unknown task, the same task id twice, a resource on an unknown map, or a task that opens nothing.

**API.** `/api/schema` lists the maps the user can see as `workflow_maps`
(`[{id, label, icon, group, sort, on_dashboard}]`). It is left out of the generated schema
snapshot, because it depends on the user. `GET /api/maps/{id}` returns:

```json
{"id": "home", "label": "Workflow",
 "blocks": [{"id": "customers", "label": "Customers", "icon": "users", "col": 0, "row": 1, "cols": 3, "rows": 1}],
 "tasks":  [{"id": "receipts", "block": "customers", "label": "Receive payments", "col": 3, "row": 0, "badge": "2",
             "open": {"kind": "resource", "slug": "receipts", "action": "list", "url": "/admin/receipts"}}],
 "links":  [{"from": "invoices", "to": "receipts", "kind": "leads"}]}
```

**Flutter admin.** Maps appear in the menu (`#/maps/<id>`). Wide screens draw the blocks on their
grid, with arrows between tiles: solid for `leads`, dashed for `feeds`. Hovering or focusing a task
highlights its arrows and dims unrelated tasks. Narrower than 720 px, each block becomes a list
and each task shows its next steps as **Then** chips. A tap opens the task's `url` through the
shell (list, `/new`, page) or `openLink` for external links. Maps marked `OnDashboard` are drawn at
the top of the dashboard. The map mirrors in RTL and follows the theme.

### Telling users about new versions

```go
adminPanel.
    Version("v1.25.0").
    BuildID("20261109-prod-sha9a1a")
```

People who have the Flutter admin open when a release with another `BuildID` goes live see a bar across the top, "A new
version is ready", with **Reload** and **Later** (it returns after four hours). The app asks `GET /admin/api/version`
when it opens, every five minutes, and when the user comes back to it. The page never reloads by itself.

The message waits while a dialog is open, so a form is not lost. A page of your own with unsaved work holds it back too:

```dart
final release = admin.updates.hold(); // when the work starts
release();                            // when it is saved or given up
```

`RequireReloadOnUpdate(true)` replaces the bar with a screen that only lets the user reload.

**Installed apps** (Android, iOS, Windows, macOS, Linux) follow the rules you attach. Below the minimum version the app
shows "Update to continue" and nothing else:

```go
adminPanel.AppUpdate(appupdate.New().LoadEnv("APP_UPDATE_")) // or SetMobile("android", appupdate.AppRule{…})
```

Build them with `--dart-define=APP_VERSION=1.4.0`, or pass `AdminController(appVersion: ...)`, so they know which version
they are (`0.0.0` is a build without a version, which is never told to update), and set `openLink` so that the
Update button can open the store or download page. See GoLaravel's `docs/app-updates.md`.

### Customizable Pre-Flutter Loading Screen

The loading screen stays until the admin, the sign-in or an error is on screen, so the app never shows an empty page or a second loader.

Eliminate blank screens while the multiplatform engine hydrates:

```go
import "github.com/golaravel/gofilament/pkg/flutter"

adminPanel.FlutterLoading(func(cfg *flutter.LoadingConfig) {
    cfg.Style = flutter.LoadingStylePulse     // LoadingStyleSpinner | LoadingStyleBar | LoadingStylePulse
    cfg.Title = "Pulse Fleet"
    cfg.Subtitle = "Connecting to telemetry cluster..."
    cfg.BackgroundColor = "#0F172A"
    cfg.PrimaryColor = "#F59E0B"
    cfg.TextColor = "#F8FAFC"
})
```

### Opening Without the Server

```go
adminPanel.Offline()
```

After the first visit the browser keeps the app, and the app keeps the panel's description for the signed-in user, their
workspace and language. When the server can't be reached the panel opens with these, shows a banner, and goes on by
itself once the server answers (it asks every 15 seconds, and when the connection is back). Online, everything comes from
the server as before. A user who signed out, or whom the server refused, has to sign in online.

The panel's own lists and forms still need the server. This is for app pages that hold their own data, such as a till:

```dart
controller.userStore;    // copies of what this user may see: emptied when they sign out
controller.offlineStore; // work the server has not got yet: stays on the device after a sign-out
controller.isOffline;    // a listenable controller: rebuild on change
controller.reconnect();  // ask now
```

Both are an `OfflineStore` of golaravel, for its `Mirror` and `Outbox`: see golaravel's `docs/offline-apps.md`. What is
kept on the device is not encrypted.

### Global Search Configuration

Global search queries across all resources via `GET /admin/global-search?q=query`:

```go
adminPanel.
    GlobalSearch(true).
    GlobalSearchKeyBinding("k").       // Command+K / Ctrl+K
    GlobalSearchResultsLimit(10).
    GlobalSearchFuzzy(true)
```

### Multi-Tenancy & Privacy Scoping

```go
adminPanel.
    TenantScoping(true)
```

When active, GoFilament injects the tenant context from `X-Tenant-ID` header, route parameter, or session cookie into `ctx.ActiveTenant()`. All resource queries can automatically scope by this identifier.

### Authentication & Session Security

```go
adminPanel.
    RequiresAuth(true).
    Login(true).
    Registration(false).
    PasswordReset(true).
    Profile(true).
    SessionDuration(24 * time.Hour).
    RememberMeDuration(30 * 24 * time.Hour).
    AuthValidator(func(ctx *filament.Context, email, password string) (any, error) {
        // Validate credentials against database/Ent
        return user, nil
    }).
    TokenValidator(func(token string) (any, error) {
        // Validate bearer token for API access
        return user, nil
    })
```

### Internationalization (i18n) & RTL Layout

GoFilament integrates natively with `github.com/hmmdlthf/golaravel/pkg/translation`:

```go
adminPanel.
    Locales("en", "ar", "es", "de").
    DefaultLocale("en").
    LocaleLabels(map[string]string{
        "en": "English",
        "ar": "العربية",
        "es": "Español",
        "de": "Deutsch",
    }).
    LocaleFlags(map[string]string{
        "en": "🇺🇸",
        "ar": "🇸🇦",
        "es": "🇪🇸",
        "de": "🇩🇪",
    }).
    Translations("ar", map[string]string{
        "dashboard": "لوحة التحكم",
        "products":  "المنتجات",
        "orders":    "الطلبات",
        "save":      "حفظ",
        "cancel":    "إلغاء",
    })
```

- When `ar` is active, the layout sets `dir="rtl"` in HTML/CSS and wraps Flutter in `Directionality(textDirection: TextDirection.rtl)`.
- Live locale switching: `POST /admin/api/locale/switch?lang=ar`.
- Translation dictionary endpoint: `GET /admin/api/translations?locale=ar`.

**Your app's own words.** Write labels and messages in English, and add a file per language with the English text as its key:

```go
//go:embed lang/*.json
var words embed.FS

panel.Locales("en", "ar").
    Words(words, "lang").                      // lang/ar.json: {"Only {n} left": "بقي {n} فقط"}
    WordKeys("data.rules", "steps.name").      // more fields of the API that hold wording
    OnLocale(func(ctx *filament.Context, locale string) error {
        return saveLanguage(ctx.User(), locale) // write to people in the language they picked
    })
```

gofilament brings Arabic for its own screens, and plugins bring theirs (`filament.RegisterWords`). The API answers in the
request's language: labels, helps, messages and options are translated, records are not. `ctx.Word("…")` translates a text
for a file or page you make yourself.

The web engine's pages are translated the same way, your own pages in the panel included, with nothing to change in a
resource. The value of a text column stays as it was typed, unless the column is wording: `status` and the like are, and
`WordKeys("data.plan")` adds one of yours. In HTML you write yourself:

- `translate="no"` on an element leaves it alone; on `<html>` it keeps the whole page, such as a printed form that is one
  document for everybody.
- `data-record=""` marks a record's own text (`data-record="plan"`: of that column, translated if it is wording).
- `data-text="Send it now?" onclick="return confirm(this.dataset.text)"` asks in the reader's language, and
  `Filament.notify` and `Filament.word('…')` know the words of `filament.js`.

---

## 5. Resource System (`Resource[T]` & `BaseResource[T]`)

Resources map a data model to full administrative CRUD capabilities.

### Resource Declaration & Model Binding

```go
package resources

import (
    "github.com/golaravel/gofilament/pkg/filament"
    "github.com/golaravel/gofilament/pkg/forms"
    "github.com/golaravel/gofilament/pkg/tables"
)

type Product struct {
    ID          string    `json:"id"`
    Title       string    `json:"title"`
    Price       float64   `json:"price"`
    Status      string    `json:"status"`
    Stock       int       `json:"stock"`
    DeletedAt   *time.Time `json:"deleted_at"`
}

func NewProductResource() *filament.BaseResource[*Product] {
    res := filament.NewResource[*Product]("products")

    res.ModelName("Product").
        PluralModelName("Products").
        NavigationGroup("Catalog").
        NavigationIcon(`<svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M20 7l-8-4-8 4m16 0l-8 4m8-4v10l-8 4m0-10L4 7m8 4v10M4 7v10l8 4"/></svg>`).
        RecordID(func(p *Product) string {
            return p.ID
        })

    return res
}
```

### Lifecycle Handlers

Attach data operations cleanly:

```go
res.
    OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*Product, int, error) {
        // Query Ent ORM or DB
        return products, totalCount, nil
    }).
    OnFind(func(ctx *filament.Context, id string) (*Product, error) {
        // Find single record
        return product, nil
    }).
    OnCreate(func(ctx *filament.Context, data map[string]any) error {
        // Insert record
        return nil
    }).
    OnUpdate(func(ctx *filament.Context, id string, data map[string]any) error {
        // Update record
        return nil
    }).
    OnDelete(func(ctx *filament.Context, id string) error {
        // Delete record
        return nil
    }).
    OnDeleteBulk(func(ctx *filament.Context, ids []string) error {
        // Bulk delete records
        return nil
    })
```

### Inline Cell Editing & Row Reordering

```go
res.
    OnCellUpdate(func(ctx *filament.Context, id, column string, value any) error {
        // Handles instant cell updates from ToggleColumn, SelectColumn, or TextInputColumn
        return updateProductField(id, column, value)
    }).
    OnReorder(func(ctx *filament.Context, orderedIDs []string) error {
        // Handles drag-and-drop table row reordering
        return updateProductSortOrder(orderedIDs)
    })
```

### Soft Deletes & Trash Recovery Bin

Enable soft deletes with a single builder call:

```go
res.
    SoftDeletes(true).
    SoftDeleteColumn("deleted_at").
    IsTrashed(func(p *Product) bool {
        return p.DeletedAt != nil
    }).
    OnRestore(func(ctx *filament.Context, id string) error {
        return restoreProduct(id)
    }).
    OnForceDelete(func(ctx *filament.Context, id string) error {
        return permanentlyDeleteProduct(id)
    }).
    OnRestoreBulk(func(ctx *filament.Context, ids []string) error {
        return restoreProductsBulk(ids)
    }).
    OnForceDeleteBulk(func(ctx *filament.Context, ids []string) error {
        return permanentlyDeleteProductsBulk(ids)
    })
```

- When active, resource tables automatically inject `tables.TrashedFilter()`.
- Active records display `Edit` and `Delete` actions.
- Trashed records display a `[Trashed]` badge, strike-through styling, and swap actions to `Restore (⟲)` and `Force Delete (🗑)`.

### Authorization Policies & Gates

```go
res.
    CanViewAny(func(ctx *filament.Context) bool {
        return ctx.UserHasRole("manager", "admin")
    }).
    CanCreate(func(ctx *filament.Context) bool {
        return ctx.UserCan("products.create")
    }).
    CanEdit(func(ctx *filament.Context, record *Product) bool {
        return ctx.UserCan("products.edit")
    }).
    CanDelete(func(ctx *filament.Context, record *Product) bool {
        return ctx.UserHasRole("admin")
    }).
    CanRestore(func(ctx *filament.Context, id string) bool {
        return ctx.UserHasRole("admin")
    }).
    CanForceDelete(func(ctx *filament.Context, id string) bool {
        return ctx.UserHasRole("super-admin")
    })
```

### Dynamic Resource Status Tabs

Group lists by workflow states with live counter badges:

```go
res.
    EnableTabs(true).
    Tabs(
        filament.NewResourceTab("all", "All Products").
            Badge(func(ctx *filament.Context) string { return "150" }),
        filament.NewResourceTab("in_stock", "In Stock").
            Badge(func(ctx *filament.Context) string { return "128" }).
            Query(func(filters map[string]string) {
                filters["status"] = "in_stock"
            }),
        filament.NewResourceTab("out_of_stock", "Low / Out of Stock").
            BadgeColor("danger").
            Badge(func(ctx *filament.Context) string { return "22" }).
            Query(func(filters map[string]string) {
                filters["status"] = "out_of_stock"
            }),
    )
```

On the web panel the list shows the tabs as a bar above the table. Each tab links to `?tab=<key>`, keeping the search, sort and filters and going back to page 1; the active tab is marked (`aria-current="page"`), the first one when no `tab` is given, and a `TabBadge` text shows beside its label. The active tab's `Query` entries reach `OnList` as filters, exactly as the client sends them to the API list (`filter_<key>=<value>`), so `OnList` reads a tab one way on both:

```go
res.Tabs(
    filament.Tab("Open").KeyName("open").QueryParam("state", "open"),
    filament.Tab("Done").KeyName("done").QueryParam("state", "done"),
)
// OnList: filters["state"] is "open" or "done" on the web (?tab=done) and through the API (?filter_state=done).
```

A polling table keeps `tab=` when it refreshes.

### Pagination & Infinite Scroll

```go
res.
    // Classic pagination
    Pagination(25).
    PerPageOptions(10, 25, 50, 100).
    // Or infinite scroll:
    // InfiniteScroll(30).
    // Mobile pagination display:
    // filament.PaginationPositionFab (circular floating button modal)
    // filament.PaginationPositionTop (compact top bar)
    MobilePaginationPosition(filament.PaginationPositionFab)
```

### Column Controls

Configure user column toggling, selectable visibility, and default columns:

```go
res.
    DefaultColumns("id", "title", "price", "status").
    SelectableColumns("id", "title", "sku", "price", "stock", "status", "created_at").
    AdvancedSearchableColumns("title", "sku", "id")
```

---

## 6. Form Builder Engine (`pkg/forms`)

### Layout Containers

```go
res.Form(func(form *forms.Form) *forms.Form {
    return form.Schema(
        // 1. Multi-Step Form Wizard
        forms.Wizard(
            forms.WizardStep("General Information").
                Description("Basic product attributes").
                Schema(
                    forms.Grid(2).Schema(
                        forms.TextInput("title").
                            Label("Product Title").
                            Required().
                            MaxLength(150),
                        forms.TextInput("sku").
                            Label("SKU Code").
                            Required().
                            Placeholder("PROD-XXXX"),
                    ),
                    forms.Textarea("description").
                        Rows(4).
                        MaxLength(1000),
                ),

            forms.WizardStep("Pricing & Inventory").
                Description("Commercial configuration").
                Schema(
                    forms.Grid(3).Schema(
                        forms.TextInput("price").
                            Numeric().
                            Prefix("$").
                            Required(),
                        forms.TextInput("cost_price").
                            Numeric().
                            Prefix("$"),
                        forms.TextInput("stock").
                            Numeric().
                            Default(0),
                    ),
                    forms.Toggle("is_published").
                        Label("Publish immediately to storefront").
                        Default(true),
                ),

            forms.WizardStep("Media & Repeater").
                Description("Images and specifications").
                Schema(
                    forms.ImageUpload("thumbnail").
                        Directory("products/thumbnails").
                        MaxFiles(1),
                    // Dynamic Nested Array Repeater
                    forms.Repeater("specifications").
                        Label("Technical Specifications").
                        Schema(
                            forms.TextInput("spec_key").Placeholder("e.g. Dimensions"),
                            forms.TextInput("spec_value").Placeholder("e.g. 10x20x5 cm"),
                        ),
                ),
        ),
    )
})
```

Other available layout containers include:
- `forms.Section(heading).Description(desc).Collapsible().Schema(...)`
- `forms.Grid(columns).Schema(...)`
- `forms.Tabs(forms.Tab("Details", ...), forms.Tab("SEO", ...))`
- `forms.Fieldset(legend).Schema(...)`
- `forms.Split(leftCol, rightCol)`

#### Card grid lists

`res.ContentGrid(minCardWidth...)` lists a resource as cards instead of table rows, on phones and desktops, for visual records (themes, media, products). The first `tables.ImageColumn` is the card's picture (4:3, on top), the first other column its title, the next two small lines under it, and the row actions at the bottom. `minCardWidth` defaults to 260 logical pixels; phones get two cards per row.

#### Builder (typed blocks)

`forms.Builder(name)` is a list where each row is one of several block types, each with its own fields (like Filament's Builder). Use it for page sections, content blocks or any list whose rows differ:

```go
forms.Builder("homepage_sections").
    Label("Homepage sections").
    AddActionLabel("Add section").
    Blocks(
        forms.Block("hero").Label("Hero").Icon("photo").MaxItems(1).Schema(
            forms.TextInput("heading").Required().MaxLength(80),
            forms.ImageUpload("image").Directory("sections"),
        ),
        forms.Block("faq").Label("FAQ").Icon("question-mark-circle").Schema(
            forms.TextInput("heading"),
            forms.Repeater("items").Schema(forms.TextInput("q").Required(), forms.Textarea("a")),
        ),
    )
```

- Rows are stored in order as objects with the block's name under `"type"` next to its fields: `[{"type":"hero","heading":"Hi","image":"…"}, {"type":"faq","items":[…]}]`.
- Validation runs each row against its own block's fields (errors like `homepage_sections.2.heading`); `Block(...).MaxItems(n)` limits rows of one block, `MinItems` / `MaxItems` on the Builder limit the whole list.
- Rows whose block the form no longer declares are kept unchanged on save, so removing a block type never loses data.
- A Builder is a Repeater underneath: `Collapsible`, `Reorderable`, `Deletable`, `AddActionLabel` apply, uploads inside blocks work, and lists (Repeaters) may sit inside a block. Give fields the same name in two blocks only when they are the same kind of field.
- The schema JSON describes it as `kind: "repeater"`, `type: "builder"` with `blocks` (one `kind: "block"` node per type, its fields as `children`). The Flutter client shows an Add menu of blocks, block labels and icons, reorder, duplicate, collapse and remove.

### Input Fields Reference

| Constructor | Methods | Description |
|---|---|---|
| `forms.TextInput(name)` | `.Email()`, `.Password()`, `.Numeric()`, `.Tel()`, `.URL()`, `.Prefix("$")`, `.Suffix("/mo")`, `.Placeholder(...)`, `.Required()`, `.Min(n)`, `.Max(n)` | Versatile text field with input mask formats |
| `forms.Textarea(name)` | `.Rows(n)`, `.Cols(n)`, `.MaxLength(n)`, `.Placeholder(...)` | Multi-line text field |
| `forms.Select(name)` | `.Options(map[string]string)`, `.Searchable()`, `.Multiple()` | A dropdown. With `Multiple()` the value is a list; web forms show the choices to tick |
| `forms.Toggle(name)` | `.OnColor("success")`, `.OffColor("gray")`, `.Default(bool)` | Boolean toggle switch |
| `forms.Checkbox(name)` | `.Label(...)`, `.Default(bool)` | Single checkbox |
| `forms.CheckboxList(name)` | `.Options(map[string]string)`, `.OptionsUsing(fn)`, `.OptionImages(map[string]string)` | Group of checkboxes. Choices with a picture (`Option.Image`) are cards in the Flutter admin; the same goes for `forms.Radio` |
| `forms.Radio(name)` | `.Options(map[string]string)`, `.OptionsUsing(fn)`, `.OptionImages(map[string]string)` | Radio button group |
| `forms.DatePicker(name)` | `.Format("2006-01-02")`, `.MinDate(...)`, `.MaxDate(...)` | Date selection |
| `forms.DateTimePicker(name)` | `.Format("2006-01-02 15:04:05")` | Date and time picker |
| `forms.TimePicker(name)` | `.Format("15:04")` | Time selection |
| `forms.FileUpload(name)` | `.Disk("s3")`, `.Directory("path")`, `.Visibility("private")`, `.Multiple()`, `.MaxFiles(n)`, `.AcceptedFileTypes(...)`, `.MaxSize(kb)` and more (see [File uploads](#file-uploads)) | Secure file upload |
| `forms.ImageUpload(name)` | Same as FileUpload, plus `.Avatar()`, `.ImageCropAspectRatio("16:9")`, `.ImageResizeTargetWidth(px)`, `.Sizes(...)` | Image upload |
| `forms.RichEditor(name)` | `.ToolbarButtons(...)` | WYSIWYG HTML rich text editor |
| `forms.MarkdownEditor(name)` | `.PreviewMode()` | Markdown editor with split preview |
| `forms.TagsInput(name)` | `.Separator(",")`, `.Suggestions(...)` | Tag list input |
| `forms.ColorPicker(name)` | `.Format("hex")` | Hex/RGB color selector |
| `forms.KeyValue(name)` | `.KeyLabel(...)`, `.ValueLabel(...)` | Key-value dictionary editor |
| `forms.CodeEditor(name)` | `.Language("json")` | Monospace code editor with syntax highlighting |
| `forms.Hidden(name)` | `.Default(val)` | Hidden input field |

`HelperText("…")` puts a hint under any field. On a select, a date, a radio or another field with settings of its own it
gives back the plain field, so call it last, or wrap the field and keep its type:
`forms.Hint(forms.DatePicker("due_on"), "The day it must be back").MinDate(…)`.

A switch or a checkbox list that is on the form and left unticked is saved as `false` or an empty list. One that is not on
the form, such as a hidden or disabled field, is not in the data.

**Defaults per request.** Every field has `.Default(val)` and `.DefaultUsing(fn)`. `DefaultUsing` computes a new record's value for each request, e.g. the next free code, today's date, or the user's branch. It wins over `Default`, and the web form and the Flutter app both use it:

```go
forms.Select("branch_id").Options(branches).DefaultUsing(func(ctx context.Context) any {
    return currentUserBranch(filament.FromContext(ctx))
}),
forms.DatePicker("due_on").DefaultUsing(func(context.Context) any { return time.Now().AddDate(0, 0, 30).Format("2006-01-02") }),
forms.Toggle("notify").DefaultUsing(func(ctx context.Context) any { return wantsEmails(ctx) }),
forms.TextInput("qty").Numeric().DefaultUsing(func(context.Context) any { return 1 }),
```

### File uploads

`FileUpload` and `ImageUpload` work like Filament's. Files are stored on a [golaravel storage disk](https://github.com/hmmdlthf/golaravel/blob/master/docs/cloud-storage-and-s3.md), `public` by default.

```go
forms.ImageUpload("avatar").Avatar().Directory("avatars").
    ImageCropAspectRatio("1:1").ImageResizeTargetWidth(512)

forms.FileUpload("attachments").Visibility("private").Directory("contracts").
    Multiple().MaxFiles(5).MaxSize(10_240).AcceptedFileTypes("application/pdf").
    StoreFileNamesIn("attachment_names").Downloadable().Openable().Reorderable()
```

**How a file is saved (Flutter app and API clients):**

1. **Pick.** The app sends each file to `POST <resource>/uploads?field=<name>` as soon as it is picked.
   - The field's size and type rules are checked against the file's bytes.
   - Images are cropped and resized here.
   - The file waits in `tmp-uploads/` on the field's disk, and the response gives the form a `tmp:` value and a preview URL.
2. **Save.** When the record is saved, `tmp:` values move into the field's `Directory` under random names, and your create or update handler gets the stored paths.
   - Any other value must already be on the record, so a client can't point a field at some other file.
   - If your handler fails, the files go back to the temporary area and the form can be sent again.
3. **Clean up.** Once the save succeeds, files that were removed from the field, or replaced, are deleted. `KeepReplacedFiles()` keeps them.
4. **Deleting the record.** Deleting a record for good also deletes the files in its form's file fields, with their image sizes. This covers single, bulk, API and force deletes and relation managers. A soft delete keeps the files so a restore brings them back, and a failed delete keeps them too. Links and `KeepReplacedFiles()` fields are left alone. Files a database cascade removes never pass through a form: sweep those with golaravel's `images:prune`.
4. **Unsaved uploads** older than 24 hours (`filament.TemporaryUploadsTTL`) are pruned from local disks. On S3 and other disks, add a lifecycle rule for `tmp-uploads/`.

**Field options:**

| Option | Effect |
|---|---|
| `Disk(name)` / `Visibility("private" \| "public")` | Where files go. `private` uses the `local` disk, so files are reachable only through signed links that expire. |
| `Directory(dir)` | The folder inside the disk. |
| `DirectoryUsing(func(ctx) string)` | The folder chosen per request, such as a tenant's own folder (`filament.FromContext(ctx)` gives the panel context). `""` falls back to `Directory`. |
| `MaxSize(kb)` / `MinSize(kb)` | Size limits, checked on upload. |
| `Multiple()`, `MaxFiles(n)`, `MinFiles(n)` | Several files per field. |
| `AcceptedFileTypes(...)` | MIME types (`application/pdf`), wildcards (`image/*`) or extensions (`.csv`), checked against the file's content. |
| `StoreFileNamesIn(field)` | Keeps the original names: a string, or a path → name map for `Multiple`. |
| `GetUploadedFileNameUsing(fn)` / `PreserveFilenames()` | Name stored files yourself, or keep the client's name in a random folder. |
| `AppendFiles()`, `Reorderable()` | New files go last; users can reorder. |
| `Downloadable()`, `Openable()` | Buttons for stored files. |
| `ImageCropAspectRatio(r)`, `ImageResizeTargetWidth/Height(px)`, `ImageResizeMode("contain" \| "cover" \| "force")` | Crop and shrink PNG, JPEG and still GIF images. Other formats are stored as sent. Images are never enlarged. |
| `Sizes(imaging.DefaultSizes)` | Also save each image in smaller WebP sizes beside the original (`<name>@thumb.webp`, golaravel `storage.PutImage`). See **Image sizes** below. |
| `AllowURL()` | Users may paste an `http(s)` link instead of uploading; the link is stored as the value. |
| `KeepReplacedFiles()` | Don't delete removed files, or a deleted record's files. |

**Image sizes:**

```go
forms.ImageUpload("photo").Directory("products").Sizes(imaging.DefaultSizes).AllowURL()
tables.ImageColumn[*Product]("photo").ImageSize("thumb")
```

- The sizes are made when the file is uploaded (`imaging.DefaultSizes`: 160, 480, 960 and 1600 px wide; `imaging.IconSizes`: 64, 192 and 512 px squares). Sizes wider than the image are skipped. They move with the image when the record is saved and are deleted with it.
- With sizes set, a file must really be a JPEG, PNG, GIF or WebP image. It is stored with the extension of its real format. An SVG is also accepted when the field's types allow it (`ImageUpload` does); it gets no sizes.
- Phone photos are turned upright, and the sizes carry no metadata.
- The field's value is still the original's path. `filament.ImageURL(disk, value, "small")` and `tables.ImageColumn(...).ImageSize("thumb")` give a size's URL, falling back to the original.
- The record's `files` carry a `thumb` link, which the Flutter client uses for previews.
- After changing the sizes, call golaravel `storage.RebuildImageSizes(disk, path, sizes)` for each stored image.

**Links to files:**

- The record endpoint returns `files`: each file field's `value`, `url` and `name`. On a private disk the `url` is a signed link, valid for 30 minutes (`tables.StorageURLTTL`).
- `tables.ImageColumn(...).Disk("public")` turns stored paths into links. List rows carry them in `row_meta[id].images`. Values that are already URLs are shown as they are.
- Call `app.ServeStorage()` so golaravel serves the `/storage/...` links.

`panel.UploadsUsing(fn)` replaces all of this with your own storage. The field then keeps whatever value `fn` returns, and nothing is moved or deleted.

**Relation managers and repeaters:**

- **Relation-manager forms** work the same way. They upload to `POST <resource>/<id>/relations/<relationship>/uploads?field=<name>`, and their form payload returns `files`.
  - Image columns in relation tables send their links in `row_meta`.
  - An upload made for one form can't be used in another.
- **Files inside repeater rows** (nested repeaters too) are saved the same way.
  - A row may keep any file that was in that repeater on the record, so rows can be reordered.
  - Files that are in no row any more are deleted after the save.
  - Errors use the row's key, such as `tracks.1.cover`.
  - `files` lists them under `<repeater>.<field>`.

**Phone layout:** list cards and relation cards show the first image column as a picture next to the title.

The HTML panel's own forms don't use the save step yet.

### Live Reactivity & Dynamic Micro-Swaps

Fields can react in real time without a full page refresh:

```go
forms.Select("discount_type").
    Options(map[string]string{
        "percentage": "Percentage Discount (%)",
        "fixed":      "Fixed Amount ($)",
    }).
    Live(). // Triggers HTMX micro-swap on change
    AfterStateUpdated(func(state any, form *forms.Form) {
        if state == "percentage" {
            // Modify form fields dynamically
        }
    })
```

### Creating a Missing Option from a Select

Users filling in a form can add an option that doesn't exist yet (a new category, a new supplier) from the select itself, without leaving the form. In the Flutter admin the field's picker shows **Create …**, or **Create "typed text"** after a search. A small form opens with the typed text filled in, and when it's saved the new option is added and selected.

```go
// Reuse another resource: its form, validation, create handler and create
// permission. Users who may not create categories don't see the entry.
forms.Select("category_id").Label("Category").
    OptionsUsing(categoryOptions).
    CreateOptionFrom("categories")

// Or a custom form and handler.
forms.Select("tag").OptionsUsing(tagOptions).
    CreateOptionForm(forms.TextInput("name").Required()).
    CreateOptionUsing(func(ctx context.Context, data map[string]any) (forms.Option, error) {
        id, err := tags.Create(ctx, data["name"].(string))
        return forms.Option{Value: id, Label: data["name"].(string)}, err
    })
```

With `CreateOptionFrom`, the target resource's `OnCreate` must report the new id, by calling `filament.SetCreatedID(ctx, id)` or setting `data["id"]`; it becomes the selected value. Its label comes from the field's options, so use `OptionsUsing` or `SearchUsing` (live options) rather than a fixed `Options` map. `CreateOptionLabel("Add supplier")` changes the entry's text (default: "Create <label>").

The API behind it is `GET` and `POST /api/resources/{slug}/form/options/create?field=<name>`. POST answers `201 {"option": {"value", "label"}}`. The resource create API (`POST /api/resources/{slug}`) now also returns the new record's `id` when the handler reports it.

---

### Conditional Sections and Fields (`VisibleWhen`)

`VisibleWhen(field, values...)` shows a section, grid or field only while another field holds one of the values. The web panel and the Flutter admin both check it as the user edits. Hidden components' values are dropped on save and their rules are skipped, so a hidden `Required()` field doesn't block the form.

```go
forms.Select("driver").Options(map[string]string{"stripe": "Stripe", "payhere": "PayHere"}),
forms.Section("Stripe").VisibleWhen("driver", "stripe").Schema(
    forms.TextInput("stripe_key").Password().Required(),
),
forms.TextInput("gift_note").VisibleWhen("gift", "true"), // a toggle holds "true" / "false"
```

Unlike `Visible(func(get) bool)`, which only the server can run, `VisibleWhen` is declarative, so clients can evaluate it.

## 7. Table Builder Engine (`pkg/tables`)

### Column Types Reference

```go
res.Table(func(table *tables.Table[*Product]) *tables.Table[*Product] {
    return table.
        Columns(
            // 1. Text Column
            tables.TextColumn[*Product]("title").
                Label("Product Name").
                Sortable().
                Searchable().
                Weight("bold").
                Copyable(),

            // 2. Formatted Money Text Column
            tables.TextColumn[*Product]("price").
                Label("Price").
                Sortable().
                Money("USD").
                Align("right"),

            // 3. Status Badge Column
            tables.BadgeColumn[*Product]("status").
                Label("Status").
                Sortable().
                Colors(map[string]string{
                    "published": "success",
                    "draft":     "warning",
                    "archived":  "gray",
                }),

            // 4. Boolean Icon Column
            tables.IconColumn[*Product]("is_featured").
                Label("Featured").
                Boolean(),

            // 5. Interactive Inline Toggle Column
            tables.ToggleColumn[*Product]("is_published").
                Label("Storefront Active"),

            // 6. Interactive Inline Select Column
            tables.SelectColumn[*Product]("status").
                Label("Quick Status").
                Options(map[string]string{
                    "draft":     "Draft",
                    "published": "Published",
                    "archived":  "Archived",
                }),

            // 7. Interactive Inline Text Column
            tables.TextInputColumn[*Product]("stock").
                Label("Live Stock"),

            // 8. Image Column
            tables.ImageColumn[*Product]("thumbnail").
                Label("Preview").
                Circular().
                Size(40),
        )
})
```

### Column Controls, Resizing, Sorting & Toggling

Columns can be configured with fine-grained visibility defaults:

```go
tables.TextColumn[*Product]("sku").
    Toggleable().                    // User can show/hide via column picker
    ToggledHiddenByDefault().        // Initially hidden
    Sortable().                      // Click header to sort ASC/DESC
    Searchable().                    // Included in quick table search
    AdvancedSearchable()             // Included in refined facet filters
```

### Filter Suite

```go
table.Filters(
    // Select filter
    tables.SelectFilter[*Product]("status").
        Label("Fulfillment Status").
        Options(map[string]string{
            "pending":   "Pending Processing",
            "shipped":   "Shipped",
            "delivered": "Delivered",
        }),

    // Boolean Ternary filter
    tables.TernaryFilter[*Product]("is_published").
        Label("Storefront Visibility").
        TrueLabel("Published Only").
        FalseLabel("Drafts Only"),

    // Automatic 3-state Trashed filter (injected automatically when SoftDeletes is enabled)
    tables.TrashedFilter[*Product](),
)
```

#### Refined Filters with Live Facet Counts
`tables.RefinedFilter(column)` is a multi-select filter. The chosen values reach `OnList` comma-separated (`filters["status"] == "paid,shipped"`), so match any of them.

Every list response carries live counts for each refined filter: `"facets": {"status": {"paid": 21, "shipped": 38}}`. The Flutter client shows them next to each option. A column's counts apply the search and every other filter, but not the column's own filter, so the other options still show what choosing them would add. A refined filter without `Options` offers the values found in the data, ordered by count; listed options appear in label order.

```go
tables.RefinedFilter("status").Label("Status").Options(orderStatus), // listed values
tables.RefinedFilter("brand").Label("Brand"),                       // values from the data
```

The counts are read through `OnList`, up to `filament.MaxFacetScan` (5,000) matching records per filter; above that the counts are left out. For large tables, count in the database instead:

```go
res.FacetCounts(func(ctx *filament.Context, column, search string, filters map[string]string) (map[string]int, error) {
    return db.CountBy(column, search, filters) // e.g. SELECT column, COUNT(*) ... GROUP BY column
})
```

#### Filters in the Column Headings
```go
panel.ColumnFilters()                 // every resource's list
table.ColumnFilters()                 // one table; ColumnFilters(false) opts it out
```

A button in each heading opens the column, as in a spreadsheet: sorting, and the column's filter. On a phone, where rows are cards, one button lists the columns. The web panel and the Flutter admin work the same way.

- A declared filter moves to the heading of its `Column`. Filters of no shown column stay over the table.
- An `AdvancedSearchable` column without a filter gets one named after it: its options (a badge column's `Labels`) to tick, a range for `Money` and `DateTime`, and a piece of text for the rest. Its value reaches `OnList` as rules of `tables.GetAdvancedSearch(filters)`, so a list that answers the advanced search needs no change. A declared filter still arrives as `filters[name]`.
- A range also asks for the rows that have a value or have none (*Has a value*, *Empty*). For figures zero is none, so a discount of 0 is left out of *Has a value*. They arrive as the rules `has_value` and `no_value`, or `is_not_empty` and `is_empty` for dates; `BuildAdvancedSearchSQL` knows them. The button in From and in To takes the value from a cell of the column that is clicked.
- The box of a text column has the same button: the value that is clicked is searched for at once.
- `table.ListValues("city")` lists all values of a text column with their counts instead of that box. **It is heavy on the server**: each time the filter is opened, every matching record is read (all of them, not up to `MaxFacetScan`) and every value is sent. Use it for columns with few values, or answer `FacetCounts` with a `GROUP BY`; leave names, numbers and notes to the text box.
- Values and counts are read when a column is opened, with `FacetCounts` or else by reading up to `MaxFacetScan` records. The API gives them as `GET …/resources/{slug}?_filter_values={filter}`: `{"values": [{"value", "label", "count"}]}`.
- The refined search is not shown with it. Rules in a saved view or a link still apply; if they are joined by *or*, the list shows the refined search and only its declared filters.

Reports (`NewReport`) always have it, and get every column's value in `ReportQuery.Filters`; `tables.TextFilter` and range filters turn theirs into rules with `Rules(value)`.

Tables made with `reports.NewTable` do this in the browser on the rows they hold; `Plain()` turns it off. For a longer list inside a screen, `reports.LiveList(url, first)` loads a resource's or report's own list there.

#### Refined search on the web
Columns marked `AdvancedSearchable()` can be used in the list's refined search: rules such as *Price between 100 and 200*, joined by and / or. The Flutter admin and the web panel send the same thing, so `OnList` reads it with `tables.GetAdvancedSearch(filters)` in both. The rules a column offers follow its type: text, number (`Money`) or date (`DateTime`); a badge column's labels are offered as a list.

### Lists on phones
Up to 1,024 px wide, each row of a web list is a card, and a Sort button takes the place of the headings. `FoldCards(n)` shows the first `n` filled columns on a card and the rest behind **More**. `reports.Table`, the small table of dashboards and summary pages, does the same from four columns on a phone and five on a tablet.

### Remembering each user's columns
By default the web list keeps a user's columns in the browser. `Panel.RememberColumns(store)` keeps them on the server instead, and downloads then hold the columns the user sees:

```go
panel.RememberColumns(store) // a filament.ColumnStore; nil keeps them in memory
```

### Report pages (`filament.NewReport`)
A report on a page of its own, with everything a resource's list has and nothing to create or edit. The app answers three questions, usually from the same query:

```go
panel.Page(filament.NewReport[Debtor]("reports/who-owes", "Who owes").
    Description("Everyone with money outstanding.").
    Icon("request_quote").Group("Reports").
    Keep("period", "campus").          // the page's own parameters, carried by every link
    DefaultSort("owes", "desc").
    RecordID(func(d Debtor) string { return d.ID }).
    Table(func(ctx *filament.Context, t *tables.Table[Debtor]) *tables.Table[Debtor] {
        return t.Columns(
            tables.ReportColumn("name", "Student", func(d Debtor) string { return html.EscapeString(d.Name) }).Fixed(),
            tables.ReportColumn("owes", "Owes", func(d Debtor) string { return money(d.Owes) }).Number().
                Export(func(d Debtor) string { return fmt.Sprint(d.Owes) }),
            tables.ReportColumn("campus", "Campus", func(d Debtor) string { return html.EscapeString(d.Campus) }).Optional(),
        ).Filters(tables.RefinedFilter("late").Label("How late").Options(bands)).
            RowURL(func(d Debtor) string { return "/admin/students/" + d.ID }).
            FoldCards(6)
    }).
    Rows(func(ctx *filament.Context, q filament.ReportQuery) ([]Debtor, int, error) { … }).   // one page and the count
    Totals(func(ctx *filament.Context, q filament.ReportQuery) (map[string]string, error) { … }). // over every matching row
    FacetCounts(func(ctx *filament.Context, column string, q filament.ReportQuery) (map[string]int, error) { … }))
```

- `ReportQuery` holds the search, the filters, the sort and the page; `q.Refined()` is the refined search.
- A cell function returns HTML, so escape what comes from data. `Export` gives a download the plain value.
- Every column can be hidden but a `Fixed()` one; `Optional()` ones start hidden. Columns sort and take part in the refined search unless they say `Sortable(false)` or `AdvancedSearchable(false)`.
- On a computer a report with many columns scrolls sideways: columns keep their width and the first one stays in view. The scrollbar sticks to the bottom of the window, as on every web list. A button in the toolbar makes the columns as narrow as they go, to see more of them at once; pressed again it gives them their full width. Pressing and holding a row marks it, without opening it, until it is held again. On a phone or tablet each row is a card.
- `Above` and `Below` put the app's own HTML, such as a month picker, around the list.
- Web panel only: the Flutter admin does not show these pages.

### Polling

`Poll` refreshes a list on an interval, like widgets' `PollingInterval`, so a queue stays current without reloading:

```go
res.Table(func(t *tables.Table[*Ticket]) *tables.Table[*Ticket] {
    return t.Columns(/* ... */).Poll("10s") // also "1m" or "500ms" (at least once a second)
})
```

The web list fetches the page again at the URL it is shown at, so the tab, search, sort, filters and page are kept, and swaps only the table (`hx-get`, `hx-trigger="every 10s"`, `hx-select=".filament-table-wrapper"`). A round is skipped while the browser tab is hidden, a row is ticked for a bulk action or the focus is in the table. The client API list answer carries `"poll": "10s"` (also in the table meta); it is left out when the table does not poll.

### Table Actions & Bulk Operations

```go
table.
    // Row Actions
    Actions(
        tables.ViewAction[*Product](),
        tables.EditAction[*Product](),
        tables.DeleteAction[*Product](),
        // Custom Action with Modal Form
        tables.NewAction[*Product]("apply_discount").
            Label("Apply Discount").
            Icon("tag").
            Color("warning").
            RequiresConfirmation().
            Form(forms.New().Schema(
                forms.TextInput("percentage").Numeric().Required().Suffix("%"),
            )).
            Action(func(ctx *filament.Context, record *Product, data map[string]any) error {
                return applyDiscount(record.ID, data["percentage"])
            }),
    ).
    // Bulk Operations
    BulkActions(
        tables.DeleteBulkAction[*Product](),
        tables.NewBulkAction[*Product]("publish_all").
            Label("Publish Selected").
            Icon("check-circle").
            Action(func(ctx *filament.Context, ids []string) error {
                return publishBatch(ids)
            }),
    )
```

A bulk action with `URL` opens a page about the selected records, such as one print page for several orders. The function gets the selected IDs and must check that the user may see them. The list and its selection stay as they are.

```go
tables.BulkAction("print-labels").Label("Print labels").Icon("printer").
    RequiresFeature(mayPrintLabels). // hides it, and refuses the request
    URL(func(ctx context.Context, ids []string) (string, error) {
        return labels.LinkForOrders(ctx, ids)
    })
```

### When someone else got there first

An action's `Handle` can lose a race: another agent took the work, another approver decided the item. Return `filament.ActionConflict(message)` (it may be wrapped) instead of an ordinary error:

```go
tables.Action[*Item]("take").Label("Take").RequiresConfirmation().
    Handle(func(ctx context.Context, it *Item, data map[string]any) error {
        if err := queue.Take(ctx, it.ID); errors.Is(err, queue.ErrTaken) {
            return filament.ActionConflict("Someone else already took this.")
        } else if err != nil {
            return err
        }
        return nil
    })
```

The web panel then goes back to the list (`303`) and shows the message there once, as a notice (a polling table's background refresh neither shows nor uses it up), rather than re-showing the action's page with an error. The client API answers `409` with `{"message": "...", "error": "..."}`. Check for it with `errors.As(err, &conflict)` where `conflict` is a `*filament.ActionConflictError`; any other error keeps its usual answer (`422` with the action's page on the web).

### A message for this run

An action's static `SuccessMessage` can't say how a particular run went. When it ran (whatever it did is kept) and has something to tell the user, its `Handle` returns `filament.ActionNotice(message)` (it may be wrapped):

```go
tables.Action[*Agent]("reassign_all").Label("Reassign all").SuccessMessage("Moved all open work").
    Handle(func(ctx context.Context, a *Agent, data map[string]any) error {
        moved, total := moveAll(ctx, a, data["to"])
        if moved < total {
            return filament.ActionNotice(fmt.Sprintf("Moved %d of %d; %d couldn't move.", moved, total, total-moved))
        }
        return nil
    })
```

**A link to a create form with fields filled in:** `filament.CreateLink("/admin", "adverts", map[string]string{"product_id": id})`, for an action's `URL` or a button elsewhere. The user sees the form and saves it. Passwords, files, disabled fields and names the form doesn't have are ignored.

It is a success, not an error. The web panel goes back to the list (`303`), or to the record when the action was started from its view page, as after any success and shows the message there once, as an info notice (a polling table's background refresh neither shows nor uses it up). The client API answers `200` with `{"success": true, "message": "..."}`, the message in place of the `SuccessMessage`. It works for row actions, header actions and relation row actions. The type is `*filament.ActionNoticeError`.

**On the view page.** A record's web view page shows its runnable row actions (those with a `Handle` runner that `Visible` and `Authorize` allow) as buttons beside Edit. Each opens the action's confirm or form page with `?from=view`: its Cancel and its result go back to the record instead of the list. Link actions (`URL`) and the built-in View, Edit and Delete stay on the list.

### Header actions on the list

Table header actions with a `Handle` runner are buttons above the list (beside *New* and *Import*) that run on the list rather than on a row, e.g. "Generate all barcodes". They take the same options as row actions: `RequiresConfirmation`, `ModalHeading` / `ModalDescription`, a `Form` for input, `Authorize` (called with a zero record), `SuccessMessage`, and gates. The record argument is the zero value.

```go
table.HeaderActions(
    tables.Action[*Product]("barcodes").Label("Generate all barcodes").Icon("heroicon-qr-code").
        RequiresConfirmation().ModalDescription("Adds a barcode to every product without one.").
        Authorize(func(ctx context.Context, _ *Product) bool { return isManager(ctx) }).
        Handle(func(ctx context.Context, _ *Product, _ map[string]any) error {
            return generateMissingBarcodes(ctx)
        }).SuccessMessage("Barcodes generated"),
)
```

- **API:**
  - `POST /admin/api/resources/{slug}/actions/{name}` runs an action;
  - `GET .../actions/{name}/form` returns its form;
  - the resource meta lists only the actions the user may run.
- **Web:** the button opens a confirmation or form page at `/admin/{slug}/actions/{name}`. Running it is a POST that is CSRF-protected.
- **Flutter:** the buttons appear in the list toolbar, or its ⋮ menu on narrow screens. Each one confirms or asks for its form, runs, then reloads the list.
- **Links:** `tables.Action[*Product]("help").Label("Help").LinkTo("/help")` opens a page in a new tab instead of running something.

### Streaming CSV Data Export & Import

Resources support high-performance streaming export:

- **Export**: Triggered via `tables.ExportAction()` or `GET /admin/api/resources/{slug}/export?format=csv`. Streams directly to client with memory efficiency.
- **Export limits**: each user may start 10 server-side exports a minute, with 2 running at a time (background export jobs count until they finish). Over either limit, the export is answered `429` with `Retry-After`. Set the limits with `panel.ExportThrottle(maxPerWindow, window, concurrent)`; `0` turns a limit off. The rate counters use golaravel's rate limit store, so call `ratelimit.SetStore` with Redis when several processes share the limits. `panel.ExportMaxRows(n)` caps the rows of an export collected in the client.
- **Import**: `res.InvokeImportCSV(ctx, reader, fieldMapping)` with automatic schema validation and batch ingestion.

---

## 8. Relationship Managers (`RelationManager`)

Manage one-to-many or many-to-many child relationships directly within a parent resource's View or Edit screens:

```go
type OrderItem struct {
    ID        string  `json:"id"`
    OrderID   string  `json:"order_id"`
    Product   string  `json:"product"`
    Quantity  int     `json:"quantity"`
    UnitPrice float64 `json:"unit_price"`
}

func NewOrderItemsRelationManager() filament.RelationManager {
    rm := filament.NewRelationManager[*Order, *OrderItem]("items")

    rm.Title("Line Items").
        Icon("shopping-cart").
        Table(func(t *tables.Table[*OrderItem]) *tables.Table[*OrderItem] {
            return t.Columns(
                tables.TextColumn[*OrderItem]("product").Label("Product"),
                tables.TextColumn[*OrderItem]("quantity").Label("Qty"),
                tables.TextColumn[*OrderItem]("unit_price").Label("Unit Price").Money("USD"),
            )
        })

    return rm
}
```

Attach to parent resource:

```go
orderResource.Relations(NewOrderItemsRelationManager())
```

`Groups("status")` and `DefaultGroup("status")` on the table add "Group by" on the web, as on a list. While the rows
are grouped, `OnList` gets the group's column as `sort`; it must sort by it, or a group comes in pieces.

A row's actions need the right to edit the parent record. When the parent can't be edited at all, such as an issued
invoice whose payments staff confirm, call `rm.ActionsOnReadOnlyParents()`: the row actions then need the right to see
the parent, and each action's own `Authorize` decides who may run it. Creating, editing, deleting, bulk and header
actions still need the right to edit the parent.

---

## 9. Infolist Engine (`pkg/infolists`)

Infolists define structured, read-only detail views for the `ViewRecord` screen:

```go
res.Infolist(func(info *infolists.Infolist) *infolists.Infolist {
    return info.Schema(
        infolists.Section("Customer Snapshot").Schema(
            infolists.TextEntry("name").Weight("bold"),
            infolists.TextEntry("email").Copyable(),
            infolists.BadgeEntry("tier").Colors(map[string]string{
                "vip":      "success",
                "standard": "gray",
            }),
            infolists.IconEntry("is_verified").Boolean(),
        ),
    )
})
```

Available entries: `TextEntry`, `BadgeEntry`, `IconEntry`, `ImageEntry`, `RepeatableEntry`, `AudioEntry`, `TimelineEntry`.

### Audio entry and audio column

`infolists.AudioEntry` plays a recording on the view page; `tables.AudioColumn` puts a compact player in a list cell. Both read the URL (or a `data:` URI) from the field of the same name, or from `Source`, which also gives the MIME type:

```go
infolists.AudioEntry("recording").Label("Voice note").
    Source(func(record any) (string, string) {
        r := record.(*Call)
        return "/files/" + r.RecordingPath, r.RecordingMime // e.g. "audio/webm"
    })

tables.AudioColumn[*Call]("recording").Label("Voice note").
    Source(func(r *Call) (string, string) { return "/files/" + r.RecordingPath, r.RecordingMime })
```

The player is `<audio controls preload="none">`, so nothing is downloaded until it is played. The URL and type are escaped. When the source is empty nothing is shown. Prefer a URL to a `data:` URI in a list: a `data:` URI puts the whole recording into the page.

### Refreshing an open view page

`Infolist.Poll` refreshes the entries on an interval while the record's page is open, like `Table.Poll` does for a list:

```go
res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
    return il.Poll("5s").Schema(/* ... */)
})
```

The web page swaps only the infolist and skips a round while the browser tab is hidden, the focus is inside or a recording is playing. The Flutter admin skips rounds while something is open above the page or the app is not in front. The client API sends the interval as `"poll"` in the record answer.

### Timeline entry

`infolists.TimelineEntry` shows a record's events as a vertical timeline, newest first, whatever order they come in:

```go
infolists.TimelineEntry("history").Label("History").
    Items(func(record any) []infolists.TimelineItem {
        t := record.(*Ticket)
        return []infolists.TimelineItem{
            {At: t.CreatedAt, Title: "Opened", Body: t.Subject, Color: "gray"},
            {At: t.AssignedAt, Title: "Assigned", Body: "To " + t.AgentName, Color: "info"},
        }
    })
```

Without `Items` it reads a `[]infolists.TimelineItem` from the field of the same name. Each item shows its title, its time as `2006-01-02 15:04` and its body; all text is escaped. `Color` is `success`, `danger`, `warning`, `info`, `primary`, `gray` (the default) or a `#hex` color. With no items the entry says "Nothing yet". `State` (`"sent"`, `"delivered"` or `"read"`) draws ticks after the time, as in a messaging app: one, two, or two blue ones. (For an audit trail of a resource's changes, use `activitylog.TimelineEntry` below.)

### Customers' own domains

`infolists.DomainSetup` shows how to connect a domain the user owns: the steps, and each DNS record with copy buttons. The records come from GoLaravel's `pkg/customdomain`, which also checks them:

```go
domains := customdomain.Config{Target: "app.example.com"}

res.ViewAfterCreate() // open the steps as soon as a domain is added
res.Infolist(func(il *infolists.Infolist) *infolists.Infolist {
    return il.Schema(
        infolists.DomainSetup(func(record any) (string, []customdomain.Record) {
            d := record.(*Domain)
            if d.Active {
                return "", nil // no records: hidden
            }
            return d.Name, domains.Records(context.Background(), d.Name, d.Token)
        }).Then("Come back here and choose Verify."),
    )
})
```

`ViewAfterCreate` works for any resource whose view page says what to do next, and `infolists.Section(…).Description(…)` puts text below a section's heading.

### Extending a resource you did not build

`Table` and `Infolist` replace a resource's builder. To add to a resource built elsewhere (a package's ready-made resource), use `ExtendTable` and `ExtendInfolist`: the function gets what the current builder made and adds to it.

```go
res.ExtendTable(func(t *tables.Table[*Ticket]) *tables.Table[*Ticket] {
    return t.AppendActions(tables.Action[*Ticket]("flag").Label("Flag").Handle(flag))
})
res.ExtendInfolist(func(il *infolists.Infolist) *infolists.Infolist {
    return il.Append(infolists.TextEntry("owner").Label("Owner"))
})
```

`Table.AppendActions` and `Infolist.Append` add after what is already there. A later `Table` or `Infolist` call replaces the builder and its extensions.

---

## 10. Dashboard Studio & Widgets (`pkg/widgets`)

GoFilament includes a rich dashboard studio featuring 9 responsive widget types (the share widget is below):

```go
adminPanel.Widgets(
    // 1. KPI Stats Overview with Sparklines
    widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
        return []widgets.Stat{
            *widgets.NewStat("Total Revenue", "$128,450").
                Description("+14.2% from last week").
                DescriptionIcon("trending-up").
                Color("success").
                Chart([]float64{65, 78, 82, 95, 110, 128}),
            *widgets.NewStat("Active Orders", "42").
                Description("8 awaiting shipment").
                Color("warning"),
            *widgets.NewStat("System Health", "99.98%").
                Description("All clusters nominal").
                Color("info"),
        }
    }),

    // 2. Chart.js Chart Widget
    widgets.NewChartWidget("Fulfillment Trends", widgets.ChartTypeLine).
        Height(300).
        Data(func(ctx *filament.Context) widgets.ChartData {
            return widgets.ChartData{
                Labels: []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
                Datasets: []widgets.ChartDataset{
                    {
                        Label:           "Delivered Orders",
                        Data:            []float64{120, 150, 180, 220, 200, 240, 310},
                        BorderColor:     "#10B981",
                        BackgroundColor: "rgba(16, 185, 129, 0.1)",
                    },
                },
            }
        }),

    // 3. Quick Table Widget
    widgets.NewTableWidget("Recent Urgent Incidents"),

    // 4. Milestone Timeline Widget
    widgets.NewTimelineWidget("Deployment Milestones"),

    // 5. Quick Shortcut Actions
    widgets.NewQuickActionsWidget("Operational Actions"),

    // 6. Progress Targets
    widgets.NewProgressWidget("Monthly Target Completion"),

    // 7. Alert Banner Widget
    widgets.NewBannerWidget("Scheduled Maintenance", "Telemetry ingest will restart at 02:00 UTC."),

    // 8. Percentage Breakdown Widget
    widgets.NewBreakdownWidget("Traffic Source Distribution"),
)
```

---

### Dashboard layout, stat changes and chart formats

The dashboard is a grid **three columns wide** (two on tablets, one on phones), in the web panel and the Flutter admin alike. Each widget takes `Span(n)` columns and widgets fill the rows in `Order(n)` order. Stat rows and banners take the whole width when no span is set.

```go
adminPanel.Widgets(
    widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
        return []widgets.Stat{
            *widgets.NewStat("Sales today", "LKR 125,400.00").
                ChangeBetween(125400, 111800, "vs last Tuesday"). // "+12.2% vs last Tuesday", green
                ChartValues(last14Days).                          // trend line from any numbers
                URL("/app/resources/sales?filter_status=paid"),   // tapping opens the filtered list
            *widgets.NewStat("Returns", "LKR 3,200.00").Change(8, "vs yesterday").LowerIsBetter(), // a rise is red
        }
    }).Order(1),

    widgets.NewChartWidget("Profit and loss", widgets.ChartTypeBar).
        Description("Last 12 months").
        Money("LKR").                                   // axis and tooltips as amounts (or ValueFormat(widgets.FormatPercent))
        Filters(map[string]string{"7d": "7 days", "30d": "30 days", "12m": "12 months"}).
        FilterOrder("7d", "30d", "12m").                // button order (otherwise sorted by key)
        DefaultFilter("12m").
        Span(2).Order(2).
        FilterData(func(ctx *filament.Context, period string) widgets.ChartData {
            return widgets.ChartData{Labels: months, Datasets: []widgets.ChartDataset{
                {Label: "Income", Data: income},
                {Label: "Expenses", Data: expenses},
                {Label: "Net", Type: "line", Data: net}, // bars and a line on one chart
            }}
        }),

    widgets.NewTableWidget("Top products").Span(1).Order(3).
        EmptyText("No sales yet").
        Columns(
            widgets.TableWidgetColumn{Name: "name", Label: "Product"},
            widgets.TableWidgetColumn{Name: "revenue", Label: "Revenue", Format: "money"}, // number, money, percent
        ).
        Rows(func(ctx *filament.Context) []map[string]any {
            return []map[string]any{{"name": "Rice 5kg", "revenue": 125000.5, widgets.RowURL: "/app/resources/products/12"}}
        }),
)
```

- **Stats**: `Change(percent, caption)` or `ChangeBetween(current, previous, caption)` (left out when the previous figure is zero), `LowerIsBetter()`, `ChartValues([]float64)` (or `Chart([]int)`), `URL(...)`.
- **Charts**: `Money(currency)` / `ValueFormat(...)`, `FilterOrder(...)`, `Description(...)`, and per-dataset `Type: "bar"` or `"line"`. In the Flutter admin, hovering or tapping shows the values at that point, or a slice's value and share.
- **Tables**: column `Format` and `Align`, `Description`, `EmptyText`. A row with `widgets.RowURL` opens it. `Wrap: true` shows a long text on several lines, and `Colors: map[string]string{"Rejected": "danger"}` colours values by what they are. In the Flutter admin, `Share` sets how much of the width a column gets, and `HideOnPhone` leaves it out on phones.
- **Breakdowns**: an item with a `URL` opens it.
- **Links** (stat `URL`, table rows, quick actions, banner actions) are panel URLs such as `/app/resources/orders?filter_status=paid&search=rice` or `orders/42`. The Flutter admin opens the resource with those filters (`filter_<name>=` or `filters[<name>]=`) and the search.
- **Every widget** has `Span`, `Order` and `Visible(fn)`, and most have `Key(id)`. In the Flutter admin, tables, breakdowns, progress meters, quick actions and banners are drawn as well as stats and charts. A dismissible banner can be closed for the visit.

#### Choices above the dashboard

`DashboardFilters` puts choices above the widgets that hold for all of them, such as which shop, or real and test figures. A widget reads the choice with `filament.DashboardChoice`:

```go
adminPanel.DashboardFilters(func(ctx *filament.Context) []filament.DashboardFilter {
    return []filament.DashboardFilter{{
        Name: "shop", Label: "Shop", Default: "all",
        Options: append([]filament.DashboardOption{{Value: "all", Label: "All shops"}}, shopsOf(ctx)...),
    }}
})

widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
    return salesStats(filament.DashboardChoice(ctx, "shop"))
})
```

`DashboardChoice` only ever answers one of the options the function gave this user, whatever the address says; otherwise the `Default`, or the first option. A filter with fewer than two options is not shown, and still answers its default. `DescriptionUsing` on charts, tables and breakdowns can say under the heading what is chosen. The choice is in the address as `filter_<name>` on the web. The Flutter admin shows up to three short options as buttons and more as a list, and keeps the choice while the app is open.

### Report popovers: explaining a figure in place

`pkg/reports` can put "how this was worked out" next to any figure. `Info` is a small ⓘ button that opens a panel on click; `Popover` opens a panel when the mouse rests on any text (a table cell, a name), on a tap, or on Enter; `PopoverURL` does the same with a panel fetched from your server the first time it opens.

```go
reports.Tiles(reports.Tile{
    Label: "Collection rate", Value: "95.2%", URL: "/receivables",
    Info: reports.HTML(`<p>Money received in the last twelve months as a share of what was invoiced in them.</p>…`),
})

t.AddRow("1000", "Bank and cash",
    reports.PopoverURL(reports.HTML(esc(amount)), "Bank and cash", "/app/journal/breakdown?account=1000&col=end"))

reports.Popover(reports.HTML(`<a href="/students/view?id=7">Ann Perera</a>`), "Ann Perera", cardHTML)
```

- A tile with `Info` keeps its link; the ⓘ sits beside the link, not inside it, so clicking the ⓘ never follows the link.
- The trigger passed to `Popover` and `PopoverURL` is HTML: escape plain text yourself. A trigger holding a link keeps it: a mouse click follows the link, a tap on a phone opens the panel.
- One panel is open at a time. Escape or a click outside closes it, and focus returns to the trigger.
- A `PopoverURL` source must be on the same origin and answer `200` with `Content-Type: text/html` and an HTML fragment (no page layout). The request carries the session cookie and `X-Requested-With: XMLHttpRequest`. Anything else (an error status, a redirect such as an expired session's login page, another content type) shows "Couldn't load this." with a "Try again" button. A panel that loaded is kept for the rest of the page's life.
- Inside a panel, a `<table>` is laid out as label and right-aligned figure, and a row with `class="rp-strong"` is a total.

#### Formulas, and a working in every cell

`Formula` says which other figures one was worked out from, in words and then with the amounts. A term's `Ref` names where that figure stands: the `Key` of a column (the cell of the same row), or the label of a tile with `Info`. While the panel is open, those places take the colours of the terms, as a spreadsheet colours the cells of a formula. `Working` makes a figure a button that opens a panel on a click, a tap or Enter, and never on hover, so a table can have one in every cell.

```go
f := reports.Formula{Label: "Earned", Value: "31,000.00", Terms: []reports.Term{
    {Label: "Per day", Value: "1,000.00", Ref: "per_day"},
    {Op: "×", Label: "Days", Value: "31", Ref: "days"},
}}
t := reports.NewTable(
    reports.Col{Title: "Per day", Num: true, Key: "per_day"},
    reports.Col{Title: "Days", Num: true, Key: "days"},
    reports.Col{Title: "Earned", Num: true, Key: "earned"})
t.AddRow("1,000.00", "31", reports.Working("31,000.00", "Earned", f.HTML()))

reports.Tile{Label: "Closing", Value: "120", Info: closing.HTML()} // terms with Ref: "Opening" colour that tile
```

In a row that is a link, the figure opens its working and the rest of the row follows the link. `reports.Formulas(a, b)` puts several formulas in one panel, one under the other; a place on the page has the same colour in all of them. Give a term a `Ref` only when that place shows the very same figure. The amounts are texts you give: test that they add up to the figure.

### Choosing a report table's columns

A `reports.Table` can let each reader choose its columns. Give the columns a `Key`, mark the extra ones `Optional`, and add the picker:

```go
t := reports.NewTable(
    reports.Col{Title: "Student", Key: "student"},
    reports.Col{Title: "Per day", Num: true, Key: "per_day"},
    reports.Col{Title: "Campus", Key: "campus", Optional: true},
)
keys, set := reports.ParseCols(r.URL.Query(), "cols") // cols=a,b or cols=a&cols=b
if !set {
    keys = savedChoice(user) // yours to store
}
t.Choose(keys).Picker("/revenue", "cols", r.URL.Query())
```

- With no keys, or none the table knows, the columns that aren't `Optional` are shown; if every column is `Optional`, all are shown. A column with no `Key` is always shown, so tables that don't use keys look exactly as before.
- The Columns control is a GET form to `path` with a box per keyed column. It carries the page's other query values (not `param` or `export`), so filters stay and a download isn't started. Reset sends `param=default`.
- `ParseCols` gives `nil, true` for `cols=default` and for a submit with every box unticked: show the defaults and forget any saved choice. `set` is false when `param` isn't in the query at all.
- `Records`, `CSV` and `XLSX` hold the shown columns only, totals included. `Visible()` returns the shown keys, for saving the choice.

### Profile completeness: `filament.NewSetupChecklist`

Shows an account what is missing in its profile and lets it fill that in one
step at a time: a page of steps, and a dashboard notice with the percentage,
the missing steps and a button. The notice goes away when nothing required is
missing.

```go
profile := filament.NewSetupChecklist("shop-profile", "Shop profile").
	Description("Customers see these details in your shop.").
	Steps(
		filament.NewSetupStep("address", "Address").Icon("map-pin").
			Description("Customers who pick up their order see it.").
			Form(forms.Textarea("address").Label("Address").Required().MaxLength(300)).
			Load(loadAddress).  // func(ctx) (map[string]any, error): the current values
			Done(hasAddress).   // func(ctx) (bool, error): read from your own data
			Save(saveAddress),  // func(ctx, data) error: the validated values
		filament.NewSetupStep("bank", "Bank details").Optional(). // not in the percentage
			Visible(sellsOnline). // also refuses saving
			Form(…).Load(…).Done(…).Save(…),
	)
panel.Page(profile)
panel.Widgets(profile.Widget().Heading("Complete your shop profile").Button("Complete profile").SortBy(-10))
```

Give the Flutter admin a page with the same id:

```dart
AdminPage(
  id: 'shop-profile',
  label: 'Shop profile',
  icon: Icons.fact_check_outlined,
  serverControlled: true,
  builder: (context, admin) => SetupChecklistPage(admin: admin, id: 'shop-profile'),
),
```

A step that is done on a page of its own, such as signing an agreement, has a `Link` in place of `Form` and `Save`: a button
that opens the page. When the user comes back, `Done` is read again.

```go
filament.NewSetupStep("agreement", "Agreement").
	Link(func(ctx *filament.Context) (label, url string, err error) { return "Read and sign", signingLink(ctx), nil }).
	Done(hasSigned),
```

A step's `Visible` should allow only users who may change what it saves: the
others see neither the step nor, when no step is left, the page. File fields
work as on a resource's form. The web engine shows neither page nor notice.

### Share widget

`widgets.NewShareWidget` shows links for the user to pass on (referral links, invites, a public page), each with **Copy link**, **Share** and a **QR code** to scan:

```go
widgets.NewShareWidget("Your referral links").
    Description("Share them anywhere; sign-ups are credited to you.").
    EmptyText("Create a referral link first.").
    Items(func(ctx *filament.Context) []widgets.ShareItem {
        return []widgets.ShareItem{
            {Label: "Newsletter", URL: "https://app.example.com/r/news", Message: "Try Acme free for 14 days", Subtitle: "12 sign-ups"},
        }
    }).
    Span(2) // .WithoutQR() hides the codes
```

- **Share** opens the system share sheet with the `Message` and link: the browser's (Web Share API) on the web, and on other platforms whatever the app sets as `shareLink` (e.g. `share_plus`, see `links.dart`). Without one, it copies the message and link.
- The QR code is drawn by the server (golaravel `pkg/qrcode`): inline SVG on the web; the Flutter admin gets the modules and paints them (tap for a large one), always dark on white so phones scan it.

### Link actions that finish elsewhere

A link action (`Action(...).URL(fn)`) whose flow ends on another site, such as a gateway's onboarding or checkout, can reload the list when the user comes back:

```go
tables.Action[*AccountRow]("onboard").Label("Finish at the gateway").
    URL(func(r *AccountRow) string { return r.OnboardLink }).
    RefreshOnReturn()
```

On the web it opens in a new tab and reloads the page when its tab gets focus again; the Flutter admin opens it through `openLink` and reloads the list (or relation) once the app is back in the foreground (`whenAppResumes` in `links.dart`).

---

## 11. Activity Log & Audit Trail Timeline (`pkg/activitylog`)

GoFilament provides an enterprise audit trail system with zero boilerplate:

### Enabling Audit on a Resource

```go
import "github.com/golaravel/gofilament/pkg/activitylog"

// Attach audit logging to any resource
activitylog.EnableAuditLog(productResource)
```

When attached:
- Every Create, Update, Delete, and Restore action is recorded.
- Intercepts authenticated causer ID, display name, client IP, and User-Agent.
- Generates field-level diffs (`OldValues` vs `NewValues`).

### Embedding Timeline In Infolists

```go
res.Infolist(func(info *infolists.Infolist) *infolists.Infolist {
    return info.Schema(
        // Renders vertical audit timeline with expandable before/after diff inspector
        activitylog.TimelineEntry("activities"),
    )
})
```

### Pre-Configured Standalone Audit Resource

Mount the administrative audit screen to view all system activity:

```go
adminPanel.Resource(activitylog.NewActivityResource())
```

---

## 12. Live Chat, AI Concierge & Multimodal Voice Feature Requests (`pkg/support`)

Updated and significantly enhanced in release **v1.26.0**, `pkg/support` delivers an enterprise-grade AI concierge, seamless live operator escalation, multimodal multilingual voice feature requests, and hierarchical multi-panel / multi-tenant routing.

### Core Concepts & Architecture

```
┌────────────────────────────────────────────────────────────────────────┐
│                   Customer / Mobile / Web Client                       │
│       • Multilingual Chat (English, Sinhala, Tamil, Arabic, etc.)      │
│       • Multimodal Voice Feature Requests (Microphone Audio Stream)    │
│       • Language Preference Cookie (golaravel_support_lang)            │
└──────────────────────────────────┬─────────────────────────────────────┘
                                   │
                                   ▼
┌────────────────────────────────────────────────────────────────────────┐
│             GoLaravel / GoFilament Support Concierge Engine            │
│  ┌──────────────────────────────────────────────────────────────────┐  │
│  │ 1. AI Support Concierge                                          │  │
│  │    • Answers inquiries instantly via Grounded Knowledge Base     │  │
│  │    • Auto-detects escalation triggers ("human agent", "help")    │  │
│  │    • Seamlessly flips mode to ModeLive for human takeover        │  │
│  └──────────────────────────────────┬───────────────────────────────┘  │
│                                     │                                  │
│  ┌──────────────────────────────────▼───────────────────────────────┐  │
│  │ 2. Multimodal Voice Feature Request Processor                    │  │
│  │    • Ingests audio in any language (Sinhala, Tamil, Arabic, etc.)│  │
│  │    • Preserves original audio bytes + Base64 for playback        │  │
│  │    • Transcribes & translates to English for engineering teams   │  │
│  │    • Checks system Knowledge Base:                               │  │
│  │      - If feature already exists: AI explains how to use it      │  │
│  │      - If new feature: rates Feasibility (simple vs complex)     │  │
│  │    • Dispatches real-time alerts to operators                    │  │
│  └──────────────────────────────────┬───────────────────────────────┘  │
│                                     │                                  │
│  ┌──────────────────────────────────▼───────────────────────────────┐  │
│  │ 3. Multi-Panel & Multi-Tenant Support Hierarchy                  │  │
│  │    • Tenant Admin Panels: Scoped to active tenant               │  │
│  │    • Super Admin Panels: Platform-wide visibility & monitoring    │  │
│  │    • Upstream Escalation: Tenant Admins can escalate to Super    │  │
│  └──────────────────────────────────────────────────────────────────┘  │
└────────────────────────────────────────────────────────────────────────┘
```

- **`Ticket`**: Represents a support inquiry or feature request with `Category` (`support`, `feature_request`, `bug`, `billing`), `Status` (`open`, `pending`, `escalated`, `resolved`, `closed`), `Mode` (`ai`, `live`), `Priority`, `TenantID`, `PanelID`, and `Feasibility` (`simple`, `complex`, `existing_feature`).
- **`VoiceRecording`**: Preserves original voice audio buffer (`AudioData`), web player payload (`AudioBase64`), original transcript, and English translation.
- **`KnowledgeBase`**: Pre-seeded knowledge repository containing system capabilities up to `v1.25.0`.
- **`LanguageCookieName`**: `"golaravel_support_lang"`, persisting customer language across sessions.
- **`ScopeSuperAdmin` vs `ScopeTenantAdmin`**: Configures whether the panel views all tickets globally or scopes to tenant records with upstream escalation.

### AI Provider & Speech Processor (required since GoLaravel v1.39.0)

The chat's replies come from an AI provider, and voice requests are transcribed by a speech processor. Neither has a default: the keyword replies and sample transcriptions of earlier versions are gone. Set both when you build the support resource:

```go
import (
    "log"
    "os"

    "github.com/golaravel/gofilament/pkg/support"
    "github.com/hmmdlthf/golaravel/pkg/ai/anthropic"
)

claude, err := anthropic.New(anthropic.Config{APIKey: os.Getenv("ANTHROPIC_API_KEY")})
if err != nil {
    log.Fatal(err)
}
// Any OpenAI-compatible transcription endpoint.
speech, err := support.NewHTTPSpeechProcessor(support.HTTPSpeechConfig{
    URL:    "https://api.openai.com/v1/audio/transcriptions",
    APIKey: os.Getenv("OPENAI_API_KEY"),
    Model:  "whisper-1",
})
if err != nil {
    log.Fatal(err)
}

panel.Resource(support.NewSupportResource(
    support.WithProvider(claude),
    support.WithSpeechProcessor(speech),
))
```

- **Where they are set.** The panel's chat routes (`/api/support/...`) use the default service, `support.GetDefaultService()`. The resource's row actions (Reply, Escalate to Live, Escalate to Super Admin, Resolve) run on the service given with `support.WithService(svc)`; without it, on the default service when that keeps the resource's store, else on a service of their own over that store. `WithProvider` and `WithSpeechProcessor` set both. The default service is shared by the whole process, so with several panels you need the options on one resource only; if several resources pass them, the last one built decides.
- **Without the resource**, set them on the default service yourself: `support.GetDefaultService().SetProvider(claude)` and `.SetSpeechProcessor(speech)`. A provider registered with GoLaravel's `ai.Register` is also used when the service has none of its own.
- **Without a provider**, every message is handed to a person: the ticket goes to live mode with status `escalated`, the user gets a system notice, and `auto_escalated` is `true` in the API response.
- **Without a speech processor**, a voice request fails with an error that wraps `support.ErrVoiceNotConfigured` (test it with `errors.Is`) and opens no ticket. `POST /api/support/voice-feature` answers `500` with `speech processing failed: support: voice is not set up`.
- **Your own drivers.** `support.Provider` is one method, `Complete(ctx, ai.Request) (*ai.Response, error)`. `support.SpeechProcessor` is one method, `ProcessVoice(ctx, audioBytes, mimeType, hintLang) (originalText, englishText, detectedLang, err)`.
- **Failures.** A failed provider call shows the user a system notice, never invented text. To log such failures, listen for `*support.ErrorEvent` with `support.GetDefaultService().OnEvent(...)`.
- **In tests**, use GoLaravel's `ai.NewFake(&ai.Response{Text: "..."})` as the provider and a stub `SpeechProcessor`.

The assistant hands a chat to a person, records a bug or records a feature request by calling tools; it no longer looks for keywords in the message. Token budgets, the product description given to the assistant and storing recordings on a disk are set on the service (`SetBudget`, `SetAbout`, `SetDisk`); see GoLaravel's `docs/support-chat.md` and `docs/ai.md`.

### Conversation and replies

A ticket's view page shows its **Conversation**: every message with its sender (Customer, Assistant, Agent or System) and time, newest first. It is an infolist timeline, so the Flutter admin's view page shows it too. The assistant's answers show their lists and bold words, as in the customer's chat (`infolists.TimelineItem.Formatted`). An open ticket refreshes every 5 seconds and the ticket list every 10.

**Ticks.** Staff replies show one tick (sent), two (delivered to the customer's chat) or two blue ones (seen), and the customer's chat shows the same for their messages once a person has the conversation: delivered when the ticket list loads them, seen when someone opens the ticket. Opening a conversation that only the assistant has leaves no ticks. This needs a store with `MarkReceipt` (GoLaravel's `ReceiptStore`): the memory store, `SQLStore` and `sqlstore` have it (`sqlstore` keeps it in the ticket's document, so there is nothing to migrate). With another store no ticks are shown.

**Reply** is a row action on live tickets that are still open (not resolved or closed). It asks for a message and posts it as the signed-in user with the service's `SendAgentMessage`: the sender name is `filament.UserLabel`'s name (the user's `GetName()`, or the `name` of its `ToMap()`, as `filament.PanelUser` has), else its identifier; the role is `super_admin`, `tenant_admin` or `support_agent` by the resource's scope. The ticket goes to `pending`, and the customer's open chat shows the reply live. It is on the list's rows and on the ticket page, and anyone who may open the ticket in that panel may reply; add an `Authorize` through `WithExtension` and `res.ExtendTable` to narrow it. The list's View button opens the ticket under the panel's own path.

### Extending the support resource

`support.WithExtension(fn)` runs `fn` on the finished resource, after everything `NewSupportResource` set up, in the order the options were given. Add row actions and view entries with `res.ExtendTable` and `res.ExtendInfolist` (see "Extending a resource you did not build"); `res.Table` or `res.Infolist` would replace the support resource's own. The agent desk adds its "Assigned to" entry, assignment history, walks and the Hand over / Reassign actions this way:

```go
panel.Resource(support.NewSupportResource(
    support.WithProvider(claude),
    support.WithExtension(d.Extension()), // d is a *desk.Desk
))
```

### Panel Configuration & Hierarchy

```go
import (
    "github.com/golaravel/gofilament/pkg/filament"
    "github.com/golaravel/gofilament/pkg/support"
)

// 1. Configure Super Admin Panel (Platform Hub)
superAdminPanel := filament.NewPanel("super_admin").
    Path("/super-admin").
    SuperAdminSupport(). // Enables cross-tenant global support visibility
    Resource(support.NewSupportResource(
        support.WithScope(support.ScopeSuperAdmin),
    ))

// 2. Configure Tenant Admin Panel (Customer Portal with Upstream Escalation)
tenantAdminPanel := filament.NewPanel("admin").
    Path("/admin").
    TenantAdminSupport("super_admin"). // Scoped to tenant, escalates to super_admin
    Resource(support.NewSupportResource(
        support.WithScope(support.ScopeTenantAdmin),
        support.WithTenantScoping(true),
        support.WithSuperAdminPanelID("super_admin"),
    ))
```

### Multimodal Voice Feature Request Ingestion

```go
service := support.GetDefaultService()

// Ingest voice recording in Sinhala, Tamil, Arabic, English, etc.
ticket, aiReply, err := service.SubmitVoiceFeatureRequest(ctx, support.VoiceFeatureRequest{
    AudioBytes:      audioBytes,
    MimeType:        "audio/webm",
    DurationSeconds: 12.4,
    Language:        "si", // Sinhala
    UserKey:         "user_102",
    UserName:        "Kasun Perera",
    UserEmail:       "kasun@example.lk",
    TenantID:        "tenant_colombo",
    PanelID:         "admin",
})

// Needs a speech processor; without one err wraps support.ErrVoiceNotConfigured.
// ticket.Voice.AudioData contains the original preserved audio
// ticket.Voice.OriginalText contains the transcript
// ticket.Voice.TranslatedEnglish contains the English text, when the speech processor returns one
// ticket.Feasibility is set when the assistant records the request ("simple", "complex" or "existing_feature")
// aiReply.Content contains the assistant's reply in the user's language
```

### Support REST API Endpoints (deprecated)

> **Deprecated.** The `<panel>/api/support/*` routes keep working for people who are signed in to the panel, but new clients should use the help chat at `<panel>/api/help` (see "Help chat and walkthroughs in the Flutter admin"). They will not get new features.
>
> Everyone reaches only their own tickets. `Panel.SupportStaff(func(ctx) bool)` names who may read, answer and escalate the others in their scope; without it nobody may.

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/admin/api/support/tickets` | `GET` | List tickets (tenant-scoped or super-admin global) |
| `/admin/api/support/message` | `POST` | Send message with automated AI response and auto-escalation |
| `/admin/api/support/voice-feature` | `POST` | Ingest voice feature request in any language |
| `/admin/api/support/audio/:id` | `GET` | Stream preserved audio recording for playback |
| `/admin/api/support/escalate` | `POST` | Escalate ticket to live agent or upstream super admin panel |
| `/admin/api/support/language` | `POST` | Set persistent `golaravel_support_lang` cookie |
| `/admin/api/support/knowledge` | `GET` | List known system features and capabilities |

---

## 13. Flutter Multiplatform Client Architecture (`pkg/flutterclient`)

When a panel runs with `.Engine(filament.EngineFlutter)`, it powers native mobile and desktop clients via a unified JSON REST API.

### REST API Endpoints

| Endpoint | Method | Description |
|---|---|---|
| `/admin/api/schema` | `GET` | Complete metadata: brand, theme colors, navigation items, resources, locales, account placement, `workflow_maps` |
| `/admin/api/maps/{id}` | `GET` | A [workflow map](#workflow-maps): blocks, tasks and arrows the user may open |
| `/admin/api/resources/{slug}` | `GET` | List records with search, pagination, sort, and filters |
| `/admin/api/resources/{slug}` | `POST` | Create a new record |
| `/admin/api/resources/{slug}/{id}` | `GET` | Retrieve single record details |
| `/admin/api/resources/{slug}/{id}` | `PUT` | Update record |
| `/admin/api/resources/{slug}/{id}` | `DELETE` | Delete record |
| `/admin/api/resources/{slug}/restore` | `POST` | Restore soft-deleted record |
| `/admin/api/resources/{slug}/force-delete` | `POST` | Permanently delete record |
| `/admin/api/resources/{slug}/export` | `GET` | Stream CSV data export |
| `/admin/api/locale/switch?lang={code}` | `POST` | Switch session locale (returns directionality, dictionary, flag) |
| `/admin/api/translations?locale={code}` | `GET` | Fetch translation dictionary |
| `/admin/api/version` | `GET` | Version and BuildID check |
| `/admin/api/tenants` | `GET` | List available tenant workspaces |

### Flutter Client Key Architecture

1. **`ResponsiveLayout`**: 
   - Screen width < 640px: Material 3 Bottom Navigation bar, full-screen card feeds with zero horizontal scroll, and a circular FAB modal trigger for pagination.
   - Screen width >= 1024px: High-density data grid tables, column resize/sort/toggle handles, and topbar navigation.
2. **Account Entrypoint Exclusivity**:
   - `header`: Circular avatar button in top header opens a floating bottom sheet (`AccountModalSheet`).
   - `bottom_bar`: Dedicated tab in bottom navigation opens a full `AccountHub` screen.
3. **Directionality Mirroring (Zero External Packages)**:
   - Root application wraps tree with `Directionality(textDirection: isRTL ? TextDirection.rtl : TextDirection.ltr)`.
   - Layout automatically mirrors AppBars, icons, grids, padding, and dialogs when switching between English and Arabic.

### Infolists in the client API

A resource with an infolist sends it as data, and the client draws it. `GET /admin/api/resources/{slug}/{id}` answers `data` and `relations` as before, plus:

- `"infolist"`: a list of entry maps, built for this record and this user (an entry hidden for the record is left out).
- `"poll"`: how often to refresh the open page (`"5s"`), when `Infolist.Poll` is set.
- `"row"`: the row meta of this one record (`update`, `delete`, `actions`, `links`), so a view page shows the same actions the list does.

`/api/schema` adds `has_infolist: true` to each resource that has an infolist, and `badge` (the navigation badge text for the signed-in user) to a resource that has one. A list answer adds `badge` next to `poll`, so the client can refresh the badge without reloading the schema. `row_meta[id]` adds `display` (`{column: text}` for columns whose text is computed by `Value(...)` or a format function) and `audio` (`{column: {url, mime}}` for `tables.AudioColumn` columns that have a source).

Every entry map has `name`, `type` and `label`:

| `type` | Go | Other fields |
| :--- | :--- | :--- |
| `text` | `TextEntry` | `value` (already formatted), `weight`, `copyable` |
| `badge` | `BadgeEntry` | `value`, `color` |
| `icon` | `IconEntry` | `value` (bool with `Boolean()`, else the icon name), `boolean` |
| `image` | `ImageEntry` | `url` (the field value as is; it is not signed for private disks), `circular` |
| `repeatable` | `RepeatableEntry` | `columns`, `items` (a list of lists of entry maps) |
| `section` | `Section` | `heading`, `columns`, `entries` (a list of entry maps) |
| `audio` | `AudioEntry` | `url` (the audio endpoint below), `mime` |
| `timeline` | `TimelineEntry` | `items`: `[{at (RFC 3339), title, body, color, state?}]`, newest first; `state` is `sent`, `delivered` or `read` (ticks). A timeline with an `Items` func always sends `items` (`[]` when empty); one with no `Items` func and no items is left out |
| `assignee` | desk "Assigned to" | `agent` (name), or `waiting: true` |
| `sources` | desk Approvals sources | `items`: `[{words, audio_url}]`. There is no MIME type; the client reads it from the audio response's `Content-Type` |

An entry describes itself by implementing `infolists.APIEntry` (`APIData(ctx, record) (map[string]any, bool)`; `false` hides it for that record). An entry that does not (a custom entry of your own) is sent as a `text` entry with the record's field of the same name, and left out when that is empty. The API never sends HTML.

**Audio endpoint.** `GET /admin/api/resources/{slug}/{id}/audio/{name}` (with `?index=i` for an entry with several recordings, such as `sources`) serves one recording. It finds the record with the resource's own Find as the signed-in user, then the infolist `audio` or `sources` entry, or the table `audio` column, called `name`, and calls its `Source`. A record the user may not open, an unknown entry and an empty source all answer `404`.

- A `data:` URI is decoded and served as bytes; an `http(s)` URL answers `302` to it.
- With `link=1` (after the same rights check) an `http(s)` source answers `200` with `{"url": "<source>"}` and `Cache-Control: private, no-store` instead of the redirect, so a client that must not follow a redirect with its credentials (the Flutter web build) can play the URL itself. A `data:` source ignores `link` and is served as bytes. Without `link=1` nothing changes.
- Only `audio/*` types are served; any other type goes out as `application/octet-stream`. Every answer carries `X-Content-Type-Options: nosniff` and `Content-Security-Policy: sandbox`.
- An id or entry name that contains `/` is not supported (the router splits on it).
- The list answer's `data` array still serialises the whole record. Keep recording bytes out of JSON-visible fields (tag them `json:"-"`), or every list poll carries them.

### Flutter admin: view page, tabs, polling and notices

- **View page.** A resource with an infolist (`has_infolist`) opens a record view from a row tap in the table, the card list, the grid and the board. The page draws the infolist by entry `type` (cards in a grid by `columns`, a player for `audio`, a newest-first list for `timeline`, "Assigned to: name" or "Waiting" for `assignee`, quoted words with a player for `sources`; an unknown type shows its `value`). The app bar has Edit (when `row.update`), the row actions and Delete (when `row.delete`); the record reloads after an action. A resource whose entries are all hidden for the record shows "No details", and a record that is gone or no longer allowed shows "This record is no longer available" and goes back to the list, which refreshes. A resource without an infolist keeps the read-only form. `/edit` always opens the form, and the edit form has a View button when the resource has an infolist.
- **Recordings.** The player fetches nothing until play is pressed, then plays the bytes it fetched with the client's own authenticated connection. It asks with `link=1`, so a recording stored at an `http(s)` URL is streamed from that URL directly, with no panel credentials. When it cannot play (a network error, webm on Safari, a recording that is gone), it shows "Can't play this recording here" and offers Download when it has a URL.
- **Tabs.** A resource with `Tabs(...)` shows a tab bar with each tab's label and badge. The first tab is applied from the very first fetch (`filter_<key>=<value>`), switching resets to page 1 and keeps search and sort, and the active tab is saved with the saved views.
- **Polling.** When the list answer carries `poll` (for example `"15s"`), the list refetches itself on that interval with the header `X-Filament-Poll: 1`. A round is skipped while rows are selected, while a dialog or another route is above the list, and while the app is in the background. An answer that arrives after a tab or search change is dropped.
- **Notices.** An action's `200 {"success": true, "message"}` shows the message as an info notice. A `409 {"message"}` (`filament.ActionConflict`) shows the message as a notice, not an error, and reloads the list or the view.
- **Computed labels and badges.** Cells use `row_meta[id].display[column]` when it is there. The side navigation shows each resource's `badge` and updates it from every list answer, polls included.
- **Links.** A link in `row_meta[id].links` that points at `/admin/{slug}/{id}` (optionally `/view` or `/edit`) of a known resource opens that record in the app (the view page when the resource has an infolist, else the form). My work's `open` action is one. Any other link opens externally.

### Printing receipts, tickets and labels from the Flutter admin

`Printing` prints pages made by golaravel's `pkg/printing`:

```dart
final way = await Printing.instance.printPage(html, role: 'receipt', openDrawer: paidInCash);
```

On a device that uses [TraySpool](https://github.com/hmmdlthf/trayspool) the page's receipts go to the printer of that
role (`receipt`, `kitchen`) without a dialog. Anywhere else, or while TraySpool is not running, the browser's print dialog
opens. A printer that refuses throws a `PrintException` whose message can be shown. Each device chooses on the
`PrintersPage`; until then the app never looks for TraySpool, so browsers do not ask people for access to it.

```dart
AdminPage(id: 'printers', label: 'Printers', builder: (_, admin) => const PrintersPage())
```

`PrintRoll` builds a receipt in the app, with the same layout as `printing.Roll`, for what has to print without a server.

### The Flutter admin as a desktop app

`flutter/gofilament_desktop` runs the same pages as an app for Windows. It asks for the panel's address once, opens links in the browser, and prints receipts and labels by itself: nobody installs TraySpool or allows a site.

```dart
import 'package:gofilament_desktop/gofilament_desktop.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(GoFilamentDesktop(
    name: 'My Shop',
    panelPath: '/app',
    hint: 'myshop.example.com',
    pages: appPages, // the same list the browser's main.dart uses
  ));
}
```

Build it with `flutter build windows -t lib/main_desktop.dart`, with `trayspool_core.dll` next to the `.exe` (from TraySpool: `go build -buildmode=c-shared -o trayspool_core.dll ./cmd/trayspool-core`). What the app cannot print itself opens in the browser with its print dialog. Links and pictures the panel sends as paths work through `linkBase`. An app with its own start-up can call `Printing.instance.useBuiltIn(open)` instead.

### Help chat and walkthroughs in the Flutter admin

A Flutter panel with support turned on shows a floating help button on every screen. It opens GoLaravel's support chat (a window anchored to the corner on wide screens, which can be made bigger, and a full-height sheet on phones). The chat shows the assistant's steps and its answer as it is written. Closing it keeps the conversation. The assistant answers "where is it / how do I" questions with a walkthrough that opens screens and highlights the admin's controls; anything else is handed one panel up.

**Setup**

```go
svc := support.NewService(store)
support.SetDefaultService(svc) // BEFORE registering any panel: each panel captures it
svc.SetDefaultPanel("admin")

shop := filament.NewPanel("shop").Path("/shop").Login().
    EnableSupport().
    EscalateTo("admin").      // the panel that receives this panel's live escalations
    TokenValidator(validate) // the Flutter admin signs in with a bearer token

admin := filament.NewPanel("admin").Path("/admin").Login().EnableSupport().TokenValidator(validate)

g, err := guide.New(guide.Config{
    Store:   guide.NewMemoryStore(),
    Support: svc,
    Screens: filament.GuideScreens(admin, shop), // build the panels first
    CanOpen: filament.GuideCanOpen,
    Details: filament.GuideDetails,
})
svc.SetGuide(g)
admin.SupportGuide(g)
shop.SupportGuide(g)
```

- **Order matters.** `support.SetDefaultService` must be called before the panels are registered, because each panel captures the default service at registration. A support-enabled panel with no default service mounts nothing and sends no `chat_url`. Likewise `Panel.SupportGuide(g)` must be called before the panel is registered: called later, no guide is mounted and no `guide_url` is sent.
- **Mounts.** Each support-enabled panel mounts GoLaravel's chat at `<panel>/api/help`. `Panel.SupportGuide(g)` mounts the guide at `<panel>/api/help/guide`, and only when the chat mounts.
- **Bearer only.** Both mounts accept the panel's bearer token, never a session cookie (the panel ignores cookies under `<panel>/api`, so a browser session cannot reach them). They send the same CORS headers and answer the same `OPTIONS` preflight as the rest of the panel API. Every refusal (signed out, or a panel access refusal) answers `401`.
- **Identity.** The chat user's key is `<panelID>:<user identifier>`, so one person's tickets in two panels stay apart; a ticket opened through one panel's `/help` is not listed or opened through another's. The tenant is the panel's active tenant and the panel is the panel ID.
- **Schema.** `GET /api/schema` carries `support.chat_url` (`<panel path>/api/help`) and `support.guide_url` (`<panel path>/api/help/guide`). Each key is absent when its mount is off. `support.chat` has the words of a new chat (below).

**The words of a new chat.** `Panel.HelpChat` sets the title, the greeting and the questions to press, for the web panel and the Flutter admin alike:

```go
panel.HelpChat(filament.HelpChat{
    Intro: "I can explain a figure, find a screen, or show you the way.",
    Suggestions: []filament.HelpSuggestion{
        {Text: "Which customers still owe money?", Icon: "search"},
        {Text: "Show me how to close a month", Icon: "way"},
        {Text: "Something looks wrong", Icon: "flag"},
    },
})
```

`Title` and `Hello` can be set too. The icons are `search`, `way`, `flag`, `book` and `chat` (the default). Write the texts in English and give other languages with `Panel.Words`. Without `Suggestions` a few general ones are shown, with an empty list none. The chat's colours and font are the panel's own, in light and dark; there is nothing to set.

**Escalation**

- `Panel.EscalateTo(panelID)` names the panel that receives this panel's live escalations; `GetEscalationTarget()` reads it. `TenantAdminSupport(id)` sets the same target.
- `filament.SupportParent(ctx, ticket)` is the support service's parent hook. It is installed when the first support panel registers and answers the escalation target of the ticket's own panel (or `""`, so the service default applies).
- An app's own `svc.SetParent(...)` called after the panels are registered wins. It may fall back to the panel rule:

```go
svc.SetParent(func(ctx context.Context, t *support.Ticket) string {
    if t.Priority == "urgent" {
        return "platform"
    }
    return filament.SupportParent(ctx, t)
})
```

**Partners who answer first**

`support.NewInbox` is a small screen for a company that answers its own customers before you do. Give each its own target, tell customers who answers, and put the screen on the partners' panel:

```go
svc.SetParent(func(ctx context.Context, t *support.Ticket) string {
    if id := partnerOf(ctx, t.TenantID); id != "" {
        return "partner:" + id
    }
    return filament.SupportParent(ctx, t)
})
svc.SetAnswerer(func(ctx context.Context, t *support.Ticket) string { return partnerName(ctx, t.TargetPanel) }) // "" is your team

inbox, err := support.NewInbox(support.InboxConfig{
    Service:  svc,
    Target:   func(ctx *filament.Context) string { return "partner:" + ctx.Tenant() },
    Allow:    func(ctx context.Context, target string, t *support.Ticket) bool { return stillTheirs(ctx, target, t.TenantID) },
    Customer: customerName,
    PassTo:   "platform", PassName: "Acme",
})
partners.Resource(inbox.Resource)
partners.Widgets(inbox.Widget()) // who waits, on the dashboard
```

- They see only conversations handed to them, never one the assistant still has. Every read and action asks `Target` and `Allow` again.
- **Pass to Acme** moves the conversation with an optional note, which the customer doesn't see. Your support screen shows it under *Why it was handed over*.
- Your own support screen shows every conversation, theirs too. To take over what waits too long, compare `support.WaitingSince(t)` and call `svc.PassOn`.

**Walkthrough screens**

`filament.GuideScreens(panels...)` lists the screens for `guide.Config.Screens`; `filament.GuideCanOpen` is the matching `CanOpen`.

| Screen path | Key |
| :--- | :--- |
| `<panel path>/` | `<panelID>.dashboard` |
| `<panel path>/resources/<slug>` | `<panelID>.resources.<slug>` |
| `<panel path>/resources/<slug>/new` | `<panelID>.resources.<slug>.new` |
| `<panel path>/pages/<id>` | `<panelID>.pages.<id>` |

`Screen.Panel` is the panel ID. Only Flutter client pages become page screens, and a `/new` screen needs the resource to have a form. Record view and edit screens are not registered. `GuideCanOpen` reuses the panel's own visibility rules (the schema's resource listing, the create ability, the client page's visibility), so a walk never opens what the user could not open. Without a panel context in `ctx` it allows only the viewer's own dashboard.

`filament.GuideDetails` is the matching `Details`: it lets the assistant read what is on a screen before it asks the user. For the dashboard it lists the widgets (type, heading, stat and column labels), for a list its place in the menu, columns, filters, tabs and actions, and for a form its fields, required marks and the options declared in the code. It lists only what the user may see, and **names, never values**: no record, number, default or option read from data goes to the AI provider. Labels are sent as they are, so keep customer data out of headings and labels.

**The user's requests.** With a request queue (`requests.Queue.Attach`), the chat has a **Requests** tab where users follow the problems and features they reported. Nothing to set up in the panel.

**Fresh chats.** The admin starts a fresh chat for each user, tenant and language, so the next person to sign in on a device never sees the previous thread.

**Mark names**

The admin marks its own controls so a walk can point at them. The names are stable.

| Area | Marks |
| :--- | :--- |
| Navigation | `nav.dashboard`, `nav.resources.<slug>`, `nav.pages.<id>` |
| List | `list.<slug>.create`, `list.<slug>.search`, `list.<slug>.filters`, `list.<slug>.tab.<key>`, `list.<slug>.header.<action>`, `list.<slug>.row.menu`, `list.<slug>.row.<action>` |
| Form | `form.<slug>.<field>`, `form.<slug>.save`, `form.<slug>.cancel` |
| Record view | `view.<slug>.<action>` |

Only navigation, search, filters, tabs and cancel are marked safe. Save, row actions, header actions and view actions are not, so a walk stops at "Press it" before them. Password and obscured fields are marked private. Header actions that sit in the overflow menu (always the case on phones) carry no marks, and neither do workflow-map entries or the form's close button.

**Locations the admin reports** (after the panel path): `/`, `/resources/<slug>`, `/pages/<id>`, `/maps/<id>`, and for screens pushed above the shell `/resources/<slug>/new`, `/resources/<slug>/<id>` and `/resources/<slug>/<id>/edit`. The browser hash stays list-level, except in a panel with `BrowserTabs` or `PagesInLayout`, where the hash names the open record.

**Microphone permission (voice messages)**

The generated client scaffold creates no native folders, so add these yourself:

- Android, `android/app/src/main/AndroidManifest.xml`: `<uses-permission android:name="android.permission.RECORD_AUDIO"/>`
- iOS, `ios/Runner/Info.plist`: `NSMicrophoneUsageDescription` with the reason shown to the user.
- macOS, `macos/Runner/Info.plist`: `NSMicrophoneUsageDescription`; and in `DebugProfile.entitlements` and `Release.entitlements`: `com.apple.security.device.audio-input` set to `true`.

**Requirements and checks.** The Flutter admin now needs Flutter 3.38 or later and Dart 3.10 or later (`file_picker` moved to ^12, which GoLaravel's `flutter_secure_storage` forces). The Linux desktop build needs the gstreamer development packages (`audioplayers_linux`). The Android build was not checked in this slice. See `examples/desk` for a working two-panel setup (`admin` and `shop`, with Cara's token `tok-cara`).

### Help chat and walkthroughs in the web panel

An answer can take a minute or more, and is streamed to the page. Give the server a `WriteTimeout` that long, or extend the deadline for `<panel>/help/` and `<panel>/api/help/` (`http.ResponseController`).

A web-engine panel with support turned on shows the same help chat on every signed-in page: GoLaravel's chat widget, a floating button in the corner, in the page's language and text direction. With `SupportGuide(g)` the assistant's walkthroughs run on the web pages too. The setup is the one above; nothing else is needed.

**Mounts.** Next to `<panel>/api/help`, a web panel mounts the chat at `<panel>/help` and, with a guide, the guide at `<panel>/help/guide`. These sign in with the panel's session cookie, not a bearer token, and send no CORS headers: only the panel's own pages call them. A request that changes something must come from the panel's own origin and carry the panel's CSRF token, as `X-XSRF-TOKEN` (what the widget sends, read from the page's `<meta name="csrf-token">`) or `X-CSRF-TOKEN`; otherwise it is refused with `403`. Signed out, every call is `401`. Flutter-engine panels do not get these mounts. Neither does a panel with a resource or page slugged `help`, which owns `<panel>/help/...`: it keeps that resource, logs a warning and shows no widget; its Flutter chat at `<panel>/api/help` is unaffected.

**One ticket for both admins.** The web mount resolves the same user as `<panel>/api/help` (user key `<panelID>:<user>`, the same tenant), so a conversation started in the Flutter admin continues on the web pages and back. Both chats show the user by `filament.UserLabel(u)`: `GetName()` / `GetEmail()`, else the `name` and `email` of `ToMap()` (a `filament.PanelUser`'s `Name` and `Email`), else the login.

**The page.** Signed-in pages carry the `csrf-token` meta tag and the widget; sign-in, password-reset and other signed-out pages carry neither, nor do pages shown to a user the chat would refuse (the verify-email notice, for example).

**Screen addresses.** Walkthrough screens (`GuideScreens`) use the Flutter admin's addresses. A web panel answers them too: `<panel>/resources/<slug>` shows the same list as `<panel>/<slug>`, and `<panel>/resources/<slug>/new` the same form as `<panel>/<slug>/create`, with the same checks. They are the pages themselves, not redirects, because the guide checks the page address, and the resource's sidebar link shows as active on them. Only panels with support turned on get them, and not a panel with a resource or page slugged `resources`.

**Marks.** The guide only sees elements marked `data-guide="<key>"`. The web panel marks its own controls with the Flutter admin's names:

| Where | Key |
|---|---|
| Sidebar | `nav.dashboard`, `nav.resources.<slug>`, `nav.pages.<id>` (a Flutter page's ID, else the page slug) |
| List | `list.<slug>.search`, `list.<slug>.create`, `list.<slug>.header.<action>`, `list.<slug>.tab.<key>`, `list.<slug>.filter.<name>`, `list.<slug>.row.<action>` (first row only) |
| Create and edit forms | `form.<slug>.<field>`, `form.<slug>.save`, `form.<slug>.cancel` |
| Record view | `view.<slug>.edit`, `view.<slug>.<action>` |
| Action confirm page | `action.<slug>.<action>.<field>`, `action.<slug>.<action>.run`, `action.<slug>.<action>.cancel` |

Navigation links (sidebar, tabs, Cancel, New, Import, View, Edit, and actions that open the panel's confirm page) are safe: the guide may follow them. Buttons, such as Save, are commits: the guide never presses one without the user's "Press it". Every other action link, including any with its own URL (an impersonate or delegated link, say), carries `data-guide-commit`, because following it may act straight away. Password fields carry `data-guide-private`, so their values never reach the guide. A radio group is marked on its wrapper (`data-guide-kind="radio"`). A list of checkboxes, a filter with several controls (refined and range filters) and the export menu are left unmarked. Keys that the guide would refuse (more than 64 characters, or characters other than `A-Z a-z 0-9 _ . : -`, such as a repeater row's `items[0][name]`) are left unmarked.

**Boosted navigation.** The panel swaps pages in the background (see Boosted navigation); the swap keeps the chat element, so the chat stays open and connected from page to page. While a walk runs, links and forms load the page in full instead, because the guide picks a walk up on a page load.

Your own pages can use the same marks: `forms.WithGuidePrefix(ctx, "form.<slug>")` marks the fields of a form rendered with that context, `table.GuidePrefix("list.<slug>")` marks a table, and `forms.ValidGuideKey` checks a key.

**Known limits.**

- A walk to a Flutter-only page (`FlutterPage(...)`, screen `<panel>/pages/<id>`) started on the web ends on a "not found" page after "Take me there".
- The sidebar link of a resource (`<panel>/<slug>`) is not the screen's address (`<panel>/resources/<slug>`), so the guide offers "Take me there" instead of highlighting the link. A user already on `<panel>/<slug>` gets "Take me there" too, which reloads the same list at the screen address.

Design: `docs/superpowers/specs/2026-12-20-web-help-chat-design.md`.

---

## 14. Artisan CLI Generator Reference (`pkg/commands`)

Integrated with GoLaravel's Artisan CLI:

```bash
# 1. Generate a new admin panel
artisan make:filament-panel Admin

# 2. Generate a resource manually
artisan make:filament-resource Product

# 3. Automatically inspect Ent AST schema to generate forms, tables, filters & relations
artisan make:filament-resource Product --generate

# 4. Generate a mobile-first Flutter admin client codebase
artisan make:filament-flutter MobileAdmin

# 5. Generate a custom panel page
artisan make:filament-page AnalyticsDashboard

# 6. Generate a dashboard widget
artisan make:filament-widget RevenueStats

# 7. Generate an in-place relationship manager
artisan make:filament-relation Order Items
```

---

## 15. Complete End-to-End Code Blueprint

Below is a complete, standalone, runnable example showing how all components integrate:

```go
package main

import (
    "context"
    "fmt"
    "net/http"
    "sync"
    "time"

    "github.com/golaravel/gofilament/pkg/activitylog"
    "github.com/golaravel/gofilament/pkg/colors"
    "github.com/golaravel/gofilament/pkg/filament"
    "github.com/golaravel/gofilament/pkg/forms"
    "github.com/golaravel/gofilament/pkg/support"
    "github.com/golaravel/gofilament/pkg/tables"
    "github.com/golaravel/gofilament/pkg/widgets"
    "github.com/hmmdlthf/golaravel/pkg/golaravel"
)

// 1. Data Model
type Device struct {
    ID          string     `json:"id"`
    Name        string     `json:"name"`
    SerialNo    string     `json:"serial_no"`
    Model       string     `json:"model"`
    Location    string     `json:"location"`
    Status      string     `json:"status"`
    Battery     int        `json:"battery_level"`
    IsActive    bool       `json:"is_active"`
    DeletedAt   *time.Time `json:"deleted_at"`
}

var (
    deviceLock sync.RWMutex
    devices    = []*Device{
        {ID: "1", Name: "Gateway Frankfurt 01", SerialNo: "SN-8821-X", Model: "EdgeCore-Pro", Location: "Frankfurt DC", Status: "online", Battery: 98, IsActive: true},
        {ID: "2", Name: "Gateway Zurich 02", SerialNo: "SN-9942-Z", Model: "EdgeCore-Pro", Location: "Zurich Hub", Status: "online", Battery: 84, IsActive: true},
        {ID: "3", Name: "Sensor Riyadh 01", SerialNo: "SN-1022-A", Model: "PulseSense", Location: "Riyadh Data Hub", Status: "maintenance", Battery: 45, IsActive: false},
    }
)

// 2. Resource Definition
func buildDeviceResource() *filament.BaseResource[*Device] {
    res := filament.NewResource[*Device]("devices")

    res.ModelName("Device").
        PluralModelName("Devices").
        NavigationGroup("Fleet Management").
        NavigationSort(1).
        NavigationIcon(`<svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 3v2m6-2v2M9 19v2m6-2v2M5 9H3m2 6H3m18-6h-2m2 6h-2M7 19h10a2 2 0 002-2V7a2 2 0 00-2-2H7a2 2 0 00-2 2v10a2 2 0 002 2zM9 9h6v6H9V9z"/></svg>`).
        RecordID(func(d *Device) string { return d.ID })

    // Soft Deletes & Trash Recovery
    res.SoftDeletes(true).
        SoftDeleteColumn("deleted_at").
        IsTrashed(func(d *Device) bool { return d.DeletedAt != nil })

    // Form Schema
    res.Form(func(f *forms.Form) *forms.Form {
        return f.Schema(
            forms.Section("Device Identity & Deployment").Schema(
                forms.Grid(2).Schema(
                    forms.TextInput("name").Required().Label("Device Name"),
                    forms.TextInput("serial_no").Required().Label("Serial Number"),
                    forms.Select("model").Options(map[string]string{
                        "EdgeCore-Pro": "EdgeCore Pro Gateway",
                        "PulseSense":   "PulseSense Telemetry Node",
                    }).Required(),
                    forms.TextInput("location").Required().Label("Data Center / Location"),
                ),
                forms.Grid(2).Schema(
                    forms.Select("status").Options(map[string]string{
                        "online":      "Online (Nominal)",
                        "offline":     "Offline (Disconnected)",
                        "maintenance": "Under Maintenance",
                    }).Default("online"),
                    forms.Toggle("is_active").Label("Active Telemetry Ingestion").Default(true),
                ),
            ),
        )
    })

    // Table Schema
    res.Table(func(t *tables.Table[*Device]) *tables.Table[*Device] {
        return t.
            Columns(
                tables.TextColumn[*Device]("name").Label("Device Name").Sortable().Searchable().Weight("bold"),
                tables.TextColumn[*Device]("serial_no").Label("Serial").Sortable().Copyable(),
                tables.BadgeColumn[*Device]("status").Label("Status").Colors(map[string]string{
                    "online":      "success",
                    "maintenance": "warning",
                    "offline":     "danger",
                }),
                tables.TextColumn[*Device]("location").Label("Location").Sortable(),
                tables.ToggleColumn[*Device]("is_active").Label("Ingestion Active"),
            ).
            Filters(
                tables.SelectFilter[*Device]("status").Options(map[string]string{
                    "online":      "Online Only",
                    "offline":     "Offline Only",
                    "maintenance": "Maintenance Only",
                }),
                tables.TrashedFilter[*Device](),
            ).
            Actions(
                tables.ViewAction[*Device](),
                tables.EditAction[*Device](),
                tables.DeleteAction[*Device](),
                tables.RestoreAction[*Device](),
                tables.ForceDeleteAction[*Device](),
            ).
            BulkActions(
                tables.DeleteBulkAction[*Device](),
                tables.RestoreBulkAction[*Device](),
                tables.ForceDeleteBulkAction[*Device](),
            )
    })

    // Handlers
    res.OnList(func(ctx *filament.Context, search, sortCol, sortDir string, page, perPage int, filters map[string]string) ([]*Device, int, error) {
        deviceLock.RLock()
        defer deviceLock.RUnlock()
        return devices, len(devices), nil
    }).
    OnFind(func(ctx *filament.Context, id string) (*Device, error) {
        deviceLock.RLock()
        defer deviceLock.RUnlock()
        for _, d := range devices {
            if d.ID == id {
                return d, nil
            }
        }
        return nil, fmt.Errorf("device not found")
    }).
    OnCellUpdate(func(ctx *filament.Context, id, column string, value any) error {
        deviceLock.Lock()
        defer deviceLock.Unlock()
        for _, d := range devices {
            if d.ID == id {
                if column == "is_active" {
                    if b, ok := value.(bool); ok {
                        d.IsActive = b
                    }
                }
                return nil
            }
        }
        return fmt.Errorf("device not found")
    })

    return res
}

// 3. Application Entrypoint
func main() {
    app := golaravel.Default()

    // Configure GoFilament Admin Panel
    adminPanel := filament.NewPanel("admin").
        Path("/admin").
        BrandName("Pulse Fleet").
        Version("v1.25.0").
        BuildID("20261109-prod").
        DarkMode(true).
        SidebarCollapsibleOnDesktop().
        MaxContentWidth(filament.Width7xl).
        Colors(map[string]any{
            colors.RolePrimary: colors.Amber,
            colors.RoleGray:    colors.Slate,
        }).
        // i18n & RTL Configuration
        Locales("en", "ar", "es", "de").
        DefaultLocale("en").
        LocaleLabels(map[string]string{
            "en": "English",
            "ar": "العربية",
            "es": "Español",
            "de": "Deutsch",
        }).
        LocaleFlags(map[string]string{
            "en": "🇺🇸",
            "ar": "🇸🇦",
            "es": "🇪🇸",
            "de": "🇩🇪",
        })

    // Mount Device Resource with Automated Audit Trail
    deviceRes := buildDeviceResource()
    activitylog.EnableAuditLog(deviceRes)
    adminPanel.Resource(deviceRes)

    // Mount Activity Audit Resource
    adminPanel.Resource(activitylog.NewActivityResource())

    // Mount Live Chat & AI Support Concierge Resource (v1.25.0)
    adminPanel.Resource(support.NewSupportResource())

    // Mount Dashboard KPI & Trend Widgets
    adminPanel.Widgets(
        widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
            return []widgets.Stat{
                *widgets.NewStat("Connected Gateways", "2 Nodes").
                    Description("99.9% uptime").
                    Color("success").
                    Chart([]float64{1, 1, 2, 2, 2, 2}),
                *widgets.NewStat("Telemetry Rate", "1.4k / sec").
                    Description("IoT live stream active").
                    Color("info"),
                *widgets.NewStat("Active Alarms", "0").
                    Description("No sensor breaches").
                    Color("success"),
            }
        }),
    )

    // Register Panel with GoLaravel Router
    if err := adminPanel.Register(app); err != nil {
        panic(err)
    }

    fmt.Println("🚀 GoFilament v1.25.0 Control Center running at http://localhost:8080/admin")
    app.Run(":8080")
}
```

---

## 16. Payment Gateways (`pkg/payments`)

`pkg/payments` puts golaravel's payment gateway layer (`pkg/payment`) in the panel. The built-in drivers are Stripe, PayPal, PayHere, OnePay, Tabby, Tamara and a test gateway. Any `payment.Driver` plugin you install shows up as well.

```go
mgr := payment.NewManager(payment.Options{BaseURL: "https://shop.example.com", Store: store, Encrypter: enc})
app.RegisterProvider(gateways.Provider(mgr)) // drivers + /payments routes (see golaravel's payment-gateways guide)

res := payments.Register(panel, mgr)
res.Gateways.AuthorizeWithGate()            // narrow access like any resource
```

- **Payment Gateways**:
  - Pick a driver; the form shows only that driver's settings (`VisibleWhen`).
  - **Two key sets:** each driver has a *sandbox keys* section and a *live keys* section.
    - The sandbox section shows where to get sandbox keys, the provider's test cards and how to receive webhooks while testing (`Driver.Sandbox`).
    - Fill in the live keys while you test. A key saved in the wrong set (Stripe's `sk_test_` in the live set) is refused.
  - New gateways start in test mode. Enable it, and turn on automatic capture if you want it.
  - Secret settings are write-only: they're encrypted at rest and never sent back. A blank field keeps the saved value.
  - Each gateway shows its webhook URL and has a **Test connection** action.
  - **Go-live actions** (on test-mode gateways):
    - **Go-live checklist** says what's left;
    - **Switch to live** only works once the checklist passes (see golaravel's *Going live*);
    - **Skip a check** records who skipped it and why;
    - **Back to sandbox** returns a live gateway to its sandbox keys;
    - **Clear test data** deletes the account's test-mode payments, saved cards, subscriptions and payouts.
  - The navigation badge says **Test** while any enabled gateway is in test mode.
  - API clients may keep sending `<driver>__<setting>` for the set of the mode being saved. Forms use `<driver>__test__<setting>` and `<driver>__live__<setting>`.
- **Payments**:
  - Lists every payment, with filters for status, gateway and mode, and search by order, email or gateway reference.
  - The record view has a **History** tab with every status change, webhook and refund.
  - Row actions show only where the gateway supports them: **Refund** (full or partial), **Capture** and **Void** for authorized payments, and **Sync with gateway**.
  - The navigation badge counts authorized payments waiting to be captured.
  - Payments can't be created, edited or deleted from the panel.
- **Subscriptions**:
  - Gateway-run subscriptions (PayHere Recurring, Stripe Billing, PayPal Billing) and subscriptions billed to a saved card.
  - Each shows its schedule, how many periods are paid, and when it next bills.
  - Every subscription has **Payments** and **History** tabs.
  - Row actions: **Retry payment** (past due or failed), **Sync with gateway**, and **Cancel**.
  - The navigation badge counts past-due subscriptions.
- **Saved Payment Methods**:
  - Cards customers saved through preapproval, shown as "Visa •••• 4242 (12/30)". The gateway token is never shown.
  - Each has a History tab and a **Revoke** action.

### Payouts

Money **out**, through golaravel's payouts (golaravel v1.25, see its `docs/payouts.md`): Stripe Connect, PayPal Payouts, or **Manual transfer** (staff transfer the money and mark it paid). A Stripe or PayPal gateway pays out with the keys it already has; for manual transfers add a gateway with the *Manual transfer* driver.

- **Payout Accounts**:
  - **Recipients:** each recipient's account at a gateway, with its status (*Onboarding*, *Verifying*, *Active*, *Restricted*, *Disabled*) and what the gateway still needs.
  - **Bank details:** a manual account's bank details are encrypted, and the account number and IBAN are shown masked.
  - **New Payout Account:** *Pay out by* shows that driver's own fields. Stripe and PayPal accounts are usually opened by your app when a partner signs up.
  - **Onboarding link:** opens the gateway's hosted onboarding (Stripe). Copy it and send it to the recipient. Each visit makes a fresh link, and when they finish they see a short "you're all set" page.
  - **Row actions:** **Sync with gateway**, and **Disable** (with a reason, recorded with your name) or **Enable**.
  - **Navigation badge:** counts restricted accounts.
- **Payouts**:
  - **New Payout:** sends money to an active account. An optional idempotency key refuses a second payout for the same thing.
  - **Approver:** your name is recorded as the approver.
  - **Row actions:**
    - **Mark paid** (with the bank reference), **Mark failed** and **Mark returned**, for manual transfers;
    - **Retry** for failed payouts and payouts whose send didn't get through;
    - **Sync with gateway** and **Cancel**.
  - **Draft batches:** payouts waiting in an unapproved batch can't be settled by hand.
  - **History tab:** every change, with who made it.
  - **Navigation badge:** counts failed payouts.
- **Payout Batches**:
  - **Review:** batches your app prepares (`mgr.CreatePayoutBatch`, e.g. a monthly commission run), with counts and totals per currency.
  - **Approve and send:** records you as the approver and sends every payout (one call on PayPal). **Cancel** drops a draft.
  - **Navigation badge:** counts drafts waiting for approval.

On an `AllTenants()` support view the payout screens are read-only: no new accounts or payouts, and no money actions unless `AllowMoneyActions()`.

### Payments per tenant

With a manager that keeps payments per tenant (`payment.Options{Tenancy: true}`, see golaravel's *Payments per tenant*), the resources work in the scope of the panel they're on:

```go
payments.Register(shopPanel, mgr)                       // a tenant panel: each store sets up its own gateways
payments.Register(central, mgr, payments.Platform())    // the platform's own gateways, for its billing
payments.Register(support, mgr, payments.AllTenants())  // every tenant's, read-only, with a Tenant column
```

- On a **tenant panel**, gateway keys are generated, and each tenant sees only its own gateways, payments, subscriptions and saved cards.
- **`AllTenants()`** shows no secrets, can't add or edit gateways, and leaves out refund, capture, void, cancel, retry and revoke. Add `payments.AllowMoneyActions()` to keep those.

## 17. Per-Tenant Features & Settings (`pkg/features`)

GoFilament builds on GoLaravel's `pkg/features`: features and settings are declared in code with a default, and a tenant gets a `tenant_settings` row only when its value differs. See GoLaravel's `docs/tenant-features-and-settings.md` for declaring features, the manager, caching and the CLI.

### Wiring a panel

```go
panel.Features(mgr)                        // settings page + API, schema "features"
panel.TenantSettings(filament.TenantSettingsConfig{
    Slug: "settings", Label: "Workspace settings", Group: "Settings",
    CanManage: func(ctx *filament.Context) bool { return isOwner(ctx) },
})
central.TenantFeaturesAdmin(mgr, filament.TenantFeaturesAdminConfig{
    Tenants: func(ctx *filament.Context) ([]filament.Tenant, error) { return allTenants(ctx) },
})
```

Every panel request carries its resolved tenant in the context (`privacy.WithTenantID`) and a request memo (`features.WithMemo`), so all the feature checks of one request read the tenant's values once. `ctx.GoContext()` is the context to pass to `features.Enabled` in your own handlers.

### Conditions

`filament.Condition` is `func(ctx context.Context) bool`. The helpers read the request's tenant and **fail closed**: with no tenant, an unregistered feature or a database error, they return `false`.

| Helper | Holds when |
|---|---|
| `FeatureEnabled(f)` | the bool feature is on |
| `FeatureDisabled(f)` | the bool feature is known to be off |
| `FeatureIs(f, v)` | the value equals `v` |
| `FeatureIn(f, v1, v2...)` | the value is one of the values |
| `AllOf(c...)`, `AnyOf(c...)` | combinations |

Every gated item uses a method named `RequiresFeature(cond)` (`VisibleWhen` already means a client-side field condition on forms and a user check on widgets):

| Item | Effect when the condition fails |
|---|---|
| `BaseResource.RequiresFeature` | left out of navigation, `/api/schema` (`resources`, `resource_meta`, `navigation`) and global search; every web and API URL under the resource answers **404**; create-option forms for it are refused |
| `BaseRelationManager.RequiresFeature` | the tab is left out of the schema's `resource_meta`, the record's `relations`, `GET …/:id/relations` and the web edit page; every request under `…/:id/relations/<rel>` (list, create, edit, delete, attach, detach, header actions, form) answers **404** |
| `FlutterPageDef.RequiresFeature`, custom pages implementing `FeatureGated` | left out of navigation and `client_pages`; URLs under the page answer 404 |
| `NavigationItem{Feature: cond}` (returned by a custom page or resource) | item hidden |
| `widgets.BaseWidget.RequiresFeature` (and every widget type) | widget hidden, its data endpoint answers 404 |
| `tables.TableAction.RequiresFeature`, `BulkActionDef.RequiresFeature` | not rendered, not in the table meta, cannot be run (web or API) |
| `tables.*Column.RequiresFeature` | not rendered, not exported, not in the schema, not editable inline |
| `forms.*.RequiresFeature` (fields, `Section`, `Grid`) | not rendered, not described to the Flutter client, its submitted values are dropped by `forms.Validate`; a gated select's option search, create-option form and a gated upload field answer 404 (`forms.FindFieldFor`, `BaseResource.FormFieldFor`) |

Tables get the request context from the panel (`Table.WithContext`). A table built without one hides every gated column and action.

### Tenant settings page

`<panel>/tenant-settings` lists the features with `ManagedBy == features.TenantAdmin`, grouped by `Meta.Group`:

| Type | Control |
|---|---|
| `bool` | toggle |
| `enum` | select over `Meta.Options` |
| `int` | number input with `Meta.Min` / `Meta.Max` |
| `string` | text input |
| `json` | JSON textarea |

Each field shows **Overridden** (with the inherited value and **Reset to default**), **Default**, or, when the features manager has plans (`features.Options{Plans}`, golaravel v1.24.0), **Plan: pro** for a value the tenant's plan sets. An override of a plan value offers **Reset to plan**. The JSON API returns each feature's `source`, `plan`, `inherited` and `inherited_from`, and the Flutter screen shows the same badges. Saving writes only the values that changed, through `mgr.Set` (strings are parsed and validated). `features.ErrInvalidValue` messages show on their field with status 422. Valid values in the same submission are saved.

Who may use it: `TenantSettingsConfig.CanManage`, else the `tenant-settings.manage` permission when the panel has `Roles`, else every user of the panel. The page needs a tenant the panel resolved and checked (403 without one). With `TenantPathScoping` it is also served at `<panel>/<tenant>/tenant-settings`, and a path tenant the user may not use is refused.

Settings that another screen changes can be left out with `TenantSettingsConfig.Hide` (their keys). They can still be changed by key.

**SuperAdmin features** are never listed. Every endpoint checks the keys it is asked to change before writing anything, and answers 403 for a `SuperAdmin` feature (404 for an unknown key), so hiding the field is not the only protection.

### JSON API

| Method & path | Body / response |
|---|---|
| `GET <panel>/api/tenant-settings` | `{tenant, groups: [{name, features: [{key, type, label, description, group, managed_by, public, options, min, max, default, value, overridden}]}]}` |
| `PUT` (or `POST`) `<panel>/api/tenant-settings` | `{"values": {"tax.mode": "exclusive", "branches.max": 7}}` → the listing; 422 with `errors: {key: message}` |
| `DELETE <panel>/api/tenant-settings/{key}` (or `POST .../{key}/reset`) | reset to default → the listing |
| `GET <central>/api/tenant-features` | `{tenants: [{key, name}], free_entry}` (`free_entry` when `Tenants` is not set) |
| `GET` / `PUT` `<central>/api/tenant-features/{tenant}` | the same for any tenant, `SuperAdmin` features included |
| `DELETE <central>/api/tenant-features/{tenant}/{key}` | reset |

`/api/schema` adds `features` (the tenant's `Public` values), `tenant_settings: {enabled, label, endpoint, path}` and, on a central panel, `tenant_features_admin`. The Flutter admin shows **Tenant settings** in the account hub when `tenant_settings.enabled` is true (`TenantSettingsScreen`), and **Tenant features** on a central panel (`TenantFeaturesAdminScreen`: pick a tenant, then the same screen with a *Super admin only* badge).

### Central screen

`TenantFeaturesAdmin` adds `<panel>/tenant-features` (a tenant list, or a tenant key field without `Tenants`) and `<panel>/tenant-features/{tenant}`, with the same controls plus a **Super admin only** badge. With `Tenants` set, only listed tenants open (404 otherwise). Access: `CanManage`, else `tenant-features.manage` with `Roles`, else every user of the panel, so protect a central panel with `CanAccess`.

## 18. AI Connector (`Panel.MCP`)

`Panel.MCP` gives a panel its own AI connector: AI apps (Claude, ChatGPT, Gemini, Cursor) connect at
`<panel>/mcp`, the user signs in with the panel's own sign-in and allows access, and every call runs as
that user in this panel. It is built on golaravel's `pkg/mcp` (protocol) and `pkg/mcp/oauth` (sign-in).

```go
store, _ := oauth.NewSQLStore(db, database.Postgres) // shared by every panel; Migrate it
panel.MCP(filament.MCPOptions{
    Store:        store,
    SignInSecret: appKey,                        // 32+ bytes, same on every instance
    User:         loadUser,                      // func(ctx, userID) — an error refuses (disabled user)
    Resources:    true,                          // <slug>_list / <slug>_get for resources marked .MCP()
    Providers:    []mcp.Provider{reports.MCP{}}, // module tools
    Enabled:      planHasAIConnector,            // func(ctx) error, at sign-in and on every call
    Audit:        activitylog.MCPAudit(),
    Confirm:      mcp.ConfirmPolicy{Destructive: mcp.ConfirmInChat},
})
products.MCP() // read-only tools for this resource; see "Creating and changing records" for more
```

What it mounts (on the root router, so call it before `Register`/`Mount`):

| Path | What |
|---|---|
| `<panel>/mcp` | the MCP server |
| `<panel>/oauth/{register,authorize,token,revoke}` | sign-in for AI apps (OAuth 2.1 + PKCE) |
| `/.well-known/oauth-protected-resource<panel>/mcp`, `/.well-known/oauth-authorization-server<panel>` | discovery |
| `<panel>/mcp/approvals/{id}` | approving a request that needs the panel (`mcp.ConfirmInPanel`) |
| `<panel>/api/mcp/...` | JSON API for the Connect AI, Connected apps and AI requests pages |

- **Sign-in.** A signed-in web session of the panel is used directly (not while impersonating).
  Otherwise the page uses the panel's `AuthValidator`, its two-factor sign-in (authenticator code or
  recovery code) and login throttling, and keeps the sign-in in a signed cookie for 15 minutes, only
  for connecting and approving. The pages carry the panel's brand (`BrandUsing`).
- **Every call is the panel.** The token's user is loaded with `User` and checked like a panel
  request: the token's tenant must still be one the user may use, roles must still give access to the
  panel, `CanAccess`, email verification. Losing a role, the workspace or the account takes effect on
  the next call, without revoking tokens. Delegated sessions cannot be used by AI apps.
- **Tools.** Read-only tools need the `read` scope, others `write`. A tool's `Ability` is checked with
  the panel's roles (`UserCan`), else the user's `HasPermission`; `MCPOptions.Authorize` replaces this.
  Handlers get the panel Context with `filament.MCPContext(ctx)` (same as `FromContext`).
- **Built-in tools:** `me` (user, panel, workspace, locale, currency) and, with global search on,
  `search`.
- **Resource tools.** `.MCP()` adds `<slug>_list` (search, filters from the table, sort, `limit` up to
  50, `cursor`; returns `{items, next_cursor, total}`) and `<slug>_get`. They show only the table's
  columns (plus `filament.MCPFields(...)`) and use the resource's own `CanViewAny`/`CanView`, roles and
  feature gate.
- **Creating and changing records** is off until a resource opts in:

  ```go
  products.MCP(
      filament.MCPCreate("products.create"),        // products_create
      filament.MCPUpdate("products.update"),        // products_update: only the fields sent change
      filament.MCPRelations("variants", "images"),  // products_related_list / _related_save
      filament.MCPActions("products.update", "publish"), // products_action, these actions only
      filament.MCPHidden("cost_price", "variants.cost_price"),
  )
  ```

  Any of them also adds `<slug>_form`, which describes the fields to send: types, choices (with a `search` for
  long lists), what is required, and the current values. Each tool needs *AI change* on its permission, and goes
  through the panel's own handlers: `CanCreate`/`CanEdit`, feature gates, form rules, `OnCreate`/`OnUpdate`.
  What a form would silently drop is refused with the reason instead (unknown, disabled, hidden or
  not-applicable fields); defaults are filled in when creating. AI apps never see or set password fields, upload
  files (a field with `AllowURL` takes a link) or delete anything.
- **Workspace settings.** `MCPOptions.SettingsPermission: "…"` adds `settings_get` and `settings_update` for the
  tenant settings page. The settings that decide what AI apps may do (`ai.…`) are not among them.
- **Failed changes.** A tool that fails still answers HTTP 200, so middleware that rolls a request's transaction
  back on an error status keeps what was half done. `MCPOptions.ChangeFailed: func(ctx *filament.Context)` is
  called when a tool that changes a resource's records fails: roll back there.
- **Audit.** `activitylog.MCPAudit(store...)` logs every call as the user, "… via Claude (AI)", with the
  tool, an argument summary and the outcome. Record changes made during an AI call are logged with
  "via <app> (AI)" too.
- **Rate limit.** 60 calls a minute and 1000 an hour per connection (`MCPOptions.RateLimit`).
- **Approvals.** A tool with `Confirm: mcp.ConfirmInPanel` returns a link to `<panel>/mcp/approvals/{id}`;
  the user approves there (or through the API) and the AI app calls again.
- `panel.MCPAuth()` gives the OAuth server (static tokens, `Prune` from the scheduler); `panel.MCPServer()`
  the MCP server.

JSON API (signed-in panel user, own connections only):

| Method | Path | |
|---|---|---|
| GET | `<panel>/api/mcp` | `{url, enabled, disabled_reason?, scopes, connections, pending}` |
| POST | `<panel>/api/mcp/tokens` | `{label, scopes, expires_in_days}` → `{token, connection, url}`; the token is shown once |
| DELETE | `<panel>/api/mcp/connections/{id}` | revoke |
| GET | `<panel>/api/mcp/approvals` | pending AI requests |
| POST | `<panel>/api/mcp/approvals/{id}/approve` or `/reject` | decide |

### AI permissions

What an AI app may do for a user narrows in layers ([plan](docs/plans/ai-permissions.md)):

1. the user's normal permission;
2. **the role's AI access** (`RoleDef.AI`): AI read is on wherever the role can read, unless switched off
   (`ReadOff`); AI change is off unless switched on (`ChangeOn`), also for `*` roles; `Off` ("No AI") leaves
   only `me`. The role screens (web and Flutter) show an *AI apps* section with AI read / AI change per resource
   and module. Apps with their own users implement `filament.AIPermissionUser` (`AIEnabled`,
   `HasAIPermission(permission, change)`) instead;
3. **the workspace**: on panels with `Features`, one setting per area, "AI apps may use <area>" (key
   `ai.<panel>.<area>`), on by default;
4. **the connection**: the consent page offers the areas left after 1–3 (all ticked); unticked ones are stored on
   the connection and can be changed on *AI apps* (web and Flutter) or `PUT <panel>/api/mcp/connections/{id}`.
   New areas reach existing connections automatically.

Areas are the resources' menu groups and the module tools' `mcp.Tool.Group`. Every tool that changes data must
name its permission (`Tool.Ability`), or `Panel.MCP` refuses to start. Resource tools stand for
`<slug>.viewAny` (`filament.MCPPermission(...)` changes it) and `filament.MCPHidden(fields...)` keeps sensitive
columns away from AI apps. `search` only returns records the AI may read. Panels with no permission system
allow AI changes only with `MCPOptions.AllowAIChanges`.

A refused call tells the AI app which switch refused it, and who can change it. For example: "General is not
ticked for this connection", "AI apps are switched off for General in this workspace's settings", "AI is switched
off for this user's role" or "AI apps may not change data for "items" … (AI change is off)". When it is the user's
normal permission that refuses the call, the AI app gets the plain "you do not have permission" message.

### Short URL (`Alias`)

`MCPOptions{Alias: "/mcp"}` lets a host's main panel answer at `https://<host>/mcp` too. Several panels can
share the alias across hosts: mount it once with `filament.MountMCPAlias(router, "/mcp", pick)`, where
`pick` returns the panel for the request's host (or nil for 404). Tokens work at both URLs.

### AI apps pages

- **Web panels** get `<panel>/ai-apps` and an *AI apps* card in the account menu: the connector URL with
  steps for Claude, ChatGPT, Gemini, Claude Code and Cursor; AI requests waiting for approval (Approve /
  Reject); the user's connected apps (Disconnect); and personal tokens (shown once).
- **Flutter panels** show the same in the account hub (*AI apps*, `AiAppsScreen`) when the schema has
  `ai_connector` (sent to signed-in users of a panel with `MCP`, not to delegates).

### Partners working in client workspaces (`MCPDelegate`)

```go
partnerPanel.MCP(filament.MCPOptions{
    ...,
    Delegate: &filament.MCPDelegate{
        Target: workspacePanel,                 // has DelegatedAccess (and MCP for its tools)
        Grants: partnerGrants,                  // func(ctx) ([]*filament.Delegation, error) for ctx.User()
        Prepare: setHostTenant,                 // optional, for apps that resolve the tenant by host
    },
})
```

The partner's connector gets `clients_list` and every tool of the workspace panel as `client_<tool>`
with a required `workspace` argument. A call runs in the workspace panel as the delegate, like a
delegated session: the grant's role, its tenant, `RefusePaths` (resource tools stand for
`/api/resources/<slug>`, other tools for `/mcp/tools/<name>`) and the workspace's `Enabled` check
apply; no grant or an expired one is a tool error. A client tool is listed when at least one active
grant allows it. Calls are audited in both panels.

`ListTool`, `Prefix` and `Label` rename the tools for other uses than partners (an operator setting up shops:
`shops_list`, `shop_products_create`), `Tools` picks which of the workspace's tools to offer, and `Always` offers
them before the user has a grant: AI apps read the tool list when they connect, so they would miss tools that
appear with the first workspace. `AlwaysTools` limits that to some of the tools. A call always needs an active grant.
A user may hold several grants in one workspace, with different roles: each tool runs with the first that allows it. When a panel has more than one kind of
delegate, `DelegatedAccess.Refuse(ctx, delegation, path)` decides per delegation instead of `RefusePaths`.

## 19. Sales Presentations (`pkg/presentations`)

Pitch decks from JSON: the engine draws the slides, a JSON file decides what each one says, and a new file is a new presentation at `/p/<slug>`.

```go
lib, err := presentations.Load(os.DirFS("presentations")) // every *.json; pictures in assets/
if err != nil {
	log.Fatal(err) // names the file, the slide and the field
}
presentations.Mount(app.Router, "/p", lib, presentations.Options{})
```

- Slide types: `title`, `statement`, `problem`, `before_after`, `stats`, `steps`, `features`, `screenshot`, `quote`, `pricing`, `cta`.
- One self-contained page per deck: keyboard, swipe and click navigation, presenter view (`P`, links in the notes have a Copy link button), overview (`O`), print-to-PDF (`?print`), phone layout.
- `?ref=CODE` puts an affiliate's code into the deck's buttons; `Options.Brand` returns a per-viewer `Branding` (name, logo, colours, contact).
- `Library.Links(base, prefix)` lists every deck's address for a sales kit.
- Preview and validate with `go run github.com/golaravel/gofilament/cmd/present -dir presentations` (`-check` for CI).

The full JSON reference is in [`pkg/presentations/README.md`](pkg/presentations/README.md).

---

## 20. Agent desk (`pkg/desk`)

The agent desk hands work to people. A support conversation handed off to staff, and a request-queue item waiting at a stage, goes to an agent of the right pool. The desk balances load across agents and logs every move. It gives web panels a "Desk" navigation group of ordinary GoFilament resources. Try it with `go run ./examples/desk`; the example keeps everything in SQLite.

The desk works on web and Flutter panels. On Flutter, My work, Team, Approvals and the rest are ordinary resources: the list tabs, polling, notices, view page and recording player described in "Infolists in the client API" and "Flutter admin: view page, tabs, polling and notices" are all they need. The support chat and walkthroughs are described in "Help chat and walkthroughs in the Flutter admin" and "Help chat and walkthroughs in the web panel" (section 13; designs: `docs/superpowers/specs/2026-12-15-flutter-support-chat-design.md`, `docs/superpowers/specs/2026-12-20-web-help-chat-design.md`).

### Pools, agents and assignments

- A **pool** is a group of agents who share work. A conversation pool is the panel a conversation was handed to, plus its tenant (`desk.Pool{Kind: desk.PoolConversation, Panel: "admin", TenantID: "t1"}`). A stage pool is a request-queue stage, plus its tenant (`desk.PoolStage`, `Stage`). `TenantID: ""` means all tenants: work always carries its ticket's or stage's tenant, and a user whose pool (from `Me` or their `Approver`) or led pool has no tenant sees, takes and reassigns that panel's or stage's work of every tenant. Your `Members` hook should list such users for each tenant's pool too, or the desk can't assign them work.
- An **agent** is a user's desk record: `Available`, `Languages` (the support languages, `support.SupportedLanguages`) and `Cap`, the most open work they hold at once (0 = no cap). Agents set their own status with "My status" on My work, and a lead can set it from Team.
- An **assignment** is one piece of work (a ticket, or an item at one step: chat, approve, price, developer) in a pool. It is either held by an agent or waiting for one.

Arriving work goes to the qualifying agent with the least open work. An agent qualifies when they are available, under their cap and, for a conversation, speak its language. A tie goes to whoever was assigned longest ago. When nobody qualifies, the work waits. After `LanguageWait` a waiting conversation drops the language rule. An agent who becomes available is given the oldest waiting work first. A reopened conversation goes back to its last agent when they qualify. So does a price step: it goes to the agent who approved the item at that stage.

### Config and wiring

```go
s := sqlstore.New(db, sqlstore.SQLite)
_ = s.Migrate(ctx)                   // the ticket store keeps intakes and recordings too
tickets := s.Tickets()
support.SetDefaultStore(tickets)
svc := support.NewService(tickets)
svc.SetDefaultPanel("admin")         // hand-offs go to this panel (default "super_admin")
support.SetDefaultService(svc)       // the panel's chat routes use the default service

d, err := desk.New(desk.Config{
    Store:      s.Desk(),            // or desk.NewMemoryStore()
    Hook:       myHook{},            // who is who (below)
    Support:    svc,                 // the service the chat routes use
    Queue:      queue,               // *requests.Queue; nil = no queue screens
    QueueStore: queueStore,          // the queue's own store; another one = no recording players
    Guide:      guideStore,          // guide.Store; nil = no Walks on the conversation
    Approver:   func(ctx *filament.Context) *requests.Approver { return approverOf(ctx) },
    LanguageWait: 2 * time.Minute,   // default
    SweepEvery:   3 * time.Minute,   // default
    Now:          time.Now,          // default
})

g, _ := guide.New(guide.Config{Store: guideStore, Support: svc, OnEvent: d.GuideEvent})
svc.SetGuide(g)

panel.Resource(support.NewSupportResource(
    support.WithStore(tickets),
    support.WithService(svc),         // the screen's escalate / resolve buttons fire on svc, which the desk hears
    support.WithExtension(d.Extension()),
))
desk.Attach(ctx, panel, d)           // before panel.Register
```

- `Store`, `Hook` and `Support` are required. `desk.New` fails without them.
- `Support` must be the service that hands conversations off. The panel's chat routes use `support.GetDefaultService()`, so set the same service as the default, and pass it to the support screen with `support.WithService(svc)` so its "Escalate to Live" and "Escalate to Super Admin" buttons reach the desk at once (without it they use the default service only when it keeps the screen's store).
- A conversation lands in the pool whose `Panel` equals the ticket's `TargetPanel`. That comes from the support service's default panel (`svc.SetDefaultPanel`) or its parent hook (`svc.SetParent`), and is `"super_admin"` when neither is set. So with an `"admin"` panel and `Pool{Panel: "admin"}` in your Hook, call `svc.SetDefaultPanel("admin")`, or no conversation is ever assigned.
- `QueueStore` must be the store the queue itself uses. With any other store, Approvals shows no recording players.
- `Approver` gives the signed-in user's own `*requests.Approver`, or nil. Every queue screen and action uses it.
- `desk.Attach(ctx, panel, d)` registers the desk screens and subscribes the desk to the support service's events and, with `Queue`, the queue's. It also starts the sweep (`Desk.Run`). The sweep reconciles once at start and then every `SweepEvery` until `ctx` is done. Call it once, before `panel.Register`.
- The guide has no subscribe method: `guide.Config.OnEvent` is fixed when the guide is built. Pass `d.GuideEvent` as that func, or call it from your own.
- With `sqlstore`, call `s.Desk()` after `s.Migrate`. It implements `desk.Store` on SQLite, MySQL and Postgres. A custom store can run the shared suite in `pkg/desk/desktest`.

### The Hook

```go
type Hook interface {
    Me(ctx *filament.Context) desk.Membership                  // Pools: the conversation pools the user works; Leads: the pools they lead
    Members(ctx context.Context, p desk.Pool) ([]desk.Member, error) // the users of a pool
}
```

- `Me` returns the conversation pools the signed-in user works and the pools they lead. The desk adds the user's stage pool from their `Approver` itself.
- `Members` lists a pool's users. The desk asks at the moment it assigns, so someone removed from a pool gets no new work at once. What they already hold stays theirs.
- For a stage pool, `Members` must list exactly the users whose `Approver` names that stage (for the developer stage, the developer). Otherwise queue work would go to people the queue won't let act on it.

### The rights rule

**Assignment never grants rights.** Holding work does not let anyone read or do anything new:

- queue screens and actions go through `requests.Queue` with the signed-in user's own `Approver`, and the queue's checks decide;
- the conversation view keeps the support resource's own checks;
- a record the user may not open (another tenant's, another pool's, closed work) answers "not found" (`filament.ErrRecordNotFound`), the same as an unknown ID.

### The screens

Each screen shows only to the users it is for.

| Screen | Slug | For | What it does |
| :--- | :--- | :--- | :--- |
| **My work** | `desk-work` | anyone with a pool (conversation pools from `Me`, or a stage pool from their `Approver`) | Tabs **Mine** (open work held) and **Waiting** (work waiting in their pools). **Take** on waiting rows; if someone else took it first: "Someone else already took this." **hand_over** (the holder passes the work, a conversation or queue work, to a member of its pool, with a note) and **reassign** (a lead of the work's pool moves it, held or waiting; a lead can open their pools' work here without working them). If the work moved meanwhile: "Someone else already changed this." **Open** goes to the conversation or the approval view. The **My status** header action sets availability, languages and cap. The list polls every 15 s, and the navigation badge counts open work. |
| **Conversation additions** | on `support-tickets` | through `support.WithExtension(d.Extension())` | View entries **Assigned to** (agent, or "Waiting") and **Assignment history** (every logged move), and **Walks** with `Guide` (the AI's walks in the conversation). Row actions **hand_over** (the holder passes it to a pool member, with a note) and **reassign** (a lead of the pool moves it, held or waiting). If the work moved meanwhile: "Someone else already changed this." |
| **Team** | `desk-team` | leads (`Me(ctx).Leads`) | Members of the pools they lead: availability, open / cap, languages, pools. **edit_status** sets a member's status. **reassign_all** moves all their open work in those pools to a colleague. If some of it could not move, it says how many did. |
| **Approvals** | `desk-approvals` | users with an `Approver` (needs `Queue`) | Tabs **Waiting**, **Decided** and, when the queue prices features, **Price**. The view shows the summary, who asked, who it is assigned to, the history timeline, and each requester's words and recording (when their stage may hear it). Actions: **approve**, **reject**, **merge**, **quote**, **pass_on**, **pay**, **decline**, each shown when the item's state allows it. If the stage already decided: "Someone else already decided this." |
| **Developer** | `desk-developer` | the developer, while the queue has no tracker (needs `Queue`) | Tabs **With the developer**, **Accepted**, **Quoted**, **In progress**, **Done**, **Rejected**, and **Failed sends** (outbox entries the queue parked; **retry** queues one again). Actions: **accept**, **quote** (when the queue prices features), **start**, **done**, **reject**, **reopen**. |
| **Boundaries** | `desk-boundaries` | whoever the queue lets read the boundaries (in GoLaravel v1.43.0, the developer) | One record: what the app accepts and refuses as requests, plus notes. Saved with `Queue.SetBoundaries`. |
| **Refusals** | `desk-refusals` | the same users as Boundaries | What the boundaries turned away, newest first. |

### Staying in step

The desk follows events: a conversation handed off (`support.TicketEscalatedEvent`), an item arriving at a stage, changing state or getting a price offer, and a guide walk starting. An event handler never fails the service that sent the event; it logs instead. The sweep (`Desk.Reconcile(ctx, nil)`) repairs what an event missed, including a hand-off made through a service the desk is not attached to, a lost or failed event, and work that arrived while the app was down:

- a conversation resolved outside the desk closes;
- a live conversation with nothing open is assigned (as reopened when it was assigned before);
- a conversation open in another panel's pool than its ticket's (say, after "Escalate to Super Admin") closes there and is assigned in the new pool;
- an item pending at a stage, or with the developer, that has no open work there is assigned there (pending items are found through `QueueStore`, so set it);
- price work follows the price walk;
- waiting work is tried again.

The sweep runs on start and every `SweepEvery`, and waiting work is also retried every 30 seconds. Before My work lists an agent's work, the desk closes their ended conversations and brings their price work in step (a cheap check of their own open work only, also on each 15 s poll). Before it assigns, it does the same for the pool's members.

Two people can act at once. Every change to one piece of work runs one at a time in the process. Across processes, the store's revision check decides. Either way, exactly one Take wins.

### GoFilament features the desk uses

The desk screens are plain resources. They use these general features, each documented in its own section:

- [Resource tabs on the web list](#dynamic-resource-status-tabs)
- [Table polling](#polling)
- [Action conflict notice](#when-someone-else-got-there-first) (`filament.ActionConflict`)
- [A message for this run](#a-message-for-this-run) (`filament.ActionNotice`)
- [Audio entry and audio column](#audio-entry-and-audio-column)
- [Timeline entry](#timeline-entry)
- [Extending a resource you did not build](#extending-a-resource-you-did-not-build) (`ExtendTable` / `ExtendInfolist`, `Table.AppendActions`, `Infolist.Append`)
- [Extending the support resource](#extending-the-support-resource) (`support.WithExtension`)

---

## 21. AI credits and the top bar's meter (`pkg/aicredits`, `Panel.TopbarMeter`)

`Panel.TopbarMeter` keeps one number in the top bar of every screen. Pressing it shows its details and links:

```go
panel.TopbarMeter(func(ctx *filament.Context) (*filament.Meter, error) {
    left, err := smsLeft(ctx.GoContext(), ctx.Tenant())
    if err != nil {
        return nil, err // hides the meter; the page still opens
    }
    return &filament.Meter{Label: "SMS left", Value: strconv.Itoa(left), Icon: "bolt",
        Links: []filament.MeterLink{{Label: "Buy more", URL: "/app/sms-packs"}}}, nil
})
```

`fn` runs for each signed-in user; return `nil` for users who see nothing. The Flutter admin reads `GET api/meter` every minute.

`pkg/aicredits` is the screens for selling AI use with golaravel's `pkg/ai/credits`:

```go
c, err := aicredits.New(aicredits.Config{
    Meter:     meter,                                                     // *credits.Meter
    Account:   func(ctx *filament.Context) string { return ctx.Tenant() }, // the customer
    CanSee:    ownerOrManager,
    CanManage: isStaff, // nobody when nil
    AccountNames: tenantNames, Accounts: tenantOptions,
    FeatureNames: map[string]string{"chat": "Help chat"},
    Currencies:   []string{"LKR"},
    BuyURL:       func(*filament.Context) string { return "/app/ai-credit-packs" },
})
c.CustomerScreens(tenantPanel)
c.OperatorScreens(platformPanel)
```

| Panel | Slug | Shows |
| --- | --- | --- |
| Customer | `ai-usage` | Every AI call: when, what for, tokens, credits used |
| Both | `ai-credits-added` | Credits bought, given and corrected |
| Operator | `ai-accounts` | Real tokens and cost by customer, credits left, Give credits |
| Operator | `ai-platform-calls` | Every AI call with its model and real cost |
| Operator | `ai-packs` | Packs for sale, with what their AI costs you |
| Operator | `ai-profit` | The profit percentage and how it is counted |
| Customer | `ai-buy` | Packs to buy and pay for, with `Buy` |

Customers never get the real cost or the profit.

**Selling the packs.** With `Buy`, customers pay for a pack with any of the app's payment gateways, and get the credits as soon as the payment is confirmed. The top bar's *Buy credits* then links to that screen:

```go
sales, err := packs.New(meter, payments, packs.Config{}) // golaravel's pkg/ai/credits/packs
c, err := aicredits.New(aicredits.Config{
    // ...
    Buy: &aicredits.Buy{Sales: sales, CanBuy: owner,
        ReturnURL: func(*filament.Context) string { return "https://app.example.com/app/ai-buy" }},
})
```

An app that bills with gofilament-saas sells them on its invoices instead: use its `panels.CreditPacks` with `BuyURL`, and leave `Buy` out.

## 22. Accounting (`pkg/accounting`)

`pkg/accounting` is the screens for a set of books kept with golaravel's `pkg/books`: the journal, accounts and what is in them, month by month, profit and loss, balance sheet, trial balance, exchange rates and settings.

```go
a, err := accounting.New(accounting.Config{
    Books: b, // *books.Books
    Scope: func(ctx *filament.Context) (context.Context, bool) { // whose books this user works in
        return books.ForTenant(ctx.GoContext(), ctx.Tenant()), ctx.Tenant() != ""
    },
    CanSee:     ownerOrAccountant, // nobody when nil
    CanEdit:    owner,             // nobody when nil
    Currencies: []string{"LKR", "USD"},
})
a.Screens(tenantPanel)
tenantPanel.Widgets(a.StatsWidget(), a.MonthsWidget()) // optional, for a dashboard
```

Money is recorded from the journal's buttons: money out, money in, a bill to pay later, moving money between accounts, and a journal entry. Entries a person made can be undone, which adds the opposite entry. Entries the app made can't: correct what they came from. `accounting.Slugs()` lists the screens in menu order, for a `NavigationLayout`.

---

## 23. Panel themes (`pkg/panelthemes`)

Customers choose how their admin panel looks: a ready-made theme, one of their own, or one an AI writes. A theme (golaravel's `pkg/paneltheme`) is plain data: colours for buttons, page, cards, side menu and top bar, dark mode, font, corners, button shape and spacing.

```go
store, err := panelthemes.NewSQLStore(db, database.Postgres) // tables panel_themes and panel_theme_choices
if err := store.Migrate(ctx); err != nil { ... }             // or create them in your own migrations
themes := panelthemes.New(store)

s, err := panelthemes.NewScreens(panelthemes.Config{
    Themes:    themes,
    Account:   func(ctx *filament.Context) string { return ctx.Tenant() },
    CanManage: isOwner,
    Write: func(ctx *filament.Context, account string, b paneltheme.Brief) (paneltheme.Idea, error) {
        return paneltheme.Write(ctx.GoContext(), meteredProvider(account), b) // no AI button when nil
    },
    Customers: &panelthemes.Customers{One: "Reseller", Many: "Resellers", List: myResellers, Find: myReseller}, // optional
    Changed:   dropCachedBrands,
})
panel.Resource(s.Themes())         // slug panel-themes
panel.Resource(s.CustomerThemes()) // slug customer-themes, only with Customers

// the look: the account's own choice, else its reseller's, else the distributor's
panel.BrandUsing(func(ctx *filament.Context) *filament.Brand {
    look, err := themes.Resolve(ctx.GoContext(), ctx.Tenant(), resellerOf(ctx), distributorOf(ctx))
    if err != nil {
        return nil
    }
    b := panelBrand(ctx).WithTheme(look.Theme)
    return &b
})
```

- **Who decides.** An account's own choice comes first. Without one, what the account above chose for this customer counts, then what it chose for all its customers (`panelthemes.Everyone`), then the next account up. `ResolveAbove` leaves out the account's own choice, for a plan without own colours.
- **`Customers.Find` must refuse accounts that are not below the signed-in one.** IDs come from the client.
- **Readable.** Text and buttons are checked against their background when a theme is saved, and moved just far enough. The result says so.
- **AI connector.** Mark both with `.MCP(...)`. `ThemeActions` and `CustomerActions` name their actions, and `MCPHidden(panelthemes.HiddenFields...)` leaves out the picture and the built-in AI's box.
- A theme in use can't be deleted. An account keeps up to 30 of its own.

To colour a panel without the screens, set the `Brand` fields yourself or use `Brand.WithTheme`. A resource whose changes alter the panel's look or menu can call `RefreshesPanel()`, and the Flutter admin loads both again after each change.

### Seasonal looks

A decoration on top of whatever theme an account has, for some days: snow and a string of lights at Christmas, paper lanterns at Vesak. The accounts above it put it on, and it can say no. The looks are golaravel's `paneltheme.Seasons()`. They change no colour or font of the theme, so everything stays readable.

```go
seasons, err := panelthemes.NewSeasons(db, database.Postgres) // tables panel_seasons and panel_seasons_off
if err := seasons.Migrate(ctx); err != nil { ... }            // or create them in your own migrations

// the panels that wear them
panel.SeasonalLook(seasons.WornBy(panelthemes.Wearer{
    Account:    func(ctx *filament.Context) string { return ctx.Tenant() },
    Above:      accountsAbove, // nearest first: reseller, distributor, the operator
    Now:        timeInTheShop,
    CanTurnOff: isOwner,
}))

// the screen to put them on, in the panels of the accounts above
screen, err := panelthemes.SeasonScreen(panelthemes.SeasonConfig{
    Seasons: seasons, Above: accountsAbove, Now: timeWhere,
    Owner:    func(ctx *filament.Context) string { return ctx.Tenant() }, // an operator uses a name of its own
    Accounts: &panelthemes.Customers{One: "Shop", Many: "Shops", List: myShops, Find: myShop},
})
operatorPanel.Resource(screen) // slug seasonal-looks
```

- **One look at a time.** The nearest account above with a look for today wins. A look holds for the account it was given to, not for the ones below it.
- **It ends by itself** after its last day, in the account's own time zone. Without days it gets the season's usual ones; Ramadan and Eid, Vesak and Deepavali move every year and need a last day.
- **Opting out.** `CanTurnOff` users turn a season off for the whole account, also for later years, until they turn it on again. Everybody can hide a look on their own device. Both are in the account menu.
- **`Accounts.Find` must refuse accounts that are not below the signed-in one**, as for themes.
- **AI connector.** Mark the screen with `.MCP(...)` and `SeasonActions`.

The Flutter admin draws the look behind the side menu and the page, and a trim below the top bar, so it covers nothing and takes no taps. It moves for 45 seconds after each change of screen (`seasonMotion`) and stands still when the device asks for less motion. It asks `GET <panel>/api/season` every five minutes. When a look arrives while somebody works, a bar offers **Show it**, **Hide for me** and **Turn off for everyone**; the page isn't reloaded. Full-screen pages, the storefront layout and the web (HTML) panel don't draw it.

## 24. Print studio (`pkg/printstudio`)

One screen where customers choose what their receipts, invoices, labels and other prints show: what is on them, where, in which order and words, how big, with their own text, lines and QR codes, and see it at once. The documents are golaravel's `pkg/printdesign`; the app says what can be on each, draws it, and keeps the designs.

```go
panel.Page(printstudio.New(printstudio.Config{
    ID: "print-studio", Label: "Print studio", Icon: "heroicon-printer", Group: "Settings",
    Intro: "Choose what your prints show.",
    Documents: []printstudio.Document{{
        Document: receiptDocument, // a printdesign.Document: areas, fields, options, presets
        Views:    []printdesign.Choice{{Value: "80", Label: "80 mm"}, {Value: "58", Label: "58 mm"}},
        Preview: func(ctx *filament.Context, d printdesign.Design, view string) (printstudio.Preview, error) {
            return printstudio.Preview{HTML: drawSample(ctx, d, view), Width: 302}, nil
        },
        Start: designFromOldSettings, // for accounts that saved none; nil: the document's Standard
    }},
    Store:   designs,         // Design, Save, Forget
    Details: businessDetails, // optional card: registered name, tax number…
    CanSave: isOwner,
}))
```

```dart
AdminPage(
  id: 'print-studio',
  label: 'Print studio',
  serverControlled: true,
  builder: (_, admin) => PrintStudioPage(admin: admin, id: 'print-studio'),
)
```

- **Nothing changes until someone saves.** An account without a design prints the standard one, or what `Start` makes of its older settings.
- **Designs from the client are checked** against the document (`Document.Check`): unknown parts, places and options, and parts that must stay, are refused.
- **Previews** are drawn by the app with the same code as the real print, and shown in a sandboxed frame. `Width` is the paper's width in CSS pixels; the frame scales it to fit. Escape the design's texts as you would any user's.
- The API is `<panel>/api/print-studio/<id>`: `GET` the state, `POST documents/<key>/preview`, `PUT` and `DELETE documents/<key>`, `PUT details`.

## Summary Checklist for AI Agents & Developers

When using this documentation to build applications with GoFilament:

1. **Panel**: Define panels with `filament.NewPanel("admin")` and register to `app` with `adminPanel.Register(app)`.
2. **Resources**: Define domain resources with `filament.NewResource[*T]("slug")`, implementing `OnList`, `OnFind`, `OnCreate`, `OnUpdate`, `OnDelete`.
3. **Forms**: Use `res.Form()` with layout containers (`Section`, `Grid`, `Wizard`, `Repeater`) and typed fields (`TextInput`, `Select`, `Toggle`, `ImageUpload`).
4. **Tables**: Use `res.Table()` with columns (`TextColumn`, `BadgeColumn`, `ToggleColumn`), filters (`SelectFilter`, `TrashedFilter`), and actions (`EditAction`, `DeleteAction`).
5. **Reactivity**: Add `.Live()` and `.OnCellUpdate()` for zero-reload table edits and form micro-swaps.
6. **Audit & Timeline**: Instrument resources with `activitylog.EnableAuditLog(res)` and mount `activitylog.NewActivityResource()`.
7. **Support Concierge**: Integrate `support.NewSupportResource()` for AI & live customer support.
8. **Multiplatform**: Add `.Engine(filament.EngineFlutter)` to serve Flutter clients natively and over REST API.

---

## 24. Website visitors (`pkg/visitors`)

The screens of golaravel's `pkg/visits`, which records who opens an app's public pages.

```go
s, err := visitors.New(visitors.Config{
	Recorder: rec,                 // needs at least one funnel
	CanSee:   isStaff,             // who sees them, and may delete a visitor
	Name:     func(kind, name string) string { return names[name] }, // "" shows the recorded name
	Location: colombo,             // time zone of the days and times
})
s.Screens(platformPanel)           // before Register
```

| Slug | Screen |
|---|---|
| `visit-steps` | Where people stop: how many reached each step, and how many went no further. A tab per funnel. |
| `visit-sources` | Where people come from: source and campaign, and how many reached the goal. |
| `visit-pages` | Pages people open: how many people, for how long, and for how many it was the last page. |
| `visit-visitors` | Each visitor with the step they stopped at, and their path. Deleting one deletes all of it. |

Everything is about people who first came in the chosen period.

---

## 25. Wallets and payment accounts

Two ways for a platform to take payments for its customers (shops, sellers), on golaravel's `pkg/wallet` and `pkg/payment/merchants`. An app can use either or both.

**`pkg/wallets`**: payments arrive in the platform's own gateway account, and each owner's share waits in a wallet until it is sent on.

```go
s, err := wallets.New(wallets.Config{
	Wallets: w, Currency: "LKR",
	Owner:      currentShop,                       // whose wallet the user sees
	CanSee:     isShopStaff, CanEdit: isShopOwner, // payouts, refunds, bank details
	CanManage:  isPlatformStaff,
	OwnerNames: shopNames,
})
s.OwnerScreens(shopPanel)         // wallet, wallet-movements, wallet-payouts
s.OperatorScreens(platformPanel)  // wallets, wallet-rules
```

Owners see what is on hold, what can be sent and what is on its way; they add bank details, choose when to be paid and ask for a payout in between. Staff see every wallet, make exceptions for one owner, correct a balance, and set the rules: gateways, schedule, days on hold, fee. Bank transfers made by hand are marked paid on the Payouts screen of `pkg/payments`. Wallets take test money until someone presses "Allow real money" and writes what allows it: holding others' money is regulated in most countries.

**`pkg/merchants`**: each customer gets a gateway account of their own. They fill in an application (`payment-account`); staff open the account at the payment company and enter its keys (`payment-applications`), which go straight onto the customer's own gateway. Identity and bank numbers are encrypted and masked; "Show the full numbers" reveals them to staff and calls `OnReveal`. A payment company with an API for this plugs in as a `merchants.Provider` in golaravel, and the staff step falls away.

Both have slugs as constants (`wallets.OwnerSlugs()`, `merchants.SlugAccount`) for a `NavigationLayout`. `payments.Fields` and `payments.FieldValues` turn a gateway's `[]payment.Field` into form fields and back, for screens of your own.

---

## 26. Brand studio (`pkg/brandstudio`)

Customers make what they put their name on: seals and stamps, business cards, letterheads, envelopes and email signatures, and leaflets, posters and online posts for what they sell. golaravel's `pkg/brandkit` draws them.

```go
store, err := brandstudio.NewSQLStore(db, database.Postgres) // tables brand_designs and brand_design_events
if err := store.Migrate(ctx); err != nil { ... }             // or create them in your own migrations

studio, err := brandstudio.New(brandstudio.Config{
    Store:        store,
    Account:      func(ctx *filament.Context) string { return ctx.Tenant() },
    Business:     businessOf,   // name, registered name and number, contact, logo, colour of an account
    SaveBusiness: saveBusiness, // what is typed on the Business details screen; nil: no such screen
    Seals:        brandstudio.Access{CanView: isOwner, CanManage: isOwner},
    Key:          []byte(secret), FilesURL: "/brand-files",
})
panel.Resources(studio.Seals(), studio.Papers(), studio.Details()) // slugs seals, business-papers, business-details
mux.Handle("GET /brand-files", studio)
```

- **Only trusted people should see seals.** Whoever sees one can download it. `Seals` has its own `Access` for that.
- **Download opens a page** with the files that fit the design, each with what it is for. The link is signed, works for an hour (`LinkTTL`) and needs no sign-in, so treat it like the file itself.
- **History.** Creating, changing, deleting and downloading are recorded with who did it, and shown on the design's page. A file that can't be recorded isn't sent.
- **Designs follow the business details.** What a form leaves empty comes from `Business` when the design is drawn, so a new phone number reaches every card.
- **A company seal needs a registration number.** Someone without a registered company makes a business stamp.
- `Business` is also asked for downloads, with the account from the signed link and no signed-in user.
- **AI connector.** Mark the papers with `.MCP(...)` and `MCPHidden(brandstudio.HiddenFields...)`. Think twice before doing that for seals.

**Leaflets, posters and online posts** need to know what the customer sells:

```go
Marketing: brandstudio.Access{CanManage: mayMarket},
Items: brandstudio.Items{
    Find:    itemOf,      // name, price as written, photo, link; brandstudio.ErrNoItem when it is gone
    Search:  searchItems, // for the picker
    Label:   itemName,
    Suggest: suggest,     // optional: headline and text, such as with golaravel's describe.Advertise
    Picture: picture,     // optional: "Make with AI", such as with golaravel's pkg/ai/images
    Languages: []forms.Option{{Value: "English", Label: "English"}, {Value: "Tamil", Label: "தமிழ்"}},
},
// panel.Resources(studio.Marketing()) // slug marketing
```

- Start one from a product with a row action to `filament.CreateLink(panelPath, brandstudio.SlugMarketing, map[string]string{"item": id})`.
- Someone with their own AI presses "Get a prompt", for a picture or for the whole design, and uploads what the AI made. A finished design is kept as it is: nothing checks the words in it.
- **"Make with AI"** is a button on the picture when `Items.Picture` is set. It sends the item's photo and what the user chose, and puts the answer into the form. Nothing is saved until they press Save. `PictureNote` returns what they agree to first, such as the price in credits, and `CanPicture` hides the button. Give your error a `StatusCode() int` method: its text is shown.
- **Not for everybody yet?** `PictureLock` shows the button grey, with a hint on hover and a "Request access" of your own. golaravel's `pkg/access` keeps the requests, and `access.Screen` is where staff decide:

```go
PictureLock: func(ctx *filament.Context) *forms.ActionLock {
    if requests.Allows(ctx.GoContext(), ctx.Tenant(), "ai-pictures") {
        return nil
    }
    return &forms.ActionLock{Hint: "Request access: this costs extra", Help: "...", Button: "Request access", Run: ask}
},

list, err := access.Screen(access.Config{Store: requests, Features: map[string]string{"ai-pictures": "Pictures made with AI"},
    Names: tenantNames, CanManage: isStaff}) // slug access-requests, on the staff's panel
```

  Any button under a form field can have a lock (`forms.FieldAction.Lock`). The server refuses a locked button, whatever the app shows.
- **Banners, roll-up stands and billboards** are sizes too, with a width and height in centimetres. With a side over 5 metres the print file is drawn at one tenth of the size, and the download page says so. The design's page gives tips, such as fewer words on a billboard or a larger photo.
- **An offer is an item** whose `Price` is what it takes off ("20% off"), with its `Code` and its conditions in `Terms`. Terms are printed on every design, so write all of them. When any of it changes after a download, the design says so. `Items.Word` names what people choose, such as "Product or offer".
- **Ready-made subjects.** An item can bring its own sentence in `Text`, printed when the design has none (not on billboards). Set `Items.Texts` so that the form says so.
- The price is read when the design is drawn. When it has changed since the last download or upload, the design says so in the list.
- Uploads go to a private disk (`Items.Disk`, `local` when empty) under `brand-studio/<account>`, and are deleted with their design.

---

## 27. Salaries (`pkg/payroll`)

`pkg/payroll` is the screens for golaravel's `pkg/payroll`: employees and their salaries, payslips, salary advances, what is owed to funds and the tax office, and everyone's own payslips.

```go
s, err := payroll.New(payroll.Config{
    Payroll: pr, Books: b, // the books pr records in
    Owner:   func(ctx *filament.Context) string { return tenantOf(ctx) },
    CanSee:  isOwner, CanEdit: isOwner,
    Users:    teamOf,     // who can be an employee's sign-in
    Business: businessOf, // name, address and logo on the payslip
    Key: []byte(secret), FilesURL: "/payslips",
    Contributions: "EPF and ETF", Tax: "APIT",
})
s.Screens(panel)              // slugs salaries, payslips, salary-advances, salary-contributions, salary-papers, gratuity, my-payslips
mux.Handle("GET /payslips", s) // the PDFs and lists
```

- **Salaries are private.** Without `CanSee` nobody sees them. An employee whose sign-in is chosen on their salary sees only their own paid payslips, on My payslips; others don't have that screen.
- **A month goes like this:** Make payslips, fill in overtime, commission and leave where there is any, pay the people, then Pay everyone. Someone who isn't ready, such as a day worker without days, is left out and named.
- **Paying here records a payment, it doesn't send money.** It goes into the books, and the payslip is final. Undo payment puts the opposite entry in the books and makes it a draft again.
- Contributions and tax are asked only of owners whose `payroll.Rules` have them.
- **Contributions and tax** and **Yearly lists** have spreadsheets for the funds and the tax office: who is in each month, half year or tax year, with the numbers and amounts the offices ask for. *Your employer number* is written on them.
- **Gratuity** says what everyone gets when they leave, and from which day. It is there when `payroll.Rules.Gratuity` is set.
- A payslip's PDF link is signed, works for an hour (`LinkTTL`) and needs no sign-in, so treat it like the file itself.
- `payroll.Slugs()` lists the screens in menu order, for a `NavigationLayout`.

---

## 28. API keys (`pkg/apikeys`)

The screen where an account makes and deletes the keys of an API it bought. golaravel's `pkg/apikeys` keeps and checks the keys; see its `docs/api-keys.md`.

```go
res, err := screen.Screen(screen.Config{
    Keys:      keys, // golaravel apikeys.Keys
    Account:   func(ctx *filament.Context) string { return ctx.Tenant() },
    CanManage: func(ctx *filament.Context) bool { return isOwner(ctx) },
    GuideURL:  "/developers",                                        // "How to use the API" above the list
    Address:   func(ctx *filament.Context) string { return "https://" + ctx.Request.Host + "/api/v1" },
})
panel.Resource(res)
```

- The screen hides itself while the account's plan has no API (`Keys.Enabled`).
- A new key is on its own page for ten minutes, only for the user who made it. It is kept in memory until then, never in the database: after a restart, or on another server, the user makes a new one.
- A key can read data without a sign-in, so let only owners manage them. The screen has no tools for AI apps.

---

## 29. Sales kit (`pkg/saleskit`)

One screen with everything someone needs to sell: messages to send, presentations to show, files to hand over. golaravel's `pkg/saleskit` keeps the messages users write themselves; see its `docs/sales-kit.md`.

```go
s, err := saleskit.New(saleskit.Config{
    Owner: tenantOf, Kit: kit, // kit: golaravel saleskit.New(store)
    Ready: func(ctx *filament.Context) ([]saleskit.Item, error) {
        return []saleskit.Item{
            {ID: "hello", Kind: saleskit.KindMessage, Title: "First hello", Text: "Hello! Prices start at {price}.\n{link}"},
            {ID: "deck", Kind: "Presentation", Title: "For shops", Text: "Have a look:", Link: "https://example.com/p/shops"},
        }, nil
    },
    Values: func(ctx *filament.Context) (map[string]string, error) {
        return map[string]string{"link": linkOf(ctx), "price": lowestPriceOf(ctx)}, nil
    },
    Placeholders: []saleskit.Placeholder{{Name: "link", Means: "your link"}, {Name: "price", Means: "your lowest price"}},
})
s.Screens(panel)
```

- **Every row is ready to use**: copy it, send it with WhatsApp (which asks to whom), or open its link.
- A line whose placeholder has no value is left out. A placeholder that `Values` doesn't have is refused while writing, with the list of the ones there are.
- Ready items can't be changed. "Make my own version" copies one to the user's own messages.
- For the same text in other languages, give an `Item` for each with its `Language` ("Español"), and list them in `Config.Languages`: each has a tab of its own, and the other tabs stay as they are.
- `CanEdit` says who writes messages; everyone who `CanSee` uses them. `List` and `Save` are for another way in, such as AI tools.
- For presentations with today's prices of who shares them, see `presentations.Options.Prepare`.

---

## 30. Training (`pkg/training`)

Short lessons about your app: a few minutes of reading, then questions. Someone who answers wrong is told why and tries again. golaravel's `pkg/training` keeps who finished what; see its `docs/training.md`.

```go
s, err := training.New(training.Config{
    Training: t, // golaravel training.New(store)
    Lessons:  lessons,
    Owner:    tenantOf,
    Values:   func(*filament.Context) map[string]string { return map[string]string{"app": "Acme"} },
    OnFinished: func(ctx *filament.Context, owner, learner string) error { return certify(ctx, owner) },
})
s.Screens(panel)                            // call before panel.Register
panel.Widgets(s.Progress("Your training")) // gone once everything is finished
```

- Every person has progress of their own. `Training.Everyone(ctx, owner)` is what a manager's list needs.
- Placeholders such as `{app}` work in titles and texts, not in questions.
- `OnFinished` runs when someone finishes the last lesson that isn't `Optional`.
- The right answers never reach the browser.

---

## 31. Campaigns and messages to leads (`pkg/campaigns`, `pkg/leads`)

`pkg/campaigns` has two screens for golaravel's `pkg/campaigns`: **Campaigns**, a link and QR code for each post, ad or leaflet with what it brought, and **My page**, where an owner turns its own page on and writes its own words. The app serves the page itself, for example with golaravel's `pkg/landing`.

```go
s, err := campaigns.New(campaigns.Config{
    Campaigns: c, // golaravel campaigns.New(store)
    Owner:     tenantOf,
    Link:      func(ctx *filament.Context, code string) (string, error) { return pageOf(ctx) + "/" + code, nil },
    Topics:    topics,  // what a page can be about; optional
    Results:   results, // leads and customers by campaign ID; optional
    Currency:  func(*filament.Context) string { return "LKR" }, // asks the cost; optional
})
s.Screens(panel) // call before panel.Register
```

"Open the page" adds `?look=1` to the link, so that the app can leave the owner's own looks out of the count.

**How the page looks**: these are all optional.

```go
Themes:       func(ctx *filament.Context) []landing.Theme { return landing.Themes() },
ThemePicture: func(ctx *filament.Context, id string) string { return "/pictures/" + id + ".jpg" },
Languages:    []forms.Option{{Value: "en", Label: "English"}, {Value: "si", Label: "සිංහල"}},
PhotoDisk:    "public", PhotoDirectory: photosOf, // photos of the owner, turned upright and without the camera's notes
Front:        func(ctx *filament.Context) string { return ownDomainOf(ctx) }, // "" hides the switch
Look:         signedLook, // an address to look at a page before anyone else can
Own:          &campaigns.OwnConfig{Brief: briefOf, Languages: languages},
```

**Pages from my AI** (`Own`): `Brief` tells the prompts what the owner sells and what is true (golaravel's `landing.Brief`). The owner copies a prompt, pastes the HTML back, and `landing.Check` says what has to change, with a text to give back to the AI. A saved page is a draft until the owner publishes it. The app shows it with golaravel's `campaigns.Shown` and `landing.Check`. `Screens.Prompts`, `Check` and `AddOwn` are the same for AI tools.

`campaigns.Review(campaigns.ReviewConfig{…})` is a screen for the people who run the app: every owner's pages, a look at each, *Take down* with a reason, and whether that owner may publish again. `TakenDown` is called so that you can tell the owner. Its slug is `own-pages`.

**A list of leads from a file**: *Import* on the leads takes Excel and CSV files with the headings people use ("Shop
name", "Mobile no", "Remarks", "Assigned to"). Whoever is on the owner's list already, or twice in the file, is left out
and named in the preview. A lead without a stage is new, and nobody gets a message.

**More to do with a lead**: `leads.Config.Actions` adds an app's own actions to open leads, for who may change them:

```go
Actions: []leads.Action{{Name: "register", Label: "Register", Icon: "shield-check", Done: "Registered",
    Help: "Nobody else can take this lead then.",
    Do:   func(ctx *filament.Context, l *talks.Lead) error { return register(ctx, l) }, // its error is shown
}},
```

**Messages to many leads** are a screen of `pkg/leads`, with `leads.Config.Messages`:

```go
Messages: &leads.MessagesConfig{
    Ready:   func(ctx *filament.Context) ([]leads.Text, error) { return myMessages(ctx) },
    HandURL: func(ctx context.Context, owner, message, lead string) string { return signedLink(owner, message, lead) },
}
```

- Leads with an email address get it by email. The app sends them: call golaravel's `leads.Leads.Deliver` every few minutes, and give each email a link that calls `StopMail`.
- For leads with only a phone number, one tap opens WhatsApp with the message. `HandURL` is an address of the app that calls `Handed` and goes on to `leads.WhatsAppURL`; without it there is a button "I sent it".
- Nothing goes out for the first ten minutes (`Wait`). "Stop this message" takes back what isn't sent yet.
- Users who don't see all leads write only to their own.

---

## 32. Quotes and invoices (`pkg/sales`)

`pkg/sales` is the screens for golaravel's `pkg/sales`: what a small business writes for its own work. It is made for many owners in one app.

```go
s, err := sales.New(sales.Config{
    Sales: engine, Site: site, Books: b, // golaravel sales.New and sales.NewSite
    Owner: tenantOf, CanSee: isStaff, CanEdit: isStaff,
    Base:      addressOf,  // the owner's address, for the customer's links
    Business:  businessOf, // who writes to the customer
    Customers: customers,  // who can be chosen instead of typed; optional
    Send:      email,      // optional
    CountryCode: "94", Key: []byte(secret), WhatsAppURL: "/papers-whatsapp",
})
s.Screens(panel)                        // slugs sales-quotes, sales-invoices, sales-repeats, sales-items
panel.Widgets(s.Widget())               // who still has to pay
mux.Handle("/papers/", site)            // the customer's page
mux.Handle("GET /papers-whatsapp", s)   // writes down that it was sent, and opens WhatsApp
```

- **A sale goes like this:** write a quote, send it, the customer says yes on its page (or tells the owner, who writes it down), Make the invoice, Give it its number, send it, and write down the payment. An invoice can also be written without a quote.
- **An invoice with a number can't change.** Take something off with a credit note, cancel it, or give it up as a loss.
- Choosing a customer or a price-list item fills in the other fields. They can still be changed for this one paper.
- `OnQuote` tells the app when a quote was sent, answered or billed here. Answers on the customer's page go to the Site's `OnAnswer`.
- Call `engine.Run` every hour, so that repeating invoices are written.
- The WhatsApp links are signed and work for 12 hours (`LinkTTL`).

## 33. Costs and suppliers (`pkg/costs`)

`pkg/costs` is the screens for golaravel's `pkg/costs`: what a small business spends. It is made for many owners in one app.

```go
s, err := costs.New(costs.Config{
    Costs: engine, // golaravel costs.New
    Owner: tenantOf, CanSee: isStaff, CanEdit: isStaff,
    CanClaim: isEmployee,    // who hands in what they paid themselves; optional
    Disk:     "private",     // photos of receipts; optional
    OnClaim:  tellThem,      // optional
})
s.Screens(panel)          // slugs costs, cost-repeats, suppliers, my-costs
panel.Widgets(s.Widget()) // what must be paid, the most urgent first
```

- **One form for all costs.** "Paid from" says the bank, cash or the owner's own money, or "Not paid yet" for a bill, which then shows on the dashboard until it is paid. A bill can be paid in parts.
- **Employees** see only *Costs I paid*, with their own. Someone with `CanEdit` says yes or no under *Costs*, on the tab *From your team*. A yes makes it a cost, and a debt to the employee.
- **Receipts** are photos or PDFs of up to 10 MB, in a folder for each owner. Use a private disk: the links are signed and work for 30 minutes. A deleted cost takes its receipt along.
- Call `engine.Run` every hour, so that repeating costs are written.
- `OnClaim` runs when an employee hands a cost in, and when it is decided on: look at `Cost.Decision`.

## 34. Goals and commission (`pkg/goals`)

`pkg/goals` is the screens for golaravel's `pkg/goals`: what everyone who sells is asked for in a month, and what they earn with it.

```go
s, err := goals.New(goals.Config{
    Goals: engine, // golaravel goals.New
    Owner: tenantOf, CanSee: isBoss, CanEdit: isBoss,
    Users: team, Currency: currencyOf,
    OnPayroll: onPayroll,             // whose commission gets on a payslip by itself; optional
    Sold:      "a lead that was won", // what counts as a sale, for the help
})
s.Screens(panel)          // slugs team-goals, my-goal
panel.Widgets(s.Widget()) // everyone's own goal; who has none doesn't see it
```

- **Goals and commission** lists every user, for this month and the two before. *Set the goal* asks for the sales a month, an amount for each sale, a percentage of what it is worth, and a bonus. Months that are over can't be changed.
- Opening someone shows the sales behind the commission, and how each is known (`Sale.Proof`): look at it before paying.
- **My goal** and the dashboard show employees their own.
- Give golaravel's payroll `Earned: engine.Earned`, and the commission is on the payslips by itself.

## 35. Day plan and leave (`pkg/planner`)

`pkg/planner` is the screens for golaravel's `pkg/planner`: what everyone in a small team does today and in the days after, and their leave.

```go
s, err := planner.New(planner.Config{
    Planner: engine, // golaravel planner.New
    Owner:   tenantOf,
    SeesAll: isBoss, // sees everyone's plan and gives tasks; everyone else sees their own
    Users:   team,
    Customers: customers,                       // who a task can be about; optional
    Others:    map[string]planner.Other{"lead": followUps}, // how lines of a planner.Source are finished and moved
    CanAsk:    isEmployee,                      // who asks for leave
    SeesLeave: isBoss, CanDecide: isBoss,       // who says yes to it
    OnLeave:   tellThem, OnGiven: tellThem,     // optional
})
s.Screens(panel)          // slugs day-plan, my-leave, leave
panel.Widgets(s.Widget()) // the signed-in user's own day; who has nothing to do doesn't see it
```

- **Day plan** opens with what is for today and what is late. *Board* shows the next seven days as columns; dragging a card moves it to that day. *Done* asks what came of it.
- Lines of a `planner.Source`, such as leads to get back to, are written down and moved with your `Others`, by what their key starts with. They can't be edited or deleted here.
- **My leave** says how many days of each kind are left. Employees can take leave back until it starts.
- **Leave** is for whoever decides: approve, refuse with a reason, or write down leave they agreed on already. *Days a year* sets how many days there are and when nobody works.
- Give golaravel's payroll `Unpaid: engine.UnpaidDays` and set `payroll.Config.CountsLeave`, and unpaid leave is off the salary by itself.

## 36. Taxes and files for the accountant (`pkg/taxes`)

`pkg/taxes` is the screens for golaravel's `pkg/taxes`: what a small business owes the tax office, worked out from its books.

```go
s, err := taxes.New(taxes.Config{
    Taxes: engine, Books: b, // golaravel taxes.New, and the books it reads
    Owner: tenantOf, CanSee: isBoss, CanEdit: isBoss,
    Key: []byte(secret), FilesURL: "/tax-files",
})
s.Screens(panel)                 // slugs tax-papers, accountant-files
mux.Handle("GET /tax-files", s)  // the spreadsheets
```

- **Tax to pay** lists the VAT of each month or quarter, the tax kept back from people the business paid, and the tax its customers kept back, with the day to pay by. *Get the list* is a spreadsheet with the totals and every invoice and bill behind them. *Record payment* puts it in the books.
- **For your accountant** has one spreadsheet for each tax year and each of the last twelve months: journal, trial balance, profit and loss, balance sheet and the tax lists.
- Give the books `taxes.Accounts()` of golaravel's `pkg/taxes`. Then *Paid* on a cost and *They paid* on an invoice ask for the part that was kept back as tax. `costs.Config.KeptHelp` and `sales.Config.HeldHelp` say when the law asks for it.
- Links to files are signed, work for an hour (`LinkTTL`) and need no sign-in, so treat them like the file itself.
- `xlsx.Workbook` writes any spreadsheet of several sheets, `xlsx.Serve` sends one to download.

## 37. Devices (`pkg/devices`)

`pkg/devices` is the screens for golaravel's `pkg/devices`: the printers, scanners and tills a small business sells or lends.

```go
s, err := devices.New(devices.Config{
    Devices: engine, // golaravel devices.New
    Owner:   tenantOf, CanSee: isStaff, CanEdit: isBoss,
    Customers: customers, // who can be chosen; a name can always be typed. Optional
    Shows:     onlyTheirs, // leaves devices out for some users. Optional
})
s.Screens(panel)          // slugs devices, device-models
panel.Widgets(s.Widget()) // warranties that end within 30 days; hidden when there are none
```

- **Devices**: *New device* takes several serial numbers at once, one on each line. *Give to a customer* asks sold or lent, and the months of warranty. *Send to repair*, *Back from repair*, *Take back* and *Broken or lost* say where it went, and the device keeps all of it under *What happened*.
- **How many I have** counts each model: in stock, at customers, lent, in repair.
- No money is written here. Use `pkg/costs` for what was bought and `pkg/sales` for what was sold.

## 38. Chats with website visitors (`support.NewWebsiteChats`)

golaravel's `support.MountVisitors` puts the AI chat on public pages, for people who are not signed in; the owner of the page pays for the answers. This is the screen where the owner reads those chats.

```go
chats, err := support.NewWebsiteChats(support.WebsiteChatsConfig{
    Service: visitors, // golaravel support.NewVisitorService
    Site:    tenantOf, // whose website, as in VisitorSite.ID; "" shows nothing
    Show:    mayReadChats, // optional
    Group:   "Online store",
})
panel.Resource(chats) // slug website-chats
```

- **Waiting for you** lists visitors who left a phone number or email address, and those who wrote back to a person. The menu shows how many.
- **Reply** takes over from the assistant, which stays silent for that visitor until **Done**.
- A user reads only the chats of their `Site`; every read and every action asks again.
- `support.DeleteOldWebsiteChats(ctx, visitors, 365*24*time.Hour)`, run once a day, deletes old conversations.

## 39. Contracts, stages and licences (`pkg/contracts`)

`pkg/contracts` is the screens for golaravel's `pkg/contracts`: work that is invoiced every month or year, projects paid in stages, hours that are included, and the licences, domain names and hosting customers have until a day. The app makes the invoices.

```go
s, err := contracts.New(contracts.Config{
    Contracts: engine, // golaravel contracts.New
    Owner:     tenantOf, CanSee: isStaff, CanEdit: isBoss,
    Customers: searchCustomers, Customer: customerByID,
    Items:     searchProducts,                                     // optional: lines can be chosen
    InvoiceURL: func(id string) string { return "/invoices/" + id }, // optional
    Unpaid:    stillToPay,                                         // optional: what is owed of the invoices
    Auto: true, Mail: true, // the app makes and emails the invoices of engine.Waiting
})
s.Screens(panel)                      // slugs contracts, contract-stages, licences
panel.Widgets(s.Income(), s.Ending()) // hidden while there is nothing to show
```

- **Contracts**: *Make the invoice* is there when one is due; the menu shows how many are. *Pause*, *End* and *Open again* keep the reason, and *Change the price* works by percent. The page of a contract lists its invoices, stages, hours and what happened.
- **Included hours** are asked for when golaravel's `Options.Time` counts them. Say in `HoursHelp` how work gets under a contract.
- **Stages** lists what is still to be done or invoiced in all projects. *Done* lets a stage be invoiced.
- **Licences and renewals** can make a key, and *Renew* adds the time after the last day. One that is paid with a contract is on hold while that contract is paused or has ended.
- `Explain` turns the refusals of your own invoices, such as a credit limit, into words for the person.

## 40. Quotation requests and approval stages (`pkg/quotes`)

`pkg/quotes` is the screens for golaravel's `pkg/quotes`: customers ask a price for things that have none for everyone, people write the quotation, the ones who must approve it do, and the customer accepts it.

```go
s, err := quotes.New(quotes.Config{
    Quotes: engine, // golaravel quotes.New
    Owner:  tenantOf, CanSee: isStaff, CanEdit: isSales, CanManage: isBoss,
    Person: personOf,                      // the user with their roles (approval.Person)
    Roles:  rolesOf,                       // what a stage can be approved by
    Customers: searchCustomers, Items: searchProducts, // optional: they can be chosen
    CustomerURL: customerPage,             // optional: where the customer answers
    MadeURL: func(m quotes.Made) string { return "/orders/" + m.ID }, // optional
})
s.Screens(panel) // slugs quotation-requests, approval-stages
```

- **Quotation requests**: a request starts with the usual prices. *Write or change* sets the prices for this customer, and *Send* asks for the approvals or, without stages, sends it. *Approve* and *Send back* are there for whoever has a role of the stage that waits. *Give more time*, *Close* and *What the customer sees* do what they say. The menu counts what waits for the user.
- **Approval stages**: the boss adds stages, chooses the roles of each and moves them up and down. A stage can be for large totals or discounts only. The last one has the final say.
- Whoever approves needs `CanSee`, but not `CanEdit`. Nobody approves what they sent themselves, except an `Owner`.
- A change after the approval takes the quotation back, and it needs its approvals again.
- *Settings* has the days a quotation can be accepted and the note on every new one.
- `Explain` turns the refusals of your own orders into words for the person.

## 41. An account's own email (`pkg/mailboxes`)

`pkg/mailboxes` is the screen for golaravel's `pkg/mailboxes`: an account types the settings of its own mailbox, and its emails go out from there instead of from your app's address.

```go
s, err := mailboxes.New(mailboxes.Config{
    Boxes: boxes, // golaravel mailboxes.New
    Owner: tenantOf, CanManage: isBoss,
    AppName:   "app@example.com",                 // shown as the sender until an account has its own
    UserEmail: func(ctx *filament.Context) string { … }, // optional: where a test email goes
})
panel.Resource(s.Resource()) // slug email-account
panel.Widgets(s.Notice())    // only there while the account doesn't work
```

- The screen has one line: who the emails come from, and whether that works. *Set up or change* asks for Gmail, Microsoft 365, Zoho or any other server, and says what each needs, such as an app password.
- Saving signs in to the server first. What is wrong is shown at its field, and nothing that doesn't work is saved.
- *Send a test email* goes out from the account itself, *Turn off* keeps the settings, and *Remove* deletes them with the password.
- When the account stops working, emails go out from your app's address. The menu and the dashboard say so until it works again.
- There are no tools for AI apps, because a password must not pass through a chat.
