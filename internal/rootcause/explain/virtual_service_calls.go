package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A failing pod whose error names a Service of the cluster ("dial tcp
// redis:6379: connection refused") calls that Service. The words are
// only matched against the Services that exist and grouped by class
// (refused, unresolved, timed out); what the error means is never read.

// clusterCall is the in-cluster Service a failing pod's error names.
type clusterCall struct {
	service inventory.EntityID
	// port is the port the error names, 0 when it names none.
	port  int
	class detection.Mode
	// line is the error text the Service was read from, quoted as is.
	line string
	// cascade is set when no error names the Service: a liveness kill
	// that runs the readiness check stands for the call.
	cascade bool
	// mount is set when the Service is only the address of a volume
	// the pod mounts: the workloads behind it are blamed, never the
	// Service.
	mount bool
}

// serviceMentions find host names in error text, most precise first:
// "host='db', port=5432" (poolHost), "host:port" anywhere, then a host
// after the words that dial or look one up. Group 1 is the host.
var serviceMentions = []*regexp.Regexp{
	poolHost,
	regexp.MustCompile(`\b([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?):(\d{2,5})\b`),
	regexp.MustCompile(`(?:dial (?:tcp|udp)[46]?|lookup|connect to|` +
		`connecting to|://)\s?([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?)\b`),
	// "connect to remote host (10.96.0.4)", "server at "db" (10.96.0.4)"
	regexp.MustCompile(`\((\d{1,3}(?:\.\d{1,3}){3})\)`),
	// "GET orders failed", "connection timeout to orders": a bare name.
	regexp.MustCompile(`\b(?:(?:get|post|put|patch|delete|head|call|` +
		`calling|request) (?:to )?|time-?out to |timed out to |` +
		`refused (?:by|to) )([a-z][a-z0-9-]*(?:\.[a-z0-9-]+)*)\b`),
}

// callFailed is a call the program says failed, without saying how.
var callFailed = regexp.MustCompile(failtext.CallFailed)

// bracketedHost reads an IPv6 address with its port: "[fd00::1]:8080".
var bracketedHost = regexp.MustCompile(`\[([0-9a-f:]+)\]:(\d{2,5})\b`)

// ModeBackendsFailing is a pod behind a Service, or the workload that
// owns such pods, that fails while the effect calls the Service. A finer
// mode names the Service: "BackendsFailing.shop/redis".
const ModeBackendsFailing detection.Mode = "BackendsFailing"

// ModeBackendChanged is a workload behind a Service with no ready
// endpoint that changed inside the causal window, such as one scaled to
// zero. A finer mode names the Service like ModeBackendsFailing.
const ModeBackendChanged detection.Mode = "BackendChanged"

// callMemo holds what a solve reads from error text and policies: the
// Service each failing pod names and the call each policy blocks.
type callMemo struct {
	clusterCalls map[inventory.EntityID]clusterCall
	blocks       map[blockKey]blockedCall
	relabeled    map[inventory.EntityID]blockedCall
	meshBlocks   map[blockKey]meshBlock
	owners       map[inventory.EntityID][]inventory.EntityID
	addressIndex *addressIndex
	// dns holds what is read once per view about the cluster DNS.
	dns *dnsState
}

// callModes are the pseudo modes of what a failing pod's call depends
// on: a policy that blocks it, the Service it names, the workloads
// behind that Service.
func (v *view) callModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if kube.IsMeshPolicy(id) {
		return v.meshModes(id, effect, link)
	}
	switch id.Kind {
	case kube.KindNetworkPolicy:
		if modes := v.isolationModes(id, effect, link); len(modes) > 0 {
			return modes
		}
		return v.blockModes(id, effect, link)
	case kube.KindService:
		if modes := v.serviceDefectModes(id, effect, link); len(modes) > 0 {
			return modes
		}
		if modes := v.calledServiceModes(id, effect, link); len(modes) > 0 {
			return modes
		}
		if modes := v.peerModes(id, effect, link); len(modes) > 0 {
			return modes
		}
		return v.missingCalledModes(id, effect, link)
	}
	return v.calledBackendModes(id, effect, link)
}

// serviceCallRows say that a Service with no ready endpoints, or the
// pods behind it, explain the pods that fail calling it.
var serviceCallRows = []Row{
	{
		// The Service the error names has nothing to answer with: its
		// pods are gone, not ready or scaled to zero.
		Name: "called-service-no-endpoints",
		Cause: Side{Kind: kube.KindService,
			Modes: []detection.Mode{detection.ModeNoEndpoints}},
		Link:   LinkCalls,
		Effect: Side{Kind: kube.KindPod, Modes: callerOrMount},
		Prior:  0.6,
	},
	{
		// The pods behind the Service the error names, or the workload
		// that owns them, fail: the workload is the one cause of both.
		Name: RuleCalledServiceBackendsFailing,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeBackendsFailing}},
		Link:   LinkBacks,
		Effect: Side{Kind: kube.KindPod, Modes: callerOrMount},
		Prior:  0.7,
	},
	{
		// A workload behind the Service the error names was changed, such
		// as scaled to zero, and the Service has no ready endpoint left.
		Name: RuleCalledServiceBackendChanged,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeBackendChanged}},
		Link:   LinkBacks,
		Effect: Side{Kind: kube.KindPod, Modes: callerOrMount},
		Prior:  0.65,
	},
	backendNotReadyRow, notReadyBackendRow, backendSaturatedRow,
}

// serviceCallHops lead from a failing pod to the Service its error
// names, and to the workloads that own the pods behind that Service. The
// second hop skips the Service so a failing workload explains the caller
// directly.
func (v *view) serviceCallHops(pod inventory.EntityID) []hop {
	if !v.unitGate(pod) {
		return nil
	}
	call, ok := v.clusterCallOf(pod)
	if !ok {
		return nil
	}
	var out []hop
	if !call.mount && (!call.cascade || !v.backendsFailing(call.service)) {
		out = append(out, hop{link: LinkCalls, to: call.service})
	}
	own := rootcause.TopOwner(v.s.Model, pod)
	v.awaitBackends(pod, call.service)
	for _, owner := range v.backendOwners(call.service) {
		if owner != own {
			out = append(out, hop{link: LinkBacks, to: owner})
		}
	}
	return append(out, v.backendConfigHops(pod, call)...)
}

// maxBackendWorkloads bounds the workloads checked for selecting one
// Service.
const maxBackendWorkloads = 256

// workloadKinds are the controllers whose pods a Service may select.
var workloadKinds = []inventory.Kind{
	kube.KindDeployment, kube.KindStatefulSet, kube.KindDaemonSet}

// backendOwners are the workloads behind a Service: the owners of the
// pods it selects and, when it has no ready endpoint, the workloads
// whose pod template it selects, which exist even when scaled to zero.
func (v *view) backendOwners(service inventory.EntityID) []inventory.EntityID {
	if cached, ok := v.owners[service]; ok {
		return cached
	}
	if v.owners == nil {
		v.owners = map[inventory.EntityID][]inventory.EntityID{}
	}
	out := v.ownersOfPods(service)
	if v.noReadyEndpoints(service) {
		out = append(out, v.selectingWorkloads(service, out)...)
		out = append(out, v.leftWorkloads(service, out)...)
	}
	v.owners[service] = out
	return out
}

// ownersOfPods are the owners of the pods the Service selects.
func (v *view) ownersOfPods(service inventory.EntityID) []inventory.EntityID {
	seen := map[inventory.EntityID]bool{}
	var out []inventory.EntityID
	for _, backend := range sortedKeys(v.selected(service)) {
		owner := rootcause.TopOwner(v.s.Model, backend)
		if owner != backend && !seen[owner] {
			seen[owner] = true
			out = append(out, owner)
		}
	}
	return out
}

// selectingWorkloads are the workloads of the Service's namespace whose
// pod template it selects, other than the known ones.
func (v *view) selectingWorkloads(
	service inventory.EntityID, known []inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	checked := 0
	for _, kind := range workloadKinds {
		for _, id := range v.s.Model.EntitiesIn(kind, service.Namespace) {
			workload, ok := v.s.Model.Entity(id)
			if checked++; !ok || checked > maxBackendWorkloads ||
				containsID(known, id) {
				continue
			}
			if containsID(kube.ServicesSelecting(v.s.Model, workload),
				service) {
				out = append(out, id)
			}
		}
	}
	return out
}

// clusterCallOf is the Service the failing pod of id names in its
// errors.
func (v *view) clusterCallOf(id inventory.EntityID) (clusterCall, bool) {
	unit, ok := v.unitOf(id)
	if !ok {
		return v.loggedCallOf(id)
	}
	if cached, ok := v.clusterCalls[unit]; ok {
		return cached, cached.line != ""
	}
	if v.clusterCalls == nil {
		v.clusterCalls = map[inventory.EntityID]clusterCall{}
	}
	var found clusterCall
	for _, f := range v.unitFindingsIn(unit, stalledFailures) {
		for _, text := range v.callTexts(f) {
			if call, ok := v.serviceIn(text, unit); ok {
				found = call
				break
			}
		}
		if found.line != "" {
			break
		}
	}
	if found.line == "" {
		found, _ = v.probeCommandCall(unit)
	}
	if found.line == "" {
		found, _ = v.cascadeCall(unit)
	}
	if found.line == "" {
		found, _ = v.mountCall(unit)
	}
	v.clusterCalls[unit] = found
	return found, found.line != ""
}

// serviceIn finds the existing Service a failed call's text names.
// Every Service the text could name is a gate of the pod: one created
// later changes the walk.
func (v *view) serviceIn(
	text string, pod inventory.EntityID,
) (clusterCall, bool) {
	lower := strings.ToLower(text)
	class := endpointClass(lower)
	if class == "" && callDenied.MatchString(lower) {
		class = endpointDenied
	}
	if class == "" && callFailed.MatchString(lower) {
		class = endpointUnreachable
	}
	if class == "" {
		return v.aliasLookup(lower, text, pod)
	}
	if dnsServerFailure.MatchString(lower) {
		return clusterCall{}, false
	}
	if noInstance.MatchString(lower) {
		return v.instancelessCall(lower, text, pod)
	}
	return v.mentionedService(lower, class, text, pod)
}

// mentionedService is the existing Service the lower-cased text names.
func (v *view) mentionedService(
	lower string, class detection.Mode, text string, pod inventory.EntityID,
) (clusterCall, bool) {
	ported := map[string]bool{}
	for _, mention := range append(
		[]*regexp.Regexp{bracketedHost}, serviceMentions...) {
		for _, m := range mention.FindAllStringSubmatch(lower, -1) {
			if len(m) > 2 {
				ported[m[1]] = true
			} else if ported[m[1]] {
				// The same host was read with its port already.
				continue
			}
			call, ok := v.serviceNamed(m, pod)
			if ok {
				call.class, call.line = class, text
				return call, true
			}
		}
	}
	return v.configuredCall(lower, class, text, pod)
}

// calledServiceModes is the pseudo mode of a Service the effect's error
// names: no ready endpoints, read from its EndpointSlices.
func (v *view) calledServiceModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkCalls {
		return nil
	}
	call, ok := v.clusterCallOf(effect)
	if !ok || call.service != id || v.aliasService(id) ||
		!v.noReadyEndpoints(id) || v.backendChanged(id) ||
		v.backendAtZero(id) || v.backendsNotReady(id) {
		return nil
	}
	return pseudoFailing(detection.ModeNoEndpoints)
}

// calledBackendModes is the pseudo mode of a pod behind the Service the
// effect's error names, or of the workload owning such a pod, when that
// pod fails. It is read from the pods, not from the workload's own
// findings, which come later than its pods' failures.
func (v *view) calledBackendModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if modes := v.gatewayBackendModes(id, effect, link); len(modes) > 0 {
		return modes
	}
	if modes := v.relabeledModes(id, effect, link); len(modes) > 0 {
		return modes
	}
	call, ok := v.callOrWait(id, effect)
	if !ok || link != LinkBacks {
		return nil
	}
	named := namedService(call.service)
	if v.heldAtZero(id) && v.backendAtZero(call.service) {
		return pseudoFailing(ModeBackendAtZero + named)
	}
	if id.Kind != kube.KindPod && len(v.changesOf(id)) > 0 &&
		v.noReadyEndpoints(call.service) {
		return pseudoFailing(ModeBackendChanged + named)
	}
	if mode := v.answersBadlySince(id, effect, call); mode != "" {
		return pseudoFailing(mode + named)
	}
	if v.joinedAndRefuses(id, effect, call) {
		return pseudoFailing(ModeBackendJoined + named)
	}
	if modes := v.backendConfigModes(id, effect, call); len(modes) > 0 {
		return modes
	}
	if v.backendFails(id, call.service) {
		return pseudoFailing(ModeBackendsFailing + named)
	}
	if modes := v.notReadyBackendMode(id, effect, call.service,
		named); len(modes) > 0 {
		return modes
	}
	return v.evidenceModes(id, effect, link)
}

// backendFails reports a failing pod behind service that id is or owns.
func (v *view) backendFails(id, service inventory.EntityID) bool {
	backends := v.selected(service)
	pods := []inventory.EntityID{id}
	if id.Kind != kube.KindPod {
		pods = rootcause.OwnedPods(v.s.Model, id)
	}
	for _, pod := range pods {
		if backends[pod] && v.unitFailing(pod) && !v.onlyWaitsForCall(pod) {
			return true
		}
	}
	return false
}
