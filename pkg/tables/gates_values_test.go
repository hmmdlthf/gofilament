package tables

import (
	"context"
	"testing"
)

type gatedRow struct {
	Photo string
}

// Image links and ValueUsing values of a feature-gated-off column are left
// out even when nothing else has applied the table's gates yet.
func TestGatedOffColumnsGiveNoValues(t *testing.T) {
	off := func(context.Context) bool { return false }
	tbl := New[*gatedRow]().WithContext(context.Background()).Columns(
		ImageColumn[*gatedRow]("photo").RequiresFeature(off),
		TextColumn[*gatedRow]("margin").
			ValueUsing(func(context.Context, *gatedRow) any { return "secret" }).
			RequiresFeature(off),
	)
	rec := &gatedRow{Photo: "https://example.com/p.png"}
	if urls := tbl.ImageURLs(rec); urls != nil {
		t.Errorf("ImageURLs = %v, want none", urls)
	}
	if tbl.HasContextColumns() {
		t.Error("HasContextColumns counts a gated-off column")
	}
	if v := tbl.ContextColumnValues(context.Background(), rec); v != nil {
		t.Errorf("ContextColumnValues = %v, want none", v)
	}
}
