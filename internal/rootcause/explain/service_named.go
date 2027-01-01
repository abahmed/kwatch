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
	service, ok := v.calledServiceID(m[1], pod)
	if !ok {
		return clusterCall{}, false
	}
	if !v.s.Model.Exists(service) {
		return v.shortNamed(m[1], pod)
	}
	return clusterCall{service: service, port: port}, true
}

// calledServiceID resolves a host a pod's text names to the Service it
// reaches (clusterServiceID), or, when no such Service exists, to the
// one that governs a pod of that stable name. The Service gates the pod.
func (v *view) calledServiceID(
	host string, pod inventory.EntityID,
) (inventory.EntityID, bool) {
	service, ok := clusterServiceID(host, pod)
	if ok {
		v.gate(pod, service)
		if v.s.Model.Exists(service) {
			return service, true
		}
	}
	if governing, found := v.governingService(host, pod); found {
		return governing, true
	}
	return service, ok
}

// governingService is the existing Service that a pod's stable name
// falls under: from namespace shop, "redis-1-0.redis" and
// "redis-1-0.redis.shop" are a pod of the headless Service shop/redis.
func (v *view) governingService(
	host string, from inventory.EntityID,
) (inventory.EntityID, bool) {
	ns, name, ok := kube.PodServiceName(host, from.Namespace)
	if !ok {
		return inventory.EntityID{}, false
	}
	service := inventory.CoreID(kube.KindService, ns, name)
	v.gate(from, service)
	return service, v.s.Model.Exists(service)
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
