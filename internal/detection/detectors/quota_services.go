package detectors

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// missingServiceWait is how long a workload may run without the Service
// others call it by: objects applied together do not appear at once.
const missingServiceWait = 2 * time.Minute

// serviceQuotas are the resource names a quota limits Services by.
var serviceQuotas = []string{"services", "count/services"}

// serviceLeftOut finds a Service a full quota left no room for. A
// refused Service leaves no event: only the client that asked is told.
// Three facts together show it: the quota admits no further Service, a
// running pod is configured to call one that does not exist, and the
// workload of that name runs in the quota's namespace with no Service.
func serviceLeftOut(
	ctx detection.Context, quota inventory.Entity, exhausted string,
) (service, caller inventory.EntityID, ok bool) {
	full := strings.Split(exhausted, ",")
	if !slices.ContainsFunc(serviceQuotas, func(name string) bool {
		return slices.Contains(full, name)
	}) || !ctx.Synced(kube.KindService) {
		return service, caller, false
	}
	for _, pod := range ctx.Model.EntitiesIn(
		kube.KindPod, quota.ID.Namespace) {
		e, exists := ctx.Model.Entity(pod)
		// The wait comes first: it asks to look again at its end.
		if !exists || !sustained(ctx, "service-left-out",
			timestamp(e, kube.AttrCreated), missingServiceWait) ||
			text(e, kube.AttrPhase) != "Running" {
			continue
		}
		for _, call := range kube.ServiceCalls(e) {
			if call.Service.Namespace == quota.ID.Namespace &&
				!ctx.Model.Exists(call.Service) &&
				runsUnserved(ctx, call.Service) {
				return call.Service, inventory.TopOwner(ctx.Model, pod),
					true
			}
		}
	}
	return service, caller, false
}

// runsUnserved reports a workload with the name of the missing Service,
// with pods, that no Service selects.
func runsUnserved(
	ctx detection.Context, service inventory.EntityID,
) bool {
	for _, kind := range []inventory.Kind{kube.KindDeployment,
		kube.KindStatefulSet, kube.KindDaemonSet} {
		id := inventory.CoreID(kind, service.Namespace, service.Name)
		if e, ok := ctx.Model.Entity(id); ok &&
			len(kube.OwnedPods(ctx.Model, id)) > 0 {
			return len(kube.ServicesSelecting(ctx.Model, e)) == 0
		}
	}
	return false
}
