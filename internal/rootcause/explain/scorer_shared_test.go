package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
)

func TestScoreSharedRewardsSeveralWorkloads(t *testing.T) {
	for _, tc := range []struct {
		name      string
		workloads []string
		want      float64
	}{
		{"three workloads meet on the node",
			[]string{"api", "service-a", "cart"}, SharedWeight},
		{"one workload on a shared node", []string{"api"},
			-SharedPenalty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			node, pods := nodeWithPods(f, 1, tc.workloads...)
			f.fail(node, "NotReady", failingH, 1, "")
			for _, pod := range pods {
				f.fail(pod, "NotReady", failingH, 2, "")
			}
			requireWeight(t, scoreOf(t, f, node, scoreShared), tc.want)
		})
	}
}

// A container the node's kernel killed for the node's memory, below its
// own limit, names the node: one workload is enough. An eviction does
// not, nor a kill whose use before it is unknown.
func TestScoreSharedSparesANodeItsKernelKilledFor(t *testing.T) {
	for _, tc := range []struct {
		name     string
		effect   detection.Mode
		evidence []detection.Evidence
		want     float64
	}{
		{"killed by the node below its limit",
			detection.ModeOOMKilledNode, usedBelowLimit, 0},
		{"killed by the node without a limit",
			detection.ModeOOMKilledNode, nil, 0},
		{"killed by the node, use unknown", detection.ModeOOMKilledNode,
			usedBelowLimit[1:], -SharedPenalty},
		{"evicted", detection.ModeEvicted, nil, -SharedPenalty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			node, pods := nodeWithPods(f, 1, "api")
			f.fail(node, detection.ModeMemoryOvercommitted, failingH, 1, "")
			f.fail(pods[0], tc.effect, failingH, 2, "")
			found := f.findings[pods[0]]
			found[0].Evidence = append(found[0].Evidence, tc.evidence...)
			requireWeight(t, scoreOf(t, f, node, scoreShared), tc.want)
		})
	}
}

var usedBelowLimit = []detection.Evidence{
	{Label: detection.EvidenceMemoryUsed, Value: "180Mi"},
	{Label: detection.EvidenceMemoryLimit, Value: "512Mi"},
}
