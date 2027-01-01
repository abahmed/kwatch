package rootcause

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
)

// TestSchedulingWordsSayOnlyWhatTheBlockerRejects words a blocker given
// beside others for the nodes those leave: a node the pod does not
// tolerate may have room, so "no node has enough cpu" would be false.
func TestSchedulingWordsSayOnlyWhatTheBlockerRejects(t *testing.T) {
	cases := []struct {
		reason string
		others bool
		want   string
	}{
		{"Insufficient cpu", false, "no node has enough cpu"},
		{"Insufficient cpu", true, "no node it may run on has enough cpu"},
		{"had untolerated taint", false,
			"the scheduler rejects every node (had untolerated taint)"},
		{"had untolerated taint", true, "the scheduler rejects nodes " +
			"(had untolerated taint, among other reasons)"},
		{"didn't match Pod's node affinity", true, "the scheduler " +
			"rejects nodes (didn't match Pod's node affinity, among " +
			"other reasons)"},
		{"didn't match Pod's node affinity/selector", true,
			"no node matches its node affinity or node selector"},
	}
	for _, c := range cases {
		if got := SchedulingWords(c.reason, c.others); got != c.want {
			t.Errorf("SchedulingWords(%q, %v) = %q, want %q", c.reason,
				c.others, got, c.want)
		}
	}
}

func TestOtherSchedulingBlockersReadTheSchedulerMessage(t *testing.T) {
	pending := func(message string) []detection.Finding {
		return []detection.Finding{{Evidence: []detection.Evidence{
			{Label: "scheduler", Value: message}}}}
	}
	alone := pending("0/3 nodes are available: 3 Insufficient cpu. " +
		"preemption: 0/3 nodes are available: 3 No preemption victims " +
		"found for incoming pod.")
	beside := pending("0/2 nodes are available: 1 Insufficient cpu, " +
		"1 node(s) had untolerated taint {gpu: true}.")
	if OtherSchedulingBlockers(alone, "Insufficient cpu") {
		t.Error("a message with one blocker has no other")
	}
	if !OtherSchedulingBlockers(beside, "Insufficient cpu") {
		t.Error("the taint is another blocker")
	}
	if OtherSchedulingBlockers(nil, "Insufficient cpu") {
		t.Error("no message names no other blocker")
	}
}
