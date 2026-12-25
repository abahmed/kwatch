package explain

import (
	"strconv"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// serviceNamed resolves one regexp match (host, optional port) to an
// existing Service; port 53 is a DNS query, never a Service call.
func (v *view) serviceNamed(
	m []string, pod inventory.EntityID,
) (clusterCall, bool) {
	if len(m) > 2 && m[2] == "53" {
		return clusterCall{}, false
	}
	port := 0
	if len(m) > 2 {
		port, _ = strconv.Atoi(m[2])
	}
	if service, ok := v.serviceAtAddress(m[1], port, pod); ok {
		return clusterCall{service: service, port: port}, true
	}
	service, ok := clusterServiceID(m[1], pod)
	if !ok {
		return clusterCall{}, false
	}
	v.gate(pod, service)
	if !v.s.Model.Exists(service) {
		return v.shortNamed(m[1], pod)
	}
	return clusterCall{service: service, port: port}, true
}

// shortNamed is the Service of another namespace a log calls by its bare
// name: the only one of that name the pod is configured to call.
func (v *view) shortNamed(
	name string, pod inventory.EntityID,
) (clusterCall, bool) {
	entity, ok := v.s.Model.Entity(pod)
	if !ok {
		return clusterCall{}, false
	}
	var found clusterCall
	for _, ref := range kube.ServiceCalls(entity) {
		if ref.Service.Name != name || ref.Service == found.service {
			continue
		}
		if found.service.Name != "" || !v.s.Model.Exists(ref.Service) {
			return clusterCall{}, false
		}
		found = clusterCall{service: ref.Service, port: ref.Port}
	}
	return found, found.service.Name != ""
}

// aliasLookup is the ExternalName Service that a lookup which failed
// without saying why (failtext.LookupFailed) was for. The
// name of any other Service resolves whatever happens to its pods, so
// there the words speak of the DNS; an alias resolves only while its
// target does.
func (v *view) aliasLookup(
	lower, text string, pod inventory.EntityID,
) (clusterCall, bool) {
	if !unsaidLookup.MatchString(lower) {
		return clusterCall{}, false
	}
	call, ok := v.mentionedService(lower, endpointUnresolved, text, pod)
	if !ok || !v.aliasService(call.service) {
		return clusterCall{}, false
	}
	return call, true
}
