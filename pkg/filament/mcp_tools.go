package filament

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/golaravel/golaravel/pkg/mcp"
)

// MCPContext returns the panel Context of an AI tool call: the connection's
// user and tenant in this panel. It is FromContext; nil outside a call.
func MCPContext(ctx context.Context) *Context { return FromContext(ctx) }

func (p *Panel) mcpBuiltinTools() []mcp.Tool {
	tools := []mcp.Tool{{
		Name:        "me",
		Title:       "Who am I",
		Description: "Who is connected: the user, this panel, the workspace, language and currency. Changes nothing.",
		Annotations: mcp.Annotations{ReadOnly: true},
		Handle: func(ctx context.Context, c *mcp.Caller, _ mcp.Args) (mcp.Result, error) {
			fctx := FromContext(ctx)
			u := fctx.User()
			name, email := userLabel(u)
			out := map[string]any{
				"user":   map[string]any{"id": u.GetAuthIdentifier(), "name": name, "email": email},
				"panel":  map[string]any{"id": p.id, "name": p.BrandFor(fctx).Name, "url": mcp.RequestOrigin(fctx.Request) + p.path},
				"locale": fctx.Locale(),
				"access": c.Scopes,
				"app":    c.ClientName,
			}
			if t := fctx.Tenant(); t != "" {
				tenant := map[string]any{"key": t}
				if rec := fctx.TenantRecord(); rec != nil {
					tenant["name"] = rec.GetTenantName()
				}
				out["workspace"] = tenant
			}
			if p.currencyResolver != nil {
				if cur := p.currencyResolver(fctx); cur != "" {
					out["currency"] = cur
				}
			}
			if r, ok := u.(interface{ GetRoles() []string }); ok {
				out["roles"] = r.GetRoles()
			}
			return mcp.JSON(out), nil
		},
	}}
	if p.hasGlobalSearch {
		tools = append(tools, mcp.Tool{
			Name:        "search",
			Title:       "Search",
			Description: "Search everything you can see in this panel (records and pages) by name. Changes nothing.",
			Annotations: mcp.Annotations{ReadOnly: true},
			Input:       mcp.Object(map[string]mcp.Schema{"query": mcp.String("At least 2 characters")}, "query"),
			Handle: func(ctx context.Context, c *mcp.Caller, a mcp.Args) (mcp.Result, error) {
				q := a.String("query")
				if len([]rune(q)) < 2 {
					return mcp.Error("query needs at least 2 characters"), nil
				}
				fctx := FromContext(ctx)
				_, all := p.searchAll(fctx, q)
				origin := mcp.RequestOrigin(fctx.Request)
				items := make([]map[string]any, 0, len(all))
				for _, r := range all {
					if len(items) == 25 {
						break
					}
					it := map[string]any{"title": r.Title, "group": r.Group}
					if r.URL != "" {
						u := r.URL
						if strings.HasPrefix(u, "/") {
							u = origin + u
						}
						it["url"] = u
					}
					if len(r.Details) > 0 {
						it["details"] = r.Details
					}
					items = append(items, it)
				}
				return mcp.JSON(map[string]any{"items": items, "total": len(all)}), nil
			},
		})
	}
	return tools
}

// ---- resource tools ----

type mcpResourceConfig struct {
	fields      []string
	description string
}

// MCPResourceOption configures a resource's AI tools.
type MCPResourceOption func(*mcpResourceConfig)

// MCPFields adds fields to <slug>_get beyond the table's columns.
func MCPFields(names ...string) MCPResourceOption {
	return func(c *mcpResourceConfig) { c.fields = append(c.fields, names...) }
}

// MCPDescription replaces the generated tool description's first line.
func MCPDescription(s string) MCPResourceOption {
	return func(c *mcpResourceConfig) { c.description = s }
}

// MCP lets AI apps connected to the panel read this resource:
// <slug>_list (search, filters, sort, paging) and <slug>_get. They show
// the table's columns the user can see (plus MCPFields), and apply the
// resource's own access checks and feature gate. Writes are not offered.
func (r *BaseResource[T]) MCP(opts ...MCPResourceOption) *BaseResource[T] {
	cfg := &mcpResourceConfig{}
	for _, o := range opts {
		o(cfg)
	}
	r.mcp = cfg
	return r
}

func mcpToolName(slug string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(slug) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

func (r *BaseResource[T]) mcpVisible(ctx *Context) bool {
	if ctx == nil {
		return false
	}
	if r.canViewAny != nil && !r.canViewAny(ctx) {
		return false
	}
	return r.featureGate.Allows(ctx)
}

func (r *BaseResource[T]) mcpColumns(ctx *Context) []string {
	var names []string
	for _, c := range r.ColumnsFor(ctx) {
		names = append(names, c.Name)
	}
	return names
}

func (r *BaseResource[T]) mcpRow(ctx *Context, rec T, fields []string) map[string]any {
	tbl := r.table(ctx)
	row := map[string]any{}
	if tbl == nil {
		return row
	}
	id := ""
	if r.idExtractor != nil {
		id = r.idExtractor(rec)
	} else {
		id = tbl.ExtractRecordID(rec)
	}
	if id != "" {
		row["id"] = id
	}
	ctxVals := tbl.ContextColumnValues(ctx.GoContext(), rec)
	for _, f := range fields {
		if v, ok := ctxVals[f]; ok {
			row[f] = v
			continue
		}
		row[f] = tbl.ExtractFieldValue(rec, f)
	}
	return row
}

func (r *BaseResource[T]) mcpTools(p *Panel) []mcp.Tool {
	if r.mcp == nil {
		return nil
	}
	name := mcpToolName(r.slug)
	plural := r.GetPluralModelName()
	single := r.GetModelName()
	allow := func(ctx context.Context, c *mcp.Caller) bool { return r.mcpVisible(callerCtx(c)) }

	// Filters and sortable columns as the table defines them (without a
	// request: feature-gated ones are checked again per call).
	filterProps := map[string]mcp.Schema{}
	var filterNames []string
	for _, f := range r.FiltersFor(nil) {
		s := mcp.String(f.Label)
		if len(f.Options) > 0 {
			var vals []string
			for _, o := range f.Options {
				vals = append(vals, fmt.Sprint(o.Value))
			}
			s["enum"] = vals
		}
		filterProps[f.Name] = s
		filterNames = append(filterNames, f.Name)
	}
	var sortable []string
	for _, c := range r.ColumnsFor(nil) {
		if c.Sortable {
			sortable = append(sortable, c.Name)
		}
	}
	listProps := map[string]mcp.Schema{
		"search": mcp.String("Text to search for, as in the list's search box"),
		"limit":  mcp.Integer("How many to return, 1 to 50 (default 20)"),
		"cursor": mcp.String("next_cursor from the previous page"),
	}
	if len(sortable) > 0 {
		listProps["sort"] = mcp.Enum("Column to sort by", sortable...)
		listProps["direction"] = mcp.Enum("Sort direction", "asc", "desc")
	}
	if len(filterProps) > 0 {
		obj := mcp.Object(filterProps)
		obj["description"] = "Filters by name, as on the list page"
		listProps["filters"] = obj
	}
	desc := r.mcp.description
	if desc == "" {
		desc = "List " + strings.ToLower(plural) + "."
	}
	sort.Strings(filterNames)

	list := mcp.Tool{
		Name:        name + "_list",
		Title:       "List " + plural,
		Description: desc + " Returns {items, next_cursor, total} with the columns you can see; pass next_cursor for the next page. Changes nothing.",
		Annotations: mcp.Annotations{ReadOnly: true, Idempotent: true},
		Input:       mcp.Object(listProps),
		Allow:       allow,
		Handle: func(ctx context.Context, c *mcp.Caller, a mcp.Args) (mcp.Result, error) {
			fctx := FromContext(ctx)
			limit, ok := a.Int64("limit")
			if !ok || limit <= 0 {
				limit = 20
			}
			if limit > 50 {
				limit = 50
			}
			page := 1
			if cur := a.String("cursor"); cur != "" {
				n, err := strconv.Atoi(cur)
				if err != nil || n < 1 {
					return mcp.Error("invalid cursor; use next_cursor from the previous result, or leave it out for the first page"), nil
				}
				page = n
			}
			filters := map[string]string{}
			if fm, ok := a["filters"].(map[string]any); ok {
				allowed := map[string]bool{}
				for _, f := range r.FiltersFor(fctx) {
					allowed[f.Name] = true
				}
				for k := range fm {
					if !allowed[k] {
						return mcp.Error(fmt.Sprintf("unknown filter %q", k), "filters: "+strings.Join(filterNames, ", ")), nil
					}
					filters[k] = mcp.Args(fm).String(k)
				}
			}
			dir := a.String("direction")
			if dir != "desc" {
				dir = "asc"
			}
			records, total, err := r.InvokeList(fctx, a.String("search"), a.String("sort"), dir, page, int(limit), filters)
			if err != nil {
				return mcp.Result{}, err
			}
			list, _ := records.([]T)
			cols := r.mcpColumns(fctx)
			items := make([]map[string]any, 0, len(list))
			for _, rec := range list {
				items = append(items, r.mcpRow(fctx, rec, cols))
			}
			next := ""
			if page*int(limit) < total {
				next = strconv.Itoa(page + 1)
			}
			return mcp.JSON(map[string]any{"items": items, "next_cursor": next, "total": total}), nil
		},
	}
	get := mcp.Tool{
		Name:        name + "_get",
		Title:       "Get " + single,
		Description: "Get one " + strings.ToLower(single) + " by id (from " + name + "_list or search). Changes nothing.",
		Annotations: mcp.Annotations{ReadOnly: true, Idempotent: true},
		Input:       mcp.Object(map[string]mcp.Schema{"id": mcp.String("The record's id")}, "id"),
		Allow:       allow,
		Handle: func(ctx context.Context, c *mcp.Caller, a mcp.Args) (mcp.Result, error) {
			fctx := FromContext(ctx)
			id := a.String("id")
			if id == "" {
				return mcp.Error("id is required"), nil
			}
			rec, err := r.InvokeFind(fctx, id)
			if err != nil {
				return mcp.Error(fmt.Sprintf("%s %s not found", strings.ToLower(single), id)), nil
			}
			t, ok := rec.(T)
			if !ok {
				return mcp.Error("record not readable"), nil
			}
			fields := r.mcpColumns(fctx)
			seen := map[string]bool{}
			for _, f := range fields {
				seen[f] = true
			}
			for _, f := range r.mcp.fields {
				if !seen[f] {
					fields = append(fields, f)
				}
			}
			return mcp.JSON(r.mcpRow(fctx, t, fields)), nil
		},
	}
	return []mcp.Tool{list, get}
}
