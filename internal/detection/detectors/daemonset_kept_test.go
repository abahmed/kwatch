package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// daemonPodOn lists a pod of the DaemonSet on a node with the taints.
func daemonPodOn(
	m *inventory.Model, ds inventory.EntityID, node, taints string,
) {
	nodeID := newID(kube.KindNode, "", node)
	put(m, nodeID, t0, map[string]inventory.Value{
		kube.AttrTaints: inventory.Text(taints),
	})
	pod := newID(kube.KindPod, ds.Namespace, ds.Name+"-"+node)
	put(m, pod, t0, map[string]inventory.Value{
		kube.AttrPhase: inventory.Text("Running"),
	})
	link(m, pod, inventory.OwnedBy, ds)
	link(m, pod, inventory.RunsOn, nodeID)
}

func misscheduledAfterGrace(
	m *inventory.Model, id inventory.EntityID,
) []detection.Finding {
	r := detection.NewRegistry(nil, NewWorkload(0))
	return r.Evaluate(m, t0.Add(DefaultUnavailable), id).Findings
}

// A NoSchedule taint keeps new pods off a node and evicts nothing: the
// DaemonSet controller counts the node as misscheduled yet leaves its
// pod there on purpose. A node being removed is the node's lifecycle.
// Neither is a pod the controller could not remove.
func TestDaemonSetPodKeptByANoScheduleTaintIsNotMisscheduled(
	t *testing.T,
) {
	for name, taints := range map[string]string{
		"untolerated taint": "dedicated=gpu:NoSchedule",
		"scale-down": "ToBeDeletedByClusterAutoscaler=" +
			"1700000000:NoSchedule",
		"out of service": "node.kubernetes.io/out-of-service=" +
			"nodeshutdown:NoExecute",
		"not ready": "node.kubernetes.io/not-ready:NoExecute," +
			"node.kubernetes.io/not-ready:NoSchedule",
	} {
		t.Run(name, func(t *testing.T) {
			m, id := misscheduledDaemonSet(1)
			daemonPodOn(m, id, "n1", "")
			daemonPodOn(m, id, "n2", taints)

			assert.Empty(t, misscheduledAfterGrace(m, id))
		})
	}
}

// Taints every DaemonSet pod tolerates do not explain the count, and
// the nodes they do not explain are still reported.
func TestDaemonSetMisscheduledCountsOnlyUnexplainedNodes(t *testing.T) {
	m, id := misscheduledDaemonSet(3)
	daemonPodOn(m, id, "n1", "node.kubernetes.io/unschedulable:NoSchedule")
	daemonPodOn(m, id, "n2", "dedicated=gpu:NoSchedule")
	daemonPodOn(m, id, "n3", "dedicated=gpu:PreferNoSchedule")

	got := misscheduledAfterGrace(m, id)

	require.Len(t, got, 1)
	assert.Equal(t, reasons.DaemonSetMisscheduled, got[0].Reason)
	assert.Equal(t, "2 nodes run its pod although it is not meant to "+
		"run there", got[0].Summary)
	assert.Contains(t, got[0].Evidence,
		detection.Evidence{Label: "misscheduled nodes", Value: "2"})
}
