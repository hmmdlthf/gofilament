package tables

import (
	"context"
	"regexp"
	"slices"
	"testing"
	"time"
)

type groupedBranch struct{ Name string }

type groupedRow struct {
	ID      int
	Status  string
	City    *string
	Active  bool
	Branch  *groupedBranch
	Manager string
	Bought  *time.Time
}

// The rows are grouped by what the column shows, not only by a field of the
// record with the column's name.
func TestGroupsByWhatTheColumnShows(t *testing.T) {
	jeddah, again, empty := "Jeddah", "Jeddah", ""
	day := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	rows := []*groupedRow{
		{1, "in_stock", &jeddah, true, &groupedBranch{"North"}, "a", &day},
		{2, "in_stock", &again, true, &groupedBranch{"North"}, "a", &day},
		{3, "gone", nil, false, nil, "", nil},
		{4, "gone", &empty, false, nil, "", nil},
	}
	branch := func(r *groupedRow) any {
		if r.Branch == nil {
			return ""
		}
		return r.Branch.Name
	}
	heading := regexp.MustCompile(`class="filament-group-cell"><span>[^<]*</span>: <span([^>]*)>([^<]*)</span> <span[^>]*>\((\d+)\)`)
	for column, want := range map[string][]string{
		"status":      {"In stock 2", "Gone 2"},
		"city":        {"Jeddah 2", "(none) 2"},
		"active":      {"Yes 2", "No 2"},
		"branch_name": {"North 2", "(none) 2"},
		"bought":      {"2026-12-29 2", "(none) 2"},
		"manager":     {"Mr a 2", "(none) 2"},
	} {
		tbl := New[*groupedRow]().Columns(
			BadgeColumn[*groupedRow]("status").Labels(map[string]string{"in_stock": "In stock", "gone": "Gone"}),
			TextColumn[*groupedRow]("city"),
			TextColumn[*groupedRow]("bought").DateTime("2006-01-02"),
			IconColumn[*groupedRow]("active").Boolean(),
			TextColumn[*groupedRow]("branch_name").Value(branch),
			TextColumn[*groupedRow]("manager").ValueUsing(func(_ context.Context, r *groupedRow) any {
				if r.Manager == "" {
					return ""
				}
				return "Mr " + r.Manager
			}),
		).Groups(column).WithContext(context.Background())
		tbl.SetData(rows, len(rows), 1, 10, "", "", "", nil)
		tbl.SetGroup(column)
		var got []string
		for _, m := range heading.FindAllStringSubmatch(tbl.Render("/x"), -1) {
			got = append(got, m[2]+" "+m[3])
			ours := column == "status" || column == "active" || column == "bought" || m[2] == "(none)"
			if ours != (m[1] == "") {
				t.Errorf("%s: %q is marked %q", column, m[2], m[1])
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("by %s: %q, want %q", column, got, want)
		}
	}
}
