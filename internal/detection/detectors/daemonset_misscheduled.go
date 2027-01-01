package detectors

import (
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// daemonSetMisscheduled reports a DaemonSet whose status says some nodes
// run its pod although it is not meant to run there, once that has held
// for the workload grace. The DaemonSet controller removes such pods at
// once, unless a NoSchedule taint is why the pod is not meant to run: it
// keeps new pods off and evicts nothing, so the controller leaves the
// pod and still counts the node (keptOnPurpose). The nodes it does not
// explain are ones the controller could not clear. It is a digest line:
// nothing fails because of it.
func daemonSetMisscheduled(
	ctx detection.Context, e inventory.Entity, grace time.Duration,
) (detection.Finding, bool) {
	count, ok := number(e, kube.AttrMisscheduled)
	if e.ID.Kind != kube.KindDaemonSet || !ok || count <= 0 {
		return detection.Finding{}, false
	}
	if count -= float64(keptOnPurpose(ctx, e.ID)); count <= 0 {
		return detection.Finding{}, false
	}
	since := ctx.Onset("misscheduled", valueSince(e, kube.AttrMisscheduled))
	if !sustained(ctx, "misscheduled", since, grace) {
		return detection.Finding{}, false
	}
	nodes := strconv.Itoa(int(count))
	return detection.Finding{
		Reason: reasons.DaemonSetMisscheduled, Severity: detection.Info,
		Since:   since,
		Summary: misscheduledSummary(count, nodes),
		Evidence: []detection.Evidence{
			{Label: "misscheduled nodes", Value: nodes}},
	}, true
}

// keptOnPurpose counts the nodes that run a pod of the DaemonSet while
// a taint keeps new pods off them: one that announces the node's
// removal, or a NoSchedule taint DaemonSet pods are not all given a
// toleration for. A pod may tolerate such a taint itself (a placed
// pod's tolerations are not kept), so the count errs high and the
// finding says less, never more.
func keptOnPurpose(ctx detection.Context, ds inventory.EntityID) int {
	if ctx.Model == nil {
		return 0
	}
	kept := map[inventory.EntityID]bool{}
	for _, pod := range ctx.Model.Related(ds, inventory.OwnedBy,
		inventory.Incoming) {
		if pod.Kind != kube.KindPod {
			continue
		}
		for _, node := range ctx.Model.Related(pod, inventory.RunsOn,
			inventory.Outgoing) {
			if keepsDaemonPod(textOf(ctx.Model, node, kube.AttrTaints)) {
				kept[node] = true
			}
		}
	}
	return len(kept)
}

// daemonTolerated are the NoSchedule taints the DaemonSet controller
// tolerates on every pod it makes. It tolerates the network-unavailable
// taint on host-network pods only, so that one is not listed.
var daemonTolerated = map[string]bool{
	"node.kubernetes.io/unschedulable":   true,
	"node.kubernetes.io/disk-pressure":   true,
	"node.kubernetes.io/memory-pressure": true,
	"node.kubernetes.io/pid-pressure":    true,
}

// keepsDaemonPod reports node taints under which the DaemonSet
// controller counts its pod as misscheduled yet does not remove it.
func keepsDaemonPod(taints string) bool {
	if removalTaint(taints) != "" {
		return true
	}
	for _, taint := range kube.ParseTaints(taints) {
		if taint.Effect == "NoSchedule" && !daemonTolerated[taint.Key] {
			return true
		}
	}
	return false
}

// misscheduledSummary names the nodes in the grammar of their count.
func misscheduledSummary(count float64, nodes string) string {
	subject := nodes + " nodes run"
	if count == 1 {
		subject = nodes + " node runs"
	}
	return subject + " its pod although it is not meant to run there"
}
