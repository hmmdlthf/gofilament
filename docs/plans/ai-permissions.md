# AI permissions: what an AI app may do, per role and resource

Status: plan, 7 Dec 2026. Follows the AI connector (gopos `docs/plans/mcp-connector.md`, released through
golaravel v1.32.0 / gofilament v1.67.0).

## 1. The problem

Today an AI connection can do **everything the signed-in user can do**, limited only by the connection's
access (read, or read and change) and the plan. An admin cannot say "Claude may read products but not
customers", or "cashiers may connect an AI app, but it may only read". AI access needs to be its own set of
permissions, organized like the existing ones (roles × resources × actions) in the same role screens.

A review of the connector also found one real gap, fixed first (section 6, step 0):

- **Theme tools have no permission check.** In the panel, themes need `workspace_settings.view` / `.update`;
  the AI theme tools name no ability, so any staff member's connection with change access can create and
  publish themes. This is in the open gopos PR #51.

## 2. The rule

An AI call is allowed only when **all** of these allow it:

| Layer | Where it is set | Exists today |
|---|---|---|
| The user may do it in the panel | role permissions (`products.viewAny`, …) | yes |
| **The user's role lets AI do it** | **new: AI permissions on the role** | **no** |
| The connection may do it | consent: read, or read and change | yes |
| The workspace has it | plan feature `AI_CONNECTOR`, module features (e-commerce) | yes |
| The workspace allows AI on it at all | new, optional: workspace setting per area (section 5) | no |

So AI permissions can only narrow what the user can already do, never add to it.

## 3. AI permissions on a role

Each role gets an **AI** column next to its permissions, per resource (and per module tool group):

| Resource | List | View | Create | Edit | Delete | **AI: read** | **AI: change** |
|---|---|---|---|---|---|---|---|
| Products | ✓ | ✓ | ✓ | ✓ | | **✓** (default) | ☐ |
| Customers | ✓ | ✓ | | | | ☐ (switched off) | — |

- **AI: read** covers the read tools of that resource (`products_list`, `products_get`, its search results).
  It is **on by default** wherever the role can list/view, and an admin can switch it off.
- **AI: change** covers the write tools of that resource (later `products_create`/`_update`, module write
  tools such as `themes_publish`). It is **off by default** and must be switched on (see question Q1).
- It can only be ticked where the role has the matching normal permission (greyed out otherwise).
- **"No AI" switch per role**: the role's users get no AI tools at all (they can still connect, see only `me`),
  or cannot connect (question Q3).
- Roles with **Everything** (`*`) get AI read everywhere by default; AI change follows Q1.
- Union over roles, as today: if any of the user's roles (in this panel and tenant) allows it, it is allowed.
- Delegated access (partners in client workspaces) uses the **grant's role**'s AI permissions, in the client
  workspace.

### Module tools

Tools that are not resource tools (themes, reports, billing) get a **permission group** on the role screen
named after the module, built from the tools' metadata:

- Every tool must name the permission it needs (`Tool.Ability`). gofilament refuses to register a write tool
  without one; read tools without one fall back to "any signed-in user".
- Tools are grouped by a new `mcp.Tool.Group` (e.g. "Themes"); the AI column shows **AI: read** / **AI: change**
  per group, using the tools' read-only annotation to decide which is which.

## 4. How it is stored and checked

### gofilament (`Panel.Roles` apps)

```go
type RoleDef struct {
    Name, Label string
    Permissions []string
    AI          *AIAccess `json:"ai,omitempty"` // nil = defaults
}

type AIAccess struct {
    Off      bool     // no AI tools for this role
    ReadOff  []string // permissions whose AI read is switched off (default on)
    ChangeOn []string // permissions whose AI change is switched on (default off)
}
```

- Stored with the role (the role store already keeps the role as one record; `SQLRoleStore` gets a column),
  so no new table. Existing roles get the defaults: AI read where they can read, no AI change.
- `Panel.AIAllowed(ctx, permission, change bool) bool` is the single check. It replaces today's
  `mcpAbility` in `Panel.MCP`'s `Authorize`, and is applied to:
  - resource tools (they get `Ability: "<slug>.viewAny"` / `".view"`, `"<slug>.update"` later);
  - module tools (their `Ability`);
  - `search` results (only resources the AI may read);
  - delegated client tools (the grant role's AI access).
- Role screens (web and Flutter `RolesScreen`) get the AI column and the "No AI" switch; the JSON roles API
  returns and saves `ai`.

### Apps with their own users (gopos and other `ShieldUser` apps)

New optional interface, checked before the role store:

```go
type AIPermissionUser interface {
    HasAIPermission(permission string, change bool) bool
}
```

gopos implements it from its own `role_permissions` rows:

- migration: `role_permissions.ai_access BOOLEAN NULL` (NULL = default: on when `can_access`) and
  `ai_change BOOLEAN NOT NULL DEFAULT FALSE`; `roles.ai_enabled BOOLEAN NOT NULL DEFAULT TRUE`;
- `auth.User` gets `AIGrants` next to `Grants`;
- the *Roles* resource's permission relation manager gets the two columns and the role form the "No AI"
  switch, so the Flutter back office shows them with no Flutter code;
- tenant admins (`Admin`): AI read everywhere, AI change per Q1.

### golaravel

Small additions only: `mcp.Tool.Group` (for the role screens); optionally `mcp.Tool.Permission` if we prefer a
name other than `Ability`. No change to the protocol, OAuth or stores.

## 5. Optional: workspace-wide AI areas

A workspace setting (gofilament tenant settings, `features`) listing areas the AI may never touch in this
workspace, whatever the roles say (e.g. "Customers", "Finance"). Useful for owners who want a hard rule
without editing every role. Proposed as a later step (question Q2).

## 6. Steps

| Step | Repo | Work | Release |
|---|---|---|---|
| 0 | gopos (PR #51, before merging) | theme tools require `workspace_settings.view` (list, preview) and `.update` (create, save slot, publish); test that a cashier's connection cannot use them | in PR #51 |
| 1 | golaravel | `mcp.Tool.Group`; docs | patch / minor |
| 2 | gofilament | `RoleDef.AI`, `AIPermissionUser`, `Panel.AIAllowed`; resource tools get abilities; `search` filtered; delegated tools use the grant role; refuse write tools without an ability; role screens (web + Flutter) with the AI column and "No AI"; roles API; consent page lists what the AI may read and change for this user | minor |
| 3 | gopos | migration (`ai_access`, `ai_change`, `ai_enabled`), `auth.User.AIGrants` + `HasAIPermission`, Roles screen columns, seed defaults; tests: cashier vs manager vs owner, switched-off area, delegated partner | minor |
| 4 | gofilament + gopos | workspace-wide AI areas (section 5), if wanted | later |

## 7. Testing

- gofilament: role with AI read off for one resource (tool hidden, call refused, search skips it); AI change
  default off (write tool hidden until switched on); "No AI" role; union of two roles; `*` role; delegated
  grant role; `AIPermissionUser` app path; role screens save and load `ai`.
- gopos: owner, manager and cashier connections see different tools; switching a role's AI read off for
  Customers hides `customers_*` on the next call without reconnecting; theme tools need
  `workspace_settings.update`.

## 8. Open questions

- **Q1. AI change default.** Off until switched on per role (safer; theme tools go dark until an owner turns
  them on), or on wherever the role can change (same as today)? Recommendation: off, owners included.
- **Q2. Workspace-wide AI areas** (section 5): now, later, or not at all? Recommendation: later.
- **Q3. "No AI" role:** may its users still connect (and see only `me`), or is connecting refused?
  Recommendation: refused at sign-in with a clear message.
- **Q4. Field level:** some table columns (cost price, margins) may need hiding from AI even when the resource
  is readable. Per-column `MCPHidden()` on the resource, or an AI permission per sensitive field?
  Recommendation: `MCPHidden()` columns now, permissions per field only if asked for.
