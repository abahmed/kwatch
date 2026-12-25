package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// WorkingRun is how long a container must have run to count as having
// worked. A program that cannot start fails within seconds.
const WorkingRun = time.Minute

// workedReader is the model's memory of runs that counted as working.
type workedReader interface {
	LastWorked(workload inventory.EntityID) time.Time
}

// WorkedBefore are the workloads of p that did work since they were
// created, so no message says that they never did. A workload counts
// when kwatch saw a run of WorkingRun or longer, when a failing pod
// replaced an earlier one, or when nothing of it fails: it is then
// blamed for what it does to others while it runs.
func WorkedBefore(
	model inventory.Reader, p Incident, near []inventory.Change,
) map[inventory.EntityID]bool {
	if model == nil {
		return nil
	}
	failing := map[inventory.EntityID]bool{}
	replaced := map[inventory.EntityID]bool{}
	for _, s := range p.Members {
		if s.Advisory {
			continue
		}
		pod := podHolding(model, s.Entity)
		workload := inventory.TopOwner(model, pod)
		failing[workload] = true
		if laterPod(model, pod, madeAt(p, near, workload)) {
			replaced[workload] = true
		}
	}
	out := map[inventory.EntityID]bool{}
	memory, _ := model.(workedReader)
	for _, id := range incidentWorkloads(p, failing) {
		ran := memory != nil && !memory.LastWorked(id).IsZero()
		if ran || replaced[id] || !failing[id] {
			out[id] = true
		}
	}
	return out
}

// incidentWorkloads are the workloads a message about p may lead with:
// its root, those in the cause chain and the failing ones.
func incidentWorkloads(
	p Incident, failing map[inventory.EntityID]bool,
) []inventory.EntityID {
	ids := []inventory.EntityID{p.Root}
	if p.Cause != nil {
		ids = append(ids, p.Cause.Chain...)
	}
	for id := range failing {
		ids = append(ids, id)
	}
	return slices.DeleteFunc(ids, func(id inventory.EntityID) bool {
		return !IsWorkload(id.Kind)
	})
}

// podHolding is the pod a container is part of, or id itself.
func podHolding(
	model inventory.Reader, id inventory.EntityID,
) inventory.EntityID {
	if id.Kind == kube.KindContainer {
		for _, pod := range model.Related(id, inventory.PartOf,
			inventory.Outgoing) {
			return pod
		}
	}
	return id
}

// laterPod reports a pod created more than WorkingRun after its
// workload was: an earlier pod ran before it, and nothing says how that
// went.
func laterPod(
	model inventory.Reader, pod inventory.EntityID, made time.Time,
) bool {
	if pod.Kind != kube.KindPod || made.IsZero() {
		return false
	}
	born, ok := model.Attribute(pod, kube.AttrCreated)
	return ok && born.Value.AsTime().Sub(made) > WorkingRun
}

// madeAt is when workload was created, read from the changes near the
// incident and the one its cause blames; zero when none says.
func madeAt(
	p Incident, near []inventory.Change, workload inventory.EntityID,
) time.Time {
	if p.Cause != nil && p.Cause.Change != nil {
		near = append([]inventory.Change{*p.Cause.Change}, near...)
	}
	for _, change := range near {
		if change.Created && change.Entity == workload {
			return change.At
		}
	}
	return time.Time{}
}
