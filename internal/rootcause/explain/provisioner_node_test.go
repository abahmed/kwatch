package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// controllerOnNode is a claim failing from minute 5 whose driver's two
// controller pods run on a node that stopped reporting at minute 1.
func controllerOnNode(f *fixture) (claim, node inventory.EntityID) {
	node = f.nodes("zone-a", "n1")[0]
	claim = provisionerClaim(f, "ebs.csi.example.com")
	f.findings[claim] = nil
	f.fail(claim, detection.ModeClaimFailed, degradedH, 5, "")
	pods := f.workload("kube-system", "ebs-csi-controller", 2, node)
	f.attrs(inventory.CoreID(kube.KindDeployment, "kube-system",
		"ebs-csi-controller"), map[string]inventory.Value{
		kube.AttrReadyReplicas: inventory.Number(0)})
	f.fail(node, detection.ModeNotReady, failingH, 1, "")
	for _, pod := range pods {
		f.fail(pod, detection.ModeNotReady, failingH, 2, "")
	}
	return claim, node
}

// A claim whose driver's controller runs only on a lost node has that
// node as its cause: the controller is down because of the node.
func TestClaimOfControllerOnLostNodeRootsAtTheNode(t *testing.T) {
	f := newFixture(t)
	claim, node := controllerOnNode(f)

	requireCause(t, f.explain(), claim, node.String())
}

// A controller with a pod on a healthy node is down for its own reason:
// the claim is not told as the lost node's.
func TestClaimOfControllerWithHealthyNodePodKeepsIt(t *testing.T) {
	f := newFixture(t)
	claim, _ := controllerOnNode(f)
	healthy := f.nodes("zone-a", "n2")[0]
	pods := rootcause.OwnedPods(f.model, inventory.CoreID(
		kube.KindDeployment, "kube-system", "ebs-csi-controller"))
	f.relate(pods[1], inventory.RunsOn, healthy)

	if c, ok := f.explain().CauseOf(claim); ok &&
		c.Root.Kind == kube.KindNode {
		t.Fatalf("blamed a node that hosts only one controller pod: %v",
			c.Root)
	}
}
