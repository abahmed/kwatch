package incident

import "github.com/abahmed/kwatch/internal/inventory"

// storyMoves reports whether the story of old, which just lost its last
// member (moving) to root, may go on under root: by moving there or by
// being superseded by root's incident. A move to a workload keeps the
// whole story (its ID, timeline, links and releases), so every failure
// old spoke for must be root's own or have gone to root with it: root
// explains them. A shared cause (a scheduler waiting, a node starting)
// whose other failures recovered in place has ended; the one failure
// left goes on under its own root as news. Starting together, or on
// the same node, is not a causal link.
func (m *Manager) storyMoves(
	old *Incident, root, moving inventory.EntityID,
) bool {
	if !IsWorkload(root.Kind) || m.model == nil {
		return true
	}
	went := m.entitiesUnder(root)
	went[moving] = true
	for _, e := range old.Timeline {
		if e.Entity != nil && *e.Entity != old.Root && !went[*e.Entity] &&
			m.foreignTo(*e.Entity, root) {
			return false
		}
	}
	return true
}

// entitiesUnder are the entities with a failure in root's incident now.
func (m *Manager) entitiesUnder(
	root inventory.EntityID,
) map[inventory.EntityID]bool {
	out := map[inventory.EntityID]bool{}
	p := m.lookup(root)
	if p == nil {
		return out
	}
	for key := range p.Members {
		out[key.Entity] = true
	}
	return out
}

// foreignTo reports a member that belongs to another workload than
// root: one of another namespace, or one the model places under
// another workload. A cluster-scoped member (a node, a zone) is the
// shared place, not another workload: a node that recovers while one
// workload on it stays down hands its story to that workload. A member
// the model no longer knows, in root's namespace (a pod a rollout
// replaced), cannot be told apart and does not count.
func (m *Manager) foreignTo(e, root inventory.EntityID) bool {
	if e.Namespace == "" || e == root ||
		sameChainBehind(m.model, e, root) {
		return false
	}
	if e.Namespace != root.Namespace {
		return true
	}
	return m.model.Exists(e)
}
