package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// markedPod lists a running pod whose Ready condition has the status
// and whose ContainersReady condition has containers.
func markedPod(
	m *inventory.Model, name, ready, containers string,
) inventory.EntityID {
	id := newID(kube.KindPod, "ns", name)
	attrs := conditionAttrs(map[string]inventory.Value{
		kube.AttrPhase: inventory.Text("Running"),
	}, "Ready", ready, "", t0)
	put(m, id, t0, conditionAttrs(attrs, "ContainersReady", containers,
		"", t0))
	return id
}

// When kubelets stop reporting, the node lifecycle controller marks
// every pod on their nodes not Ready (MarkPodsNotReady) and leaves
// ContainersReady as the kubelet last said. Such a pod was not seen to
// fail: the hold of a pool gone silent goes on.
func TestSilentPoolHoldsWhenPodsAreOnlyMarkedNotReady(t *testing.T) {
	m := newTestModel()
	node := silentPool(m)
	markedPod(m, "service-a-1", "False", "True")
	markedPod(m, "service-b-1", "False", "True")

	assert.False(t, heartbeatAt(m, node), "the whole pool is held")
}

// A pod whose containers are not ready either was felt: the hold ends.
func TestSilentPoolWithUnreadyContainersIsReported(t *testing.T) {
	m := newTestModel()
	node := silentPool(m)
	markedPod(m, "service-a-1", "False", "True")
	markedPod(m, "service-b-1", "False", "False")

	assert.True(t, heartbeatAt(m, node))
}
