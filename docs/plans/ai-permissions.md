# AI permissions: what an AI app may do

Status: built 7 Dec 2026 (golaravel `feat/mcp-areas`, gofilament `feat/ai-permissions`, gopos `feat/ai-permissions`); plan written the same day. Follows the AI connector (gopos
`docs/plans/mcp-connector.md`, released through golaravel v1.32.0 / gofilament v1.67.0).

## 1. The problem

Today an AI connection can do **everything the signed-in user can do**, limited only by the connection's
access (read, or read and change) and the plan. Nobody can say "Claude may read products but not customers",
"cashiers' AI may only read", or "in my business AI never touches Finance".

That is too loose for a POS that holds customers, money and stock:

- **Exposure:** an AI reads in bulk (50 customers in one call), and what it reads leaves the system into the AI
  vendor's logs. A cashier opening one customer is not the same as their AI listing all of them.
- **Prompt injection:** an AI that reads untrusted text (a product review, a customer note, a web page) can be
  steered into doing something else. The less it can touch, and above all change, the less that costs.

So AI access becomes its own set of permissions, kept in the same places as the existing ones (role screens,
workspace settings), never a second permission system.

A review of the connector also found one real gap, fixed first (section 9, step 0):

- **Theme tools have no permission check.** In the panel, themes need `workspace_settings.view` / `.update`;
  the AI theme tools name no ability, so any staff member's connection with change access can create and
  publish themes. This is in the open gopos PR #51.

## 2. The rule

An AI call is allowed only when **every** layer allows it:

| # | Layer | Who sets it | Where | Exists today |
|---|---|---|---|---|
| 1 | The user may do it in the panel | admin | role permissions (`products.viewAny`, …) | yes |
| 2 | **The user's role lets AI do it** | admin | **AI columns on the role** (section 4) | no |
| 3 | **The workspace allows AI in that area** | owner | **workspace setting** (section 6) | no |
| 4 | **The connection was given that area** | the user, when connecting | **consent page** (section 5) | no |
| 5 | The connection may change data | the user, when connecting | consent: read, or read and change | yes |
| 6 | The workspace has the connector and module | plan | `AI_CONNECTOR`, module features | yes |
| 7 | Sensitive fields stay hidden | developer | `MCPHidden()` columns (section 7) | no |

Each layer can only narrow what the ones above allow; nothing adds access. A change takes effect on the next
call; no connection has to be made again.

## 3. Areas

Two granularities, so each person sees a list of a sensible size:

- **Resources** (Products, Customers, Sales, …): what admins tick on a role (layer 2).
- **Areas**: the panel's **navigation groups** (Sales, Inventory, Customers, Finance, Settings, …), plus one
  area per module tool group (Themes, Reports). Each resource belongs to its navigation group; each module tool
  to its `mcp.Tool.Group`. Areas are what owners and users see (layers 3 and 4), so the consent page lists
  about 8 items, not 40.

`me` belongs to no area and is always available.

## 4. AI permissions on a role (layer 2)

Each role gets two AI columns next to its permissions, per resource and per module tool group:

| Resource | List | View | Create | Edit | Delete | **AI: read** | **AI: change** |
|---|---|---|---|---|---|---|---|
| Products | ✓ | ✓ | ✓ | ✓ | | **✓** (default) | ☐ (default) |
| Customers | ✓ | ✓ | | | | ☐ (switched off) | — |

- **AI: read** covers the resource's read tools (`products_list`, `products_get`, its `search` results). It is
  **on by default** wherever the role can list or view; an admin can switch it off.
- **AI: change** covers write tools (later `products_create`/`_update`; module tools such as `themes_publish`).
  It is **off by default**, for every role including owners and `*` roles, and must be switched on.
- A box can only be ticked where the role has the matching normal permission (greyed out otherwise).
- **"No AI" switch per role**: its users can still connect, but their AI gets no tools except `me` (which says
  AI is switched off for their role).
- Roles with **Everything** (`*`): AI read everywhere, AI change only where switched on.
- Union over the user's roles in this panel and tenant, as for normal permissions.
- Delegated access (partners in client workspaces) uses the **grant's role** in the client workspace.
- Only two columns: no AI per action (create / edit / delete separately). Finer control would be clutter nobody
  fills in.

### Module tools

- Every tool names the permission it needs (`Tool.Ability`). gofilament refuses to register a write tool
  without one; a read tool without one needs only a signed-in user.
- Tools carry a group (`mcp.Tool.Group`, e.g. "Themes"); the role screen shows one row per group with the two
  AI columns; a tool's read-only annotation decides which column applies.

## 5. Areas per connection, chosen when connecting (layer 4)

The same person may connect Claude for reports and Cursor for themes and want each to see less. The consent
page therefore lists the **areas this user's AI may use** (after layers 1–3), all ticked for reading:

> **Connect Claude to Acme POS?**
> It will be able to read: ☑ Sales ☑ Inventory ☐ Customers ☑ Reports
> and change: ☐ Themes *(only shown with "read and change" access)*

- The connection stores the areas the user **unticked** (not the ones ticked), so it can be narrowed or widened
  later (never beyond layers 1–3) on the *Connected apps* screen (web and Flutter), without reconnecting.
- Personal tokens choose their areas when they are created.
- A connection made before this release has no unticked areas: all areas (today's behaviour).
- New areas added later (a new module) are **given to existing connections automatically**, as far as layers
  1–3 allow; the user can untick them on *Connected apps*.

## 6. Workspace-wide AI areas (layer 3)

Workspace settings: **"AI apps may use <area>"**, one switch per area (group "AI apps"), changed by whoever
may change workspace settings. Default: on. It is the hard rule an owner reaches for first ("AI never touches
Finance") without editing every role.

- On panels with tenant settings (gofilament `Panel.Features` / `TenantSettings`), `Panel.MCP` registers one
  tenant feature per area, `ai.<panel>.<area>` (e.g. `ai.app.themes`), shown on the workspace settings page.
  (Built as switches rather than the planned `ai.blocked_areas` multi-select: new areas then appear on their own.)
- On the platform panel (no workspace), there is no such setting; roles and connections still apply.

## 7. Sensitive fields (layer 7)

Some columns must not reach an AI even where the resource is readable (cost price, margins, personal IDs):

- `resource.MCP(filament.MCPHidden("cost_price", "margin"))` hides table columns and `MCPFields` from resource
  tools (one option on the resource rather than a method on every column type).
- Per-field AI permissions are not planned; added only if asked for.

## 8. How it is stored and checked

### golaravel

- `mcp.Tool.Group` (shown on role screens and consent).
- `oauth.Token.AreasOff []string` (areas the user unticked; nil = all, so new areas are included), a new
  column `areas_off` on `mcp_tokens` added by `SQLStore.Migrate` (gopos adds it in its own migration);
  `Server.SetAreasOff(ctx, tokenID, areas)`; static tokens take `AreasOff`; `Caller.Values["areas_off"]`.
- The consent page passes the unticked areas through the authorization code to the token (`AuthCode.AreasOff`).

### gofilament

```go
type RoleDef struct {
    Name, Label string
    Permissions []string
    AI          *AIAccess `json:"ai,omitempty"` // nil = defaults
}

type AIAccess struct {
    Off      bool     // users with only this role cannot connect AI apps
    ReadOff  []string // permissions whose AI read is switched off (default on)
    ChangeOn []string // permissions whose AI change is switched on (default off)
}

// Apps with their own users (gopos): optional, checked instead of the role store.
type AIPermissionUser interface {
    AIEnabled() bool
    HasAIPermission(permission string, change bool) bool
}
```

- `Panel.AIAllowed(ctx, permission, area string, change bool) bool` is the single check (layers 2, 3, 4). It
  replaces `mcpAbility` in `Panel.MCP`'s `Authorize` and is applied to:
  - resource tools (generated with `Ability: "<slug>.viewAny"`, area = the resource's navigation group);
  - module tools (`Ability`, area = `Tool.Group`);
  - `search` results (only resources the AI may read);
  - delegated client tools (the grant's role, the client workspace's blocked areas).
- Users whose roles are all "No AI" can still connect; the consent page says their AI will have no tools, and
  otherwise shows only the areas left after layers 1–3.
- Role screens (web and Flutter `RolesScreen`) get the two AI columns and the "No AI" switch; the roles API
  returns and saves `ai`.
- *Connected apps* (web `/ai-apps` and Flutter `AiAppsScreen`) shows each connection's areas and lets the user
  change them (`PUT <panel>/api/mcp/connections/{id}` `{areas_off}`); creating a personal token asks for areas.

### gopos

- Migration: `role_permissions.ai_access BOOLEAN NOT NULL DEFAULT TRUE` (AI read where `can_access`),
  `role_permissions.ai_change BOOLEAN NOT NULL DEFAULT FALSE`, `roles.ai_enabled BOOLEAN NOT NULL DEFAULT TRUE`,
  `platform_mcp_tokens.areas_off TEXT NULL`.
- `auth.User` gets `AIGrants` and implements `AIPermissionUser`; tenant admins (`Admin`): AI read everywhere,
  AI change only where switched on (via the admin role's rows).
- The *Roles* resource: two columns on the permissions relation manager and "No AI" on the role form, so the
  Flutter back office shows them with no Flutter code.
- Workspace settings: the `ai.app.<area>` switches gofilament registers.
- Tenant admins have no permission rows of their own; AI change for them is switched on with a row on their
  `OWNER` role (`ai_change`).
- `MCPHidden()` on sensitive columns once resource tools are turned on (plan phase 5a): cost price, margins.

## 9. Steps

| Step | Repo | Work | Release |
|---|---|---|---|
| 0 | gopos (PR #51, before merging) | theme tools require `workspace_settings.view` (list, preview) and `.update` (create, save slot, publish); test that a cashier's connection cannot use them | in PR #51 |
| 1 | golaravel | `mcp.Tool.Group`; `Token.AreasOff` / `AuthCode.AreasOff` + `areas_off` column + `SetAreasOff`; static tokens with areas; docs | minor |
| 2 | gofilament | role AI access (`RoleDef.AI`, `AIPermissionUser`, `Panel.AIAllowed`); areas from navigation groups and tool groups; workspace setting `ai.blocked_areas`; consent page with areas; *Connected apps* areas (web + Flutter, API); `MCPHidden()`; resource tools get abilities; `search` filtered; delegated tools; refuse write tools without an ability; role screens (web + Flutter) | minor |
| 3 | gopos | migration; `auth.User.AIGrants` + `AIPermissionUser`; Roles screen columns; workspace setting; tests | minor |

Steps 1–3 ship as one round; nothing is half on.

## 10. Testing

- **golaravel:** unticked areas survive code → token → refresh; `SetAreasOff`; nil = all; static token areas.
- **gofilament:**
  - layer by layer: AI read off for one resource (tool hidden, call refused, `search` skips it); AI change
    default off; "No AI" role connects but gets only `me`; union of two roles; `*` role; blocked area in the workspace;
    a connection with an unticked area; a new module's area reaches existing connections; widening a
    connection's areas never beyond the role;
  - delegated grant role and client workspace blocked areas; `AIPermissionUser` path; `MCPHidden()` columns
    absent from `_list` and `_get`; role screens and *Connected apps* save and load.
- **gopos:** owner, manager and cashier connections see different tools; switching a role's AI read off for
  Customers hides `customers_*` on the next call without reconnecting; blocking Finance for the workspace hides
  its tools for everyone; theme tools need `workspace_settings.update` and AI change on.

## 11. Decisions and open questions

Decided (7 Dec 2026):

- AI permissions live on roles, in the existing role screens: **AI read on by default** where the role can
  read, switchable off; **AI change off by default** for every role, owners included.
- **Areas per connection** are chosen on the consent page and editable on *Connected apps*.
- The **workspace-wide "never" switch** ships in the first round, not later.
- **Sensitive fields** are hidden per column with `MCPHidden()`; no per-field permissions.

- A **"No AI" role**'s users can still connect; their AI gets only `me`.
- **New modules** are added to existing connections automatically (connections store unticked areas).

No open questions.
