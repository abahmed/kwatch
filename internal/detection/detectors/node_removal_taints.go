package detectors

import "strings"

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

// draining reports a node whose taints say its pods are being evicted.
func draining(taints string) bool {
	for _, key := range drainTaints {
		if strings.Contains(taints, key+":") ||
			strings.Contains(taints, key+"=") {
			return true
		}
	}
	return false
}

// removalTaint names the removal a node's taints announce, or "".
func removalTaint(taints string) string {
	for _, taint := range removalTaints {
		if strings.Contains(taints, taint.key+":") ||
			strings.Contains(taints, taint.key+"=") {
			return taint.reason
		}
	}
	return ""
}
