package desk_test

import (
	"testing"
	"time"

	"github.com/golaravel/gofilament/pkg/desk"
)

func cand(id string, open int, avail bool, cap int, last time.Time, langs ...string) desk.Candidate {
	return desk.Candidate{
		Agent: &desk.Agent{UserID: id, Available: avail, Cap: cap, LastAssignedAt: last, Languages: langs},
		Open:  open,
	}
}

func TestPickLeastLoaded(t *testing.T) {
	cands := []desk.Candidate{
		cand("u1", 3, true, 0, t0),
		cand("u2", 1, true, 0, t0.Add(time.Hour)),
		cand("u3", 2, true, 0, time.Time{}),
	}
	if got := desk.Pick(cands, ""); got != "u2" {
		t.Fatalf("Pick = %q, want u2 (fewest open)", got)
	}
	if got := desk.Pick(nil, ""); got != "" {
		t.Fatalf("Pick(nil) = %q, want none", got)
	}
}

func TestPickTieLongestWaiting(t *testing.T) {
	cands := []desk.Candidate{
		cand("u1", 1, true, 0, t0.Add(2*time.Minute)),
		cand("u2", 1, true, 0, t0),
		cand("u3", 1, true, 0, t0.Add(time.Minute)),
	}
	if got := desk.Pick(cands, ""); got != "u2" {
		t.Fatalf("Pick = %q, want u2 (earliest last assignment)", got)
	}
	// Never assigned (zero time) waits longest of all.
	cands = append(cands, cand("u4", 1, true, 0, time.Time{}))
	if got := desk.Pick(cands, ""); got != "u4" {
		t.Fatalf("Pick = %q, want u4 (never assigned)", got)
	}
}

func TestPickSkipsAwayAndCapped(t *testing.T) {
	cands := []desk.Candidate{
		cand("away", 0, false, 0, time.Time{}),
		cand("full", 2, true, 2, time.Time{}),
		cand("over", 3, true, 2, time.Time{}),
		cand("room", 4, true, 5, t0),
	}
	if got := desk.Pick(cands, ""); got != "room" {
		t.Fatalf("Pick = %q, want room (only one available and under cap)", got)
	}
	if got := desk.Pick(cands[:3], ""); got != "" {
		t.Fatalf("Pick = %q, want none", got)
	}
}

func TestPickLanguage(t *testing.T) {
	cands := []desk.Candidate{
		cand("en", 0, true, 0, time.Time{}, "en"),
		cand("none", 0, true, 0, time.Time{}),
		cand("ta", 5, true, 0, t0, "si", "ta"),
	}
	if got := desk.Pick(cands, "ta"); got != "ta" {
		t.Fatalf("Pick(ta) = %q, want ta (only speaker, even though busiest)", got)
	}
	if got := desk.Pick(cands, "ar"); got != "" {
		t.Fatalf("Pick(ar) = %q, want none", got)
	}
	if got := desk.Pick(cands, ""); got != "en" {
		t.Fatalf("Pick(no language) = %q, want en (first of the least loaded)", got)
	}
}
