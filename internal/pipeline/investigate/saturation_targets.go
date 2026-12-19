package investigate

import (
	"sort"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Bounds of the dependency reads.
const (
	// maxSaturationWorkloads is how many called workloads one
	// investigation measures.
	maxSaturationWorkloads = 2
	// maxSaturationPods is how many of a workload's pods the queries
	// name; a workload with more is measured on its first ones.
	maxSaturationPods = 6
)

// saturationTarget is a workload behind a Service the incident's pods
// call, and the names of its pods.
type saturationTarget struct {
	workload inventory.EntityID
	pods     []string
}

// saturationTargets are the workloads behind the Services that the
// incident's pods are configured to call, in name order. A workload the
// incident already blames is measured too: saturation corroborates a
// failure as much as it explains a silent one.
func saturationTargets(
	model inventory.Reader, p incident.Incident,
) []saturationTarget {
	var out []saturationTarget
	seen := map[inventory.EntityID]bool{}
	for _, service := range calledServices(model, p) {
		for _, t := range backendWorkloads(model, service) {
			if !seen[t.workload] {
				seen[t.workload] = true
				out = append(out, t)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].workload.String() < out[j].workload.String()
	})
	return out[:min(len(out), maxSaturationWorkloads)]
}

// calledServices are the Services of the cluster that the pods of the
// incident are configured to call, each once, in name order.
func calledServices(
	model inventory.Reader, p incident.Incident,
) []inventory.EntityID {
	var out []inventory.EntityID
	seen := map[inventory.EntityID]bool{}
	for _, pod := range incidentPods(model, p) {
		e, ok := model.Entity(pod)
		if !ok {
			continue
		}
		for _, call := range kube.ServiceCalls(e) {
			if !seen[call.Service] && model.Exists(call.Service) {
				seen[call.Service] = true
				out = append(out, call.Service)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].String() < out[j].String()
	})
	return out
}

// backendWorkloads are the workloads that own the pods a Service
// selects, with those pods' names.
func backendWorkloads(
	model inventory.Reader, service inventory.EntityID,
) []saturationTarget {
	byOwner := map[inventory.EntityID][]string{}
	for _, link := range kube.Links(model, service) {
		if link.Type != inventory.Selects || link.To.Kind != kube.KindPod {
			continue
		}
		if owner, ok := topWorkload(model, link.To); ok {
			byOwner[owner] = append(byOwner[owner], link.To.Name)
		}
	}
	var out []saturationTarget
	for owner, pods := range byOwner {
		sort.Strings(pods)
		out = append(out, saturationTarget{workload: owner,
			pods: pods[:min(len(pods), maxSaturationPods)]})
	}
	return out
}

// topWorkload is the Deployment, StatefulSet or DaemonSet above a pod.
func topWorkload(
	model inventory.Reader, pod inventory.EntityID,
) (inventory.EntityID, bool) {
	id := pod
	for range maxOwnerHops {
		owner, ok := ownerOf(model, id)
		if !ok {
			break
		}
		id = owner
		if owner.Kind != kube.KindReplicaSet {
			return owner, owner != pod
		}
	}
	return inventory.EntityID{}, false
}
