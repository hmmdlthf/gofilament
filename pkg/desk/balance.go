package desk

import "slices"

// Candidate is an agent who might get a piece of work, with the number of
// open assignments they hold right now.
type Candidate struct {
	Agent *Agent
	Open  int
}

// Pick returns the agent to assign, or "" when none qualifies.
// language == "" means no language rule.
//
// A candidate qualifies when they are Available, under their Cap (0 = no
// cap) and, when language is set, speak it. Of those, the fewest Open wins;
// a tie goes to the earliest LastAssignedAt (never assigned first), then to
// the earlier candidate in cands.
func Pick(cands []Candidate, language string) string {
	var best *Candidate
	for i := range cands {
		c := &cands[i]
		if !qualifies(c, language) {
			continue
		}
		if best == nil || c.Open < best.Open ||
			(c.Open == best.Open && c.Agent.LastAssignedAt.Before(best.Agent.LastAssignedAt)) {
			best = c
		}
	}
	if best == nil {
		return ""
	}
	return best.Agent.UserID
}

func qualifies(c *Candidate, language string) bool {
	a := c.Agent
	switch {
	case a == nil, !a.Available, a.Cap != 0 && c.Open >= a.Cap:
		return false
	case language != "" && !slices.Contains(a.Languages, language):
		return false
	}
	return true
}
