package tables

import (
	"strings"
	"testing"
)

func TestBadgeCellShowsLabel(t *testing.T) {
	c := BadgeColumn[map[string]any]("status").Colors(map[string]string{"pending_onboarding": "warning"}).
		Labels(map[string]string{"pending_onboarding": "Onboarding"})
	out := c.RenderCell(nil, "pending_onboarding")
	if !strings.Contains(out, ">Onboarding<") || !strings.Contains(out, "badge-warning") {
		t.Fatalf("badge %s", out)
	}
	if out := c.RenderCell(nil, "other"); !strings.Contains(out, ">other<") {
		t.Fatalf("unlabelled value %s", out)
	}
}
