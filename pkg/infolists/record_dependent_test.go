package infolists

import (
	"strings"
	"testing"
)

func TestMoneyInAndHiddenWhen(t *testing.T) {
	record := map[string]any{"price": 25000.0, "cur": "LKR", "lines": 0}
	price := TextEntry("price").Label("Price").MoneyIn(func(r any) string { s, _ := r.(map[string]any)["cur"].(string); return s })
	if m, _ := price.APIData(APIContext{}, record); m["value"] != "LKR 25,000.00" {
		t.Fatalf("money: %v", m["value"])
	}
	if m, _ := price.APIData(APIContext{}, map[string]any{"price": 25000.0}); m["value"] != "25000" {
		t.Fatalf("without a currency: %v", m["value"])
	}
	lines := Section("Lines").HiddenWhen(func(r any) bool { return r.(map[string]any)["lines"] == 0 }).Schema(price)
	if _, shown := lines.APIData(APIContext{}, record); shown || lines.Render(record) != "" {
		t.Fatal("an empty section shows")
	}
	if _, shown := lines.APIData(APIContext{}, map[string]any{"lines": 2}); !shown || !strings.Contains(lines.Render(map[string]any{"lines": 2}), "Lines") {
		t.Fatal("a section with lines is hidden")
	}
}
