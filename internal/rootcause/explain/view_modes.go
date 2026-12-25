package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// The health modes of each kind of entity a cause can be.

// changeModes turns recent changes into pseudo modes. The change of a
// controller whose owner also changed belongs to the owner's rollout
// (a Deployment edit creates a ReplicaSet), so only the owner keeps it.
// A change made after effect began to fail is left out unless the link
// is the workload's own or id is a node (see changeCutoff).
func (v *view) changeModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if v.ownerChanged(id) {
		return nil
	}
	cutoff := v.changeCutoff(id, effect, link)
	var out []modeHealth
	terminating := v.namespaceTerminating(id.Namespace)
	for _, change := range v.changesOf(id) {
		if terminating && change.Deleted {
			// A namespace deletion removes its objects on purpose.
			continue
		}
		if cutoff.ok && change.At.After(cutoff.t) ||
			v.innocentChange(id, effect, link, change) {
			continue
		}
		if link == LinkUses && v.loadedByRestart(id, effect) {
			out = append(out, modeHealth{mode: ModeLoadedByRestart,
				health: detection.Failing, pseudo: true})
		}
		out = append(out, modeHealth{mode: changeMode(change),
			health: detection.Failing, pseudo: true})
	}
	return out
}

// innocentChange reports a change of id that cannot have broken effect:
// its own creation, one that repeats an earlier failure or is too old,
// one that is no rollout, or a restart that only loaded a config.
func (v *view) innocentChange(
	id, effect inventory.EntityID, link LinkType, change inventory.Change,
) bool {
	return change.Created && v.ownCreation(id, effect) ||
		v.repeatsEarlierFailure(id, change) ||
		v.tooOldFor(id, effect, change) ||
		link == LinkOwns && v.notRollout(id, effect, change) ||
		v.onlyLoadedConfig(id, change) ||
		v.restartMetOutage(effect, change)
}

// changeCutoff is the latest a change of id may be made and still count
// as a possible cause of effect: the moment effect began to fail, with
// the slack for clock skew. A change made after the failures began is a
// fix attempt, not what broke them. Nothing is cut when the effect has
// no known start. A node is exempt, since its conditions and taints are
// written as it breaks, and so is the workload's own link, which
// selfMatch dates itself.
func (v *view) changeCutoff(
	id, effect inventory.EntityID, link LinkType,
) timeValue {
	if link == LinkSelf || id.Kind == kube.KindNode ||
		id.Kind == kube.KindZone || id.Kind == kube.KindNodePool {
		return timeValue{}
	}
	first := v.earliestSince([]inventory.EntityID{effect})
	if !first.ok {
		return timeValue{}
	}
	return timeValue{t: first.t.Add(TemporalSlack), ok: true}
}

// changedAfterOnset reports a change of id inside the window that was
// made after effect began to fail, and so was cut by changeCutoff.
func (v *view) changedAfterOnset(id, effect inventory.EntityID) bool {
	cutoff := v.changeCutoff(id, effect, "")
	if !cutoff.ok {
		return false
	}
	for _, change := range v.changesOf(id) {
		if change.At.After(cutoff.t) {
			return true
		}
	}
	return false
}

// ownerChanged reports whether an owner of id changed in the window.
func (v *view) ownerChanged(id inventory.EntityID) bool {
	for _, owner := range rootcause.OwnerChain(v.s.Model, id) {
		for _, change := range v.changesOf(owner) {
			if changeMode(change) != ModeScaled {
				return true
			}
		}
	}
	return false
}

// changeMode names a change: a creation, a scale or a spec change.
func changeMode(change inventory.Change) detection.Mode {
	if change.Created {
		return ModeCreated
	}
	if change.Deleted {
		return ModeDeleted
	}
	if len(change.Fields) == 0 {
		return ModeChanged
	}
	if reachOf(change) == reachCount {
		return ModeScaled
	}
	return ModeSpecChanged
}

// virtualModes are the pseudo modes of absent and virtual entities.
func (v *view) virtualModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if modes, ok := v.objectModes(id, effect, link); ok {
		return modes
	}
	for _, modesOf := range []func(
		id, effect inventory.EntityID, link LinkType,
	) []modeHealth{
		v.disruptorModes, preemptionModes, v.storeRefusesModes,
		v.namedModes, v.failingUnitModes, v.sharedServiceModes,
		v.dnsServingModes, v.nodeGoneModes,
	} {
		if modes := modesOf(id, effect, link); len(modes) > 0 {
			return modes
		}
	}
	switch id.Kind {
	case kube.KindZone, kube.KindNodePool:
		return v.groupModes(id)
	case kindAPIServer:
		return v.leadershipModes(effect)
	case kube.KindPVC:
		if modes := v.claimModes(id, effect, link); len(modes) > 0 {
			return modes
		}
	case KindScheduling:
		return pseudoFailing(ModeRejectsNodes)
	case KindExternalEndpoint, KindFailureSignature, kube.KindClusterEgress:
		return v.calledModes(id, effect, link)
	case kube.KindService:
		if modes := v.backendModes(id, effect, link); len(modes) > 0 {
			return modes
		}
	}
	if modes := v.servedBackendModes(id, effect, link); len(modes) > 0 {
		return modes
	}
	if modes := v.callModes(id, effect, link); len(modes) > 0 {
		return modes
	}
	if modes := v.missingModes(id, effect, link); len(modes) > 0 {
		return modes
	}
	return v.keyMissingModes(id, effect, link)
}

// sharedServiceModes are the pseudo modes of the cluster services every
// workload uses, read from the effect's own error: its registry, DNS and
// metrics API.
func (v *view) sharedServiceModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	switch id.Kind {
	case kube.KindRegistry:
		if class, ok := v.registryClass(effect, id.Name); ok {
			return pseudoFailing(class)
		}
	case kube.KindNode:
		if link == LinkRunsOn && v.pullThrottledOnNode(effect) {
			return pseudoFailing(ModePullThrottled)
		}
	case kindClusterDNS:
		if v.resolutionFailing(effect, link) &&
			!(link == LinkResolvesVia && v.dnsServersReady()) {
			return pseudoFailing(ModeResolution)
		}
	case kube.KindAPIService:
		if link == LinkServedBy && hasSignal(SignalMetricsAPI,
			v.text(effect)) {
			return pseudoFailing(ModeMetricsUnserved)
		}
	case kindResourceClaim:
		return v.claimUnallocatedModes(id, effect, link)
	}
	return nil
}

// groupModes is ModeMembersFailing for a zone or pool with several
// broken nodes. A booting group has young nodes that fail while they
// come up: that is the boot, not a failing group. One failing node is
// that node's problem, not its group's.
func (v *view) groupModes(group inventory.EntityID) []modeHealth {
	if v.membersFailing(group) < MinGroupMembersFailing {
		return nil
	}
	if left := kube.GroupBootRemaining(
		v.s.Model, group, v.s.Now); left > 0 {
		v.decidesAt(v.s.Now.Add(left))
		return nil
	}
	return pseudoFailing(ModeMembersFailing)
}

// backendModes are the pseudo modes of a webhook's backend Service, read
// from the webhook's own finding: the Service does not exist, or it has
// no ready endpoints. A Service scaled to zero has no finding of its own,
// so the webhooks behind it would each be a root; with these modes the
// Service is the one root they share, and the rows that use them ask for
// more than one webhook before inferring it.
func (v *view) backendModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkServedBy ||
		!(isAdmissionKind(effect.Kind) || effect.Kind == kube.KindAPIService) {
		return nil
	}
	if !v.s.Model.Exists(id) {
		return pseudoFailing(ModeMissing)
	}
	for _, m := range findingModes(v.s.Findings[effect]) {
		if m.mode == detection.ModeWebhookNoEndpoints {
			return pseudoFailing(detection.ModeNoEndpoints)
		}
	}
	return nil
}

func isAdmissionKind(kind inventory.Kind) bool {
	for _, k := range admitKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// missingModes is ModeMissing for an object named by reference (used,
// mounted or routed to) that does not exist. An object the control
// plane publishes into a namespace created moments ago is only late
// (kube.BootstrapPending).
func (v *view) missingModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if (link != LinkUses && link != LinkMounts && link != LinkRoutesTo) ||
		v.s.Model.Exists(id) || v.spelledWithoutGroup(id) ||
		v.toolNotMissing(id) || v.onlyCertificate(id, effect) ||
		v.schedulerSaysOtherwise(id, effect) ||
		v.namespaceTerminating(id.Namespace) {
		return nil
	}
	if left := kube.BootstrapPending(
		v.s.Model, id, v.s.Now); left > 0 {
		v.decidesAt(v.s.Now.Add(left))
		return nil
	}
	return pseudoFailing(ModeMissing)
}

// spelledWithoutGroup reports a reference that names a kind and no API
// group when an object of that kind and name exists in a group: the
// reference is not dangling, only its group was left out (an issuerRef
// of a custom resource, a store of an operator kwatch has no data on).
func (v *view) spelledWithoutGroup(id inventory.EntityID) bool {
	return id.Group == "" && v.groupedNames(id.Kind, id.Namespace)[id.Name]
}

// kindPlace is a kind in a namespace.
type kindPlace struct {
	kind      inventory.Kind
	namespace string
}

// groupedNames are the names of the objects of kind in namespace that
// live in an API group, memoised per view: one lookup per reference
// would copy and sort the whole namespace each time.
func (v *view) groupedNames(
	kind inventory.Kind, namespace string,
) map[string]bool {
	key := kindPlace{kind: kind, namespace: namespace}
	if names, ok := v.grouped[key]; ok {
		return names
	}
	names := map[string]bool{}
	for _, other := range v.s.Model.EntitiesIn(kind, namespace) {
		if other.Group != "" {
			names[other.Name] = true
		}
	}
	if v.grouped == nil {
		v.grouped = map[kindPlace]map[string]bool{}
	}
	v.grouped[key] = names
	return names
}

// namespaceTerminating reports a namespace being deleted: what it held
// is removed on purpose, so an object missing from it is not a cause.
func (v *view) namespaceTerminating(namespace string) bool {
	if namespace == "" {
		return false
	}
	ns, ok := v.s.Model.Entity(
		inventory.CoreID(kube.KindNamespace, "", namespace))
	return ok && (attrText(ns, kube.AttrPhase) == "Terminating" ||
		attrBool(ns, kube.AttrDeleting))
}

// objectModes are the pseudo modes of kinds whose state is read from
// the object together with the effect's error text: admission webhooks
// and the storage chain. ok is false for every other kind.
func (v *view) objectModes(
	id, effect inventory.EntityID, link LinkType,
) (modes []modeHealth, ok bool) {
	if modes, ok := v.refusalModes(id, effect, link); ok {
		return modes, true
	}
	if modes, ok := v.finalizerModes(id, effect, link); ok {
		return modes, true
	}
	if modes, ok := v.addressHolderModes(id, effect, link); ok {
		return modes, true
	}
	return v.storageModes(id, effect, link)
}

// membersFailing counts the broken nodes of a zone or pool. A node
// under strain, with a CPU stall or high usage, is not a broken node:
// two strained nodes do not make their pool fail as a whole, and a
// pool blamed for them would take over every workload incident on
// those nodes and hand them back when the strain passes.
func (v *view) membersFailing(group inventory.EntityID) int {
	count := 0
	for _, node := range v.s.Model.Related(
		group, inventory.PartOf, inventory.Incoming,
	) {
		if v.broken(node) &&
			(group.Kind != kube.KindZone || !v.outOfResources(node)) {
			count++
		}
	}
	return count
}

// outOfResources reports a node under memory, disk or process pressure.
// What runs on it used that up, and a heartbeat that stops after it is
// the same story: no zone does that to its nodes. A pool may: its nodes
// share the size of their disk and memory.
func (v *view) outOfResources(node inventory.EntityID) bool {
	return v.hasMode(node, pressureModes)
}

var pressureModes = []detection.Mode{detection.ModeMemoryPressure,
	detection.ModeDiskPressure, detection.ModePIDPressure}

// broken reports whether id has a failing finding, one that says it
// does not do its job: not ready, under pressure, its network
// unavailable. A degraded finding, such as a CPU stall or high usage,
// does not count.
func (v *view) broken(id inventory.EntityID) bool {
	for _, f := range v.s.Findings[id] {
		if f.Health == detection.Failing {
			return true
		}
	}
	return false
}

// claimModes is the pseudo mode of a claim that pins the effect pod to
// a zone it cannot be placed in; nothing otherwise.
func (v *view) claimModes(
	claim, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkMounts || !v.pinnedClaim(claim, effect) {
		return nil
	}
	return pseudoFailing(ModeVolumePinned)
}
