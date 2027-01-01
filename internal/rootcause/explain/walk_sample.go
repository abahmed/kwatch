package explain

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// sampleHops sorts the hops out of from and keeps at most MaxFanIn:
// first those whose target is suspect, then the others, each spread
// evenly over the sorted list so the sample is the same on every run.
// Every dropped target becomes a gate of from: when it starts failing
// or changes, the walks through from are solved again.
func (v *view) sampleHops(from inventory.EntityID, hops []hop) []hop {
	sort.Slice(hops, func(i, j int) bool {
		if hops[i].link != hops[j].link {
			return hops[i].link < hops[j].link
		}
		return inventory.CompareIDs(hops[i].to, hops[j].to) < 0
	})
	if len(hops) <= MaxFanIn {
		return hops
	}
	var suspects, rest []int
	for i, h := range hops {
		if v.suspectHop(h) {
			suspects = append(suspects, i)
		} else {
			rest = append(rest, i)
		}
	}
	keep := make([]bool, len(hops))
	suspects = spread(suspects, MaxFanIn)
	for _, i := range append(suspects,
		spread(rest, MaxFanIn-len(suspects))...) {
		keep[i] = true
	}
	out := make([]hop, 0, MaxFanIn)
	for i, h := range hops {
		if keep[i] {
			out = append(out, h)
		} else {
			v.gateDropped(from, h.to)
		}
	}
	return out
}

// suspectHop reports whether the target may be a cause: it fails, it
// has a change in the history read, or it is a referenced object that
// does not exist.
func (v *view) suspectHop(h hop) bool {
	if v.unitFailing(h.to) || len(v.historyOf(h.to)) > 0 {
		return true
	}
	return (h.link == LinkUses || h.link == LinkMounts) &&
		!v.s.Model.Exists(h.to)
}

// gateDropped makes a dropped target, and the containers of a dropped
// pod, inputs of the walks through from.
func (v *view) gateDropped(from, to inventory.EntityID) {
	v.gate(from, to)
	if to.Kind != kube.KindPod {
		return
	}
	for _, container := range v.s.Model.Related(
		to, inventory.PartOf, inventory.Incoming,
	) {
		v.gate(from, container)
	}
}

// historyOf returns every change of id the history keeps, whatever
// the causal window; changesOf applies the window.
func (v *view) historyOf(id inventory.EntityID) []inventory.Change {
	if v.s.Changes == nil {
		return nil
	}
	kept, ok := v.changes[id]
	if !ok {
		if v.history.IsZero() {
			v.history = v.historyFrom()
		}
		since := v.thisMachine(id, v.inThisNamespace(id, v.history))
		kept = dropHarmlessCreations(v.s.Changes.Changes(id, since,
			v.s.Now))
		v.changes[id] = kept
	}
	return kept
}

// inThisNamespace moves since up to when id's namespace was created. A
// namespace deleted and made again under the same name holds new objects:
// what happened to those of the old one broke nothing here.
func (v *view) inThisNamespace(
	id inventory.EntityID, since time.Time,
) time.Time {
	if id.Namespace == "" {
		return since
	}
	ns, ok := v.s.Model.Entity(
		inventory.CoreID(kube.KindNamespace, "", id.Namespace))
	if !ok {
		return since
	}
	if at := attributeTime(ns, kube.AttrCreated); at.After(since) {
		return at
	}
	return since
}

// thisMachine moves since up to when node id was created. Cloud node
// names follow the machine's address, which a new machine can get again:
// a node removed and made again under the same name is another machine,
// and what happened to the old one broke nothing on it.
func (v *view) thisMachine(
	id inventory.EntityID, since time.Time,
) time.Time {
	if id.Kind != kube.KindNode {
		return since
	}
	node, ok := v.s.Model.Entity(id)
	if !ok {
		return since
	}
	if at := attributeTime(node, kube.AttrCreated); at.After(since) {
		return at
	}
	return since
}

// spread keeps at most n of items, evenly spread over them.
func spread[T any](items []T, n int) []T {
	if len(items) <= n {
		return items
	}
	out := make([]T, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, items[i*len(items)/n])
	}
	return out
}

// spreadIDs keeps at most n ids, sorted and evenly spread.
func spreadIDs(ids []inventory.EntityID, n int) []inventory.EntityID {
	sorted := append([]inventory.EntityID(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool {
		return inventory.CompareIDs(sorted[i], sorted[j]) < 0
	})
	return spread(sorted, n)
}

// sampleIDs keeps at most MaxFanIn ids, sorted and evenly spread.
func sampleIDs(ids []inventory.EntityID) []inventory.EntityID {
	return spreadIDs(ids, MaxFanIn)
}

// deletedSince reports that changes hold a deletion of the object after
// creation.
func deletedSince(
	changes []inventory.Change, creation inventory.Change,
) bool {
	for _, change := range changes {
		if change.Deleted && change.At.After(creation.At) {
			return true
		}
	}
	return false
}
