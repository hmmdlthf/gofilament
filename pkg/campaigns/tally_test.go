package campaigns_test

import (
	"testing"

	links "github.com/hmmdlthf/golaravel/pkg/campaigns"
	"github.com/hmmdlthf/golaravel/pkg/leads"

	"github.com/golaravel/gofilament/pkg/campaigns"
)

func TestTally(t *testing.T) {
	got := campaigns.Tally(
		[]*links.Campaign{{ID: "a", Ref: "code-a"}, {ID: "b"}},
		[]*leads.Lead{
			{Campaign: "a", Stage: leads.StageWon, CustomerID: "7"},
			{Campaign: "a", Stage: leads.StageNew},
			{Campaign: links.PageID, Stage: leads.StageLost},
			{Stage: leads.StageWon, CustomerID: "9"},
		},
		[]campaigns.Customer{{ID: "7", Ref: "code-a"}, {ID: "8", Ref: "code-a"}, {ID: "8", Ref: "code-a"}, {ID: "9", Ref: "other"}, {ID: "10"}})
	want := map[string]campaigns.Result{"a": {Leads: 2, Customers: 2}, links.PageID: {Leads: 1}}
	if len(got) != len(want) || got["a"] != want["a"] || got[links.PageID] != want[links.PageID] {
		t.Errorf("got %v, want %v", got, want)
	}
}
