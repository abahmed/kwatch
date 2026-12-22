package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// modeRunContainerError is a container the runtime could not start.
const modeRunContainerError detection.Mode = "RunContainerError"

// releaseStartModes are the ways a pod fails before its app runs: it
// stays Pending or cannot be placed, the kubelet refuses it at
// admission, a volume cannot be mounted, or the runtime cannot start
// its container. Many causes produce them, so the rollout row reads
// them only for a pod of the newest revision while the previous one
// serves (Side.NewRevision).
var releaseStartModes = []detection.Mode{
	detection.ModePending, detection.ModeUnschedulable,
	detection.ModeAdmissionRejected, modeFailedMount,
	modeRunContainerError}

// rolloutStartRow lets a new template explain the pod of its newest
// revision that cannot start while the revision before it serves and
// none of its pods fails: what changed between them is the release.
// Weaker than a crash after a rollout: an object the start error names
// (a missing claim, Secret or ConfigMap) or the scheduler's own verdict
// is the more precise cause of the same release.
var rolloutStartRow = Row{
	Name: RuleRollout,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeSpecChanged, ModeCreated}},
	Link: LinkOwns,
	Effect: Side{Kind: kube.KindPod, Modes: releaseStartModes,
		NewRevision: true, Unless: []detection.Mode{detection.ModeEvicted}},
	Prior: 0.55,
}

// rolloutInitRow lets a new template explain an init container of its
// newest revision that waits without end while the revision before it
// serves: what it waits for, or that it waits, is what the release set.
var rolloutInitRow = Row{
	Name: RuleRollout,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeSpecChanged}},
	Link: LinkOwns,
	Effect: Side{Kind: kube.KindContainer, NewRevision: true,
		Modes: []detection.Mode{detection.ModeInitWaiting}},
	Prior: 0.6,
}

// onNewRevision reports an effect whose pod runs the newest revision
// of its Deployment, StatefulSet or DaemonSet while the previous
// revision has served and none of the earlier revisions' pods fails,
// and that does not wait on the cluster (waitsOnCluster).
func (v *view) onNewRevision(id inventory.EntityID) bool {
	pod, ok := v.unitOf(id)
	if !ok || v.waitsOnCluster(pod) {
		return false
	}
	model := v.s.Model
	if deployment, ok := deploymentOf(model, pod); ok {
		newest, ok := v.s.newestReplicaSet(deployment)
		return ok && directlyOwned(model, pod, newest) &&
			v.s.previousHealthy(deployment)
	}
	workload, ok := revisionWorkloadOf(model, pod)
	if !ok {
		return false
	}
	newest, ok := controllerNewest(model, workload)
	return ok && podOfRevision(model, pod, workload, newest) &&
		v.s.previousHealthy(workload)
}

// previousHealthy reports a workload whose previous revision served
// and none of whose earlier revisions has a failing pod.
func (s Snapshot) previousHealthy(workload inventory.EntityID) bool {
	if !s.previousServed(workload) {
		return false
	}
	if workload.Kind == kube.KindDeployment {
		return !s.previousSetFails(workload, s.Now)
	}
	return !s.previousRevisionFails(workload, s.Now)
}

// directlyOwned reports an entity that owner owns directly.
func directlyOwned(model inventory.Reader, id, owner inventory.EntityID) bool {
	for _, o := range model.Related(id, inventory.OwnedBy,
		inventory.Outgoing) {
		if o == owner {
			return true
		}
	}
	return false
}

// waitsOnCluster reports a pod the scheduler cannot place although what
// it asks for fits some node: free room, its priority or other pods
// decide where it goes, not its template alone (templateUnplaceable).
func (v *view) waitsOnCluster(pod inventory.EntityID) bool {
	return v.hasMode(pod, []detection.Mode{detection.ModeUnschedulable}) &&
		!v.templateUnplaceable(pod)
}
