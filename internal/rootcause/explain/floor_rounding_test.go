package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A score that is the floor up to rounding stays viable, as the words
// of a message read it (rootcause.AtLeast).
func TestSplitViableKeepsAScoreAtTheFloorUpToRounding(t *testing.T) {
	c := &candidate{id: inventory.EntityID{Kind: "deployment", Name: "a"}}
	near := scored{c: c, confidence: ConfidenceFloor - 1e-12}
	below := scored{c: c, confidence: ConfidenceFloor - 0.001}

	viable, _ := splitViable([]scored{near},
		map[inventory.EntityID]rejectNote{})
	if len(viable) != 1 {
		t.Error("a floor-sized score was rejected")
	}
	viable, rejected := splitViable([]scored{below},
		map[inventory.EntityID]rejectNote{})
	if len(viable) != 0 || len(rejected) != 1 {
		t.Error("a score below the floor was kept")
	}
}

func TestChainTrustsAScoreAtTheFloorUpToRounding(t *testing.T) {
	cx := &chainCtx{}
	if !cx.trusted(scored{confidence: ConfidenceFloor - 1e-12}, 0) {
		t.Error("a floor-sized score lost its chain")
	}
	if cx.trusted(scored{confidence: ConfidenceFloor - 0.001}, 0) {
		t.Error("a score below the floor kept its chain")
	}
}
