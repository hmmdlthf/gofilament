# GoFilament 🚀

> **High-Performance, Type-Safe Full-Stack Admin Panel & Application Toolkit for GoLaravel & Ent ORM**
>
> 📖 **Comprehensive AI & Developer Documentation**: See [DOCUMENTATION.md](DOCUMENTATION.md) for the complete API reference, dual-engine architecture guide, and end-to-end code blueprints.

Inspired by Laravel's renowned Filament ecosystem, **GoFilament** reimagines rapid admin panel and portal development for Go. Built natively on top of the **GoLaravel** kernel and **Ent ORM**, GoFilament combines compile-time type safety with sub-millisecond execution, Templ SSR, a small plain browser script, and HTMX micro-swaps—all within a single compiled Go binary.

---

## ⚡ Key Architectural Highlights

- **Compiled Type-Safety (`Resource[T]`)**: Full CRUD schemas, forms, tables, and filters are bound to your Ent models at compile time without reflection bottlenecks.
- **Ent ORM Direct Graph Integration**: Native hooks for predicates, mutations, eager-loading, soft deletes, and multi-tenancy privacy scopes.
- **Zero-Node Reactive Frontend**: Powered by **Templ** (compile-time SSR), one plain script, `filament.js` (client state), and **HTMX** (targeted DOM morphing) with no Node.js, Webpack, or npm runtime dependency.
- **Micro-Millisecond Performance**: Table rendering under 1ms, form hydration under 0.8ms, and throughput exceeding 85,000 requests/sec on GoLaravel's zero-allocation radix router.
- **Embedded Web Assets**: The stylesheet, `filament.js`, the font and the SVG icons are compiled directly into the binary via `//go:embed`.
- **Artisan Code Generators**: `artisan make:filament-panel`, `artisan make:filament-resource`, `artisan make:filament-widget`, etc.

---

## 📦 Installation

```bash
go get github.com/golaravel/gofilament
```

GoFilament builds on a released GoLaravel version (see `go.mod`), whose module path is
`github.com/hmmdlthf/golaravel` from v1.45.0. Import GoLaravel by that path in your app too, and drop any
`replace` line for the old `github.com/golaravel/golaravel` path.

### Working on GoLaravel and GoFilament together

To build against a local GoLaravel checkout instead of the release, use a Go workspace
(`go.work` is git-ignored) rather than editing `go.mod`:

```bash
go work init .
go work edit -replace github.com/hmmdlthf/golaravel=../golaravel
```

When GoLaravel ships a new version, bump it in `go.mod`:

```bash
go get github.com/hmmdlthf/golaravel@vX.Y.Z
go mod tidy
```

---

## 🛠️ Quickstart: Building an Admin Panel

### 1. Configure the Panel

```go
package main

import (
    "github.com/golaravel/gofilament/pkg/filament"
    "github.com/golaravel/gofilament/pkg/widgets"
    "github.com/hmmdlthf/golaravel/pkg/golaravel"
)

func main() {
    app := golaravel.Default()

    // 1. Configure Panel
    adminPanel := filament.NewPanel("admin").
        Path("/admin").
        BrandName("Acme Operations").
        DarkMode(true).
        SidebarCollapsibleOnDesktop().
        MaxContentWidth(filament.Width7xl).
        NavigationGroups([]string{
            "Staff & Permissions",
            "Shop Management",
        })

    // 2. Add Dashboard KPI Widget with Sparklines
    adminPanel.Widget(widgets.NewStatsOverviewWidget(func(ctx *filament.Context) []widgets.Stat {
        return []widgets.Stat{
            *widgets.NewStat("Total Revenue", "$128,430").
                Description("+32% this month").
                Color("success").
                Chart([]int{15, 22, 35, 45, 60, 78, 128}),
            *widgets.NewStat("Active Orders", "84").
                Description("5 pending dispatch").
                Color("warning"),
        }
    }))

    // 3. Register Panel into GoLaravel
    adminPanel.Register(app)

    app.Run(":8080")
}
```

---

### 2. Define a Typed Ent Resource (`Resource[T]`)

```go
package resources

import (
    "github.com/golaravel/gofilament/pkg/filament"
    "github.com/golaravel/gofilament/pkg/forms"
    "github.com/golaravel/gofilament/pkg/tables"
    "github.com/golaravel/gofilament/pkg/infolists"
    "my-app/app/ent"
)

type UserResource struct {
    *filament.BaseResource[*ent.User]
}

func NewUserResource() *UserResource {
    res := filament.NewResource[*ent.User]("users").
        ModelName("User").
        PluralModelName("Users").
        NavigationGroup("Staff & Permissions").
        NavigationIcon("heroicon-users").
        NavigationBadge(func(ctx *filament.Context) string {
            count, _ := ctx.Ent().User.Query().Count(ctx)
            return fmt.Sprintf("%d", count)
        }).
        Form(func(form *forms.Form) *forms.Form {
            return form.Schema(
                forms.Section("Account Profile").
                    Columns(2).
                    Schema(
                        forms.TextInput("name").Required().Placeholder("e.g. John Doe"),
                        forms.TextInput("email").Email().Required().Placeholder("user@example.com"),
                        forms.Select("role").
                            Options(map[string]string{
                                "admin":  "Administrator",
                                "editor": "Editor",
                                "viewer": "Viewer",
                            }).
                            Default("viewer"),
                        forms.Toggle("is_active").Label("Active Status"),
                    ),
            )
        }).
        Table(func(table *tables.Table[*ent.User]) *tables.Table[*ent.User] {
            return table.
                Columns(
                    tables.TextColumn[*ent.User]("id").Sortable(),
                    tables.TextColumn[*ent.User]("name").Searchable().Sortable().Weight("bold"),
                    tables.TextColumn[*ent.User]("email").Searchable().Copyable(),
                    tables.BadgeColumn[*ent.User]("role").Colors(map[string]string{
                        "admin":  "danger",
                        "editor": "warning",
                        "viewer": "success",
                    }),
                    tables.ToggleColumn[*ent.User]("is_active"),
                    tables.TextColumn[*ent.User]("created_at").DateTime().Sortable(),
                ).
                Filters(
                    tables.SelectFilter("role").Options(map[string]string{
                        "admin":  "Administrators",
                        "editor": "Editors",
                    }),
                ).
                Actions(
                    tables.ViewAction[*ent.User](),
                    tables.EditAction[*ent.User](),
                    tables.DeleteAction[*ent.User](),
                ).
                BulkActions(
                    tables.DeleteBulkAction(),
                )
        }).
        Infolist(func(infolist *infolists.Infolist) *infolists.Infolist {
            return infolist.Schema(
                infolists.Section("User Overview").
                    Columns(2).
                    Schema(
                        infolists.TextEntry("name").Weight("bold"),
                        infolists.TextEntry("email").Copyable(),
                        infolists.BadgeEntry("role"),
                        infolists.TextEntry("created_at").DateTime(),
                    ),
            )
        })

    return &UserResource{BaseResource: res}
}
```

```go
    // In your resource constructor:
    userResource := resources.NewUserResource()

    // Bind directly to your Ent client with zero boilerplate!
    entdriver.BindClient(userResource, client.User)
```

---

## 🎨 Form Builder Components

| Component | Description |
|---|---|
| `forms.TextInput(name)` | Text, email, password, tel, numeric with live debouncing and validation |
| `forms.Textarea(name)` | Multi-line text with configurable rows and character count |
| `forms.RichEditor(name)` | Full WYSIWYG rich text editor with toolbar (bold, lists, headings, links, code) |
| `forms.MarkdownEditor(name)` | Markdown editor with toolbar and real-time Write / Preview tabbed interface |
| `forms.Select(name)` | Dropdown options with searchability and multi-select |
| `forms.Toggle(name)` | Boolean toggle switch |
| `forms.DatePicker(name)` | Date and datetime-local picker |
| `forms.FileUpload(name)` | Drag-and-drop file upload with live previews, multi-file and size limits |
| `forms.ImageUpload(name)` | Specialized image uploader with avatar circular mode and live preview cards |
| `forms.ColorPicker(name)` | Visual color picker with palette presets, native wheel, and hex sync |
| `forms.TagsInput(name)` | Interactive tag pills with autocomplete suggestions and key triggers |
| `forms.Grid(cols)` | Responsive multi-column layout grid |
| `forms.Section(title)` | Bordered card section with collapsible support |
| `forms.Tabs(...)` | Tabbed form schemas |
| `forms.Wizard(...)` | Sequential step-by-step form wizard with progress indicators |
| `forms.Repeater(name)` | Dynamic nested arrays with reordering (`↑`/`↓`), collapsing, and grid support |

### 🛡️ Server-side validation and input whitelisting

Every create, update, inline edit, relation form and row-action form is checked
on the server against the form you declared, in both engines and in the API
(`forms.Validate`). Your handler receives **only the form's fields**:

- keys that are not fields, `Disabled()` fields, fields hidden by `Visible(...)`
  and fields whose `Dehydrated(...)` returns false are dropped;
- `Required()` / `RequiredOnCreate()`, `MinLength` / `MaxLength`, `Numeric()`,
  `Email()`, `URL()`, select / radio / checkbox options (including
  `OptionsUsing`, resolved per request), dates and times, tag limits and
  repeater `MinItems` / `MaxItems` are enforced, repeater items recursively;
- updates are partial: absent keys are left alone, but a required field cannot
  be emptied.

A failed check answers `422` with `{"error": "...", "errors": {"field": "..."}}`
(`lines.0.sku` inside repeaters); the web engine re-renders the form with the
messages. Inline cell edits only reach columns that are editable in the table
(`ToggleColumn`, `SelectColumn` with its options, `TextInputColumn`, `.Editable()`).
Resources without a form get the data unchanged; call
`res.AcceptUnvalidatedInput()` (or the same on a relation manager) only if your
handlers validate and whitelist input themselves.

Writes also need a record the user may see: update, delete, inline edit and
bulk delete load the record first, and a lookup error (`404`), `CanView` or
`CanEdit` / `CanDelete` refusal (`403`) stops them. Bulk restore and force
delete check `CanRestore` / `CanForceDelete` for every id.

Sign-in is throttled: 5 failed attempts per client and login name per minute
(and 20 per client across names) answer `429` with `Retry-After`, on
`POST <panel>/api/login` and the web login form. Tune it with
`panel.LoginThrottle(n, window)` (`0` disables it). Counters use golaravel's
rate limit store, in memory by default: use a Redis store when the panel runs
on several processes. While that store is failing, each process counts failed
attempts itself, so the limit still holds (per process) and people can sign in.

### 📁 File & Image Uploads (`forms.FileUpload` & `forms.ImageUpload`)

Support for drag-and-drop file handling with instant client-side image preview and circular avatar mode:

```go
// 1. Standard Drag & Drop File Upload
forms.FileUpload("attachment").
    Label("Contract Document").
    AcceptedFileTypes("application/pdf", "image/png", "image/jpeg").
    MaxSize(10240). // 10 MB
    Required()

// 2. Mobile-First Circular Avatar Mode
forms.ImageUpload("avatar").
    Label("Profile Photo").
    Avatar().
    HelperText("Recommended: 400x400 square photo").
    Required()
```
- **Automatic Multipart Encoding**: Forms containing upload fields automatically render with `enctype="multipart/form-data"`.
- **Existing File Retention**: Retains existing file paths (`name_existing`) if no replacement file is chosen.
- **Client Previews**: Generates instant `URL.createObjectURL` thumbnail previews upon file selection without waiting for server roundtrips.

---

### 📝 Rich Text & Markdown Editors (`forms.RichEditor` & `forms.MarkdownEditor`)

```go
// 1. WYSIWYG Rich Text Editor
forms.RichEditor("content").
    Label("Article Body").
    MinHeight("280px").
    Required()

// 2. Dual-Mode Markdown Editor with Write / Preview Tabs
forms.MarkdownEditor("documentation").
    Label("API Documentation").
    Rows(12).
    Previewable(true)
```
- **RichEditor**: Full formatting suite: Bold (`B`), Italic (`I`), Underline (`U`), Strikethrough (`S`), Headings (`H1`, `H2`, `H3`, `P`), Bullet Lists, Numbered Lists, Blockquotes, Code blocks, Hyperlinks with modal prompts, Clear format, and Undo/Redo.
- **MarkdownEditor**: Real-time Write / Preview tab switching with instant client-side markdown parsing and token insertion toolbar.

---

### 🔁 Dynamic Reorderable Repeater (`forms.Repeater`)

Allow operators to dynamically add, remove, collapse, and reorder sub-record arrays with automatic input name scoping (`items[0][sku]`, `items[1][sku]`):

```go
forms.Repeater("line_items").
    Label("Order Items").
    ItemLabel("Item").
    Collapsible(true).
    Reorderable(true). // Enables Move Up (↑) and Move Down (↓) buttons
    Grid(3).           // 3-column responsive layout per repeater item
    MinItems(1).
    MaxItems(15).
    AddActionLabel("+ Add Line Item").
    Schema(
        forms.TextInput("sku").Label("SKU").Required(),
        forms.TextInput("quantity").Numeric().Label("Qty").Required(),
        forms.TextInput("price").Numeric().Label("Price ($)").Required(),
    )
```
- **Automatic Bracket Notation Parsing**: Server-side `forms.ParseFormData` automatically converts `line_items[0][sku]` into structured `[]map[string]any` slices inside resource create and update handlers.
- **Reorderable & Collapsible**: Move items up and down with instant DOM reordering controls; collapse completed cards to save screen space.

---

### 🏷️ TagsInput & ColorPicker

```go
// Interactive tag chips with autocomplete suggestions
forms.TagsInput("technologies").
    Label("Tech Stack").
    Suggestions("Go", "Ent ORM", "Laravel", "Flutter", "Tailwind", "Alpine.js").
    MaxTags(8)

// Color picker with palette swatches and 2-way hex synchronization
forms.ColorPicker("primary_color").
    Label("Brand Primary Color").
    Presets("#6366f1", "#10b981", "#f59e0b", "#ef4444", "#3b82f6", "#8b5cf6")
```

---

### 🧙 Multi-Step Form Wizard (`forms.Wizard`)

Break complex or lengthy input workflows into structured, intuitive multi-step wizards with full step validation, progress indicators, and custom actions:

```go
forms.Wizard(
    forms.WizardStep("Personal Information").
        Description("Your contact and profile details").
        Icon("heroicon-o-user").
        Badge("Step 1").
        BadgeColor("primary").
        Schema(
            forms.TextInput("name").Required(),
            forms.TextInput("email").Email().Required(),
        ),
    forms.WizardStep("Company Details").
        Description("Tell us about your organization").
        Icon(`<svg viewBox="0 0 20 20"><path d="..."/></svg>`).
        Badge("Optional").
        BadgeColor("warning").
        Schema(
            forms.TextInput("company_name"),
            forms.TextInput("vat_number"),
        ),
    forms.WizardStep("Confirmation").
        Description("Review terms and finalize").
        Badge("Final").
        BadgeColor("success").
        Schema(
            forms.Toggle("terms_agreed").Label("I accept terms & conditions").Required(),
        ),
).
    Skippable(false).                         // Gate forward navigation behind valid step completion
    ProgressBar(true).                        // Animated completion percentage bar
    StartStep(1).                             // Initial active step
    NextActionLabel("Continue →").           // Custom Next button label
    PreviousActionLabel("← Go Back").         // Custom Previous button label
    SubmitAction("Complete Registration").    // Custom final Submit button label
    CancelAction("/admin/users", "Cancel")    // Cancel action link
```

- **Client-Side Validation Gate**: Evaluates `checkValidity()` and `reportValidity()` across inputs on the active step before allowing forward progression.
- **Flexible Navigation**: With `.Skippable(false)`, users can return to any previously visited step at any time while forward progression requires valid input. With `.Skippable(true)`, users may freely jump directly to any step.
- **Dynamic Progress Bar**: Live visual indicator displaying completed percentage `((currentStep / totalSteps) * 100)%`.
- **Badges & Icons**: Contextual badges (`primary`, `success`, `warning`, `danger`, `info`) and support for SVG or font icon classes.
- **Error Auto-Activation**: If server validation fails upon form submission, the wizard automatically switches directly to the first step containing invalid fields.
- **Mobile Responsive**: Adapts seamlessly to mobile viewports with a compact step summary (`Step X of Y: Step Title`) without horizontal layout overflow.

---

### Live Reactive Fields (`.Live()`)

While the user types or picks an option, the server recalculates the form and the page takes over what changed. Nothing is saved until the user presses Save:

```go
forms.TextInput("slug"),

forms.TextInput("title").
    Live(forms.Debounce(300 * time.Millisecond)).
    AfterStateUpdated(func(state any, form *forms.Form) {
        title, _ := state.(string)
        form.SetState("slug", slugify(title))
    })
```

In a repeater or builder row, the hook's form is that row; `Parent()` is the whole form:

```go
forms.Repeater("lines").Schema(
    forms.TextInput("price"),
    forms.TextInput("qty").Live().AfterStateUpdated(func(state any, row *forms.Form) {
        row.SetState("sum", multiply(state, row.GetState("price")))
        row.Parent().SetState("total", total(row.Parent().GetState("lines")))
    }),
    forms.TextInput("sum"),
)
```

---

## 📊 Table Builder Features

GoFilament's Table Builder (`pkg/tables`) provides a high-performance, type-safe data grid with server-side pagination, sorting, filtering, bulk actions, and advanced client interactivity:

```go
table := tables.New[*Customer]().
    Toggleable(true).               // Enable Column Show/Hide dropdown
    Reorderable("sort_order").      // Enable Drag-and-Drop row reordering
    Columns(
        tables.TextColumn[*Customer]("id").Sortable(),
        tables.TextColumn[*Customer]("name").Editable(true).Sortable(), // Inline editable on click
        tables.SelectColumn[*Customer]("status").Options(map[string]string{
            "active":   "Active",
            "inactive": "Inactive",
            "pending":  "Pending Review",
        }), // Inline select dropdown
        tables.ToggleColumn[*Customer]("is_verified"),                 // Interactive toggle switch
        tables.TextColumn[*Customer]("email").Copyable(),
        tables.TextColumn[*Customer]("notes").ToggledHiddenByDefault(true), // Hidden until toggled
    ).
    Filters(
        tables.SelectFilter("status").Options(map[string]string{
            "active": "Active Only",
        }),
    ).
    Actions(
        tables.EditAction[*Customer](),
        tables.DeleteAction[*Customer](),
    ).
    BulkActions(
        tables.DeleteBulkAction(),
        tables.ExportBulkAction(),
    )
```

---

### 🗑️ Soft Deletes & Trash Recovery Bin (`res.SoftDeletes()`)

Protect your application from accidental data loss with full lifecycle soft-delete support and Trash Recovery Bin:

```go
res := filament.NewResource[*Document]("documents").
    SoftDeletes(true).                           // Enables soft-delete awareness and trash scoping
    OnRestore(func(ctx *filament.Context, id string) error {
        return db.RestoreDocument(ctx, id)
    }).
    OnForceDelete(func(ctx *filament.Context, id string) error {
        return db.PermanentlyDeleteDocument(ctx, id)
    })
```

- **Automatic Trashed Filter**: Injects a 3-state scope filter (`Without Trashed` (default active), `With Trashed`, and `Only Trashed` (trash bin view)) into the table toolbar.
- **Dynamic Row Action Swapping**: Active records show standard `Edit` and `Delete` actions, while trashed records automatically display `Restore` (`⟲`) and `Force Delete` (`🗑`) actions with safety confirmation modals.
- **Visual Highlight**: Trashed records automatically display `[Trashed]` badges and muted row styling (`.table-row-trashed`).
- **Bulk Operations**: Seamlessly restore or purge batches of records with `tables.RestoreBulkAction()` and `tables.ForceDeleteBulkAction()`.
- **Activity Log Audit Trail**: Intercepts restore and force delete operations, recording `restored` and `force_deleted` events in the audit trail.
- **REST API Support**: Native endpoints at `/admin/api/resources/{slug}/restore` and `/admin/api/resources/{slug}/force-delete`.

### ⚡ Advanced Table Capabilities:

- **✏️ Inline Cell Editing**: Edit values directly in the table row without opening edit modals or full pages:
  - `TextInputColumn[T](name)`: Direct inline text edits synced on blur or `Enter`.
  - `SelectColumn[T](name)`: Immediate status/role updates via interactive dropdown.
  - `ToggleColumn[T](name)`: Instant visual switch animation persisting state asynchronously.
  - `TextColumn[T](name).Editable(true)`: Click-to-edit inline field with `Esc` revert and `Enter` save.
  - Automatic backend integration: Routes `POST /admin/{resource}/cell` and `POST/PATCH /admin/api/resources/{slug}/:id/cell`, triggering `r.OnCellUpdate(func(ctx, id, column, value) error)` or model updates.
- **👁️ Dynamic Column Toggling (Show/Hide)**: Operators can customize which columns are visible via a "Columns" dropdown menu. Preferences are automatically persisted to browser `localStorage` across page visits.
- **↕️ Drag-and-Drop Row Reordering**: Reorder records with grip handles (`⋮⋮`). Dragging a row dispatches an asynchronous update to `POST /admin/{resource}/reorder` and `POST /admin/api/resources/{slug}/reorder`, calling `r.OnReorder(func(ctx, orderedIDs) error)`.
- **🚀 Server-Side Sorting & Filtering**: Multi-column sorting (`↑`, `↓`), search bars, `SelectFilter`, and `TernaryFilter` (soft-deletes).
- **📅 Range filters**: `tables.DateRangeFilter("created_at")` and `tables.NumberRangeFilter("amount")` give "from / to" inputs (web) and a range dialog (Flutter). Your list handler receives `filters["created_at"] = "2026-01-01,2026-01-31"` (either side may be empty). Turn it into SQL with `f.Condition(value)` + `tables.BuildAdvancedSearchSQLFor` (the end date is inclusive), or check in-memory records with `f.Matches(value, v)`.
- **🧮 Summaries & grouping**: `tables.TextColumn[T]("amount").Summarize(tables.Sum, tables.Avg)` shows aggregates under the column for the page and per group (`tables.Sum`, `Avg`, `Count`, `Min`, `Max`). `res.SummariesUsing(func(ctx, search, filters) (tables.Summaries, error))` adds an "All results" row computed by your database (and `summaries` in the API). `t.Groups("status")` / `t.DefaultGroup("status")` let users group rows with a header and subtotal per group; while grouped, the list is sorted by the group column. Web and Flutter.
- **🔒 Edit conflicts**: `res.Versioned(func(r *Order) string { return r.UpdatedAt.String() })` stops one admin from silently overwriting another's save. Edit forms (web and Flutter) carry the version they were opened with; a stale save gets 409 and the editor offers *Reload* or *Overwrite*. For a race-free write, use `filament.ExpectedVersion(ctx)` in your `OnUpdate` (`UPDATE ... WHERE id = ? AND updated_at = ?`). Inline cell edits are checked too (rows carry their version, and each save returns the new one), and relation managers take the same `rm.Versioned(...)` (needs `OnFind`). API clients that send no `_version` are not checked.
- **🧮 Summaries & grouping**: `tables.TextColumn[T]("amount").Summarize(tables.Sum, tables.Avg)` shows aggregates under the column for the page and per group (`tables.Sum`, `Avg`, `Count`, `Min`, `Max`). `res.SummariesUsing(func(ctx, search, filters) (tables.Summaries, error))` adds an "All results" row computed by your database (and `summaries` in the API). `t.Groups("status")` / `t.DefaultGroup("status")` let users group rows with a header and subtotal per group; while grouped, the list is sorted by the group column. Web and Flutter (table and phone layouts).
- **🔒 Edit conflicts**: `res.Versioned(func(r *Order) string { return r.UpdatedAt.String() })` stops one admin from silently overwriting another's save. Edit forms (web and Flutter) carry the version they were opened with; a stale save gets 409 and the editor offers *Reload* or *Overwrite*. For a race-free write, use `filament.ExpectedVersion(ctx)` in your `OnUpdate` (`UPDATE ... WHERE id = ? AND updated_at = ?`). API clients that send no `_version` are not checked.
- **📦 Streaming Bulk & Header Actions**: In-line View/Edit/Delete actions, multi-record delete, and streaming data export (`CSV`, `TSV`, `JSON`).

---

## 🔔 Real-Time Notifications Engine & Drawer

GoFilament features a complete notification ecosystem with toast popups, database persistence, an interactive slide-out drawer, and real-time Server-Sent Events (SSE) push powered by GoLaravel's `pkg/broadcast` hub:

```go
// 1. Enable Database Notifications on your panel
adminPanel.DatabaseNotifications(true)

// 2. Dispatch a real-time notification from any handler, background job, or event listener
notifications.Send("admin_user", notifications.Make("Order #101 Placed").
    Success().
    Body("Customer placed a new order for $250.").
    Action("View Order", "/admin/orders/101").
    DurationMs(4000),
)

// Or broadcast to all connected operators
notifications.SendToAll(notifications.Make("Deployment Succeeded").Info())
```

- **Topbar Bell & Badge**: Displays live unread count (`#notif-unread-badge`), which auto-increments upon receiving real-time events.
- **Slide-Out Notification Drawer**: Click the bell icon to slide out the notification center, view historical alerts, open action links, mark individual items as read, or clear all.
- **Server-Sent Events (SSE)**: Built-in `GET /admin/notifications/stream` connection streams new alerts instantly into the browser with zero polling overhead.
- **REST API Support**: Native endpoints for mobile/Flutter clients at `/admin/api/notifications`.

---

## 🏢 Multi-Tenancy & Tenant Switcher

GoFilament integrates natively with GoLaravel's `privacy.TenantMixin`, providing tenant resolution, automatic privacy scope injection, and an interactive topbar organization switcher:

```go
panel := filament.NewPanel("admin").
    Path("/admin").
    Tenancy(&filament.TenantConfig{
        Enabled:         true,
        PathScoping:     true, // scoped URLs: /admin/{tenant}/...
        RegistrationURL: "/admin/tenants/new",
        ProfileURL:      "/admin/{tenant}/settings",
    }).
    TenantLoader(func(ctx *filament.Context) ([]filament.Tenant, error) {
        // Return workspaces accessible to the authenticated user
        return []filament.Tenant{
            filament.TenantItem{Key: "acme", Name: "Acme Corp"},
            filament.TenantItem{Key: "wayne", Name: "Wayne Enterprises"},
        }, nil
    })
```

- **Seamless Privacy Integration**: Automatically injects `privacy.WithTenantID` into standard `context.Context`, scoping all Ent queries and mutations without manual `WHERE tenant_id = ?` clauses.
- **Flexible Resolution**: Resolves tenants via route params (`:tenant`), cookies (`filament_tenant`), headers (`X-Tenant-ID`), subdomains (`{tenant}.app.com`), or custom resolvers.
- **Instant Switcher Dropdown**: Live dropdown in topbar with avatar initials, organization switching links, and settings/registration buttons.

---

## 🪄 Buttons Under Form Fields

A `forms.FieldAction` is a button under a field that runs on the server with what the user has typed so far, saved or not:

```go
forms.Textarea("description").Label("Description").Actions(forms.FieldAction{
    Name: "write", Label: "Write with AI", Icon: "sparkles",
    Feature: filament.FeatureEnabled(appfeatures.AI), // optional
    Run: func(ctx context.Context, in forms.FieldActionInput) (forms.FieldActionResult, error) {
        text, err := write(ctx, in.Text("name"), in.Text("description"))
        if err != nil {
            return forms.FieldActionResult{}, err // its text is shown to the user
        }
        return forms.FieldActionResult{Set: map[string]any{"description": text}, Message: "Written. Check it, then save."}, nil
    },
})
```

- `Set` fills fields of the form. The user can undo it, and nothing is stored until they save.
- `Copy` opens a dialog with texts to choose from and copy; `Message` alone shows a short message.
- `in.State` comes straight from the client and is not validated. The action needs the right to create records, or to edit the record that is open.
- The Flutter admin draws the buttons on a resource's create and edit form, not inside repeaters, relation forms or action forms. The web panel leaves them out.

---

## 🎛️ Per-Tenant Features & Settings

GoLaravel's [`pkg/features`](https://github.com/hmmdlthf/golaravel/blob/main/docs/tenant-features-and-settings.md) gives each tenant its own value for features and settings whose defaults live in code. GoFilament builds a settings page from them and hides whatever a tenant doesn't have:

```go
// app/features/features.go
var (
    RecurringInvoices = features.Bool("invoices.recurring", false).
        Label("Recurring invoices").Group("Billing").
        ManagedBy(features.SuperAdmin) // sold per plan: tenants can't turn it on
    TaxMode = features.Enum("tax.mode", "inclusive", "inclusive", "exclusive", "none").
        Label("Tax mode").Group("Billing") // the tenant's own choice
)

mgr, _ := features.New(features.Options{DB: db})
_ = mgr.Migrate(ctx)
_ = mgr.Register(RecurringInvoices, TaxMode)

on := filament.FeatureEnabled(RecurringInvoices)

panel := filament.NewPanel("admin").
    Tenancy(...).
    Features(mgr). // adds <panel>/tenant-settings and <panel>/api/tenant-settings
    Resource(filament.NewResource[*Invoice]("recurring-invoices").RequiresFeature(on))

// The same Condition gates every kind of item:
tables.Action[*Invoice]("repeat").RequiresFeature(on)
tables.TextColumn[*Invoice]("interval").RequiresFeature(on)
forms.Select("interval").RequiresFeature(on)
widgets.NewStatsOverviewWidget(mrr).RequiresFeature(on)
filament.FlutterPage("pos", "Point of sale").RequiresFeature(on)
&filament.NavigationItem{Label: "Plans", Feature: on} // from a custom page's NavigationItem
filament.FeatureIs(TaxMode, "exclusive") // FeatureIn, FeatureDisabled, AllOf, AnyOf
```

- **Tenant settings page**: every `TenantAdmin` feature, grouped by `Group`: a toggle for `bool`, a select for `enum`, a number input with min/max for `int`, a text input for `string` and a JSON editor for `json`. Each field shows **Overridden** or **Default** and has **Reset to default**. Invalid values show their error on the field. The Flutter admin opens the same settings from the account hub. Configure the page with `TenantSettings(filament.TenantSettingsConfig{...})`. With `Roles`, only users with `tenant-settings.manage` may use it.
- **SuperAdmin features stay with the platform**: they never appear on the tenant's page, and its web and API endpoints answer 403 to any attempt to set or reset them.
- **Central screen**: `central.TenantFeaturesAdmin(mgr, filament.TenantFeaturesAdminConfig{Tenants: listTenants})` lists tenants at `<panel>/tenant-features` and edits one tenant's features, `SuperAdmin` ones included, through `features.ForTenant`. The Flutter admin has the same screen in the account hub.
- **Hidden means refused**: a resource or page whose feature is off disappears from the navigation, the API schema, `resource_meta` and global search, and every web and API URL under it answers 404. Gated actions can't be run, and gated form fields are dropped by validation.
- **Fails closed**: with no tenant or a failed lookup, every condition is false.
- **One load per request**: panel requests carry the tenant (`privacy.WithTenantID`) and a request memo (`features.WithMemo`), so all the checks of a request read the tenant's values once.
- **Flutter**: `/api/schema` sends the tenant's `Public` features as `features`, and `tenant_settings` when the user may change them.

---

## 🌐 Multi-Language Localization & Right-to-Left (RTL)

GoFilament integrates natively with GoLaravel v1.1.0's translation architecture (`pkg/translation`), offering seamless multi-language administration with automatic Right-to-Left (RTL) layout switching:

```go
panel := filament.NewPanel("admin").
    Path("/admin").
    Locales("en", "ar", "es", "fr"). // Supported languages
    DefaultLocale("en").
    LocaleLabels(map[string]string{
        "en": "English (US)",
        "ar": "العربية الفصحى",
    }).
    LocaleFlags(map[string]string{
        "en": "🇺🇸",
        "ar": "🇸🇦",
    })
```

### 🌍 Key Localization Features:
- **Automatic Topbar Language Switcher**: An interactive dropdown pill in the Topbar displays current flags, localized names, and active checkmarks when more than one locale is configured.
- **Direction-Aware (RTL/LTR)**: Evaluates `ctx.IsRTL()` and `ctx.Direction()`, automatically rendering `<html lang="%s" dir="%s">` across dashboards, resource CRUD views, and login screens.
- **Dedicated RTL Stylesheet**: Reverses sidebar borders, mirrors notification drawers to slide in from the left, flips unread indicators, and aligns text appropriately.
- **Flexible Resolution**: Automatically resolves language from URL query parameters (`?lang=ar`), persistent cookies (`locale=ar`), context defaults, or panel configuration with fallback validation.
- **Web & REST Endpoints**:
  - Web: `GET /admin/locale/switch?lang={code}` & `POST /admin/locale/switch` (sets persistent cookie, redirects back to Referer).
  - REST API: `POST /admin/api/locale/switch` (JSON body `{"locale": "ar"}` returning `{success, locale, direction, is_rtl}`).
  - REST API Schema: `GET /admin/api/schema` includes `locale`, `direction`, `is_rtl`, and `supported_locales`.

---

## 🎨 Custom Theme Builder & Brand Color Palettes

GoFilament features a full-spectrum Theme Builder and Color Palette Engine (`pkg/colors`), allowing you to completely brand your admin panel with zero build tools or complex asset pipelines:

```go
import "github.com/golaravel/gofilament/pkg/colors"

panel := filament.NewPanel("admin").
    Path("/admin").
    Font("Poppins"). // Auto Google Fonts integration
    Colors(map[string]any{
        "primary": colors.Indigo,   // Built-in preset
        "gray":    colors.Zinc,     // Zinc, Slate, Stone, Neutral, Gray
        "danger":  "#e11d48",       // Hex string auto-generates 11 shades!
        "warning": colors.Amber,
        "success": colors.Emerald,
        "info":    colors.Sky,
    }).
    Theme("/css/custom-theme.css"). // Custom stylesheets
    RenderHook(filament.PanelsRenderHookHeadEnd, func(ctx *filament.Context) string {
        return `<meta name="application-name" content="My App">`
    })
```

### 🌈 Key Theme & Color Features:
- **11-Shade Mathematical Palette Generator (`pkg/colors`)**: Pass any single hex color (e.g. `"#6366f1"`) and GoFilament will automatically calculate the full 11-step scale (`50`, `100`, `200`, `300`, `400`, `500`, `600`, `700`, `800`, `900`, `950`) using perceptually balanced HSL interpolation.
- **22 Built-in Color Presets**: Includes Tailwind/Filament presets (`Amber`, `Blue`, `Cyan`, `Emerald`, `Fuchsia`, `Gray`, `Green`, `Indigo`, `Lime`, `Neutral`, `Orange`, `Pink`, `Purple`, `Red`, `Rose`, `Sky`, `Slate`, `Stone`, `Teal`, `Violet`, `Yellow`, `Zinc`).
- **Dynamic CSS Variables Injection**: Automatically injects `<style id="filament-theme-vars">` into `<head>`, updating primary buttons, active links, badges, focus outlines, and typography without full rebuilds.
- **Typography & Google Fonts**: Set `Font("Poppins")` or provide custom font CDN URLs. GoFilament automatically adds preconnect links and updates `--font-sans`.
- **Filament Render Hooks**: Inject arbitrary HTML, analytics scripts, or custom UI elements into standard lifecycle hooks (`PanelsRenderHookHeadStart`, `PanelsRenderHookHeadEnd`, `PanelsRenderHookBodyStart`, `PanelsRenderHookBodyEnd`, `PanelsRenderHookTopbarStart`, `PanelsRenderHookTopbarEnd`, `PanelsRenderHookSidebarNavStart`, `PanelsRenderHookSidebarNavEnd`).
- **REST API Schema Alignment**: `GET /admin/api/schema` exports `"theme"` (font family, font URL, and full color palettes) so Flutter and mobile admin apps render with exact brand consistency.
- **White-label brands per request**: `BrandUsing(func(ctx) *filament.Brand)` picks the brand by host, tenant or partner. The web pages (titles, sidebar logo, favicon, login, theme colours and font) and the Flutter client both use it. The Flutter admin's page has the brand's title, icon, link preview (`Tagline`, `ShareImageURL`) and loading screen before the app starts, so a link sent in a messaging app shows the customer's name and not yours. Brand values are escaped, so they can come from your users.

```go
panel.BrandUsing(func(ctx *filament.Context) *filament.Brand {
    return brands.ForHost(ctx.Request.Host) // nil keeps the panel's own brand
})
```

- **Your own web login page**: `LoginPage` picks a layout, `LoginSplit` (artwork beside the form) or `LoginCover` (artwork behind it), and fills it. Without it the login is a card in the middle of the page. The forgotten password, two-factor and registration pages follow the same layout. The Flutter client's login is not affected.

```go
panel.LoginPage(filament.LoginPage{
    Layout:   filament.LoginSplit,
    Headline: "Every order, from cart to door",
    ImageURL: "/static/warehouse.jpg", // or Artwork: func(ctx) string for your own HTML or SVG
    Subtitle: "-",                     // no line under "Sign in"
    Links:    []filament.LoginLink{{Before: "Are you a customer?", Label: "Go to the shop", URL: "/shop"}},
})
```

`IdentifierLabel` renames the email field for people who sign in with something else, such as a student number, and lets it take any text; a `RememberLabel` of `"-"` leaves the "Remember me" box out.

`Background` and `TextColor` (hex) colour the artwork, the panel's primary colour with white text by default. `Font` with `FontURL` loads a font file for these pages only. What `Artwork` returns is written as it is, on a page anyone can open: escape what comes from users, and leave out what only signed-in people may see.

---

## 🔗 Interactive In-Place Relation Managers

Relation Managers allow you to embed related child models (e.g. `OrdersRelationManager`, `AddressesRelationManager`, or `LineItemsRelationManager`) directly inside a parent resource's View and Edit screens:

```go
ordersRM := filament.NewRelationManager[*Order]("orders", "Customer Orders").
    RecordTitleAttribute("order_no").
    Form(func(f *forms.Form) *forms.Form {
        return f.Schema(
            forms.TextInput("order_no").Required(),
            forms.TextInput("total").Numeric().Required(),
            forms.Select("status").Options(map[string]string{
                "pending":   "Pending",
                "completed": "Completed",
            }),
        )
    }).
    Table(func(t *tables.Table[*Order]) *tables.Table[*Order] {
        return t.Columns(
            tables.TextColumn[*Order]("id").Sortable(),
            tables.TextColumn[*Order]("order_no").Searchable(),
            tables.TextColumn[*Order]("total").Money("USD"),
            tables.BadgeColumn[*Order]("status"),
        )
    }).
    OnList(func(ctx *filament.Context, customerID string, search, sort, dir string, page, perPage int) ([]*Order, int, error) {
        // Query child orders where customer_id = customerID
        return queryOrdersByCustomer(customerID)
    }).
    OnCreate(func(ctx *filament.Context, customerID string, data map[string]any) error {
        // Create order linked to customerID in-place
        return createOrderForCustomer(customerID, data)
    }).
    OnUpdate(func(ctx *filament.Context, customerID, orderID string, data map[string]any) error {
        // Update order in-place
        return updateOrder(orderID, data)
    }).
    OnDelete(func(ctx *filament.Context, customerID, orderID string) error {
        // Delete or detach order in-place
        return deleteOrder(orderID)
    })

// Attach to parent resource
customerResource.Relations(ordersRM, addressesRM)
```

- **In-Place Modals**: Create and Edit operations open clean modal dialogs directly on the parent edit page without full-page navigation.
- **Multi-Relation Tabs**: Automatically generates responsive tabs (`activeRelTab`) when multiple relation managers are attached.
- **REST API Support**: Native endpoints for mobile/Flutter clients at `/admin/api/resources/:slug/:id/relations/:rel`.

---

## 🛡️ Filament Shield & Policy Access Control

GoFilament provides role-based and policy-based access control at the panel, resource, and row levels:

```go
// 1. Guard the entire panel with roles or abilities
adminPanel.CanAccess(filament.Role("admin", "super-admin"))

// 2. Define a typed Ent resource policy
type InvoicePolicy struct {
    filament.BasePolicy[Invoice]
}

func (p InvoicePolicy) Create(ctx *filament.Context) bool {
    return ctx.User() != nil && ctx.User().HasPermission("invoices.create")
}

func (p InvoicePolicy) Delete(ctx *filament.Context, record Invoice) bool {
    return record.Status != "paid" // Cannot delete paid invoices
}

// 3. Attach policy or GoLaravel Gate to resource
invoiceResource.Policy(&InvoicePolicy{})
// Or bind directly to GoLaravel's auth.Gate conventions
taskResource.AuthorizeWithGate("tasks")
```

- **Panel Guarding**: Unauthorized requests return 403 Forbidden or redirect to `/admin/login`.
- **Automatic UI Pruning**: Unauthorized resources disappear from sidebar navigation; prohibited create/edit/delete buttons are removed from tables and infolists automatically.
- **Row-Level Action Visibility**: `tables.Action.Visible(func(record T) bool)` conditionally toggles table action buttons per record.

---

## 📜 Activity Log & Audit Trail Timeline (`pkg/activitylog`)

GoFilament features a comprehensive, production-grade **Activity Log & Audit Trail** package for tracking entity history, user actions, system events, and changesets:

### 1. Fluent Activity Logger

```go
// Log custom actions anywhere in your application
activitylog.Log("Customer credit limit increased").
    Subject("Customer", "42").
    Causer("Admin", "1", "Alice Admin").
    Event("updated").
    WithDiff(
        map[string]any{"credit_limit": 5000},
        map[string]any{"credit_limit": 15000},
    ).
    Property("approved_by_finance", true).
    IP(c.ClientIP()).
    Save(c.Request.Context())
```

### 2. Automated Resource Auditing (Zero Boilerplate)

Automatically track all Create, Update, and Delete actions with pre/post changeset diffs and authenticated causers:

```go
userResource := filament.NewResource[*ent.User]("users")

// Automatically logs all CRUD actions on the resource (call it after the On* handlers)
activitylog.EnableAuditLog(userResource)
// Or via the top-level helper:
gofilament.EnableAuditLog(userResource)

// With options: never store these fields' values
activitylog.EnableAuditLogWith(userResource, activitylog.AuditOptions{Except: []string{"ssn"}})
```

- **Record history**: the view and edit pages get a *History* section (who,
  when, each changed field before → after), the API serves it at
  `GET /admin/api/resources/:slug/:id/history`, and the Flutter record form
  has a History button. It is shown to users who can view the record;
  `resource.HistoryVisible(fn)` narrows that, `AuditOptions.NoHistory` turns it off.
- Only fields that really changed are recorded (form fields are matched to the
  record's keys, so `FullName` and `full_name` are the same field); an update
  that changes nothing is not logged. Inline cell edits and bulk deletes are
  logged too.
- Password fields, fields named like `*password*`, `*secret*`, `*token*` and
  `AuditOptions.Except` are stored as "(hidden)" / "(changed)", never their values.
- In `OnCreate`, call `filament.SetCreatedID(ctx, id)` so the "created" entry
  belongs to the new record.

### 3. Vertical Audit Timeline & Infolist Component

Embed visual audit timelines with interactive diff inspectors directly inside resource View schemas:

```go
userResource.Infolist(func(infolist *infolists.Infolist) *infolists.Infolist {
    return infolist.Schema(
        infolists.Section("User Details").Schema(
            infolists.TextEntry("name"),
            infolists.TextEntry("email"),
        ),
        infolists.Section("Audit Trail & History").Schema(
            activitylog.TimelineEntry("activities").
                Title("Recent Activity").
                Filterable(true).        // Live client-side event filtering and search
                CollapsibleDiffs(true),  // Expandable changeset diff accordions
        ),
    )
})
```

- **Interactive Changeset Diff Inspector**: Expands before/after comparison tables showing field changes with strikethrough red pills for previous values and green pills for updated values.
- **Continuous Connected Timeline Spine**: Visual status node circles with event icons (plus for created, pencil for updated, trash for deleted, check for approved, etc.).
- **Actor Badges & Fallbacks**: Renders actor avatars or automatic initials badges (`AA` for Alice Admin) with hoverable exact timestamps and relative time representation ("just now", "15 minutes ago", "yesterday").
- **Standalone Audit Resource**: Mount `gofilament.NewActivityResource()` (or `activitylog.NewActivityResource()`) to provide administrators with a complete audit browsing and search interface in the panel navigation.

---

## 📱 Flutter Multiplatform & Mobile-First Admin Engine

GoFilament introduces **multi-engine admin panel support**. In addition to the default Templ SSR web engine, you can run your admin panel with **Flutter Multiplatform** (`filament.EngineFlutter`), turning your admin panel into a **native, responsive, mobile-first experience** across iOS, Android, macOS, Windows, Linux, and compiled Web SPA:

```go
panel := filament.NewPanel("admin").
    Path("/admin").
    BrandName("TechMart Operations").
    Flutter(). // Automatically enables Flutter engine & mounts client/build/web
    Resource(productResource)
```

### 📱 Mobile-First Features:
- **One-Thumb Navigation**: Bottom `NavigationBar` for natural mobile interaction without stretching across large phone screens.
- **Pull-to-Refresh**: Native `RefreshIndicator` on all resource listings for seamless pull-to-refresh data updates.
- **Floating Action Button (FAB)**: Quick one-tap record creation docked at the bottom right.
- **Bottom-Sheet Forms**: Record creation and editing occur inside mobile-optimized bottom sheets (`showModalBottomSheet`) rather than cumbersome desktop modals.
- **Swipe-to-Delete**: Dismissible swipe gestures (`Dismissible`) with confirmation feedback.

### 🖥️ Responsive Desktop & Tablet Adaptation:
- **Adaptive Breakpoints**: Screen widths > 768px seamlessly switch from the bottom nav bar to an expandable `NavigationRail` sidebar.
- **Split-Pane & Data Grid**: Displays dense tables with column sorting and split-view master-detail inspection on tablets and desktops.

### ⚡ Scaffolding a Flutter Admin:
```bash
# 1. Create a Flutter-enabled panel provider
php artisan make:filament-panel MobileStore --engine=flutter

# 2. Generate the responsive Flutter admin client
php artisan make:filament-flutter MobileStore --dir=client

# 3. Run natively or compile for web
cd client && flutter run         # iOS, Android, Desktop
cd client && flutter build web   # Compiles to Web SPA served by GoLaravel
```

### 🧬 Typed Dart from the panel (`flutterclient.GenerateFromPanel`)

The `gofilament_admin` package renders a panel from its API at runtime. When you
also want **static, typed Dart** for your own screens, generate it from the Go
panel instead of writing it by hand:

```go
// tools/gen-flutter/main.go — run with `go run ./tools/gen-flutter`
err := flutterclient.GenerateFromPanel(panels.Admin(), "resources/flutter", flutterclient.GenerateOptions{})
```

or register the artisan command (it needs a function that builds your panel):

```go
reg.Register(commands.FlutterGenerateCommand(panels.Admin, commands.DefaultFlutterDir, flutterclient.GenerateOptions{}))
// artisan filament:flutter-generate [--out=dir] [--check]
```

The panel is booted in-process and read through its own API with `httptest`:
no port is opened and no create / update / delete / action handler runs (list,
form and option loaders do). Five files are written to `lib/generated/`, each
marked `DO NOT EDIT`; the only other files it creates are stubs for pages that
have no file yet:

| File | Contents |
|---|---|
| `schema.g.dart` | `panelSchema` (a snapshot of `/api/schema`) and `panelForms` (resource, relation and action forms) |
| `models.g.dart` | a class per resource record, built from the Go record type (`fromJson` / `toJson`, unknown keys kept in `raw`); an `…Input` class per form, relation form and action form; classes for endpoint request / response types |
| `client.g.dart` | `PanelClient`: `list` / `find` / `create` / `update` / `delete` / `run<Action>` per resource, a client per relation, and a typed method per `filament.Endpoint` |
| `pages.g.dart` | `panelPages(PanelPageBuilders(...))`: the `AdminPage`s of every `filament.FlutterPage`, with one **required** builder each |
| `registry.g.dart` | `panelAppPages` and `panelComponents`: your pages and components from `lib/pages` and `lib/components` |

#### `resources/flutter`: your Dart lives next to your Go

Like Laravel's `resources/` folder, the panel's Flutter app sits in the Go
project, and hand-written Dart has a fixed place in it:

```
resources/flutter/
  lib/main.dart                 ← written once by make:filament-flutter-app
  lib/pages/pos_page.dart       ← yours: class PosPage, one file per filament.FlutterPage("pos", ...)
  lib/components/fields/signature_pad_field.dart    ← class SignaturePadField: forms.Custom(name, "signature_pad")
  lib/components/cells/paid_badge_cell.dart         ← class PaidBadgeCell: tables.CustomColumn(name, "paid_badge")
  lib/components/widgets/sales_total_widget.dart    ← class SalesTotalWidget: filament.FlutterWidget(id, "sales_total")
  lib/generated/*.g.dart        ← generator only (DO NOT EDIT)
```

```bash
artisan make:filament-flutter-app                 # resources/flutter, typed main.dart
artisan make:filament-flutter-page pos --label="Point of sale" --fullscreen
#   → lib/pages/pos_page.dart and the Go line: panel.Pages(filament.FlutterPage("pos", "Point of sale").Fullscreen())
artisan filament:flutter-generate                 # writes lib/generated, stubs missing pages
```

A page id maps to `lib/pages/<snake_id>_page.dart` and the class
`<PascalId>Page({super.key, required AdminController admin})`. Declaring a
page in Go and regenerating creates that file once if it is missing; the
generator never changes an existing page. A page file that does not define its
class stops generation with a clear error, and `--check` lists pages that have
no file yet.

#### Build and ship it in the Go binary

Like `npm run build` for Laravel's `resources/`, one command regenerates the
typed code and builds the web app; `--embed` turns the build into a Go
package, so the panel ships as a single binary:

```go
reg.Register(commands.FlutterBuildCommand(panels.Admin, commands.DefaultFlutterDir, flutterclient.GenerateOptions{}))
```

```bash
artisan filament:flutter-build --embed=internal/adminweb          # generate + flutter build web --release
artisan filament:flutter-build --no-generate -- --wasm            # extra flutter build web arguments after --
```

```go
import "yourapp/internal/adminweb"

panel.FlutterFS(adminweb.FS) // instead of panel.Flutter("resources/flutter/build/web")
```

`--embed=<dir>` writes `<dir>/dist` (the web build) and `<dir>/embed.go`
(`package <dir name>`, `var FS fs.FS`). Rebuilds replace `dist`; a `dist` the
command did not write is never touched. `FlutterFS` serves any `fs.FS` the
same way the directory server does: base href set to the panel path,
version / build id tags, the loading screen, no caching of the entry files,
and `index.html` for client-side routes. In Go code without artisan, call
`flutterclient.BuildWeb(appDir, flutterclient.BuildOptions{EmbedDir: ...})`.

#### Custom field, cell and dashboard components

When a built-in input or cell is not enough, name a Flutter component in Go
and write it once in Dart:

```go
forms.Custom("signature", "signature_pad").Required().
    Props(map[string]any{"pen_color": "#112233", "height": 160}).
    Rule(func(ctx context.Context, v any) string { /* server-side check */ return "" })

tables.CustomColumn[*Order]("paid", "paid_badge").Props(BadgeProps{Tone: "success"})

panel.Widget(filament.FlutterWidget("sales", "sales_total").Heading("Sales today").
    Data(func(ctx *filament.Context) (any, error) { return salesToday(ctx) }).
    Visible(func(ctx *filament.Context) bool { return isManager(ctx) }))
```

The generator creates `lib/components/<kind>s/<name>_<kind>.dart` with class
`<Name>Field` / `<Name>Cell` / `<Name>Widget` once, a typed
`<Name><Kind>Props` class in `models.g.dart` (inferred from the props values
set in Go: a key is non-null only when every use sets it, and keeps its type
only when every use agrees), and `panelComponents` in `registry.g.dart` for
`GoFilamentAdmin(components: panelComponents)`.

| Component | Receives | Server keeps |
|---|---|---|
| field | `AdminFieldContext`: `value`, `onChanged(v)`, `enabled`, `required`, `errorText`, `props` | Required / RequiredOnCreate / Disabled / Visible and your `Rule` on every save |
| cell | `AdminCellContext`: `value`, the whole `row`, `props` | what the list endpoint returns for the user |
| widget | `AdminWidgetContext`: `data` from `Data(...)` for this user, `heading`, `props` | `Visible`, and `Data` runs per request |

A component missing from the app falls back to a read-only value (cells), a
"not available in this app" note (fields, widgets). The web engine shows
custom fields and cells as read-only values and does not show Flutter widgets.
Avoid component names whose class would clash with Flutter's own (for example
`text` → `TextField`).

```dart
void main() => runApp(GoFilamentAdmin(
      initialSchema: panelSchema, // first frame without waiting for /api/schema
      pages: panelAppPages,       // or panelPages(PanelPageBuilders(pos: ...)) to wire them yourself
    ));

// in lib/pages/pos_page.dart (PanelClient get client => PanelClient(admin.api);)
final orders = await client.salesOrders.list(search: 'SO');
await client.salesOrders.runRefund('12', const SalesOrderRefundInput(amount: 5));
final summary = await client.salesSummary(till: 't1');
```

Declare Flutter pages and typed endpoints in Go:

```go
panel.
    Pages(filament.FlutterPage("pos", "Point of sale").Icon("heroicon-o-shopping-cart").Fullscreen().
        Visible(func(ctx *filament.Context) bool { return ctx.User() != nil })).
    Endpoints(filament.Endpoint("salesSummary", "GET", "/pos/tills/:till/summary",
        func(ctx *filament.Context, q SummaryQuery) (Summary, error) { ... }).
        Authorize(func(ctx *filament.Context) bool { ... }))
```

Endpoints are mounted under `<panel>/api` behind the panel's authentication;
GET and DELETE read the request struct from the query string, other methods
from the JSON body. Use `struct{}` for no request or no response.

**The server stays authoritative.** The snapshot has no permissions, dashboard
values, tenants or data-loaded select options: until the live schema arrives
nothing can be created, edited or run, and Flutter pages are shown only when
the live schema lists them in `client_pages`. Every request is still checked
on the server. Abilities, row visibility and validation never come from
generated code.

**Keep it in sync in CI.** Output is deterministic (sorted keys, stable order),
so regenerate and fail on a diff, or use `--check`:

```bash
go run ./tools/gen-flutter && git diff --exit-code resources/flutter/lib/generated
```

The generator reads the panel as a `SimpleShieldUser` with the `super-admin`
role and the `*` permission. If your authorization callbacks type-assert your
own user type, pass one in `GenerateOptions.User`. Generated files are not
`dart format`ted; leave `lib/generated` out of format checks.
`flutterclient.GenerateFlutterAdmin` (the old 12k-line scaffold) is
deprecated: use `GenerateAdminApp` for the app and `GenerateFromPanel` for its
typed code.

### 📎 Uploads from API clients

`POST <panel>/api/resources/<slug>/uploads?field=<name>` (multipart `file`)
stores a file for a `FileUpload` / `ImageUpload` field of the resource form
and answers `{value, url, name}`; the client then saves `value` in the form.
The user must be able to see the resource; the field's `MaxSize` (KB) and
`AcceptedFileTypes` are checked against the bytes, not the client's claim
(PNG, JPEG, GIF, WebP, PDF, ZIP... are sniffed; other types go by extension).
Files are stored on the field's golaravel storage `Disk(...)` under
`Directory(...)` with a random name, or by your `panel.UploadsUsing(fn)`.
`Disk("")` without `UploadsUsing` refuses uploads (501). The saved value is
only a reference: check it in your handler before trusting it.

### 🔐 Panel login on golaravel sessions

Give the panel a credential check and a user loader; golaravel's session
manager does the rest (cookie, driver, lifetime, CSRF, logout):

```go
drv, _ := session.NewSQLDriver(db, database.Postgres) // or NewRedisDriver, NewFileDriver...
_ = drv.Migrate(ctx)
mgr := session.NewManager(session.Config{Driver: drv, SecretKey: os.Getenv("APP_KEY"), Lifetime: 8 * time.Hour})

panel.Login().
    AuthValidator(checkPassword). // func(ctx, login, password) (auth.Authenticatable, token, error); token is ignored for the web engine
    Sessions(mgr, func(ctx *filament.Context, id string) (auth.Authenticatable, error) {
        return users.Find(ctx.GoContext(), id) // reloaded on every request
    })
```

Sign-in calls `auth.Login` (new session id, new CSRF token, the session row
gets `user_id`), sign-out calls `auth.Logout`, and `auth.User(c)` works in
your own handlers. `Sessions(nil, users)` uses `session.DefaultManager()`
(keyed by `APP_KEY`). To end a user's sessions everywhere, call
`mgr.DestroyUserSessions(userID)`. The session lifetime is the manager's
`Lifetime`; `SessionDuration` / `RememberMeDuration` apply to API tokens.

For the API and Flutter, `panel.BearerGuard(auth.BearerGuardFunc(jwt, provider))`
checks bearer tokens with golaravel's guard (`TokenValidator` still works).

**Migrating:** replace `WebSessionsUsing(s.WebSessions(), loader)` with
`Sessions(mgr, loader)`. `WebSessionsUsing` and the in-memory fallback are
deprecated; existing sessions in `gofilament_web_sessions` are not carried
over, so users sign in once more. Using a `TokenValidator` token as the web
cookie keeps working but is superseded by `Sessions`.

### 👤 Profile, password and two-factor screens

`panel.Accounts(...)` turns on the web engine's account screens. Each group of
callbacks enables one feature:

```go
panel.Accounts(filament.Accounts{
    // Profile page (user menu → Profile)
    Profile:       func(ctx *filament.Context, u auth.Authenticatable) (name, email string, err error) { ... },
    UpdateProfile: func(ctx *filament.Context, u auth.Authenticatable, name, email string) error { ... },
    // Change password (profile page) and reset password
    PasswordHash:   func(ctx *filament.Context, u auth.Authenticatable) (string, error) { ... },
    UpdatePassword: func(ctx *filament.Context, u auth.Authenticatable, newHash string) error { ... },
    // Forgot password: "Forgot password?" on the sign-in page
    FindByEmail:   func(ctx *filament.Context, email string) (auth.Authenticatable, error) { ... },
    SendResetLink: func(ctx *filament.Context, u auth.Authenticatable, email, link string) error { ... }, // e.g. golaravel mail
    ResetTokens:   resets, // auth.NewSQLResetTokenStore(db, dialect); default in memory
    // Two-factor sign-in with an authenticator app (needs panel.Sessions)
    TwoFactorSecret:     func(ctx *filament.Context, u auth.Authenticatable) (string, error) { ... },
    SaveTwoFactorSecret: func(ctx *filament.Context, u auth.Authenticatable, secret string) error { ... },
    // Optional single-use recovery codes (the panel passes SHA-256 hashes)
    RecoveryCodes:     func(ctx *filament.Context, u auth.Authenticatable) ([]string, error) { ... },
    SaveRecoveryCodes: func(ctx *filament.Context, u auth.Authenticatable, hashes []string) error { ... },
})
```

- Changing the password needs the current one and signs out the user's other
  devices; a reset signs out all of them (with `panel.Sessions`).
- Reset links are single-use, expire after `ResetTTL` (60 minutes), and the
  page answers the same for unknown addresses. Requests are throttled.
- Links in emails (reset, verification) point at `panel.URL("https://example.com")`,
  or the `APP_URL` environment variable. Set one of them: otherwise the link is
  built from the request's `Host` header, which a client can forge.
- With a TOTP secret saved, sign-in asks for a code after the password. Codes
  are single-use (golaravel's cache; use a shared cache store on several
  instances) and attempts are throttled. Turning it off needs the password.
- With `RecoveryCodes`, turning two-factor on makes 8 recovery codes, shown
  once on the profile page. Each one replaces a code at sign-in once; the
  profile shows how many are left and can make a new set.
- The topbar now shows the signed-in user's name with the user menu
  (Profile when available, Sign Out, and `panel.UserMenu` items).

**Flutter and other API clients** get the same screens over the API (bearer
token): `GET/PUT /account`, `POST /account/password`,
`/account/two-factor/{enable,confirm,disable,recovery-codes}` and
`POST /forgot-password` (the link opens the web reset page). `GET /boot`
lists the available ones under `auth.accounts`. The Flutter app shows *Your
account* in the account menu, a *Forgot your password?* link and the code step
at sign-in.

With two-factor on, `POST /login` answers `{"two_factor": true, "challenge":
"..."}` instead of a token; `POST /login/two-factor {challenge, code}` returns
the token once a valid authenticator or recovery code is given. The issued
token waits in golaravel's cache (use a shared store on several instances);
without `panel.Sessions` the user is looked up as a `PanelUser` with the login
id, so `TwoFactorSecret` should find users by `GetAuthIdentifier()`.
When `TwoFactorSecret` returns an error, sign-in is refused with `503`: for a
user without two-factor return `"", nil`, not `sql.ErrNoRows`.

**Sign-up and email verification**:

```go
panel.Registration().Accounts(filament.Accounts{
    // ...the callbacks above, plus:
    Register: func(ctx *filament.Context, name, email, passwordHash string) (auth.Authenticatable, error) {
        // create the user; return filament.ErrEmailTaken for a used address
    },
    EmailVerified:        func(ctx *filament.Context, u auth.Authenticatable) (bool, error) { ... },
    MarkEmailVerified:    func(ctx *filament.Context, u auth.Authenticatable) error { ... },
    SendVerificationLink: func(ctx *filament.Context, u auth.Authenticatable, email, link string) error { ... },
})
```

- `/register` (web) and `POST /api/register` create the account (throttled
  per IP) and sign the new user in; the login screens link to it.
- With the verification callbacks, new users get a signed link (golaravel's
  `EmailVerificationBroker`, keyed by `VerificationSecret` or `APP_KEY`, valid
  `VerificationTTL`, default 60 minutes). Until it is opened the web panel
  shows only a "verify your email" page and the API answers 403 with
  `"email_unverified": true`; the Flutter app shows a matching screen.
  `EmailVerified` runs on every request, and existing users must count as
  verified, so mark them before you turn this on. When it returns an error the
  panel answers `503`, so return `false, nil` for a user with nothing stored.

**Sign-in codes, social sign-in and verification codes** (golaravel
`pkg/auth/verify` and `pkg/auth/oauth`):

```go
codes := verify.New(verify.Options{Secret: os.Getenv("APP_KEY"), Store: verify.CacheStore(cache)}).
    Sender(verify.Email, verify.MailSender{Driver: mailer, From: "shop@example.com"}).
    Sender(verify.SMS, verify.SMSSender{Driver: sms})

panel.Accounts(filament.Accounts{
    // ...
    Verification:      filament.VerifySoft, // or VerifyRequired (default), VerifyOff
    Codes:             codes,
    FindByContact:     func(ctx *filament.Context, ch verify.Channel, address string) (auth.Authenticatable, error) { ... },
    CreateFromContact: func(ctx *filament.Context, ch verify.Channel, address, name string) (auth.Authenticatable, error) { ... }, // optional: sign-up by code
    SignInUser:        func(ctx *filament.Context, u auth.Authenticatable) (string, error) { ... }, // a token
    Social: func(ctx *filament.Context) []filament.SocialProvider {
        return []filament.SocialProvider{{Name: "google", Web: google,
            IDToken: func(c context.Context, tok, nonce string) (*oauth.User, error) {
                return google.UserFromIDToken(c, tok, nonce) // native apps
            }}}
    },
    SocialUser: func(ctx *filament.Context, p *oauth.User) (auth.Authenticatable, error) {
        // link by email only when p.EmailVerified; return a *filament.PublicError to explain a refusal
    },
}).ShareSession("/").Layout(filament.LayoutStorefront)
```

- **Codes.** With an `Email` sender, verification emails carry a 6-digit code
  as well as a link (`SendVerificationLink` is then optional). The user types it
  at `POST /api/email/verify {code}` or on the web verify page.
- **Code sign-in.** `POST /api/login/code {channel, address}` sends a code on
  `email`, `sms` or `whatsapp`. It answers the same way whether or not the
  address has an account. `POST /api/login/code/verify {channel, address, code,
  name?}` signs in and may ask for the two-factor step. Emails also carry a
  link to `<panel>/login/link`: opening it asks before signing in, because mail
  scanners open links. A code that proves an email address marks it verified.
- **Social sign-in.** `<panel>/auth/<name>` runs the browser flow; the callback
  is `<panel>/auth/<name>/callback` (GET, or POST for Apple). Native apps send
  the SDK's ID token to `POST /api/login/social {provider, id_token, nonce}`.
  The web login page shows a button for each provider.
- **Verification policy.** `VerifyRequired` holds an unverified user at the
  verify screen. `VerifySoft` lets them in; the Flutter app shows a banner, and
  your code checks `EmailVerified` before anything sensitive.
- **Shared session.** `ShareSession("/")` scopes the session cookie to the whole
  host, so a storefront beside the panel can see who is signed in through
  `panel.UserFromRequest(c)`, and link with `panel.LoginURL("/shop/checkout")`.
  The Flutter web client signs this cookie in (`POST /api/session`) and picks it
  up (`POST /api/session/token`), both same-origin only. Signing out on either
  side signs out of both.
- **return_to.** Login, link and social sign-in go back to `?return_to=` when it
  is a local path. Other sites, `//host` and backslash paths are ignored.
- **Looks.** `Brand` has theme tokens: `Style`, `Radius`, `BackgroundColor`,
  `SurfaceColor`, `TextColor`, `HeadingFont`, `ButtonShape` and `Density`. The
  Flutter theme uses them. `Layout(filament.LayoutStorefront)` draws the panel
  like a shop: a header with the site's links, search and cart, tabs (bottom
  navigation on phones) and a footer. `StorefrontUsing(func(ctx)
  *filament.StorefrontNav)` supplies the links per request.
- **Themes customers choose.** `pkg/panelthemes` adds screens to pick a ready-made
  theme for the admin, change it or have an AI write one, for the account itself
  and for the accounts below it. See section 22 of `DOCUMENTATION.md`.
- **Seals and business papers.** `pkg/brandstudio` adds screens to make seals,
  stamps, business cards, letterheads and email signatures, and to download them
  for a stamp maker or a print shop. See section 25 of `DOCUMENTATION.md`.
- `GET /api/boot` lists all of this under `auth.sign_in`, with `layout` and
  `storefront`.

### 🗄️ Keeping runtime state in your database (`pkg/sqlstore`)

By default (without `Sessions`, see above) web-engine sessions, database
notifications, the activity log and support tickets live in process memory:
they vanish on restart and are not shared between processes. `sqlstore` keeps
them in any `database/sql` database (SQLite, MySQL, Postgres):

```go
s := sqlstore.New(db, sqlstore.Postgres)
if err := s.Migrate(ctx); err != nil { log.Fatal(err) } // creates gofilament_* tables

notifications.SetDefaultStore(s.Notifications())
activitylog.SetDefaultStore(s.Activities())
gsupport.SetDefaultStore(s.Tickets()) // golaravel/pkg/support

panel.WebSessionsUsing(s.WebSessions(), func(ctx *filament.Context, id string) (auth.Authenticatable, error) {
    return users.Find(ctx.GoContext(), id) // reloaded on every request: disabling a user ends their sessions
})
```

Session ids are stored as hashes, never as the cookie value;
`s.WebSessions().DeleteUserSessions(ctx, userID)` signs a user out everywhere.
Broadcast notifications (sent to `"all"`) are marked read per user. For login
throttling across processes, give golaravel's `ratelimit` a Redis store.

### 🔌 Standardized Panel REST API:
The Flutter client and external integrations connect to GoFilament's standardized JSON REST API:
- `GET /admin/api/schema`: Panel metadata, registered resources, fields, and navigation groups.
- `GET /admin/api/resources/:slug`: Paginated, searchable, sortable list endpoints.
- `GET /admin/api/resources/:slug/export`: Direct streaming data export (`format=csv|tsv|json`, `ids`, `search`, filters).
- `POST /admin/api/resources/:slug/import`: High-throughput batch import (multipart CSV file, raw CSV string, or JSON array batches).
- `GET/POST/PUT/DELETE /admin/api/resources/:slug/:id`: Full CRUD with Shield policy authorization.
- `GET /admin/api/tenants` & `POST /admin/api/tenants/switch`: Active tenant management.
- `GET /admin/api/widgets`: Real-time KPI stats overview and sparklines.

---

## ⚡ High-Throughput Data Streaming: Import & Export

GoFilament features a streaming data export and interactive column-mapping import engine designed for large datasets with minimal memory overhead ($O(\text{chunk size})$):

### 📤 High-Throughput Export:
- Stream thousands of records directly to the browser or API clients without buffering whole tables in memory.
- Formats supported: **CSV** (`text/csv`), **TSV** (`text/tab-separated-values`), **Excel** (`.xlsx`, `format=xlsx`) and **JSON** (`application/json`). `columns=name,email` limits the export to those columns.
- Automatically exports configured table columns and labels, stripping HTML tags to output clean data.
- Row-level bulk export via `tables.ExportBulkAction()`, or header actions with `tables.ExportAction()`.
- Filter-aware: respects table search terms, active column filters, advanced search and selected record IDs. The web list's Export buttons (CSV and Excel) download the list as it is filtered and sorted.

```go
// Add Export to table header actions or bulk actions
table.HeaderActions(
    tables.ExportAction[*Customer](),
    tables.ImportAction[*Customer](),
).BulkActions(
    tables.ExportBulkAction(),
)
```

### 📥 Import with preview:
- Upload **CSV, TSV or Excel (.xlsx)** files (up to 10 MB) on the web (`/admin/{resource}/import`), from the Flutter app (an Import button when the table has `tables.ImportAction`) or through the API.
- **Preview before saving**: the file's columns are matched to form fields (by name or label; change any of them), and every row is checked against the resource form. The preview shows the first rows with their problems and lists all rows that will be skipped; only then are the valid rows imported.
- **Files as people have them**: `ImportHeadings(map[string][]string{"phone": {"Mobile", "Tel no"}})` matches other headings, `ImportHelp("...")` shows a text and an empty Excel file before the file is chosen, and a select takes its labels as well as its values. `OnImport` checks each row before the form does, in the preview too, to fill in what is missing or refuse a duplicate:

```go
res.OnImport(func(ctx *filament.Context) (func(data map[string]any) error, error) {
    known, err := phones(ctx) // once for the whole file
    return func(data map[string]any) error {
        if known[fmt.Sprint(data["phone"])] {
            return &forms.ValidationError{Errors: map[string]string{"phone": "They are on your list."}}
        }
        return nil
    }, err
})
```
- **Same rules as the create form**: imported rows go through form validation, `CanCreate` and `OnCreate`. Resources without a form keep the old behaviour (headers are normalized to field names).
- Excel dates in date / datetime fields are converted from Excel day numbers.
- API: `POST /admin/api/resources/:slug/import` with a `file` (multipart), `csv` or `file_base64` (JSON); add `dry_run=1` for the preview and `mapping` (`{"File header": "field"}`, `""` skips a column). Results list failed rows with field errors (`rows`).
### ✏️ Bulk edit
`res.BulkEditable("status", "owner_id")` lets users set one of those form
fields to the same value on many selected rows: a *Change Selected* bulk
action on the web, a *Change* button in the Flutter selection bar, and
`POST /admin/api/resources/:slug/bulk-update {ids, field, value}`. The value
goes through the field's validation; each record through `CanEdit` and the
trashed check, then `OnUpdate` with just that field (or `OnBulkUpdate(fn)`
once for all). Records that fail are reported, the others are changed. At
most 1000 records per bulk edit.
### ⏳ Background jobs (long exports and imports)

```go
panel.BackgroundJobs(filament.JobsConfig{Disk: "local"}) // storage disk for result files
```

- Web exports then run as a job: the user goes to a progress page
  (`/admin/jobs/:id`) and gets a notification with a *Download* link when it
  is ready. Imports confirmed on the preview page run as jobs too.
- API: `GET .../export?background=1` and `POST .../import` with
  `background=1` answer 202 with the job; `GET /admin/api/jobs`,
  `/jobs/:id` and `/jobs/:id/download` (only the user who started it). The
  Flutter app's Export uses this when the panel has jobs.
- Job state is kept in golaravel's cache for `TTL` (7 days; use a shared
  cache store with several instances), result files in `Dir` on the disk.
  Jobs run in the process that started them (`Concurrency` at once); a restart
  stops running jobs. Delete old files in `Dir` with a scheduled task.
### 🎭 Impersonation ("sign in as")
With `panel.Sessions(...)`, an admin can sign in as another user to see the
panel as they do:

```go
panel.Impersonation(filament.Impersonation{
    CanImpersonate: func(ctx *filament.Context, target auth.Authenticatable) bool {
        return isAdmin(ctx.User()) && !isAdmin(target)
    },
    OnImpersonate: func(ctx *filament.Context, admin, target auth.Authenticatable, leaving bool) { /* audit */ },
})
// a row action on the users table:
tables.Action[*User]("impersonate").Label("Sign in as").URL(func(u *User) string { return panel.ImpersonateURL(u.ID) })
```

A banner on every page shows who you are signed in as, with *Return to my
account*. While impersonating, the user's profile, password and two-factor
settings cannot be changed, and you cannot impersonate someone else. Only the
web engine supports it (no API tokens are issued for other users).
`filament.ImpersonatorID(ctx)` tells your code who is really signed in.

### 🤝 Delegated access (partner sessions)

Someone from outside the panel, such as a partner's or MSP's technician, can work in **one tenant**, with **one role**, until their access ends (like Microsoft's GDAP). They act as themselves, never as one of the tenant's users. Your app grants the access and signs a token for it (gofilament-saas `partners` does). The panel verifies the token on **every request**, so revoking or expiring the access ends the session at once.

```go
panel.Roles(roleStore). // required: the delegate gets exactly the role's permissions
    DelegatedAccess(filament.DelegatedAccess{
        Verify: func(ctx *filament.Context, token string) (*filament.Delegation, error) {
            return grants.Check(ctx, token) // who, for whom, which tenant and role, until when
        },
        OnStart: func(ctx *filament.Context, d *filament.Delegation) { /* audit */ },
        ReturnURL: "/partner",
    })
// the partner's panel links to it:
link := customerPanel.DelegateURL(token) // /app/delegate?token=…
```

How a delegated session works:

- **Starting it.** Web sessions start at `<panel>/delegate?token=…` and need `panel.Sessions`. API and Flutter requests send the token in the `X-Delegation-Token` header.
- **Who it is.** The delegate is a `filament.DelegatedUser`, with the identifier `delegate:<user id>` and the name "Pat (Acme Partners)". `filament.DelegationOf(ctx)` returns the grant.
- **What it can do.**
  - The tenant is fixed: any other tenant is refused.
  - Permissions are the role's in that tenant. Role management, impersonation and the account pages are never included, even for a `"*"` role.
- **What others see.**
  - A banner on every page shows who is acting, for whom, with which role and until when, with *End session*.
  - The audit log (`activitylog`) records the delegate as the causer (type `Delegate`), with the grant, the organisation and the role.

**Apps with their own users and permissions.** If your panel authorises through its own user type (a `ShieldUser`) rather than `panel.Roles`, give the delegate one of your users with `User`. `Roles` is then not needed:

```go
panel.DelegatedAccess(filament.DelegatedAccess{
    Verify: verify,
    // your user for the delegate: only the granted role's permissions, no user or role management
    User: func(ctx *filament.Context, d *filament.Delegation) (auth.Authenticatable, error) {
        return myUsers.ForDelegate(ctx, d)
    },
    RefusePaths: []string{"/api/resources/users"}, // more pages a delegate never opens
})
```

- **The tenant.** It is checked even when your app resolves the tenant itself (by host, say): a delegate is refused anywhere `ctx.Tenant()` is not the delegation's tenant.
- **Still the delegate.** `DelegationOf(ctx)`, the banner and the audit log work as before.

**Flutter panels:**

- **The link.** `<panel>/delegate?token=…` redirects to `<panel>/?delegation=…`. The Flutter admin takes the token off the address bar, shows whose account it is and the access it gives, and asks the delegate to confirm.
- **During the session.** It then sends `X-Delegation-Token` on every request, and keeps the token across reloads.
- **The banner.** It shows the details from `/api/me`'s `delegation`, with *End session*, which calls `POST /api/delegation/end` and returns to `ReturnURL`. Full-screen pages can show it too with `DelegationBanner(admin: admin)`.

### 🗂️ Kanban board

```go
res.Kanban(filament.KanbanConfig[*Task]{
    Field:   "status", // OnList receives filters["status"] = column value
    Columns: []filament.KanbanColumn{{Value: "todo", Label: "To do"}, {Value: "doing", Label: "Doing"}, {Value: "done", Label: "Done"}},
    Title:       func(t *Task) string { return t.Title },
    Description: func(t *Task) string { return t.Assignee },
})
```

A *Board* button on the list (web) and in the Flutter toolbar shows the
records as cards; dragging a card to another column sets the field. A move is
an edit of that one field: form validation, `CanEdit`, the trashed check,
edit conflicts (`Versioned`) and `OnUpdate` (so the audit log records it).
API: `GET /admin/api/resources/:slug/board`, `POST .../board/move {id, value}`.

### 🛡️ Roles and permissions (role bindings)

Roles are defined once and given to users **in a place**: a *role binding* is
`{user, role, panel, tenant}`, where `*` means every panel or every tenant (the
model used by Kubernetes and the cloud IAM systems). A user's permissions are
those of their bindings that cover the panel and tenant they are in now.

```go
store := sqlStore.Roles() // or filament.NewMemoryRoleStore(); panels may share one store
panel.Roles(store, filament.RolesConfig{
    Panels:      map[string]string{"admin": "Admin", "app": "Customer app"}, // panels sharing the store
    Permissions: map[string]string{"reports.export": "Export reports"},       // your own
    FindUsers:   func(ctx *filament.Context, q string) ([]filament.UserRef, error) { ... },
    // Tenants: who can be offered on the screens (default: the panel's TenantLoader)
})
// the first super admin, once:
store.SaveRole(ctx, filament.RoleDef{Name: "super_admin", Label: "Super admin", Permissions: []string{"*"}})
store.AddBinding(ctx, filament.RoleBinding{UserID: "1", Role: "super_admin", Panel: "*", Tenant: "*"})
```

- **Panel access**: users need a binding in a panel to use it
  (`RequirePanelAccess`, default on), so someone can have the admin panel and
  not the customer app, or the reverse.
- **Super admins** (`roles.manage` or `*` in every panel and tenant) define
  roles and give any role in one or more panels and tenants at once.
- **Tenant admins** get `roles.assign` in their tenant: they give and remove
  roles only there, and only roles whose permissions they have themselves
  (never `*` or `roles.manage`).
- Every resource gets `<slug>.viewAny`, `.view`, `.create`, `.update`,
  `.delete`; resources without their own `Can*` callbacks are checked against
  them (`EnforceResources`). `filament.Permission("x")` reads the bindings too.
- Nobody can remove their own right to manage roles (409).
- Screens: Roles (web Settings menu, Flutter account menu) and Users, where
  each user's bindings are listed with *Give role* (role + panels + tenants).
  API: `/admin/api/roles`, `/roles/users`, `POST/DELETE /roles/bindings`.

When the app keeps its own users and rights, `ScreenAccess` limits each
user's screens without a role store:

```go
panel.ScreenAccess(func(ctx *filament.Context, slug string) filament.ScreenLevel {
    return levelOf(ctx.User(), slug) // ScreenHidden, ScreenReadOnly or ScreenFull
})
```

Read-only screens show their records and export them; everything that may
change something is left out and refused. Mark an action that changes nothing
with `ReadOnly()` to keep it. Widgets and pages ask `panel.AccessTo(ctx, slug)`.

### 🌍 The Flutter app in other languages
The Flutter app's own words (buttons, dialogs, messages) follow the panel's
language: they come with boot as `ui_translations`, keyed by the English text.
Arabic, German, Spanish and French are built in; add or change words for any
language with:

```go
panel.UITranslations("pt", map[string]string{"Sign in": "Entrar", "{n} selected": "{n} selecionados"})
```

Keep placeholders such as `{n}` in the translation. Labels that come from the
panel (resources, fields, columns) use the panel's normal translations.

### 🔖 Saved views
Users can name the current state of a list (search, sort, filters, advanced
search, visible columns, grouping, page size), come back to it from a *Views*
menu, and share it with everyone who can see the resource (web and Flutter).

```go
panel.SavedViews(nil)              // in memory
panel.SavedViews(sqlStore.Views()) // in the database (pkg/sqlstore)
panel.SavedViewsShareable(
    func(ctx *filament.Context) bool { return true },              // who may share
    func(ctx *filament.Context) bool { return isAdmin(ctx.User()) }, // who may delete others' shared views
)
```

API: `GET/POST /admin/api/resources/:slug/views`, `DELETE .../views/:id`.
On the web, visible columns are chosen in the browser and are not part of a
saved view.

### 📥 Interactive Column-Mapping Import:
- Upload CSV or TSV files via web modal (`/admin/{resource}/import`) or REST API.
- **Smart Auto-Mapping**: Automatically normalizes file headers (e.g., `Customer Name` $\rightarrow$ `customer_name` $\rightarrow$ `name`) to match model fields.
- **Explicit Mapping**: Override column definitions with custom mapping fields.
- **Batch Processing & Error Resilience**: Processes rows sequentially with `OnCreate`, collecting failure logs without terminating the batch.
- **Real-Time Notification**: Dispatches toast and drawer notifications with success counts and warning reports via `notifications.Send(...)`.

---

## 📊 Dynamic Chart Drilldowns & Live Metric Dashboards

Build reactive, real-time KPI and graphical dashboards with zero JavaScript build steps:

### 📈 Interactive Chart Widgets:
- **Filters & Preset Ranges**: Select from filter presets (`today`, `7d`, `30d`, `quarter`, `year`) or native date range pickers (`DateRangePicker(true)`).
- **Asynchronous In-Place Updates**: Changing a filter triggers a background fetch to `/admin/widgets/:id/data?filter=...` that updates chart datasets smoothly using Chart.js animations without reloading the page.
- **Click-Through Drilldowns**: Click on any bar, line point, or pie segment to navigate directly to filtered resource tables with token replacement:
  ```go
  chart := widgets.NewChartWidget("Revenue Analytics", widgets.ChartTypeBar).
      WidgetID("revenue_analytics").
      Filters(map[string]string{
          "7d":  "Last 7 Days",
          "30d": "Last 30 Days",
      }).
      DefaultFilter("7d").
      Drilldown("/admin/orders?status={label}&source=chart").
      DateRangePicker(true).
      Polling("15s").
      FilterData(func(ctx *filament.Context, filter string) widgets.ChartData {
          return widgets.ChartData{
              Labels: []string{"Completed", "Pending", "Failed"},
              Datasets: []widgets.ChartDataset{
                  {Label: "Orders", Data: []float64{120, 45, 8}},
              },
          }
      })
  ```
- **Live Metric Polling**: Configure `Polling("10s")` for continuous background telemetry updates.
- **Clickable Stat Overview Cards**: Wrap KPI cards in drilldown links (`Stat.URL("/admin/invoices?status=pending")`) with animated hover elevation.
- **Automatic Grid Placement**: The panel automatically arranges registered widgets in responsive 3-column CSS grids respecting `.SetColumnSpan()` and `.SetSort()`.

---

## 🔍 Advanced Global Search & Spotlight Command Palette (⌘K / Ctrl+K)

GoFilament features a macOS Spotlight / Raycast-inspired **Command Palette & Global Search Modal** powered by a zero-dependency, typo-tolerant **Fuzzy Search Algorithm** (`pkg/globalsearch`):

```go
panel := filament.NewPanel("admin").
    Path("/admin").
    GlobalSearch(true).                     // Enable or disable global search (default: true)
    GlobalSearchKeyBinding("k").            // Shortcut key: Cmd+K / Ctrl+K
    GlobalSearchResultsLimit(10).           // Maximum results per group/panel
    GlobalSearchFuzzy(true)                 // Typo tolerance and subsequence matching
```

### 🎯 Customizing Resource Global Search:

Equip any Ent resource with rich global search capabilities, secondary badge tags, quick action shortcuts, and custom URLs:

```go
customerResource := filament.NewResource[*Customer]("customers").
    ModelName("Customer").
    PluralModelName("Customers").
    GloballySearchable(true).
    GlobalSearchColumns("name", "email", "company").
    GlobalSearchResultsLimit(5).
    GlobalSearchResultTitle(func(record *Customer) string {
        return record.Name
    }).
    GlobalSearchResultDetails(func(record *Customer) map[string]string {
        return map[string]string{
            "Email":   record.Email,
            "Company": record.Company,
        }
    }).
    GlobalSearchResultActions(func(record *Customer) []filament.GlobalSearchAction {
        return []filament.GlobalSearchAction{
            {
                Label: "View Orders",
                URL:   fmt.Sprintf("/admin/orders?customer_id=%d", record.ID),
                Icon:  "heroicon-shopping-cart",
            },
        }
    }).
    GlobalSearchResultURL(func(record *Customer) string {
        return fmt.Sprintf("/admin/customers/%d/edit", record.ID)
    })
```

### ⚡ Key Spotlight & Fuzzy Search Features:
- **Keyboard-Driven Navigation**: Tap `⌘K` or `Ctrl+K` from any screen to summon the backdrop-blurred Spotlight modal. Navigate through categorized results with `ArrowUp` / `ArrowDown`, jump directly with `Enter`, or dismiss with `Escape`.
- **Typo-Tolerant Fuzzy Scoring (`pkg/globalsearch`)**: Evaluates exact matches (`1.0`), prefix matches (`0.95`), substring matches (`0.85`), word-boundary acronym subsequences (`0.70-0.84`), and Levenshtein distance edits ($\le 2$ typos) with automatic `<mark class="spotlight-highlight">` matched term highlighting.
- **Cross-Domain Discovery**: Searches across registered Ent database resources, custom panel pages (`p.pages`), and sidebar navigation menu items (`BuildNavigation`) in a unified, grouped view.
- **Rich Metadata & Inline Actions**: Results display categorized badges (`NAVIGATION`, `CUSTOMERS`), detail tag pills, and clickable action buttons alongside the primary record link.
- **Dual Web & REST API Architecture**:
  - Web: `/admin/global-search?query=...` serves instant rendered HTML spotlight items or direct JSON when `Accept: application/json` is sent.
  - Dedicated REST API: `GET /admin/api/global-search?query=...` returns structured JSON `{query, total, groups, results}` with pre-calculated relevance scores for Flutter, mobile, and external integrations.
  - Schema Metadata: `GET /admin/api/schema` exposes `global_search: {enabled, key_binding, results_limit, fuzzy}`.

---

## 🛒 Complete Example Application: Apex eCommerce Store

GoFilament ships with a complete, production-grade eCommerce store admin panel example located in [`examples/ecommerce`](./examples/ecommerce). It serves as a real-world reference implementation demonstrating all of GoFilament's major capabilities working in unison:

```bash
# Run the eCommerce demo application
go run ./examples/ecommerce

# Open your browser at
# http://localhost:8080/admin
```

### ✨ Features Showcased:
1. **Executive KPI Dashboard (`widgets.NewStatsOverviewWidget`)**:
   - Total Revenue (`$124,580.00`), Orders Fulfilled (`1,482`), Average Order Value (`$84.07`), and Active Customers (`3,890`).
   - SVG sparklines, trend comparisons (`+18.4% vs last month`), and one-click drilldown URLs into resource tables.
2. **Product Catalog (`ProductResource`)**:
   - **Multi-Step Form Wizard (`forms.Wizard`)**: Multi-step creation flow spanning *Basic Info*, *Pricing & Stock*, and *Media & Description* with dynamic progress indicators and validation autofocus.
   - **Interactive Table**: Inline cell editing (`TextInputColumn("price")`, `SelectColumn("inventory_status")`, `ToggleColumn("is_published")`), drag-and-drop row reordering (`Reorderable("sort_order")`), column toggling modal (`Toggleable(true)`), and soft-deletes Trash Recovery Bin (`SoftDeletes(true)`).
3. **Orders & Logistics (`OrderResource`)**:
   - **Dynamic Line Items**: Multi-item invoice repeater (`forms.Repeater("items")`) with automatic line item total calculations.
   - **Audit Trail & Changeset Timeline**: Infolist detail view featuring `activitylog.TimelineEntry` displaying real-time before/after diffs, fulfillment milestones, and webhook event logs.
4. **Customer CRM (`CustomerResource`)**:
   - Tag management (`forms.TagsInput("tags")`), VIP membership toggle, customer spending tracking, and soft-delete recovery.
5. **Automated Audit Logging & Standalone Audit Resource**:
   - Zero-boilerplate audit trail recording via `activitylog.EnableAuditLog(resource)`.
   - Dedicated `activitylog.NewActivityResource()` management screen with filterable event tags (`created`, `updated`, `deleted`, `restored`).

---

## 📱 Multiplatform Example: Pulse Fleet (Flutter Engine)

GoFilament supports delivering panels as **Flutter Multiplatform Applications** (`EngineFlutter`), targeting Mobile (iOS, Android), Desktop (macOS, Linux, Windows), and Web through a single codebase driven by GoFilament's JSON REST API:

```bash
# 1. Run the Go backend server (port :8081)
go run ./examples/flutter_admin

# Open browser at http://localhost:8081/admin (serves the Flutter Web shell)
# Or inspect dynamic metadata at http://localhost:8081/admin/api/schema

# 2. (Optional) Run natively on mobile simulator or desktop via Flutter SDK
cd examples/flutter_admin/client
flutter run
```

### ⚡ Flutter Engine Features:
- **Dynamic Schema Hydration**: The Flutter client queries `GET /admin/api/schema` on launch to dynamically configure brand titles, theme colors, navigation destinations, and active tenant contexts.
- **Mobile-First Responsive Shell**: Uses `ResponsiveLayout` to swap seamlessly between Material 3 Bottom Navigation on phones and a Desktop Navigation Rail on larger screens.
- **Native Touch Interactions**: Haptic feedback on tap, pull-to-refresh on entity feeds, swipe-to-delete, and fluid modal dialogs.
- **Artisan Scaffolding**: Generate customized mobile-first Flutter admin clients anytime using:
  ```bash
  artisan make:filament-flutter MobileAdmin
  ```

---

## 💻 Artisan CLI Generators

Integrated directly with GoLaravel's Artisan CLI:

```bash
# Create a new panel
artisan make:filament-panel Admin

# Create an Ent CRUD resource manually
artisan make:filament-resource Customer

# Automatically inspect Ent schema AST to generate forms, tables, filters & relations
artisan make:filament-resource Invoice --generate

# Create a custom panel page
artisan make:filament-page Settings

# Create a KPI dashboard widget
artisan make:filament-widget RevenueStats

# Create an in-place relationship manager
artisan make:filament-relation Customer Orders
```

---

## 🧪 Testing

Run the comprehensive test suite with zero network overhead:

```bash
go test ./... -v
```

---

## 📄 License

Open-source software licensed under the **MIT License**.
