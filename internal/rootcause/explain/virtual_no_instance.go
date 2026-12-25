package explain

import (
	"regexp"
	"slices"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A client-side load balancer that found no instance of the service it
// calls says so, and most do not say which service. The cluster does
// when one Service alone lost its last ready endpoint at that time.

var noInstance = regexp.MustCompile(failtext.NoInstance)

// instanceOf is the service such a line names, when it does. Group 1.
var instanceOf = regexp.MustCompile(`\bfor (?:the )?` +
	`(?:service|client):? ([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?)`)

// instancelessCall is the Service a call that found no instance was for:
// the one the text names, else the only one that can be meant.
func (v *view) instancelessCall(
	lower, text string, pod inventory.EntityID,
) (clusterCall, bool) {
	if call, ok := v.mentionedService(lower, endpointErring, text,
		pod); ok {
		return call, true
	}
	call := clusterCall{class: endpointErring, line: text}
	if m := instanceOf.FindStringSubmatch(lower); m != nil {
		service, ok := clusterServiceID(m[1], pod)
		if ok {
			v.gate(pod, service)
		}
		call.service = service
		return call, ok && v.s.Model.Exists(service)
	}
	service, ok := v.onlyEmptyService(pod)
	call.service = service
	return call, ok
}

// onlyEmptyService is the one Service such a call can have been for: it
// lost its last ready endpoint when the call began to fail, no other of
// the pod's namespace is empty, and none elsewhere emptied then. A
// workload parked long ago does not explain a call that fails since
// today. Two leave it open: none is named.
func (v *view) onlyEmptyService(
	pod inventory.EntityID,
) (inventory.EntityID, bool) {
	own := rootcause.TopOwner(v.s.Model, pod)
	found := map[inventory.EntityID]inventory.EntityID{}
	recent := false
	for _, service := range v.emptyServices() {
		near := service.Namespace == pod.Namespace
		for _, owner := range v.backendOwners(service) {
			emptied := v.emptiedLately(owner)
			// The caller's own Service is not what it calls.
			if owner == own || !near && !emptied {
				continue
			}
			v.gate(pod, owner)
			// Several Services of one workload are one place to call.
			if _, known := found[owner]; !known {
				found[owner] = service
			}
			recent = near && emptied
		}
	}
	if len(found) != 1 || !recent {
		return inventory.EntityID{}, false
	}
	for _, service := range found {
		return service, true
	}
	return inventory.EntityID{}, false
}

// emptyServices are, once per solve, the Services of the cluster without
// a ready endpoint.
func (v *view) emptyServices() []inventory.EntityID {
	if v.empty != nil {
		return v.empty
	}
	v.empty = []inventory.EntityID{}
	services := v.s.Model.Entities(kube.KindService)
	sortIDs(services)
	for _, service := range services {
		if v.noReadyEndpoints(service) {
			v.empty = append(v.empty, service)
		}
	}
	return v.empty
}

// emptiedLately reports a workload that was changed, or whose pods began
// to fail, inside the window of the failure being explained.
func (v *view) emptiedLately(workload inventory.EntityID) bool {
	if len(v.changesOf(workload)) > 0 {
		return true
	}
	from := v.changeFrom(workload)
	for _, pod := range rootcause.OwnedPods(v.s.Model, workload) {
		if slices.ContainsFunc(v.unitFindingsIn(pod, stalledFailures),
			func(f detection.Finding) bool { return !f.Since.Before(from) }) {
			return true
		}
	}
	return false
}
