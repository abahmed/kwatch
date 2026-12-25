package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// callsAbsentService reports a failing pod that is configured to call a
// Service that does not exist, and whose error names no other host. Its
// lookups fail while the cluster DNS works, whatever words the resolver
// library uses ("Try again"), so they are no evidence against the DNS.
func (v *view) callsAbsentService(effect inventory.EntityID) bool {
	pod, ok := v.unitOf(effect)
	if !ok || !v.s.synced(kube.KindService) || v.dnsUnwell(pod) {
		return false
	}
	entity, _ := v.s.Model.Entity(pod)
	host := lookedUpHost(v.text(effect))
	return slices.ContainsFunc(kube.ServiceCalls(entity),
		func(call kube.ServiceRef) bool {
			v.gate(pod, call.Service)
			named, _ := clusterServiceID(host, pod)
			return v.namesMissingService(call.Service, pod) &&
				(host == "" || named == call.Service)
		})
}
