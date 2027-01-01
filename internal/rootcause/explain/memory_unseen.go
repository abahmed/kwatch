package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func init() {
	scorers = append(scorers, scorer{"memory-unseen", scoreMemoryUnseen})
}

// scoreMemoryUnseen rejects a node that stopped being ready before
// kwatch began watching while it reported memory pressure, and a zone
// or pool whose failing nodes all did. What used up the memory is out of
// sight: a workload without limits that took the node down before the
// start, and moved on or was removed, leaves no trace in a first list,
// and the kernel's system OOM events that named it may have expired.
// The node's own failure is still told; it is not stated as the cause
// of what fails on it. A node seen running out of memory while kwatch
// watched is judged as usual (scoreNodeExhausted).
func scoreMemoryUnseen(v *view, c *candidate) outcome {
	var nodes []inventory.EntityID
	switch {
	case isTopology(c.id):
		for _, node := range v.s.Model.Related(c.id, inventory.PartOf,
			inventory.Incoming) {
			if v.failing(node) {
				nodes = append(nodes, node)
			}
		}
	case c.id.Kind == kube.KindNode:
		nodes = []inventory.EntityID{c.id}
	}
	if len(nodes) == 0 {
		return outcome{}
	}
	for _, node := range nodes {
		if !v.memoryRanOutUnseen(node) {
			return outcome{}
		}
	}
	return outcome{veto: "it ran out of memory before kwatch began " +
		"watching, so what used it up is not known"}
}

// memoryRanOutUnseen reports a node that is not ready since before
// kwatch began watching and last reported memory pressure.
func (v *view) memoryRanOutUnseen(node inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(node)
	if !ok || v.s.Started.IsZero() ||
		attrText(e, kube.ConditionKey("MemoryPressure")) != "True" {
		return false
	}
	ready := kube.ConditionKey("Ready")
	if attrText(e, ready) == "True" {
		return false
	}
	since, ok := attrTime(e, ready+kube.AttrConditionSince)
	return ok && since.Before(v.s.Started)
}
