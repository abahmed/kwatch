package compose

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// aboutLead reports whether "it" and "its" in a sentence about the
// member id read as the lead's own subject (owns). For any other member
// (a container beside a node or Secret lead) the sentence must name it.
func (f caseFacts) aboutLead(id inventory.EntityID) bool {
	return f.owns(leadSubject(f), id)
}

// owns reports whether a finding of id may be told as subject's own:
// id is subject, or part of it by the cluster's relations
// (incident.Belongs): a pod, container or job it runs, its own
// autoscaler, a Service or disruption budget that selects only its
// pods. Every sentence that puts a member's finding on a subject (the
// lead's state, a probe or CPU lead, "it" in a proof) asks this
// first: a node is never "not ready: its readiness check fails"
// because a container on it is, and a Secret never "exits". A name
// alone never makes an object of another kind the subject's.
func (f caseFacts) owns(subject, id inventory.EntityID) bool {
	if owned, known := f.p.Belongs.Of(subject, id); known {
		// A pod is told as its controller's own only when that
		// controller runs code: an operator's resource names it.
		return owned && (id == subject || !createdKinds[id.Kind] ||
			incident.IsApplicationKind(subject.Kind))
	}
	return ownsByName(subject, id)
}

// ownsByName is owns for an object the incident holds no relation for
// (an older record): only what a controller creates and names after
// itself, a pod, container or job, counts as the subject's.
func ownsByName(subject, id inventory.EntityID) bool {
	if id == subject {
		return true
	}
	if id.Kind == kube.KindContainer {
		pod, _ := splitContainer(id.Name)
		id = inventory.CoreID(kube.KindPod, id.Namespace, pod)
		if id == subject {
			return true
		}
	}
	if owner, ok := ownerIn([]inventory.EntityID{subject}, id); ok {
		return owner == subject
	}
	return createdKinds[id.Kind] && subject.Kind != kube.KindContainer &&
		incident.IsApplicationKind(subject.Kind) &&
		id.Namespace == subject.Namespace && subject.Name != "" &&
		strings.HasPrefix(id.Name, subject.Name+"-")
}

// createdKinds are the kinds a controller creates and names after
// itself.
var createdKinds = map[inventory.Kind]bool{
	kube.KindPod: true, kube.KindContainer: true, kube.KindJob: true,
	kube.KindReplicaSet: true,
}

// othersState is what follows subject when the lead's finding is
// another object's (owns): with one failing object, its finding said
// of it ("is failing; secret tls has expired"), with more, how many
// workloads they run under ("is failing, affecting two workloads"),
// the members listed after the lead.
func (f caseFacts) othersState(subject inventory.EntityID) string {
	text := stateWords(f.p)
	missing := f.missingSubject(subject)
	if missing {
		text = "does not exist"
	}
	if n := f.affected(subject); n > 1 {
		return text + ", affecting " + plural(n, "workload")
	}
	if missing {
		return text + "; " + f.memberName(f.lead.Entity) + " needs it"
	}
	return text + "; " + f.memberName(f.lead.Entity) + " " +
		beforeColon(leadState(f))
}

// missingReasons are the findings of a pod that names an object which does
// not exist.
var missingReasons = map[string]bool{
	reasons.ProjectedSecretMissing: true, reasons.RuntimeClassMissing: true,
	reasons.ProjectedConfigMapMissing: true,
	reasons.ServiceAccountMissing:     true,
}

// missingSubject reports a subject that the lead's finding says does not
// exist: it cannot be "failing".
func (f caseFacts) missingSubject(subject inventory.EntityID) bool {
	return missingReasons[f.lead.Reason] && slices.Contains(
		f.lead.Evidence, detection.Evidence{Label: "missing",
			Value: subject.Name})
}

// affected counts the workloads other than subject that the failing
// members run under, each once (a pod or job of none counts on its own).
func (f caseFacts) affected(subject inventory.EntityID) int {
	seen := map[inventory.EntityID]bool{}
	for _, m := range failing(f.members) {
		if !incident.IsApplicationKind(m.Entity.Kind) {
			continue
		}
		if id := f.runsUnder(m.Entity); !f.owns(subject, id) {
			seen[id] = true
		}
	}
	return len(seen)
}

// runsUnder is the workload a pod, container or job is part of: the
// one in the impact it is named after, else its top owner by the
// cluster's relations (incident.Belongs), else id itself.
func (f caseFacts) runsUnder(id inventory.EntityID) inventory.EntityID {
	if owner, ok := ownerIn(f.p.Impact, id); ok {
		return owner
	}
	if owner, ok := f.p.Belongs[id]; ok && createdKinds[id.Kind] {
		return owner
	}
	return id
}

// memberName names the member a sentence is about, relative to the
// lead's root: "container app in pod api-7d9f in shop".
func (f caseFacts) memberName(id inventory.EntityID) string {
	return nameFrom(f.p.Root, id)
}
