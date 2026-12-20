package scenarios

import (
	"slices"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

func TestRuleMetadataReadsRowsAndScenarios(t *testing.T) {
	rows := []explain.Row{{Name: "r",
		Cause: explain.Side{Kind: "Node",
			Modes: []detection.Mode{detection.ModeUnavailable}}}}
	firings := []firing{
		{name: "win", passed: true,
			marks: map[string]uint8{"rule/r": markWin}},
		{name: "neg", passed: true,
			marks: map[string]uint8{"rule/r": markLoss | markWeak}},
		{name: "unpinned", passed: true,
			marks: map[string]uint8{"rule/q": markWin | markWeak}},
		{name: "failing", passed: false,
			marks: map[string]uint8{"rule/q": markWin | markWeak}},
	}
	pinned := map[string]bool{"win": true, "neg": true, "failing": true}
	got := metadataOf([]string{"r", "q"}, rows, firings, pinned, nil)
	if p := got[0].problems(); len(p) != 0 {
		t.Errorf("r should meet the bar, got %v", p)
	}
	want := []string{"no-kind rule/q", "no-evidence rule/q",
		"no-pin rule/q", "no-lookalike rule/q"}
	if p := got[1].problems(); !slices.Equal(p, want) {
		t.Errorf("q problems = %v, want %v", p, want)
	}
}
