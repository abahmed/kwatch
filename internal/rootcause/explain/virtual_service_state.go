package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// What a Service that a failing pod calls looks like right now.

// aliasService reports an ExternalName Service: it names a host outside
// the cluster and has no endpoints by design, so an empty answer from its
// EndpointSlices says nothing about a call to it.
func (v *view) aliasService(id inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(id)
	return ok && attrText(e, kube.AttrServiceType) == "ExternalName"
}

// backendChanged reports a workload behind the Service that changed
// inside the causal window: it, not the empty Service, is the cause.
func (v *view) backendChanged(service inventory.EntityID) bool {
	for _, owner := range v.backendOwners(service) {
		if len(v.changesOf(owner)) > 0 {
			return true
		}
	}
	return false
}

// noReadyEndpoints reports a Service with no ready endpoint at all. A
// Service whose slices were not seen yet is not known to have none.
func (v *view) noReadyEndpoints(service inventory.EntityID) bool {
	slices := rootcause.Reach(v.s.Model, service, inventory.Incoming, 1,
		inventory.Backs)
	if len(slices) == 0 {
		return v.s.synced(kube.KindEndpointSlice)
	}
	for _, slice := range slices {
		entity, ok := v.s.Model.Entity(slice.ID)
		if !ok {
			continue
		}
		attribute, ok := entity.Attribute(kube.AttrEndpointsReady)
		if ready, _ := attribute.Value.AsNumber(); ok && ready > 0 {
			return false
		}
	}
	return true
}

// leftWorkloads are the workloads that backed the Service until an edit
// of their pod labels inside the change window took them out of its
// selector (kube.LinkJournal), other than the known ones.
func (v *view) leftWorkloads(
	service inventory.EntityID, known []inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, kind := range workloadKinds {
		for _, id := range v.s.Model.EntitiesIn(kind, service.Namespace) {
			if !containsID(known, id) && v.stoppedBacking(id, service) {
				out = append(out, id)
			}
		}
	}
	return out
}

func (v *view) stoppedBacking(workload, service inventory.EntityID) bool {
	// The whole history: no failure has led to the workload yet, so the
	// window it will be judged by is not known (noteReach).
	changes := v.historyOf(workload)
	for _, change := range changes {
		rel, target, ok := change.RemovedLink()
		if ok && rel == inventory.Backs && target == service {
			return true
		}
	}
	return len(changes) > 0 &&
		v.releasedAway(workload, service)
}

// releasedAway reports a workload whose Service selects the pods of its
// release before and not those it runs now: what a kwatch that started
// after the edit reads from the records the controller keeps.
func (v *view) releasedAway(workload, service inventory.EntityID) bool {
	now, ok := v.s.Model.Entity(workload)
	if !ok || containsID(kube.ServicesSelecting(v.s.Model, now), service) {
		return false
	}
	for _, id := range v.s.Model.Related(
		workload, inventory.OwnedBy, inventory.Incoming) {
		record, ok := v.s.Model.Entity(id)
		if ok && id.Kind == kube.KindReplicaSet && containsID(
			kube.ServicesSelecting(v.s.Model, record), service) {
			return true
		}
	}
	return false
}

// awaitBackends solves the pod again once a workload of the Service's
// namespace changes, while the Service has nothing behind it: that a
// workload left it is recorded only after kube.LinkFlapWindow.
func (v *view) awaitBackends(pod, service inventory.EntityID) {
	if len(v.backendOwners(service)) > 0 || !v.noReadyEndpoints(service) {
		return
	}
	left := maxBackendWorkloads
	for _, kind := range workloadKinds {
		for _, id := range v.s.Model.EntitiesIn(kind, service.Namespace) {
			if left--; left < 0 {
				return
			}
			v.gate(pod, id)
		}
	}
}
