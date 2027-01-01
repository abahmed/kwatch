package detectors

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// removalTaints are the taints Kubernetes and its autoscalers put on a
// node they are taking away, each with how a message names the reason.
// The unschedulable taint is not listed: every cordon adds it, so it
// says nothing beyond spec.unschedulable.
//
// The AWS Node Termination Handler taints exist only when it runs with
// taintNode enabled, which is off by default; without it the node is
// only cordoned. They are listed because they are free when present.
// A taint's value may be an event id, hence the "key=" match below.
var removalTaints = []struct{ key, reason string }{
	{"node.kubernetes.io/out-of-service", "marked out of service"},
	{"node.cloudprovider.kubernetes.io/shutdown", "shut down"},
	{"ToBeDeletedByClusterAutoscaler", "Cluster Autoscaler scale-down"},
	{"DeletionCandidateOfClusterAutoscaler",
		"Cluster Autoscaler scale-down"},
	{"karpenter.sh/disrupted", "Karpenter disruption"},
	{"karpenter.sh/disruption", "Karpenter disruption"},
	{"karpenter.sh/rebooting", "Karpenter reboot"},
	{"aws-node-termination-handler/spot-itn", "spot interruption"},
	{"aws-node-termination-handler/scheduled-maintenance",
		"AWS scheduled maintenance"},
	{"aws-node-termination-handler/asg-lifecycle-termination",
		"Auto Scaling scale-in"},
}

// drainTaints are the removal taints of a node whose pods are being
// evicted now. Karpenter drains a node it disrupts without cordoning
// it, so its taint is the only sign of the drain. The Cluster
// Autoscaler's DeletionCandidate taint only marks a node it may remove
// later, and the out-of-service and shutdown taints are not drains.
var drainTaints = []string{
	"ToBeDeletedByClusterAutoscaler", "karpenter.sh/disrupted",
	"karpenter.sh/disruption",
	"aws-node-termination-handler/spot-itn",
	"aws-node-termination-handler/scheduled-maintenance",
	"aws-node-termination-handler/asg-lifecycle-termination",
}

// drainTaintKey is the key of the taint that says the node's pods are
// being evicted, or "".
func drainTaintKey(taints string) string {
	for _, key := range drainTaints {
		if hasTaintKey(taints, key) {
			return key
		}
	}
	return ""
}

// removalTaint names the removal a node's taints announce, or "".
func removalTaint(taints string) string {
	_, reason := removalTaintKey(taints)
	return reason
}

// removalTaintKey is the key of the taint that announces the node's
// removal, and how a message names the reason; both "" when none does.
func removalTaintKey(taints string) (key, reason string) {
	for _, taint := range removalTaints {
		if hasTaintKey(taints, taint.key) {
			return taint.key, taint.reason
		}
	}
	return "", ""
}

func hasTaintKey(taints, key string) bool {
	return strings.Contains(taints, key+":") ||
		strings.Contains(taints, key+"=")
}

// taintSince is when the taint key appeared on the node: when the
// node's taints last changed at the evaluation that first saw the key,
// kept for as long as the key stays. A taint added later, such as the
// unreachable taint of a node whose instance is gone, does not move it.
func taintSince(
	ctx detection.Context, node inventory.Entity, key string,
) time.Time {
	return ctx.Onset("taint-since/"+node.ID.Name+"/"+key,
		valueSince(node, kube.AttrTaints))
}
