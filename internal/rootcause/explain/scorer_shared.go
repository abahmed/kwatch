package explain

import (
	"fmt"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// sharedKinds are the dimensions many workloads share. A problem of
// one of them shows up in several workloads at once. etcd is left out:
// the API server is its only direct dependent.
var sharedKinds = map[inventory.Kind]bool{
	kube.KindNode: true, kube.KindZone: true, kube.KindNodePool: true,
	kube.KindRegistry: true, kindClusterDNS: true, kindAPIServer: true,
	kube.KindNamespace: true, kindScheduler: true,
	kindControllerManager: true, KindExternalEndpoint: true,
	kube.KindClusterEgress: true,
	KindFailureSignature:   true,
}

// scoreShared rewards a candidate that is what several failing
// workloads have in common, and punishes a shared candidate (a node,
// a registry) blamed for one workload only: a crash on one app's pods
// is the app's problem even if the pods share a node.
func scoreShared(v *view, c *candidate) outcome {
	effects := c.others()
	if len(effects) == 0 || holdsFinalizers(c) {
		return outcome{}
	}
	if fillsDisks(c) {
		return diskHogOutcome(effects)
	}
	if exhaustsMemory(c) {
		return memoryHogOutcome(effects)
	}
	workloads := v.workloadsOf(effects)
	switch {
	case c.split:
		w := ReplicaSplitWeight
		if isTopology(c.id) && v.nodeLocalErrors(effects) {
			// The errors name what a node does: the group is it.
			w += ReplicaSplitWeight
		}
		return outcome{weight: w,
			code: rootcause.ProofReplicasNodeLocal,
			text: "the workload's replicas on other nodes run"}
	case workloads >= SharedMinWorkloads:
		return outcome{weight: SharedWeight,
			code: rootcause.ProofWorkloadsMeet, count: workloads,
			text: fmt.Sprintf(
				"failures of %d workloads meet here", workloads)}
	case c.stated():
		return outcome{}
	case refusedByNode(c, c.direct()) || v.killedByNode(effects):
		// The node's own kubelet refused the pod, or its kernel killed
		// the container for the node's memory: one workload is enough.
		return outcome{}
	case c.id.Kind == kindClusterDNS && v.lookupsNamedServices(effects):
		// Names that exist did not resolve: no other workload is needed
		// to say the DNS failed it.
		return outcome{}
	case sharedKinds[c.id.Kind] && !isTopology(c.id) && !quotesCheck(c):
		return outcome{weight: -SharedPenalty,
			code: rootcause.ProofOneWorkload,
			text: "only one workload fails behind it"}
	}
	return outcome{}
}

// killedByNode reports that every effect is a container the node's
// kernel killed for the node's memory and not at its own limit: the
// kill names the node, whatever the number of workloads. The caller
// passes at least one effect.
func (v *view) killedByNode(effects []inventory.EntityID) bool {
	for _, effect := range effects {
		if !v.killedBelowLimit(effect) {
			return false
		}
	}
	return true
}

// killedBelowLimit reports a kill by the node (OOMKilled.Node) that
// shows the container stayed under its limit: what it used is known, or
// it had no limit. A system OOM at the time of the kill alone does not
// tell which limit killed it.
func (v *view) killedBelowLimit(effect inventory.EntityID) bool {
	for _, f := range v.s.Findings[effect] {
		if f.Mode != detection.ModeOOMKilledNode {
			continue
		}
		if evidenceValue(f, detection.EvidenceMemoryUsed) != "" ||
			evidenceValue(f, detection.EvidenceMemoryLimit) == "" {
			return true
		}
	}
	return false
}

// workloadsOf counts the distinct top owners of the effects.
func (v *view) workloadsOf(effects []inventory.EntityID) int {
	owners := map[inventory.EntityID]bool{}
	for _, effect := range effects {
		owners[v.workloadOf(effect)] = true
	}
	return len(owners)
}

// workloadOf is the top owner of an effect, or of its pod.
func (v *view) workloadOf(effect inventory.EntityID) inventory.EntityID {
	unit := effect
	if pod, ok := v.podOf(effect); ok {
		unit = pod
	}
	return rootcause.TopOwner(v.s.Model, unit)
}

// quotesCheck reports a namespace blamed because the failures' own
// errors quote its Pod Security check: it names itself, so one workload
// is evidence enough.
func quotesCheck(c *candidate) bool {
	if c.id.Kind != kube.KindNamespace || len(c.covers) == 0 {
		return false
	}
	for _, how := range c.covers {
		if how.match.causeMode != ModePodSecurityDenied {
			return false
		}
	}
	return true
}
