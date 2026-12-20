package tables

import (
	"context"
	"strings"
	"testing"
)

type grow struct{ ID, Name string }

func guideTable() *Table[grow] {
	return New[grow]().
		Columns(TextColumn[grow]("Name")).
		Filters(SelectFilter("status").Options(map[string]string{"open": "Open"})).
		HeaderActions(Action[grow]("create").Label("New"), Action[grow]("import").Label("Import")).
		Actions(Action[grow]("edit").Label("Edit"), DeleteAction[grow]()).
		SetData([]grow{{ID: "1", Name: "A"}, {ID: "2", Name: "B"}}, 2, 1, 10, "", "", "", nil)
}

// tagWith returns the first HTML tag of out that contains attr.
func tagWith(out, attr string) string {
	i := strings.Index(out, attr)
	if i < 0 {
		return ""
	}
	start := strings.LastIndex(out[:i], "<")
	end := strings.Index(out[i:], ">")
	return out[start : i+end+1]
}

func TestTableGuideMarks(t *testing.T) {
	out := guideTable().GuidePrefix("list.tickets").Render("/admin/tickets")
	for key, tag := range map[string]string{
		"list.tickets.search":        `<input type="text" name="search"`,
		"list.tickets.create":        "<a",
		"list.tickets.header.import": "<a",
		"list.tickets.filter.status": "<select",
		"list.tickets.row.edit":      "<a",
		"list.tickets.row.delete":    "<a",
	} {
		got := tagWith(out, `data-guide="`+key+`"`)
		if got == "" || !strings.HasPrefix(strings.Replace(got, ` data-guide="`+key+`"`, "", 1), tag) {
			t.Errorf("mark %s on %q, want a %s tag", key, got, tag)
		}
	}
	for _, key := range []string{"list.tickets.search", "list.tickets.row.edit", "list.tickets.row.delete"} {
		if n := strings.Count(out, `data-guide="`+key+`"`); n != 1 {
			t.Errorf("%s marked %d times, want once (first row only)", key, n)
		}
	}
}

func TestTableNoPrefixNoMarks(t *testing.T) {
	if out := guideTable().Render("/admin/tickets"); strings.Contains(out, "data-guide") {
		t.Error("table without a guide prefix has marks")
	}
}

func TestTableRowActionsThatChangeDataAreCommits(t *testing.T) {
	out := guideTable().GuidePrefix("list.tickets").Render("/admin/tickets")
	if tag := tagWith(out, `data-guide="list.tickets.row.delete"`); !strings.Contains(tag, "data-guide-commit") {
		t.Errorf("delete link %q lacks data-guide-commit", tag)
	}
	if tag := tagWith(out, `data-guide="list.tickets.row.edit"`); strings.Contains(tag, "data-guide-commit") {
		t.Errorf("edit link %q is a commit", tag)
	}
	confirm := New[grow]().Columns(TextColumn[grow]("Name")).
		Actions(Action[grow]("archive").Label("Archive").RequiresConfirmation()).
		SetData([]grow{{ID: "1"}}, 1, 1, 10, "", "", "", nil).GuidePrefix("list.tickets").Render("/admin/tickets")
	if tag := tagWith(confirm, `data-guide="list.tickets.row.archive"`); !strings.Contains(tag, "data-guide-commit") {
		t.Errorf("confirmed link action %q lacks data-guide-commit", tag)
	}
}

func TestTableFilterWithSeveralControlsUnmarked(t *testing.T) {
	out := New[grow]().Columns(TextColumn[grow]("Name")).GuidePrefix("list.tickets").
		SetData(nil, 0, 1, 10, "", "", "", nil)
	html := out.markFilter("tags", `<input type="checkbox" name="filter_tags" value="a"><input type="checkbox" name="filter_tags" value="b">`)
	if strings.Contains(html, "data-guide") {
		t.Errorf("multi-control filter marked: %s", html)
	}
}

func TestTableUnknownLinkActionsAreCommits(t *testing.T) {
	out := New[grow]().Columns(TextColumn[grow]("Name")).
		HeaderActions(Action[grow]("create"), Action[grow]("import"), Action[grow]("sync"),
			Action[grow]("recalc").Handle(func(context.Context, grow, map[string]any) error { return nil })).
		Actions(
			Action[grow]("view"), Action[grow]("edit"),
			Action[grow]("impersonate").URL(func(r grow) string { return "/admin/impersonate/" + r.ID }),
			Action[grow]("approve"),
			Action[grow]("close").Handle(func(context.Context, grow, map[string]any) error { return nil }),
		).
		SetData([]grow{{ID: "1"}}, 1, 1, 10, "", "", "", nil).GuidePrefix("list.users").Render("/admin/users")
	for key, commit := range map[string]bool{
		"list.users.create": false, "list.users.header.import": false, "list.users.header.sync": true,
		"list.users.header.recalc": false, // opens the confirm page
		"list.users.row.view":      false, "list.users.row.edit": false,
		"list.users.row.impersonate": true, "list.users.row.approve": true,
		"list.users.row.close": false, // opens the confirm page
	} {
		tag := tagWith(out, `data-guide="`+key+`"`)
		if tag == "" {
			t.Errorf("%s not marked", key)
			continue
		}
		if got := strings.Contains(tag, "data-guide-commit"); got != commit {
			t.Errorf("%s commit = %v, want %v (%s)", key, got, commit, tag)
		}
	}
}

// The built-in View action opens the record's page, basePath/<id>; there
// is no basePath/<id>/view route.
func TestViewActionLinksToTheRecord(t *testing.T) {
	html := ViewAction[grow]().Render(grow{ID: "7"}, "7", "/admin/users")
	if !strings.Contains(html, `href="/admin/users/7"`) {
		t.Errorf("View link = %s, want href=\"/admin/users/7\"", html)
	}
}
