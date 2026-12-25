package tables

import "testing"

type pictured struct {
	ID    int64
	Photo *string
}

// An optional photo shows its address, and nothing while it is empty.
func TestImageURLOfOptionalValue(t *testing.T) {
	tbl := New[pictured]().Columns(ImageColumn[pictured]("photo"))
	photo := "https://example.test/a.jpg"
	if got := tbl.ImageURLs(pictured{Photo: &photo})["photo"]; got != photo {
		t.Errorf("photo: %q", got)
	}
	if got, ok := tbl.ImageURLs(pictured{})["photo"]; ok {
		t.Errorf("no photo: %q", got)
	}
}
