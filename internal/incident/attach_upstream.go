package incident

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A Service with no ready endpoints explains what calls it or waits for
// it, while the workload behind it, whose pods fail, explains the
// Service. The solver may choose both, and each would root an incident
// of its own: one failure told twice, the second time as the Service's
// own. The Service's empty endpoints only repeat that its pods fail: it
// is a step of its workload's failure, and its failures go where that
// workload's go.

// backendOf is the cause of the area that explains the Service blamed
// by cause i and blames the workload behind that Service; i itself when
// cause i blames no Service or no such cause was chosen.
func (a *areaPlacer) backendOf(i int) int {
	if up, ok := a.upstream[i]; ok {
		return up
	}
	if a.upstream == nil {
		a.upstream = map[int]int{}
	}
	a.upstream[i] = i
	service := a.area.Causes[i].Root
	if service.Kind != kube.KindService {
		return i
	}
	for j, other := range a.area.Causes {
		if j != i && slices.Contains(other.Covers, service) &&
			a.serves(service, causeRoot(a.s.Model, other.Root)) {
			a.upstream[i] = j
			break
		}
	}
	return a.upstream[i]
}

// serves reports a Service that selects the pods of workload.
func (a *areaPlacer) serves(service, workload inventory.EntityID) bool {
	w, ok := a.s.Model.Entity(workload)
	return ok && slices.Contains(kube.ServicesSelecting(a.s.Model, w),
		service)
}
