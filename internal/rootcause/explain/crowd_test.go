package explain

import (
	"fmt"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

func crowdOf(leader inventory.EntityID, n int) crowd {
	c := crowd{}
	for i := range n {
		c[inventory.CoreID("Pod", "shop", fmt.Sprintf("web-%d", i))] = leader
	}
	return c
}

func TestFollowersTakeTheirLeadersExplanation(t *testing.T) {
	leader := inventory.CoreID("Pod", "shop", "web-a")
	other := inventory.CoreID("Pod", "shop", "api-a")
	f := crowdOf(leader, 3).followedBy(nil, nil)
	area := Area{Failures: []inventory.EntityID{other, leader},
		Causes: []Cause{{Row: "x", Covers: []inventory.EntityID{leader}},
			{Row: "y", Covers: []inventory.EntityID{other}}}}

	wide := f.widen(area)

	if len(wide.Failures) != 5 || len(wide.Causes[0].Covers) != 4 ||
		len(wide.Causes[1].Covers) != 1 {
		t.Errorf("widened to %d failures, covers %d and %d",
			len(wide.Failures), len(wide.Causes[0].Covers),
			len(wide.Causes[1].Covers))
	}
	if len(area.Failures) != 2 || len(area.Causes[0].Covers) != 1 {
		t.Error("the cached area was changed")
	}
}

// A follower already placed is told again only when it moved.
func TestOnlyMovedFollowersAreToldAgain(t *testing.T) {
	leader := inventory.CoreID("Pod", "shop", "web-a")
	c := crowdOf(leader, 3)
	late := inventory.CoreID("Pod", "shop", "web-1")
	area := Area{Failures: []inventory.EntityID{leader}}

	if _, ok := c.followedBy(c, nil).movedOf(area); ok {
		t.Error("nothing moved, yet an area was told again")
	}
	got, ok := c.followedBy(c, map[inventory.EntityID]bool{late: true}).
		movedOf(area)
	if !ok || len(got.Failures) != 1 || got.Failures[0] != late {
		t.Errorf("told again: %v (%v), want only %v", got.Failures, ok, late)
	}
}

// Replicas that fail with another error are never in one crowd.
func TestFindingKeyKeepsErrorsApart(t *testing.T) {
	with := func(text string) detection.Finding {
		return detection.Finding{Reason: "CrashLoopBackOff",
			Evidence: []detection.Evidence{{
				Label: detection.EvidenceError, Value: text}}}
	}
	first := findingKey(with("dial tcp 10.0.0.7:5432: connection refused"))
	if first != findingKey(with(
		"dial tcp 10.0.0.9:5432: connection refused")) {
		t.Error("the same error from two addresses was kept apart")
	}
	if first == findingKey(with("fatal: missing setting DB_HOST")) {
		t.Error("two different errors were taken as one")
	}
}
