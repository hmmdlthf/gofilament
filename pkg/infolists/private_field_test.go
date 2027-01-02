package infolists

import "testing"

// A record often keeps the raw value in a private field next to the public one.
func TestPrivateFieldDoesNotHideThePublicOne(t *testing.T) {
	type row struct {
		Status string
		status int
	}
	m, _ := BadgeEntry("status").APIData(APIContext{}, &row{Status: "Active", status: 2})
	if m["value"] != "Active" {
		t.Fatalf("value = %q, want Active", m["value"])
	}
}
