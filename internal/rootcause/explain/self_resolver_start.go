package explain

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ResolverStartWindow is how soon after its pod started a failure must
// begin for the pod's own resolver to explain an error that names
// nothing. Settings that ran that long without the failure, such as a
// database link that worked for half an hour, did not cause it: the
// resolver was the same before. A setting a release changed starts new
// pods, so it begins with them too.
const ResolverStartWindow = 5 * time.Minute

// asksClusterDNS reports a resolver value whose name servers include the
// address of a cluster DNS Service: a pod with dnsPolicy None that lists
// it (to tune ndots or search domains) asks the cluster DNS.
func (v *view) asksClusterDNS(resolver string) bool {
	servers := kube.ResolverServers(resolver)
	if len(servers) == 0 {
		return false
	}
	for _, svc := range kube.DNSServices(v.s.Model) {
		e, ok := v.s.Model.Entity(svc)
		ip := attrText(e, kube.AttrClusterIP)
		if ok && ip != "" && slices.Contains(servers, ip) {
			return true
		}
	}
	return false
}

// failedFromStart reports a pod whose failure began within
// ResolverStartWindow of its start.
func (v *view) failedFromStart(pod inventory.Entity) bool {
	started, ok := attrTime(pod, kube.AttrStartTime)
	if !ok {
		started, ok = attrTime(pod, kube.AttrCreated)
	}
	began := v.unitStart(pod.ID)
	return ok && began.ok &&
		!began.t.After(started.Add(ResolverStartWindow))
}
