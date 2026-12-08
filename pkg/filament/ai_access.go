package filament

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/golaravel/golaravel/pkg/features"
	"github.com/golaravel/golaravel/pkg/mcp"
	"github.com/golaravel/golaravel/pkg/mcp/oauth"
)

// AI permissions: what an AI app connected to the panel (Panel.MCP) may do
// for a user. Every layer can only narrow the one before:
//
//  1. the user's normal permission (roles, or the app's HasPermission);
//  2. the AI access of their roles: AI read is on wherever the role can
//     read, unless switched off; AI change is off unless switched on;
//  3. the workspace: areas AI may never use (workspace settings);
//  4. the connection: areas the user unticked when connecting or later;
//  5. the connection's access (read, or read and change) and the plan.
//
// An area is a menu group of the panel (for resource tools) or a module
// (a tool's Group).

// AIAccess is a role's AI permissions (RoleDef.AI). nil means the defaults.
type AIAccess struct {
	// Off: AI apps of users with only this role get no tools but me.
	Off bool `json:"off,omitempty"`
	// ReadOff lists permissions whose AI read is switched off (AI read is
	// on by default wherever the role has the permission).
	ReadOff []string `json:"read_off,omitempty"`
	// ChangeOn lists permissions whose AI change is switched on (AI change
	// is off by default, also for "*" roles).
	ChangeOn []string `json:"change_on,omitempty"`
}

// AIPermissionUser is implemented by users of apps with their own
// permissions (not Panel.Roles), to give their AI permissions.
type AIPermissionUser interface {
	// AIEnabled is false when the user's roles all have AI switched off.
	AIEnabled() bool
	// HasAIPermission reports whether an AI app may use permission
	// ("products.view", "workspace_settings.update") for the user: to read
	// (change false) or to change (change true). It must also require the
	// user's normal permission.
	HasAIPermission(permission string, change bool) bool
}

// aiArea is one area tools are grouped in.
type aiArea struct {
	Key, Label string
	setting    string // workspace switch's feature key ("": none)
}

// areaKey turns a group label into an area key ("Sales & orders" -> "sales-orders").
func areaKey(group string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(group)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// toolArea is the area key of a tool ("" = none: me, search).
func toolArea(t *mcp.Tool) string {
	if t.Group == "" {
		return ""
	}
	return areaKey(t.Group)
}

// aiRoles are the user's roles that apply in this panel and tenant (the
// grant's role for a delegate), loaded once per request.
func (p *Panel) aiRoles(ctx *Context) []RoleDef {
	const key = "filament_ai_roles"
	if v, ok := ctx.Get(key); ok {
		if rs, ok := v.([]RoleDef); ok {
			return rs
		}
	}
	var out []RoleDef
	if p.roles != nil && ctx.User() != nil {
		roles, _ := p.roles.store.ListRoles(ctx.GoContext())
		byName := map[string]RoleDef{}
		for _, r := range roles {
			byName[r.Name] = r
		}
		if d := DelegationOf(ctx); d != nil {
			if r, ok := byName[d.Role]; ok {
				out = append(out, r)
			}
		} else {
			bindings, _ := p.roles.store.ListBindings(ctx.GoContext(), BindingFilter{UserID: ctx.User().GetAuthIdentifier()})
			for _, b := range bindings {
				if b.covers(p.id, ctx.Tenant()) {
					if r, ok := byName[b.Role]; ok {
						out = append(out, r)
					}
				}
			}
		}
	}
	if out == nil {
		out = []RoleDef{}
	}
	ctx.Set(key, out)
	return out
}

// AIEnabled reports whether the user's AI may use anything but me.
func (p *Panel) AIEnabled(ctx *Context) bool {
	u := ctx.User()
	if u == nil {
		return false
	}
	if ap, ok := u.(AIPermissionUser); ok {
		return ap.AIEnabled()
	}
	if p.roles != nil {
		for _, r := range p.aiRoles(ctx) {
			if r.AI == nil || !r.AI.Off {
				return true
			}
		}
		return false
	}
	return true
}

// AIAllowed reports whether an AI app may use permission for the signed-in
// user: to read, or to change (layers 1 and 2). An empty permission is a
// read anyone signed in may do; changes always need a permission.
func (p *Panel) AIAllowed(ctx *Context, permission string, change bool) bool {
	u := ctx.User()
	if u == nil || (permission == "" && change) {
		return false
	}
	if ap, ok := u.(AIPermissionUser); ok {
		if !ap.AIEnabled() {
			return false
		}
		return permission == "" || ap.HasAIPermission(permission, change)
	}
	if p.roles != nil {
		for _, r := range p.aiRoles(ctx) {
			if r.AI != nil && r.AI.Off {
				continue
			}
			if permission == "" {
				return true
			}
			if !slices.Contains(r.Permissions, "*") && !slices.Contains(r.Permissions, permission) {
				continue
			}
			if d := DelegationOf(ctx); d != nil && (permission == PermManageRoles || permission == PermAssignRoles) {
				continue
			}
			if !change && (r.AI == nil || !slices.Contains(r.AI.ReadOff, permission)) {
				return true
			}
			if change && r.AI != nil && slices.Contains(r.AI.ChangeOn, permission) {
				return true
			}
		}
		return false
	}
	// No permission system: reads follow the user's permission check;
	// changes only when the app allows them.
	if change && (p.mcp == nil || !p.mcp.o.AllowAIChanges) {
		return false
	}
	return p.mcpAbility(ctx, permission)
}

// areaBlocked reports whether the workspace switched AI off for area.
func (p *Panel) areaBlocked(ctx *Context, area string) bool {
	if p.mcp == nil || area == "" {
		return false
	}
	a, ok := p.mcp.areas[area]
	if !ok || a.setting == "" || p.featureMgr == nil {
		return false
	}
	v, err := p.featureMgr.Get(ctx.GoContext(), a.setting)
	on, isBool := v.(bool)
	return err == nil && isBool && !on
}

// aiToolAllowed is the AI check for one of the panel's tools: layers 1–4
// (the connection's access and the plan are checked by pkg/mcp).
func (p *Panel) aiToolAllowed(ctx *Context, c *mcp.Caller, t *mcp.Tool) bool {
	if t.Name == "me" {
		return true
	}
	if area := toolArea(t); area != "" {
		if slices.Contains(oauth.AreasOff(c), area) || p.areaBlocked(ctx, area) {
			return false
		}
	}
	if p.mcp != nil && p.mcp.clientTools[t.Name] {
		// delegated client tools check the client workspace themselves
		return p.AIEnabled(ctx)
	}
	change := !t.Annotations.ReadOnly
	if p.mcp != nil && p.mcp.o.Authorize != nil && !p.mcp.o.Authorize(ctx, t) {
		return false
	}
	if !p.AIAllowed(ctx, t.Ability, change) {
		return false
	}
	// the user's normal permission, also for AIPermissionUser apps
	return p.mcpAbility(ctx, t.Ability)
}

// aiRefusal says why aiToolAllowed refused t, naming the switch the user
// (or an admin) can change; "" when no AI switch is the cause.
func (p *Panel) aiRefusal(ctx *Context, c *mcp.Caller, t *mcp.Tool) string {
	if ctx == nil {
		return ""
	}
	if area := toolArea(t); area != "" {
		label := area
		if p.mcp != nil {
			if a, ok := p.mcp.areas[area]; ok && a.Label != "" {
				label = a.Label
			}
		}
		if slices.Contains(oauth.AreasOff(c), area) {
			return fmt.Sprintf("%s is not ticked for this connection; the user can tick it under Connected apps (AI apps) in the panel", label)
		}
		if p.areaBlocked(ctx, area) {
			return fmt.Sprintf("AI apps are switched off for %s in this workspace's settings", label)
		}
	}
	if !p.AIEnabled(ctx) {
		return "AI is switched off for this user's role here; an admin can turn it on on the role"
	}
	if p.mcp != nil && p.mcp.clientTools[t.Name] {
		return ""
	}
	if p.mcp != nil && p.mcp.o.Authorize != nil && !p.mcp.o.Authorize(ctx, t) {
		return ""
	}
	if !p.mcpAbility(ctx, t.Ability) {
		return "" // the user may not do it in the panel either
	}
	if !t.Annotations.ReadOnly && !p.AIAllowed(ctx, t.Ability, true) {
		return fmt.Sprintf("AI apps may not change data for %q with this user's role (AI change is off); an admin can switch on \"AI: change\" for it on the role", aiPermLabel(t.Ability))
	}
	if !p.AIAllowed(ctx, t.Ability, false) {
		return fmt.Sprintf("AI apps may not read %q with this user's role (AI read is off); an admin can switch it on on the role", aiPermLabel(t.Ability))
	}
	return ""
}

// aiPermLabel names a permission's subject ("workspace_settings.update" ->
// "workspace settings").
func aiPermLabel(perm string) string {
	subject, _, _ := strings.Cut(perm, ".")
	return strings.NewReplacer("_", " ", "-", " ").Replace(subject)
}

// aiAreasFor lists the areas the user's AI could use (layers 1–3), for
// the consent page and Connected apps, in menu order.
func (p *Panel) aiAreasFor(ctx *Context) []oauth.Area {
	if p.mcp == nil {
		return nil
	}
	read, change := map[string]bool{}, map[string]bool{}
	for i := range p.mcp.tools {
		t := &p.mcp.tools[i]
		area := toolArea(t)
		if area == "" || p.areaBlocked(ctx, area) {
			continue
		}
		var ok bool
		if p.mcp.clientTools[t.Name] {
			ok = p.AIEnabled(ctx)
		} else {
			ok = (p.mcp.o.Authorize == nil || p.mcp.o.Authorize(ctx, t)) &&
				p.AIAllowed(ctx, t.Ability, !t.Annotations.ReadOnly) && p.mcpAbility(ctx, t.Ability)
		}
		if !ok {
			continue
		}
		read[area] = true
		if !t.Annotations.ReadOnly {
			change[area] = true
		}
	}
	var out []oauth.Area
	for _, key := range p.mcp.areaOrder {
		if read[key] {
			out = append(out, oauth.Area{Key: key, Label: p.mcp.areas[key].Label, Change: change[key]})
		}
	}
	return out
}

// buildAIAreas collects the areas of the panel's tools and, on panels
// with workspace settings, registers one switch per area.
func (p *Panel) buildAIAreas(tools []mcp.Tool) {
	m := p.mcp
	m.areas = map[string]*aiArea{}
	m.areaOrder = nil
	for i := range tools {
		t := &tools[i]
		key := toolArea(t)
		if key == "" {
			continue
		}
		if _, ok := m.areas[key]; !ok {
			m.areas[key] = &aiArea{Key: key, Label: strings.TrimSpace(t.Group)}
			m.areaOrder = append(m.areaOrder, key)
		}
	}
	if p.featureMgr == nil {
		return
	}
	// the manager may be shared and outlive the panel (an app built twice
	// in tests): a switch registered before is reused
	known := map[string]bool{}
	for _, d := range p.featureMgr.Definitions() {
		known[d.Key] = true
	}
	var defs []features.Definition
	for _, key := range m.areaOrder {
		a := m.areas[key]
		a.setting = "ai." + areaKey(p.id) + "." + key
		if known[a.setting] {
			continue
		}
		defs = append(defs, features.Bool(a.setting, true).
			Label("AI apps may use "+a.Label).
			Description("Off: no AI app connected by anyone in this workspace can read or change "+a.Label+".").
			Group("AI apps"))
	}
	if err := p.featureMgr.Register(defs...); err != nil {
		panic("filament: AI area settings: " + err.Error())
	}
}

// AIRow is one line of the AI columns on the role screens: a resource or
// a module, with the permissions its AI read and AI change stand for.
type AIRow struct {
	Key           string   `json:"key"`
	Label         string   `json:"label"`
	Group         string   `json:"group,omitempty"`
	ReadPerms     []string `json:"read"`
	ChangePerms   []string `json:"change"`
	ReadDefaultOn bool     `json:"read_default_on"`
}

// AIRows lists the rows of the AI columns for the role screens: one per
// resource and module with AI tools.
func (p *Panel) AIRows() []AIRow {
	if p.mcp == nil {
		return nil
	}
	rows := map[string]*AIRow{}
	var order []string
	add := func(key, label, group, perm string, readOnly bool) {
		if perm == "" {
			return
		}
		r, ok := rows[key]
		if !ok {
			r = &AIRow{Key: key, Label: label, Group: group, ReadDefaultOn: true}
			rows[key] = r
			order = append(order, key)
		}
		list := &r.ChangePerms
		if readOnly {
			list = &r.ReadPerms
		}
		if !slices.Contains(*list, perm) {
			*list = append(*list, perm)
		}
	}
	for i := range p.mcp.tools {
		t := &p.mcp.tools[i]
		if p.mcp.clientTools[t.Name] || t.Ability == "" {
			continue
		}
		key, label := t.Group, t.Group
		if slug := p.mcp.toolResource[t.Name]; slug != "" {
			key, label = slug, p.mcp.resourceLabels[slug]
		} else if key == "" {
			key, label = t.Name, firstSet(t.Title, t.Name)
		}
		add(key, label, t.Group, t.Ability, t.Annotations.ReadOnly)
	}
	out := make([]AIRow, 0, len(order))
	for _, k := range order {
		r := rows[k]
		sort.Strings(r.ReadPerms)
		sort.Strings(r.ChangePerms)
		out = append(out, *r)
	}
	return out
}

// cleanAIAccess keeps only permissions the role has, in a stable order.
func cleanAIAccess(r RoleDef) *AIAccess {
	if r.AI == nil {
		return nil
	}
	has := func(p string) bool { return slices.Contains(r.Permissions, "*") || slices.Contains(r.Permissions, p) }
	keep := func(list []string) []string {
		var out []string
		for _, p := range list {
			if has(p) && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
		sort.Strings(out)
		return out
	}
	a := &AIAccess{Off: r.AI.Off, ReadOff: keep(r.AI.ReadOff), ChangeOn: keep(r.AI.ChangeOn)}
	if !a.Off && len(a.ReadOff) == 0 && len(a.ChangeOn) == 0 {
		return nil
	}
	return a
}

// aiRowState is whether a role's AI may read / change in a row: read is on
// unless every read permission of the row is switched off; change is on
// when every change permission of the row is switched on.
func aiRowState(a *AIAccess, row AIRow) (read, change bool) {
	read = len(row.ReadPerms) > 0
	if a != nil && len(row.ReadPerms) > 0 {
		read = false
		for _, p := range row.ReadPerms {
			if !slices.Contains(a.ReadOff, p) {
				read = true
			}
		}
	}
	if a != nil && len(row.ChangePerms) > 0 {
		change = true
		for _, p := range row.ChangePerms {
			if !slices.Contains(a.ChangeOn, p) {
				change = false
			}
		}
	}
	return read, change
}

// aiFromForm builds a role's AI access from the role form's ticks (row keys).
func aiFromForm(rows []AIRow, off bool, read, change []string) *AIAccess {
	a := &AIAccess{Off: off}
	for _, row := range rows {
		if !slices.Contains(read, row.Key) {
			a.ReadOff = append(a.ReadOff, row.ReadPerms...)
		}
		if slices.Contains(change, row.Key) {
			a.ChangeOn = append(a.ChangeOn, row.ChangePerms...)
		}
	}
	return a
}
