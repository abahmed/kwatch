package incident

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// minDependencyChain is the shortest cause chain that reaches its end
// through an object in between: root, dependency, affected object.
const minDependencyChain = 3

// affectedObject names the member of p that the cause's chain ends at,
// when the chain reaches it through an object in between and it is an
// object of its own rather than the root, a pod, a node or a workload
// that runs pods: an Ingress that waits for a Secret the root makes.
// Nothing the root's own message says links the two, so the member is
// news once it joins. A direct dependent (a namespace whose deletion
// waits for the root) is what the root's failure already implies. Empty
// when there is none.
func affectedObject(p *Incident) string {
	if p.Cause == nil || len(p.Cause.Chain) < minDependencyChain {
		return ""
	}
	end := p.Cause.Chain[len(p.Cause.Chain)-1]
	if end == p.Root || !objectKind(end.Kind) {
		return ""
	}
	for key, s := range p.Members {
		if key.Entity == end && !s.Advisory && !s.Symptom {
			return end.String()
		}
	}
	return ""
}

// objectKind reports a kind that is not a pod, a node or a workload that
// runs pods.
func objectKind(kind inventory.Kind) bool {
	switch kind {
	case kube.KindPod, kube.KindContainer, kube.KindNode,
		kube.KindReplicaSet, kube.KindJob:
		return false
	}
	return !IsWorkload(kind)
}
