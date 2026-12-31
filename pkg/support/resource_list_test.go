package support_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/support"
)

// The list is sorted by what a column shows and comes in pages, so its rows
// can be grouped.
func TestSupportResource_SortsAndPages(t *testing.T) {
	var tickets []*support.Ticket
	for i, tk := range []support.Ticket{
		{Category: support.CategorySupport, Status: support.StatusOpen, UserName: "bo"},
		{Category: support.CategoryBug, Status: support.StatusEscalated, UserName: "Ana"},
		{Category: support.CategoryGeneral, Status: support.StatusClosed, UserName: "Cy"},
		{Category: support.CategoryBilling, Status: support.StatusOpen, UserName: "Ana"},
	} {
		tk.ID, tk.Subject, tk.CreatedAt = fmt.Sprint("T-", i), "Help", time.Now().Add(-time.Duration(i)*time.Hour)
		tickets = append(tickets, &tk)
	}
	a := newReplyApp(t, "/admin", tickets...)
	row := regexp.MustCompile(`<tr data-id="([^"]+)"`)
	list := func(query string) string {
		var out []string
		for _, m := range row.FindAllStringSubmatch(a.do("GET", "/admin/support-tickets?"+query, nil).Body.String(), -1) {
			out = append(out, m[1])
		}
		return strings.Join(out, " ")
	}
	all := list("")
	for query, want := range map[string]string{
		"sort=category&perPage=2":        "T-3 T-1",
		"sort=status&perPage=1":          "T-2",
		"sort=status&perPage=1&page=2":   "T-1",
		"sort=id&direction=desc":         "T-3 T-2 T-1 T-0",
		"sort=id&perPage=3&page=2":       "T-3",
		"sort=id&perPage=3&page=9":       "",
		"sort=nothing":                   all,
		"sort=status&search=nobody-here": "",
	} {
		if got := list(query); got != want {
			t.Errorf("%s: %q, want %q", query, got, want)
		}
	}
}
