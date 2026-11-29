package incident

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// withoutOwnPartCause drops a cause that only says a pod or ReplicaSet
// of p's own root workload is not ready, for a failure of that same
// workload (its pods, its Service). That is the workload's own failure,
// not a cause of it: during a rollout one old pod that is not ready
// would otherwise swing the cause from the workload to that pod and
// back. p keeps the cause it has. A pod of the workload with a failure
// of its own (a crash, a volume it holds), or one that explains another
// workload's failure, can still be a cause.
func (m *Manager) withoutOwnPartCause(
	p *Incident, failing inventory.EntityID, where placement,
) placement {
	c := where.cause
	if c == nil || m.model == nil || c.Root == p.Root ||
		!sameChain(m.model, p.Root, failing) ||
		!ownPartKinds[c.Root.Kind] ||
		!c.Mode.Within(detection.ModeNotReady) ||
		causeRoot(m.model, c.Root) != p.Root {
		return where
	}
	where.cause = nil
	return where
}

// ownPartKinds are the kinds that are only a part of a workload.
var ownPartKinds = map[inventory.Kind]bool{
	kube.KindPod: true, kube.KindReplicaSet: true,
}
