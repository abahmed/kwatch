package explain

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const unreachableVerdict = "0/3 nodes are available: 1 node(s) had " +
	"untolerated taint {node.kubernetes.io/unreachable: }, 2 node(s) " +
	"didn't match Pod's node affinity/selector."

// downWithRoom is a node that stopped answering, with room for a pod,
// apart from the attributes in but.
func downWithRoom(
	f *fixture, node inventory.EntityID, but map[string]inventory.Value,
) {
	attrs := map[string]inventory.Value{
		kube.AttrReady:             inventory.Bool(false),
		kube.AttrCPUAllocatable:    inventory.Number(2),
		kube.AttrMemoryAllocatable: inventory.Number(8 << 30),
		kube.AttrTaints: inventory.Text(
			"node.kubernetes.io/unreachable:NoSchedule")}
	maps.Copy(attrs, but)
	f.attrs(node, attrs)
	f.fail(node, detection.ModeNotReady, failingH, 0,
		"Kubelet stopped posting node status.")
}

// A down node is named for a waiting pod only when the pod would fit it
// once the node is back.
func TestDownNodeNamedOnlyWhenPodWouldFit(t *testing.T) {
	for name, tc := range map[string]struct {
		but   map[string]inventory.Value
		named bool
	}{
		"fits": {nil, true},
		"too small": {map[string]inventory.Value{
			kube.AttrCPUAllocatable: inventory.Number(0.1)}, false},
		"kept off by a taint of its own": {map[string]inventory.Value{
			kube.AttrTaints: inventory.Text("gpu=true:NoSchedule")}, false},
		"cordoned too": {map[string]inventory.Value{
			kube.AttrUnschedulable: inventory.Bool(true)}, false},
	} {
		f := newFixture(t)
		node := f.nodes("zone-a", "n3")[0]
		downWithRoom(f, node, tc.but)
		pod := f.workload("shop", "service-a", 1)[0]
		f.attrs(containerOf(pod), map[string]inventory.Value{
			kube.AttrCPUReq: inventory.Number(0.5)})
		pendingWith(f, pod, unreachableVerdict)

		c, ok := f.explain().CauseOf(pod)
		assert.Equal(t, tc.named, ok && c.Root == node, name)
	}
}
