package incident

import (
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// memberPods are the pods the incident's findings are about, a
// container's finding counted for its pod.
func memberPods(
	model inventory.Reader, p *Incident,
) map[inventory.EntityID]bool {
	out := map[inventory.EntityID]bool{}
	for key := range p.Members {
		if pod, ok := rootcause.PodOf(model, key.Entity); ok {
			out[pod] = true
		}
	}
	return out
}

// stillServing are the Services in the impact that have a ready pod
// outside the failure, and the Ingresses whose every Service is one of
// them: losing one pod of three is not an outage. A Service with a
// finding of its own that is more than fewer ready backends (a wrong
// port, no endpoints) does not count.
func stillServing(
	model inventory.Reader, p *Incident,
) []inventory.EntityID {
	if model == nil {
		return nil
	}
	failing := memberPods(model, p)
	broken := map[inventory.EntityID]bool{p.Root: true}
	for key, s := range p.Members {
		if s.Reason != reasons.ServiceBackendsDegraded {
			broken[key.Entity] = true
		}
	}
	serves := func(service inventory.EntityID) bool {
		return service.Kind == kube.KindService && !broken[service] &&
			hasReadyPod(model, service, failing)
	}
	var out []inventory.EntityID
	for _, id := range p.Impact {
		if refusedWhileFull(model, p, id) || serves(id) ||
			id.Kind == kube.KindIngress && !broken[id] &&
				allRoutesServe(model, id, serves) {
			out = append(out, id)
		}
	}
	return out
}

// refusedWhileFull reports a workload that a quota or a limit range
// refuses new pods, while the pods it has cover its desired count: its
// rollout is stuck and nothing is down.
func refusedWhileFull(
	model inventory.Reader, p *Incident, id inventory.EntityID,
) bool {
	if p.Root.Kind != kube.KindQuota &&
		p.Root.Kind != kube.KindLimitRange {
		return false
	}
	desired, ready, ok := ReplicasOf(model, id)
	return ok && desired > 0 && ready >= desired
}

func hasReadyPod(
	model inventory.Reader, service inventory.EntityID,
	failing map[inventory.EntityID]bool,
) bool {
	for _, slice := range model.Related(
		service, inventory.Backs, inventory.Incoming,
	) {
		for _, pod := range model.Related(
			slice, inventory.RoutesTo, inventory.Outgoing,
		) {
			if !failing[pod] && podReady(model, pod) {
				return true
			}
		}
	}
	return false
}

func allRoutesServe(
	model inventory.Reader, ingress inventory.EntityID,
	serves func(inventory.EntityID) bool,
) bool {
	services := model.Related(ingress, inventory.RoutesTo,
		inventory.Outgoing)
	for _, service := range services {
		if !serves(service) {
			return false
		}
	}
	return len(services) > 0
}
