package explain

import (
	"regexp"
	"slices"
	"strings"
	"time"

	storagev1 "k8s.io/api/storage/v1"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// unboundModes are the modes of a claim that cannot get a volume.
var unboundModes = []detection.Mode{detection.ModeClaimFailed,
	detection.ModeVolumeProvisioningFailed, detection.ModePending}

// provisionerHops lead from a claim that cannot get a volume to the
// workloads that serve its StorageClass's provisioner.
func (v *view) provisionerHops(claim inventory.EntityID) []hop {
	if claim.Kind != kube.KindPVC ||
		!v.hasMode(claim, unboundModes) && !v.claimPending(claim) {
		return nil
	}
	name := v.claimProvisioner(claim)
	if name == "" || !v.provisionerAsked(claim) {
		return nil
	}
	workloads := v.blameable(kube.ProvisionerWorkloads(v.s.Model, name))
	return append(hopsTo(LinkProvisions, workloads...),
		hopsTo(LinkProvisions, v.provisionerNodes(workloads)...)...)
}

// provisionerNodes are the nodes that run the pods of workloads when
// every pod of every one runs on a node with a problem of its own: the
// workloads have no ready pod because of those nodes, so a claim that
// waits for them waits for the nodes.
func (v *view) provisionerNodes(
	workloads []inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, workload := range workloads {
		pods := rootcause.OwnedPods(v.s.Model, workload)
		if len(pods) == 0 || !v.noReadyPods(workload) {
			return nil
		}
		for _, pod := range pods {
			nodes := v.s.Model.Related(
				pod, inventory.RunsOn, inventory.Outgoing)
			if len(nodes) == 0 || !v.allUnhealthy(nodes) {
				return nil
			}
			out = appendNew(out, nodes)
		}
	}
	return out
}

// appendNew adds the ids of more that list does not hold yet.
func appendNew(list, more []inventory.EntityID) []inventory.EntityID {
	for _, id := range more {
		if !slices.Contains(list, id) {
			list = append(list, id)
		}
	}
	return list
}

// allUnhealthy reports whether every one of ids has an unhealthy
// finding.
func (v *view) allUnhealthy(ids []inventory.EntityID) bool {
	for _, id := range ids {
		if !v.earliestSince([]inventory.EntityID{id}).ok {
			return false
		}
	}
	return true
}

// blameable keeps the serving workloads only when blaming is safe: one
// workload serves the provisioner, or every one that may does and none
// is ready. With several candidates and some ready, kwatch cannot tell
// which one the claim waits for.
func (v *view) blameable(
	workloads []inventory.EntityID,
) []inventory.EntityID {
	if len(workloads) > 1 {
		for _, id := range workloads {
			if !v.noReadyPods(id) {
				return nil
			}
		}
	}
	return workloads
}

// volumeBindingWords are the scheduler's and the volume controller's
// words for a claim whose pod has a node: binding, and so provisioning,
// has begun.
var volumeBindingWords = regexp.MustCompile(`(?i)volumebinding|` +
	`binding volumes|waiting for a volume to be created`)

// provisionerAsked reports a claim its provisioner has been asked to
// make a volume for. A claim of a WaitForFirstConsumer class is Pending
// by design until the scheduler picks a node for its pod: before that,
// a pod that cannot be placed (no CPU left) is what it waits for, not
// the provisioner. Then the claim names the node, or the scheduler or
// the volume controller speak of binding its volume.
func (v *view) provisionerAsked(claim inventory.EntityID) bool {
	if v.claimBindingMode(claim) !=
		string(storagev1.VolumeBindingWaitForFirstConsumer) {
		return true
	}
	if node, ok := v.s.Model.Attribute(claim, kube.AttrSelectedNode); ok &&
		node.Value.AsText() != "" {
		return true
	}
	if volumeBindingWords.MatchString(v.text(claim)) {
		return true
	}
	for _, pod := range v.s.Model.Related(
		claim, inventory.Mounts, inventory.Incoming,
	) {
		if volumeBindingWords.MatchString(v.text(pod)) {
			return true
		}
	}
	return false
}

// claimBindingMode is the volume binding mode of the claim's class.
func (v *view) claimBindingMode(claim inventory.EntityID) string {
	for _, id := range v.s.Model.Related(
		claim, inventory.References, inventory.Outgoing,
	) {
		if id.Kind == kube.KindStorageClass {
			mode, _ := v.s.Model.Attribute(id, kube.AttrBindingMode)
			return mode.Value.AsText()
		}
	}
	return ""
}

// claimPending reports a claim the model shows as Pending: the pod that
// waits for it may fail before the claim has a finding of its own.
func (v *view) claimPending(claim inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(claim)
	return ok && attrText(e, kube.AttrPhase) == "Pending"
}

// claimProvisioner is the provisioner of the claim's StorageClass.
func (v *view) claimProvisioner(claim inventory.EntityID) string {
	for _, id := range v.s.Model.Related(
		claim, inventory.References, inventory.Outgoing,
	) {
		if id.Kind != kube.KindStorageClass {
			continue
		}
		if class, ok := v.s.Model.Entity(id); ok {
			return attrText(class, kube.AttrProvisioner)
		}
	}
	return ""
}

// provisionerModes is ModeProvisionerDown for a workload that serves the
// provisioner of the effect claim's class and has no ready pod, and did
// not lose them only after the claim began to fail: a driver that
// answered the claim, even to refuse it, was up when it was refused.
func (v *view) provisionerModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkProvisions {
		return nil
	}
	// A node reached by this link runs the whole provisioner (see
	// provisionerNodes): it is what keeps the volume from being made.
	if id.Kind == kube.KindNode ||
		v.noReadyPods(id) && !v.downAfterClaim(id, effect) &&
			!v.driverAnswers(id, effect) {
		return pseudoFailing(ModeProvisionerDown)
	}
	return nil
}

// driverRefusal is a volume driver's own answer: a gRPC status other
// than the ones that say nobody answered.
var driverRefusal = regexp.MustCompile(
	`rpc error: code = (\w+) desc = `)

// noAnswerCodes are the gRPC statuses of a call that got no answer.
var noAnswerCodes = []string{"unavailable", "deadlineexceeded", "canceled",
	"unknown"}

// driverAnswers reports a claim whose newest error is the driver's own
// refusal, repeated within a retry of now. A driver that answers is not
// what the claim waits for; what it answers is. A workload without pods
// answers nothing.
func (v *view) driverAnswers(driver, claim inventory.EntityID) bool {
	if len(rootcause.OwnedPods(v.s.Model, driver)) == 0 {
		return false
	}
	for _, note := range v.s.Model.Notes(claim,
		v.s.Now.Add(-provisionRetry)) {
		m := driverRefusal.FindStringSubmatch(strings.ToLower(note.Message))
		if m != nil && !slices.Contains(noAnswerCodes, m[1]) {
			return true
		}
	}
	return false
}

// provisionRetry is the longest wait of a provisioner between two tries.
const provisionRetry = 5 * time.Minute

// downAfterClaim reports a provisioner whose trouble began only after
// the claim began to fail, beyond the slack the clocks allow: scaled
// down, or its pods crashing or not ready. A driver that answers a claim
// is up when it does, so what broke it later cannot be the reason it
// refused. Trouble at or before the claim's start keeps it a suspect.
func (v *view) downAfterClaim(provisioner, claim inventory.EntityID) bool {
	waiting := v.earliestSince([]inventory.EntityID{claim})
	if !waiting.ok {
		return false
	}
	trouble := v.earliestSince(v.workloadMembers(provisioner))
	for _, change := range v.changesOf(provisioner) {
		if changeMode(change) == ModeScaled {
			trouble = trouble.earlier(change.At)
		}
	}
	// Trouble dated when kwatch started may be older than the claim.
	return trouble.ok && !v.observedAtStart(trouble.t) &&
		trouble.t.After(waiting.t.Add(TemporalSlack))
}

// workloadMembers are a workload, its pods and their containers: the
// entities whose findings are the workload's own failures.
func (v *view) workloadMembers(id inventory.EntityID) []inventory.EntityID {
	out := []inventory.EntityID{id}
	for _, pod := range rootcause.OwnedPods(v.s.Model, id) {
		out = append(out, pod)
		out = append(out, v.s.Model.Related(
			pod, inventory.PartOf, inventory.Incoming)...)
	}
	return out
}

// noReadyPods reports a workload with no ready replica.
func (v *view) noReadyPods(id inventory.EntityID) bool {
	e, ok := v.s.Model.Entity(id)
	if !ok {
		return false
	}
	if ready, known := attrNumber(e, kube.AttrReadyReplicas); known {
		return ready == 0
	}
	pods := rootcause.OwnedPods(v.s.Model, id)
	for _, pod := range pods {
		if !v.notReady(pod) {
			return false
		}
	}
	return len(pods) > 0
}
