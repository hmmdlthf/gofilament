package campaigns

import (
	"github.com/hmmdlthf/golaravel/pkg/campaigns"
	"github.com/hmmdlthf/golaravel/pkg/leads"
)

// Customer is who bought through the code of a campaign's link
// (campaigns.Campaign.Ref), without leaving their details first. ID is what
// leads.Lead.CustomerID has for them.
type Customer struct{ ID, Ref string }

// Tally counts what came of an owner's campaigns (Config.Results). Somebody
// counts once as a customer: by the lead that was won, or else by the code.
func Tally(all []*campaigns.Campaign, list []*leads.Lead, customers []Customer) map[string]Result {
	out := map[string]Result{}
	bought := map[string]bool{} // customers who count already
	for _, l := range list {
		if l.Campaign == "" {
			continue
		}
		r := out[l.Campaign]
		r.Leads++
		if l.Stage == leads.StageWon {
			r.Customers++
			bought[l.CustomerID] = true
		}
		out[l.Campaign] = r
	}
	byRef := map[string]string{}
	for _, c := range all {
		if c.Ref != "" {
			byRef[c.Ref] = c.ID
		}
	}
	for _, x := range customers {
		if id := byRef[x.Ref]; id != "" && !bought[x.ID] {
			bought[x.ID] = true
			r := out[id]
			r.Customers++
			out[id] = r
		}
	}
	return out
}
