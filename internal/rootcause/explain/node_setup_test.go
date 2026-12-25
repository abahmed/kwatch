package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var nodeSetupRowCases = []rowCase{
	{row: RuleNodeNoPodAddress, want: "node//n1",
		build: func(f *fixture) inventory.EntityID {
			return sandboxFails(f, "failed to allocate for range 0: no IP "+
				"addresses available in range set: 10.244.1.1-10.244.1.254")
		}},
	{row: RuleNodeCannotStartPods, want: "node//n1",
		build: func(f *fixture) inventory.EntityID {
			setupFailsOn(f, "n1", "cart")
			return setupFailsOn(f, "n1", "media")
		}},
}

// setupFailsOn is a pod of its own workload that node cannot set up.
func setupFailsOn(f *fixture, node, name string) inventory.EntityID {
	pod := f.workload("shop", name, 1, f.nodes("zone-a", node)...)[0]
	f.fail(pod, detection.ModePending, failingH, 2, "failed to setup "+
		"network for sandbox \"3f9c\": connect: connection refused")
	return pod
}

func TestNodeCannotStartPodsIsNotEveryNode(t *testing.T) {
	f := newFixture(t)
	setupFailsOn(f, "n1", "cart")
	setupFailsOn(f, "n2", "orders")
	effect := setupFailsOn(f, "n1", "media")
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == RuleNodeCannotStartPods {
		t.Errorf("a fault of two nodes blames %s", c.Root)
	}
}

func TestNodeCannotStartPodsNeedsTwoWorkloads(t *testing.T) {
	f := newFixture(t)
	effect := setupFailsOn(f, "n1", "media")
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == RuleNodeCannotStartPods {
		t.Errorf("one workload blames %s", c.Root)
	}
}

// sandboxFails is a pod on n1 whose sandbox the kubelet cannot create.
func sandboxFails(f *fixture, message string) inventory.EntityID {
	pod := f.workload("shop", "media", 1, f.nodes("zone-a", "n1")...)[0]
	f.fail(pod, detection.ModeNetwork, failingH, 2, message)
	return pod
}

func TestNodeNoPodAddressNeedsThePluginToSayIt(t *testing.T) {
	f := newFixture(t)
	effect := sandboxFails(f, "failed to setup network for sandbox: "+
		"dial unix /run/plugin.sock: connect: no such file or directory")
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == RuleNodeNoPodAddress {
		t.Errorf("another sandbox error blames %s", c.Root)
	}
}

// The pods that already have an address keep running, so healthy pods on
// the node do not clear it.
func TestNodeNoPodAddressHoldsBesideHealthyPods(t *testing.T) {
	f := newFixture(t)
	effect := sandboxFails(f, "failed to allocate for range 0: no IP "+
		"addresses available in range set")
	f.workload("batch", "import", 8, f.nodes("zone-a", "n1")...)
	f.fail(inventory.CoreID(kube.KindDeployment, "shop", "media"),
		detection.ModeUnavailable, failingH, 1, "")
	c, ok := f.explain().CauseOf(effect)
	if !ok || c.Row != RuleNodeNoPodAddress || c.Level == LevelPossible {
		t.Errorf("cause = %s by %q (%s), want the node", c.Root, c.Row,
			c.Level)
	}
}
