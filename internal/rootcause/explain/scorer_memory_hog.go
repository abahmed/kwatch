package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func init() {
	scorers = append(scorers,
		scorer{"memory-hog", scoreNodeExhausted})
}

// scoreNodeExhausted rejects a node as the cause of its own memory
// trouble when the kernel named a workload's process in its system
// OOM: the workload is the cause, and the node only the place it ran. So
// is the zone or pool of the nodes it took down one after the other.
func scoreNodeExhausted(v *view, c *candidate) outcome {
	nodes := []inventory.EntityID{c.id}
	switch {
	case isTopology(c.id):
		nodes = v.s.Model.Related(c.id, inventory.PartOf,
			inventory.Incoming)
	case c.id.Kind != kube.KindNode:
		return outcome{}
	}
	for _, node := range nodes {
		if len(v.memoryHogHops(node)) > 0 {
			return outcome{veto: "a workload's process was killed for " +
				"memory on it"}
		}
	}
	return outcome{}
}
