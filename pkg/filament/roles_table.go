package filament

import (
	"cmp"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/golaravel/gofilament/pkg/tables"
)

// roleRow is a role as the web list shows it.
type roleRow struct {
	RoleDef
	users int
}

func (r roleRow) everything() bool { return slices.Contains(r.Permissions, "*") }

// access is the value of the Access column.
func (r roleRow) access() string {
	if r.everything() {
		return "all"
	}
	return "some"
}

// roleOrder compares two roles by a column of the list.
var roleOrder = map[string]func(a, b roleRow) int{
	"role":   func(a, b roleRow) int { return cmp.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label)) },
	"access": func(a, b roleRow) int { return cmp.Compare(a.access(), b.access()) },
	"permissions": func(a, b roleRow) int {
		if a.everything() != b.everything() {
			if a.everything() {
				return 1
			}
			return -1
		}
		return cmp.Compare(len(a.Permissions), len(b.Permissions))
	},
	"users": func(a, b roleRow) int { return cmp.Compare(a.users, b.users) },
}

// rolesTable is the list of roles as the address asks for it. Roles are few,
// so all are read and searched, sorted and paged here.
func (p *Panel) rolesTable(ctx *Context) *tables.Table[roleRow] {
	base, esc := p.path+"/roles", html.EscapeString
	tbl := tables.New[roleRow]().
		RecordID(func(r roleRow) string { return r.Name }).
		Columns(
			tables.ReportColumn("role", "Role", func(r roleRow) string {
				return fmt.Sprintf(`<a href="%s/%s" data-role="%s"><strong>%s</strong></a> <span style="color: var(--gf-muted);">%s</span>`,
					esc(base), esc(url.PathEscape(r.Name)), esc(r.Name), esc(r.Label), esc(r.Name))
			}).Fixed().AdvancedSearchable(false),
			tables.BadgeColumn[roleRow]("access").Label("Access").Sortable().Toggleable().
				Labels(map[string]string{"all": "Everything", "some": "Chosen permissions"}).
				Colors(map[string]string{"all": "warning", "some": "gray"}).
				Value(func(r roleRow) any { return r.access() }),
			tables.TextColumn[roleRow]("permissions").Label("Permissions").Sortable().Toggleable().
				Value(func(r roleRow) any {
					if r.everything() {
						return "—"
					}
					return len(r.Permissions)
				}),
			tables.TextColumn[roleRow]("users").Label("Users").Sortable().Toggleable().
				Value(func(r roleRow) any { return r.users }),
			// the form is outside the table, which has one of its own
			tables.ReportColumn("actions", "Actions", func(r roleRow) string {
				return fmt.Sprintf(`<button type="submit" form="role-delete" formaction="%s/%s/delete" class="btn btn-danger btn-sm" data-text="Delete this role?" onclick="return confirm(this.dataset.text)">Delete</button>`,
					esc(base), esc(url.PathEscape(r.Name)))
			}).Fixed().Sortable(false).AdvancedSearchable(false),
		).
		Toggleable().SearchPlaceholder("Search roles...").Groups("access", "users")

	roles, _ := p.roles.store.ListRoles(ctx.GoContext())
	bindings, _ := p.roles.store.ListBindings(ctx.GoContext(), BindingFilter{})
	users := map[string]int{}
	for _, b := range bindings {
		users[b.Role]++
	}
	search := strings.TrimSpace(ctx.Query("search"))
	var rows []roleRow
	for _, r := range roles {
		if search == "" || strings.Contains(strings.ToLower(r.Label+" "+r.Name), strings.ToLower(search)) {
			rows = append(rows, roleRow{RoleDef: r, users: users[r.Name]})
		}
	}

	sortCol, dir := ctx.Query("sort"), ctx.Query("direction")
	if roleOrder[sortCol] == nil {
		sortCol = ""
	}
	if dir != "desc" {
		dir = "asc"
	}
	group := tbl.ResolveGroup(ctx.Query("group"))
	if group != "" && sortCol != group {
		sortCol, dir = group, "asc"
	}
	if order := roleOrder[sortCol]; order != nil {
		slices.SortStableFunc(rows, func(a, b roleRow) int {
			if dir == "desc" {
				a, b = b, a
			}
			return order(a, b)
		})
	}

	perPage, _ := strconv.Atoi(ctx.Query("perPage"))
	tbl.PerPageSet(perPage > 0)
	if perPage <= 0 {
		perPage = tbl.GetPerPage()
	}
	perPage = min(perPage, maxWebPerPage)
	total := len(rows)
	page, _ := strconv.Atoi(ctx.Query("page"))
	page = min(max(page, 1), max(1, (total+perPage-1)/perPage))
	from := (page - 1) * perPage
	return tbl.SetData(rows[from:min(from+perPage, total)], total, page, perPage, search, sortCol, dir, nil).SetGroup(group)
}
