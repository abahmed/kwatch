package explain

import (
	"reflect"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// What a cached area rests on (Area.Inputs), and what moves it. The
// caller of Solve names as dirty the entities whose relations, notes,
// changes or findings moved; movedFindings and movedWithUnits widen that
// to what the rows and scorers read through them.

// noteInputs records what the walk from a failure went through,
// including the gates of every entity it expanded.
func (v *view) noteInputs(effect inventory.EntityID, reached []reach) {
	ids := []inventory.EntityID{effect}
	if pod, ok := v.podOf(effect); ok && pod != effect {
		ids = append(ids, pod)
	}
	for _, r := range reached {
		ids = append(ids, r.id)
	}
	walked := ids
	for _, id := range walked {
		ids = append(ids, v.gates[id]...)
	}
	v.inputs[effect] = ids
}

// noteRead records that what is said of a candidate rests on ids: they
// are inputs of every area that weighs it.
func (v *view) noteRead(
	candidate inventory.EntityID, ids ...inventory.EntityID,
) {
	if v.reads == nil {
		v.reads = map[inventory.EntityID][]inventory.EntityID{}
	}
	v.reads[candidate] = append(v.reads[candidate], ids...)
}

// movedFindings adds to moved the entities whose findings differ from
// those of the last Solve, remembers the new ones and returns those
// entities. A finding reworded with fresh evidence (a restart count,
// the readiness of a pod) raises no transition, so the caller does not
// name it, yet rows and scorers read it.
func (sv *Solver) movedFindings(
	now map[inventory.EntityID][]detection.Finding,
	moved map[inventory.EntityID]bool,
) []inventory.EntityID {
	var out []inventory.EntityID
	for id, found := range now {
		if old, ok := sv.findings[id]; !ok || !sameFindings(old, found) {
			out = append(out, id)
		}
	}
	for id := range sv.findings {
		if _, ok := now[id]; !ok {
			out = append(out, id)
		}
	}
	for _, id := range out {
		moved[id] = true
	}
	sv.findings = now
	return out
}

// sameFindings reports two finding lists with the same content. A list
// the caller kept as it was is the same slice.
func sameFindings(a, b []detection.Finding) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 || &a[0] == &b[0] {
		return true
	}
	return reflect.DeepEqual(a, b)
}

// kindPodsOn is the virtual kind of the pods of one node, read as one
// input: what scoreNodePeers counts. A pod on it whose findings move
// moves it. The node itself moves only with its own findings and
// relations, so the walks through it are not solved again for every
// pod it runs.
const kindPodsOn inventory.Kind = "pods-on"

// podsOn is the input standing for the pods of node.
func podsOn(node inventory.EntityID) inventory.EntityID {
	return inventory.CoreID(kindPodsOn, "", node.Name)
}

// movedWithUnits adds to moved, for each moved entity, its pod and the
// owners of that pod. A container's failure is its pod's, and a pod or
// Job that appears changes what its owners count: replicas, healthy
// pods, runs.
func movedWithUnits(
	model inventory.Reader, moved map[inventory.EntityID]bool,
) {
	for _, id := range sortedKeys(moved) {
		unit := id
		if pod, ok := rootcause.PodOf(model, id); ok {
			unit = pod
		}
		moved[unit] = true
		for _, owner := range rootcause.OwnerChain(model, unit) {
			moved[owner] = true
		}
	}
}

// movedPeers adds to moved the pods of the node (podsOn) of each pod
// that can lower what scoreNodePeers counts: one whose findings moved,
// and one the caller named that is not ready now. A ready pod that was
// placed or changed adds a healthy peer at most; solving every area on
// a busy node again for each such pod costs more than it can tell.
func movedPeers(
	model inventory.Reader, findings, dirty []inventory.EntityID,
	moved map[inventory.EntityID]bool,
) {
	for _, id := range findings {
		markPeers(model, id, moved)
	}
	for _, id := range dirty {
		if pod, ok := rootcause.PodOf(model, id); ok && !readyPod(model, pod) {
			markPeers(model, pod, moved)
		}
	}
}

// markPeers marks the pods of the node of id's pod as moved.
func markPeers(
	model inventory.Reader, id inventory.EntityID,
	moved map[inventory.EntityID]bool,
) {
	pod, ok := rootcause.PodOf(model, id)
	if !ok {
		return
	}
	for _, node := range model.Related(pod, inventory.RunsOn,
		inventory.Outgoing) {
		moved[podsOn(node)] = true
	}
}

// readyPod reports a pod that is ready and not being deleted.
func readyPod(model inventory.Reader, pod inventory.EntityID) bool {
	ready, _ := model.Attribute(pod, kube.AttrReady)
	deleting, _ := model.Attribute(pod, kube.AttrDeleting)
	isReady, _ := ready.Value.AsBool()
	isDeleting, _ := deleting.Value.AsBool()
	return isReady && !isDeleting
}
