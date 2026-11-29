package dashboard

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeGoneSlack is how long after the later of two starts a node's
// removal still counts as "around that time": a node that fails is
// drained and replaced within minutes, and its pods go with it.
const nodeGoneSlack = 30 * time.Minute

// nodeHistory is the part of the inventory that keeps what is gone:
// what a deleted pod ran on and the health marks of an entity. The
// production model has both; a small test model may not.
type nodeHistory interface {
	FormerRelated(
		id inventory.EntityID, relation inventory.RelationType,
	) []inventory.EntityID
	HealthMarks(id inventory.EntityID, since time.Time) []inventory.HealthMark
}

// runsOn is the nodes a pod runs on, or ran on when it was deleted.
func runsOn(
	model inventory.Reader, pod inventory.EntityID,
) []inventory.EntityID {
	nodes := model.Related(pod, inventory.RunsOn, inventory.Outgoing)
	if h, ok := model.(nodeHistory); ok && len(nodes) == 0 &&
		!model.Exists(pod) {
		nodes = h.FormerRelated(pod, inventory.RunsOn)
	}
	return nodes
}

// shareFailingNode reports a node both issues involve that was
// failing when they started (at a and b). A shared healthy node is no
// link: two pods that start on it at the same time, as every pod does
// when the nodes start in the morning, are not related by it.
func shareFailingNode(
	model inventory.Reader, mine, theirs map[inventory.EntityID]bool,
	a, b time.Time,
) bool {
	from, to := a, b
	if to.Before(from) {
		from, to = to, from
	}
	for id := range mine {
		if theirs[id] && nodeFailedNear(model, id,
			from.Add(-sameTimeWindow), to) {
			return true
		}
	}
	return false
}

// nodeFailedNear reports a node that was failing at some time in
// [from, to], from what the model keeps rather than its state now: it
// was removed then or before (or is gone with no trace of when), a
// health mark says it was failing, or its Ready flips or a trouble
// condition put it in trouble then. A node that has since recovered
// still counts; one that went bad only later does not. Without a
// model nothing says it fails.
func nodeFailedNear(
	model inventory.Reader, node inventory.EntityID, from, to time.Time,
) bool {
	if model == nil {
		return false
	}
	if removedBy(model, node, from, to.Add(nodeGoneSlack)) ||
		markedFailing(model, node, from, to) {
		return true
	}
	e, ok := model.Entity(node)
	if !ok {
		return false
	}
	if ready, ok := e.Attribute(kube.AttrReady); ok &&
		falseDuring(ready, from, to) {
		return true
	}
	for _, c := range nodeTroubleConditions {
		a, ok := e.Attribute(kube.ConditionKey(c))
		if ok && text(e, kube.ConditionKey(c)) == "True" &&
			!a.Since.After(to) {
			return true
		}
	}
	return false
}

// removedBy reports a node deleted at or before by (and not before
// from while it is back), or gone now with no record of when.
func removedBy(
	model inventory.Reader, node inventory.EntityID, from, by time.Time,
) bool {
	present := model.Exists(node)
	known := false
	for _, c := range model.Changes(node, time.Time{}) {
		if !c.Deleted {
			continue
		}
		known = true
		if !c.At.After(by) && (!present || !c.At.Before(from)) {
			return true
		}
	}
	return !present && !known
}

// markedFailing reports a health mark that has the node failing at
// some time in [from, to]: the last mark before from, or one inside.
func markedFailing(
	model inventory.Reader, node inventory.EntityID, from, to time.Time,
) bool {
	h, ok := model.(nodeHistory)
	if !ok {
		return false
	}
	failing := false
	for _, m := range h.HealthMarks(node, time.Time{}) {
		if m.At.After(to) {
			break
		}
		if m.At.After(from) && m.Failing {
			return true
		}
		failing = m.Failing
	}
	return failing
}

// falseDuring reports a boolean attribute that was false at some time
// in [from, to], read back from its value now and its flips: before
// each flip it held the other value. Before it was first seen (a value
// with no flips since after to) it says nothing.
func falseDuring(a inventory.Attribute, from, to time.Time) bool {
	now, known := a.Value.AsBool()
	if !known || (len(a.Flips) == 0 && a.Since.After(to)) {
		return false
	}
	at := func(t time.Time) bool {
		v := now
		for _, f := range a.Flips {
			if f.After(t) {
				v = !v
			}
		}
		return v
	}
	if !at(from) {
		return true
	}
	for _, f := range a.Flips {
		if f.After(from) && !f.After(to) && !at(f) {
			return true
		}
	}
	return false
}

// nodeTroubleConditions are the node conditions that mean the node
// itself is in trouble when True.
var nodeTroubleConditions = []string{
	"MemoryPressure", "DiskPressure", "PIDPressure", "NetworkUnavailable",
}
