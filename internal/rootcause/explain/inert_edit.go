package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// inertEdit reports an edit of a pod or node in trouble that cannot be
// why it is: labels, a node's taints or a cordon. They are often the
// answer to the trouble, so they neither date it nor count as evidence
// for it. On a healthy object the edit itself can be what others lost (a
// label a Service or a pod selects), and an upgrade of the kubelet, the
// runtime or the kernel can break a node: both keep counting.
func (v *view) inertEdit(change inventory.Change) bool {
	return reachOf(change) <= reachPlacing && v.inTrouble(change.Entity)
}

// labelEdit reports an edit of nothing but the labels of a pod or node
// in trouble. changesOf leaves it out, so it plays no part at all. A
// taint stays: the control plane adds one when a node is lost, and what
// fails next follows from that.
func (v *view) labelEdit(change inventory.Change) bool {
	return reachOf(change) == reachNothing && v.inTrouble(change.Entity)
}

// inTrouble reports a pod or node that fails, a node that stalls what runs
// on it, or a pod that is not ready or going away.
func (v *view) inTrouble(id inventory.EntityID) bool {
	if v.unitFailing(id) || v.failing(id) ||
		id.Kind == kube.KindNode && kube.NodeStalls(v.s.Model, id) {
		return true
	}
	e, ok := v.s.Model.Entity(id)
	if !ok || id.Kind != kube.KindPod {
		return false
	}
	_, has := e.Attribute(kube.AttrReady)
	ready, _ := attributeValue(e, kube.AttrReady).AsBool()
	deleting, _ := attributeValue(e, kube.AttrDeleting).AsBool()
	return has && !ready || deleting
}

// onlyEditBefore reports a candidate blamed for its own failure that
// began after first, the first failure it would explain, when only an
// edit of it came before. The edit is evidence of its own (scoreChange);
// it does not make the failure an earlier one, so the order proves
// nothing. A failure dated by when kwatch looked (observedAtStart) has
// no known order and is left alone.
func (v *view) onlyEditBefore(c *candidate, first timeValue) bool {
	if c.bestMatch().match.causeMode.Within(ModeChanged) {
		return false
	}
	own := v.earliestSince([]inventory.EntityID{c.id})
	return own.ok && !v.observedAtStart(own.t) &&
		own.t.After(first.t.Add(TemporalSlack))
}
