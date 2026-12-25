package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// leadSubject is the entity the lead sentence is about. It follows the
// choice leadText makes.
func leadSubject(f caseFacts) inventory.EntityID {
	p := f.p
	switch {
	case !f.ok && p.State == incident.Resolved && !zeroID(p.Subject) &&
		(!movedAway(p) || f.asAnnounced) && !f.subjectFailing:
		return p.Subject
	case f.possible != nil:
		return f.symptom
	case policyBlocksCall(p.Cause):
		// The caller the policy cuts off is the subject; the policy is
		// the cause it names.
		return callerWorkload(f)
	case targetPortUnlistened(f), leadIsGroup(f), removedDependency(p.Cause):
		// The zone or pool failing as a whole, not its worst node; the
		// dependency every user lost, not the first user.
		return p.Cause.Root
	case ownCause(p.Cause), blamedChange(f) != nil:
		return affectedWorkload(f)
	case p.Cause != nil && rootFinding(p, f.members) == nil:
		return symptomSubject(f)
	}
	return f.p.Root
}

// affectedWorkload is the workload a cause broke: the first workload in
// the cause chain, else the workload running the failing pod, else the
// root.
func affectedWorkload(f caseFacts) inventory.EntityID {
	if f.p.Cause != nil && !serverConfigCause(f.p.Cause) {
		for _, id := range f.p.Cause.Chain {
			if f.p.Cause.Rule == explain.RowPreemptor &&
				id == f.p.Cause.Root {
				continue // the preemptor is the cause, not the victim
			}
			if incident.IsWorkload(id.Kind) {
				return id
			}
		}
	}
	if f.ok {
		if owner, ok := ownerIn(f.p.Impact, f.lead.Entity); ok {
			return owner
		}
	}
	return f.p.Root
}

// symptomSubject is what the reader runs: the workload hit by the
// cause, else the failing entity itself.
func symptomSubject(f caseFacts) inventory.EntityID {
	if workload := affectedWorkload(f); incident.IsWorkload(workload.Kind) {
		return workload
	}
	if f.ok {
		return f.lead.Entity
	}
	return f.p.Root
}

// ownerIn finds the workload in impact that runs a pod or container.
// Pods are named after their workload ("cart-7d9f-a" belongs to cart),
// so the longest matching workload name wins.
func ownerIn(
	impact []inventory.EntityID, id inventory.EntityID,
) (inventory.EntityID, bool) {
	if id.Kind != kube.KindPod && id.Kind != kube.KindContainer {
		return inventory.EntityID{}, false
	}
	pod, _ := splitContainer(id.Name)
	if id.Kind == kube.KindPod {
		pod = id.Name
	}
	var best inventory.EntityID
	for _, w := range impact {
		if incident.IsWorkload(w.Kind) && w.Namespace == id.Namespace &&
			strings.HasPrefix(pod, w.Name+"-") &&
			len(w.Name) > len(best.Name) {
			best = w
		}
	}
	return best, best.Name != ""
}

// leadName names the lead's subject with its namespace and, when one is
// configured, the cluster: "service-b in shop (prod-eu-1)".
func (f caseFacts) leadName(id inventory.EntityID) string {
	return f.objectName(id) + f.clusterTag()
}

// subjectName names the lead's subject in a sentence that goes on to say
// what it does, and says whether that is several things: a grouped node
// outage is "Nodes n1–n5 (prod-eu-1)", everything else its leadName.
func (f caseFacts) subjectName(id inventory.EntityID) (string, bool) {
	if leadIsNodes(f) {
		return upperFirst(nodesLabel(f)) + f.clusterTag(), true
	}
	return f.leadName(id), false
}

// clusterTag is " (prod-eu-1)", or nothing without a cluster name.
func (f caseFacts) clusterTag() string {
	if f.cluster == "" {
		return ""
	}
	return " (" + f.cluster + ")"
}

func zeroID(id inventory.EntityID) bool { return id == inventory.EntityID{} }
