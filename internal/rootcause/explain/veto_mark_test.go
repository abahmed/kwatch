package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A candidate a check ruled out is marked so: the evidence speaks
// against it. One only below the floor is not: it may lack evidence.
func TestSplitViableMarksARuledOutCandidate(t *testing.T) {
	vetoed := &candidate{id: inventory.EntityID{Kind: "configmap",
		Name: "a"}}
	weak := &candidate{id: inventory.EntityID{Kind: "secret", Name: "b"}}

	_, rejected := splitViable([]scored{
		{c: vetoed, confidence: 0.9, veto: "its change was undone"},
		{c: weak, confidence: ConfidenceFloor - 0.1},
	}, map[inventory.EntityID]rejectNote{})

	if !rejected[vetoed.id].vetoed {
		t.Error("the ruled out candidate is not marked")
	}
	if rejected[weak.id].vetoed {
		t.Error("a candidate below the floor is marked as ruled out")
	}
}
