package explain

import (
	"slices"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// dnsWorkloadHops lead from the workload that serves the cluster DNS,
// of any kind (see kube.DNSServerPods), to the cluster DNS.
// Its pods run but never pass readiness when the cluster DNS is down,
// so the Deployment's own never-ready finding belongs to the DNS outage
// too, not to a second incident.
func (v *view) dnsWorkloadHops(id inventory.EntityID) []hop {
	if dnsWorkloadKinds[id.Kind] && v.dnsNow().workloads[id] {
		return []hop{{link: LinkContains, to: kube.ClusterDNS}}
	}
	return nil
}

// dnsState is the cluster DNS as one view sees it. Finding its servers
// reads the pods and labels of a namespace, and every failure asks, so
// it is read once per view.
type dnsState struct {
	servers []inventory.EntityID
	serves  map[inventory.EntityID]bool
	// workloads, of any kind, run the servers.
	workloads map[inventory.EntityID]bool
	unwell    bool
}

// dnsNow is the state of the cluster DNS, computed on first use.
func (v *view) dnsNow() *dnsState {
	if v.dns != nil {
		return v.dns
	}
	d := &dnsState{servers: kube.DNSServerPods(v.s.Model),
		serves:    map[inventory.EntityID]bool{},
		workloads: map[inventory.EntityID]bool{}}
	for _, server := range d.servers {
		d.serves[server] = true
		if top := kube.TopOwner(v.s.Model, server); top != server {
			d.workloads[top] = true
		}
	}
	d.unwell = v.failing(kube.ClusterDNS) ||
		slices.ContainsFunc(d.servers, v.dnsServerDown)
	v.dns = d
	return d
}

// dnsServerDown reports a DNS server that fails, or is not ready yet
// without a finding: it may be down before its failure has lasted long
// enough to be one.
func (v *view) dnsServerDown(server inventory.EntityID) bool {
	if len(v.s.Findings[server]) > 0 && v.unitFailing(server) {
		return true
	}
	ready, known := v.s.Model.Attribute(server, kube.AttrReady)
	isReady, _ := ready.Value.AsBool()
	return known && !isReady
}

// dnsServers are the pods that serve the cluster DNS, sorted.
func (v *view) dnsServers() []inventory.EntityID {
	return v.dnsNow().servers
}

// dnsServer reports whether a pod serves the cluster DNS, found
// through the DNS Service (see kube.DNSServerPods).
func (v *view) dnsServer(pod inventory.EntityID) bool {
	return v.dnsNow().serves[pod]
}

// dnsWorkloadKinds are the kinds that can run the cluster DNS.
var dnsWorkloadKinds = map[inventory.Kind]bool{
	kube.KindDeployment: true, kube.KindDaemonSet: true,
	kube.KindStatefulSet: true, kube.KindReplicaSet: true,
}
