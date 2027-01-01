package detectors

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// DefaultSelectorChangeWindow is how long after a selector or port edit
// a Service that selects nothing is still that edit's failure. Later it
// may be on purpose, as an empty Service usually is.
const DefaultSelectorChangeWindow = time.Hour

// selectsNothing reports a Service left without endpoints by its own
// selector or port edit. An empty Service is normally scaled to zero on
// purpose; one that emptied right after its selector changed was broken
// by that edit, while its pods may be perfectly healthy.
func selectsNothing(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	edit, ok := selectorEdit(ctx, e.ID)
	if !ok || !sustained(ctx, "selects-nothing", edit.At, DefaultNoEndpoints) {
		return detection.Finding{}, false
	}
	ctx.RecheckAfter(edit.At.Add(DefaultSelectorChangeWindow).
		Sub(ctx.Now))
	return detection.Finding{
		Reason: reasons.ServiceNoEndpoints, Severity: detection.Critical,
		Since: edit.At,
		Summary: "Service selects no pods since its " + edit.Fields[0].Path +
			" changed",
		Evidence: []detection.Evidence{{Label: "change",
			Value: edit.Fields[0].Before + " -> " + edit.Fields[0].After}},
	}, true
}

// selectorEdit returns the latest selector or port edit of a Service
// inside DefaultSelectorChangeWindow.
func selectorEdit(
	ctx detection.Context, id inventory.EntityID,
) (inventory.Change, bool) {
	changes := ctx.Model.Changes(id, ctx.Now.Add(
		-DefaultSelectorChangeWindow))
	for i := len(changes) - 1; i >= 0; i-- {
		for _, field := range changes[i].Fields {
			if field.Path == "spec.selector" || field.Path == "spec.ports" {
				edit := changes[i]
				edit.Fields = []inventory.FieldChange{field}
				return edit, true
			}
		}
	}
	return inventory.Change{}, false
}

// selectorMatchesNothing reports a used Service whose selector no pod
// and no workload pod template in its namespace carries.
// An empty Service is normally a workload scaled to zero, which still has a
// template carrying the labels; here nothing ever will serve the
// traffic an Ingress, route, LoadBalancer or NodePort sends it, or the
// workload that is configured to call it (its Calls link). Every
// source it reads must be synced: a missing one hides the pods.
func selectorMatchesNothing(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	selector := text(e, kube.AttrSelector)
	if ctx.Model == nil || selector == "<none>" || !labelsSynced(ctx) ||
		len(kube.SelectedPods(ctx.Model, e)) > 0 ||
		kube.SelectedByTemplate(ctx.Model, e) ||
		!isUsed(ctx, e) ||
		!sustained(ctx, "selector-matches-nothing", e.FirstSeen,
			DefaultNoEndpoints) ||
		calledOnlyAfterEdit(ctx, e.ID) {
		return detection.Finding{}, false
	}
	return detection.Finding{
		Reason: reasons.ServiceNoEndpoints, Severity: detection.Critical,
		Since: e.FirstSeen,
		Summary: "Service " + e.ID.Name + " selects " + selector +
			"; no pod or workload template in " + e.ID.Namespace +
			" has those labels",
		Evidence: []detection.Evidence{{Label: "selector",
			Value: selector}},
		Place: &detection.Place{Object: e.ID, Path: "spec.selector",
			Value: selector},
	}, true
}

// isUsed reports a Service something is meant to reach: it is exposed,
// called, or named after a running workload it misses.
func isUsed(ctx detection.Context, e inventory.Entity) bool {
	return len(serviceExposures(ctx, e.ID)) > 0 ||
		len(serviceCallers(ctx, e.ID)) > 0 ||
		kube.MissesNamesake(ctx.Model, e)
}

// labelsSynced reports whether every kind that can carry pod labels is
// watched. It asks about each kind, so all the missing ones are noted.
func labelsSynced(ctx detection.Context) bool {
	synced := ctx.SyncedFor(kube.KindPod, reasons.ServiceNoEndpoints)
	for _, kind := range kube.TemplateKinds() {
		synced = ctx.SyncedFor(kind, reasons.ServiceNoEndpoints) && synced
	}
	return synced
}

// allSelectedPending reports a Service whose selected pods all exist
// but are all Pending: they have no address, so the EndpointSlice is
// empty although the Service is not scaled to zero.
func allSelectedPending(
	ctx detection.Context, e inventory.Entity,
) bool {
	if ctx.Model == nil ||
		!ctx.SyncedFor(kube.KindPod, reasons.ServiceNoEndpoints) {
		return false
	}
	pods := kube.SelectedPods(ctx.Model, e)
	for _, id := range pods {
		pod, ok := ctx.Model.Entity(id)
		if !ok || text(pod, kube.AttrPhase) != "Pending" {
			return false
		}
	}
	return len(pods) > 0
}

// serviceCallers are the pods and workloads whose configuration calls
// the Service: its in-cluster users when nothing outside routes to it.
func serviceCallers(
	ctx detection.Context, service inventory.EntityID,
) []inventory.EntityID {
	return ctx.Model.Related(service, inventory.Calls, inventory.Incoming)
}

// calledOnlyAfterEdit reports a Service only its callers use whose
// selector or port was just edited: selectsNothing names that edit, so
// the plainer finding would hide it.
func calledOnlyAfterEdit(
	ctx detection.Context, id inventory.EntityID,
) bool {
	if len(serviceExposures(ctx, id)) > 0 {
		return false
	}
	_, edited := selectorEdit(ctx, id)
	return edited
}
