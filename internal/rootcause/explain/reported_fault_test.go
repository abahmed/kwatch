package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var reportedFaultRowCases = []rowCase{
	{row: RuleVolumeReportedFaulty, want: "persistentvolumeclaim/shop/data",
		build: func(f *fixture) inventory.EntityID {
			return claimWarns(f, "Volume pv-1 is not accessible",
				"PANIC: Input/output error")
		}},
	{row: RuleNodeNetworkFault, want: "node//n2",
		build: func(f *fixture) inventory.EntityID {
			return nodeWarns(f, "nf_conntrack: table full",
				"dial tcp 10.96.14.7:5432: i/o timeout")
		}},
}

// claimCase is the cause of a crashing pod with an error, when its claim
// has a warning.
func claimCase(
	t *testing.T, warning, podError string,
) (Cause, bool) {
	f := newFixture(t)
	effect := claimWarns(f, warning, podError)
	return f.explain().CauseOf(effect)
}

func claimWarns(f *fixture, warning, podError string) inventory.EntityID {
	node := f.nodes("zone-a", "n1")[0]
	pod := f.workload("shop", "db", 1, node)[0]
	claim := inventory.CoreID(kube.KindPVC, "shop", "data")
	f.add(claim)
	f.relate(pod, inventory.Mounts, claim)
	f.fail(claim, detection.ModeUnusualEvent, degradedH, 1, warning)
	f.fail(containerOf(pod), detection.ModeCrashLoop, failingH, 2, podError)
	return containerOf(pod)
}

func TestVolumeReportedFaultyNeedsTheSameFaultOnBothSides(t *testing.T) {
	const inaccessible = "Volume pv-1 is not accessible: Inaccessible"
	c, ok := claimCase(t, inaccessible, "PANIC: Input/output error")
	if !ok || c.Row != RuleVolumeReportedFaulty {
		t.Errorf("cause = %s by %s, want the claim", c.Root, c.Row)
	}
	for _, other := range [][2]string{
		{inaccessible, "panic: nil pointer dereference"},
		{"Resizing is slow", "PANIC: Input/output error"},
	} {
		if c, ok := claimCase(t, other[0], other[1]); ok &&
			c.Root.Kind == kube.KindPVC {
			t.Errorf("%q and %q blame %s", other[0], other[1], c.Root)
		}
	}
}

// networkCase is three workloads with one pod on n2 and one on n1; the
// pods on n2 fail with podError while n2 reports warning.
func networkCase(
	t *testing.T, warning, podError string,
) (Cause, bool) {
	f := newFixture(t)
	effect := nodeWarns(f, warning, podError)
	return f.explain().CauseOf(effect)
}

func nodeWarns(f *fixture, warning, podError string) inventory.EntityID {
	nodes := f.nodes("zone-a", "n1", "n2")
	f.fail(nodes[1], detection.ModeUnusualEvent, degradedH, 1, warning)
	var last inventory.EntityID
	for _, name := range []string{"cart", "orders", "search"} {
		pods := f.workload("shop", name, 2, nodes...)
		last = containerOf(pods[1])
		f.fail(last, detection.ModeCrashLoop, failingH, 2, podError)
	}
	return last
}

func TestNodeNetworkFaultNeedsTheSameFaultOnBothSides(t *testing.T) {
	const full = "nf_conntrack: table full, dropping packet"
	c, ok := networkCase(t, full, "dial tcp 10.96.14.7:5432: i/o timeout")
	if !ok || c.Row != RuleNodeNetworkFault {
		t.Errorf("cause = %s by %s, want the node", c.Root, c.Row)
	}
	c, ok = networkCase(t, full, "panic: nil pointer dereference")
	if ok && c.Row == RuleNodeNetworkFault {
		t.Error("a program's own bug is blamed on the node's network")
	}
	c, ok = networkCase(t, "image cache is stale", "i/o timeout")
	if ok && c.Row == RuleNodeNetworkFault {
		t.Error("an unrelated node warning reads as a network fault")
	}
}
