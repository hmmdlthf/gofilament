package filament

import "testing"

func TestContentGrid(t *testing.T) {
	type row struct{ ID int }
	r := NewResource[*row]("things")
	if contentGridOf(r) != 0 {
		t.Fatal("a resource lists as a table by default")
	}
	r.ContentGrid()
	if contentGridOf(r) != 260 {
		t.Fatalf("default card width: %d", contentGridOf(r))
	}
	r.ContentGrid(320)
	if r.GetContentGrid() != 320 {
		t.Fatalf("card width: %d", r.GetContentGrid())
	}
}
