package pipeline

import (
	"cmp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// withReach adds, to a decision about an incident that reaches an
// Ingress, a route or a Service, the addresses users reach it at. The
// writer reads them as data; it never reads the model.
func (a *announcer) withReach(d incident.Decision) incident.Decision {
	if d.Action == incident.Resolve || a.history == nil {
		return d
	}
	d.Facts.Reach = reachOf(a.history, d.Incident)
	return d
}

// reachOf lists the public addresses of the incident's Ingresses and
// routes, and of any address that leads to an affected Service or to a
// Service in front of the incident's pods, worst first: no ready
// endpoint, then the more specific path.
func reachOf(model inventory.Reader, p incident.Incident) []incident.Reach {
	sources, services, namespaces := reachTargets(model, p)
	var out []incident.Reach
	seen := map[string]bool{}
	for namespace := range namespaces {
		for _, addr := range kube.PublicAddresses(model, namespace) {
			r, ok := addressReach(model, addr, sources, services)
			key := r.Address() + "\x00" + addr.Source.String()
			if !ok || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, r)
		}
	}
	slices.SortFunc(out, compareReach)
	if len(out) > incident.MaxReach {
		out = out[:incident.MaxReach]
	}
	return out
}

// reachTargets are the Ingresses and routes (sources) and the Services
// the incident affects, and the namespaces they are in. A pod, a
// container or a workload affects the Services in front of its pods.
func reachTargets(model inventory.Reader, p incident.Incident) (
	sources, services map[inventory.EntityID]bool,
	namespaces map[string]bool,
) {
	sources = map[inventory.EntityID]bool{}
	services = map[inventory.EntityID]bool{}
	namespaces = map[string]bool{}
	ids := append([]inventory.EntityID{p.Root}, p.Impact...)
	for _, m := range p.Members {
		ids = append(ids, m.Entity)
	}
	seen, others := map[inventory.EntityID]bool{}, 0
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if id.Kind != kube.KindIngress && id.Kind != kube.KindIngressRoute &&
			id.Kind != kube.KindHTTPRoute && id.Kind != kube.KindService {
			if others++; others > maxReachOthers {
				continue
			}
		}
		switch id.Kind {
		case kube.KindIngress, kube.KindIngressRoute, kube.KindHTTPRoute:
			sources[id] = true
		case kube.KindService:
			services[id] = true
		default:
			for _, svc := range servicesBehind(model, id) {
				services[svc] = true
				namespaces[svc.Namespace] = true
			}
			continue
		}
		namespaces[id.Namespace] = true
	}
	return sources, services, namespaces
}

// maxReachOthers bounds the distinct objects other than Services and
// routes whose Services an incident's reach reads.
const maxReachOthers = 50

// maxBehindPods bounds the pods read for the Services in front of a
// workload.
const maxBehindPods = 20

// servicesBehind are the Services that select the pods of id: the pod
// itself, the pod of a container, or the pods a workload owns directly
// or through its ReplicaSets.
func servicesBehind(
	model inventory.Reader, id inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, pod := range podsBehind(model, id) {
		out = append(out, kube.SelectingServices(model, pod)...)
	}
	return out
}

func podsBehind(
	model inventory.Reader, id inventory.EntityID,
) []inventory.EntityID {
	switch {
	case id.Kind == kube.KindPod:
		return []inventory.EntityID{id}
	case id.Kind == kube.KindContainer:
		return model.Related(id, inventory.PartOf, inventory.Outgoing)
	case !incident.IsWorkload(id.Kind):
		return nil
	}
	var pods []inventory.EntityID
	for _, owned := range model.Related(id, inventory.OwnedBy,
		inventory.Incoming) {
		if owned.Kind == kube.KindReplicaSet {
			pods = append(pods, model.Related(owned, inventory.OwnedBy,
				inventory.Incoming)...)
		} else if owned.Kind == kube.KindPod {
			pods = append(pods, owned)
		}
	}
	return pods[:min(len(pods), maxBehindPods)]
}

// compareReach puts the addresses with no ready endpoint first, then
// the more specific path, then by address.
func compareReach(a, b incident.Reach) int {
	return cmp.Or(
		cmp.Compare(boolRank(b.Down()), boolRank(a.Down())),
		cmp.Compare(len(b.Path), len(a.Path)),
		strings.Compare(a.Address(), b.Address()))
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// cleanHost keeps a host as written (a wildcard stays "*.example.com")
// and refuses anything that is not one: credentials, a path or a query
// in a host never reach a message.
func cleanHost(host string) string {
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, "@?#/ \t") {
		return ""
	}
	return host
}

// cleanPath is "" for the root path and a path without its query.
func cleanPath(path string) string {
	path, _, _ = strings.Cut(path, "?")
	path, _, _ = strings.Cut(path, "#")
	if path == "/" || path == "" {
		return ""
	}
	return strings.TrimRight(path, "/")
}

// endpointCounts sums the ready and the non-terminating endpoints of
// the Service's slices.
func endpointCounts(
	model inventory.Reader, service inventory.EntityID,
) (ready, total int) {
	for _, id := range model.Related(service, inventory.Backs,
		inventory.Incoming) {
		slice, ok := model.Entity(id)
		if !ok {
			continue
		}
		up := numberAttr(slice, kube.AttrEndpointsReady)
		all := numberAttr(slice, kube.AttrEndpoints)
		leaving := numberAttr(slice, kube.AttrEndpointsTerminating)
		ready += int(up)
		total += int(all - leaving)
	}
	return ready, total
}

func numberAttr(e inventory.Entity, name string) float64 {
	attribute, ok := e.Attribute(name)
	if !ok {
		return 0
	}
	n, _ := attribute.Value.AsNumber()
	return n
}

// addressReach is the reach of one public address when it leads to an
// affected object: its Ingress or route is in the incident, or the
// Service it leads to is. An Ingress in the impact leads to its
// Services; only the addresses whose Service lost endpoints are told.
func addressReach(
	model inventory.Reader, addr kube.PublicAddress,
	sources, services map[inventory.EntityID]bool,
) (incident.Reach, bool) {
	service := inventory.CoreID(kube.KindService, addr.Source.Namespace,
		addr.Service)
	host := cleanHost(addr.Host)
	ready, total := endpointCounts(model, service)
	affected := services[service] ||
		(sources[addr.Source] && ready < total)
	if host == "" || !affected {
		return incident.Reach{}, false
	}
	return incident.Reach{Host: host, Path: cleanPath(addr.Path),
		Source: addr.Source, Ready: ready, Total: total}, true
}
