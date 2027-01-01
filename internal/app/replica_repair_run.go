package app

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/metrics"
)

const (
	// repairComponent is the health component of the repairs.
	repairComponent = "replica_repair"
	// reasonRepairForbidden: the API refused a repair.
	reasonRepairForbidden = "replica_repair_forbidden"
	repairCallTimeout     = 10 * time.Second
	// diskRetries bounds the deletes of a pod the StatefulSet creates
	// again while the old claim is still going away; diskJobLimit bounds
	// the whole replacement.
	diskRetries  = 3
	diskJobLimit = 10 * time.Minute
)

// repairer runs the repairs while this pod leads, one at a time.
type repairer struct {
	client    kubernetes.Interface
	namespace string
	settings  dutySettings
	health    dutyHealth
	// last is when each ordinal was last repaired or refused.
	last map[int]time.Time
	// job is the disk replacement under way, nil without one.
	job *diskJob
	// refusedLogged is set once a refusal was logged.
	refusedLogged bool
}

func newRepairer(
	client kubernetes.Interface, namespace string, settings dutySettings,
	health dutyHealth,
) *repairer {
	return &repairer{client: client, namespace: namespace,
		settings: settings, health: health, last: map[int]time.Time{}}
}

// pass makes at most one repair step: the disk replacement under way,
// or the first repair a pod needs.
func (rp *repairer) pass(
	ctx context.Context, scene repairScene, pods []corev1.Pod,
) {
	if rp.job != nil {
		rp.stepDisk(ctx, scene)
		return
	}
	scene.last = rp.last
	for i := range pods {
		pod := &pods[i]
		n, ok := scene.eligible(pod)
		if !ok {
			continue
		}
		if act, ok := rp.decide(ctx, scene, pod, n); ok {
			rp.run(ctx, scene, act)
			return
		}
	}
}

// decide is the repair pod needs now, if any.
func (rp *repairer) decide(
	ctx context.Context, scene repairScene, pod *corev1.Pod, n int,
) (repair, bool) {
	if rp.settings.forceDelete {
		if act, ok := rp.forceCandidate(ctx, scene, pod, n); ok {
			return act, true
		}
	}
	if rp.settings.diskReplace {
		return rp.diskCandidate(ctx, scene, pod, n)
	}
	return repair{}, false
}

func (rp *repairer) forceCandidate(
	ctx context.Context, scene repairScene, pod *corev1.Pod, n int,
) (repair, bool) {
	after := rp.settings.forceAfter
	stopping, over := terminatingFor(pod, scene.now)
	if !over || stopping < after || pod.Spec.NodeName == "" {
		return repair{}, false
	}
	callCtx, cancel := context.WithTimeout(ctx, repairCallTimeout)
	defer cancel()
	node, err := rp.client.CoreV1().Nodes().Get(callCtx,
		pod.Spec.NodeName, metav1.GetOptions{})
	if err != nil || !forceDue(pod, node, scene.now, after) {
		return repair{}, false
	}
	down, _ := notReadyFor(node, scene.now)
	return repair{kind: repairPodForceDeleted, pod: pod.Name,
		uid: pod.UID, ordinal: n,
		why: "Terminating for " + format.Duration(stopping) +
			" on node " + node.Name + ", not Ready for " +
			format.Duration(down)}, true
}

func (rp *repairer) diskCandidate(
	ctx context.Context, scene repairScene, pod *corev1.Pod, n int,
) (repair, bool) {
	claim, ok := podClaim(pod, scene.set, n)
	if !ok {
		return repair{}, false
	}
	after := rp.settings.diskAfter
	multi := false
	if awaitsAttach(pod, scene.now, after) {
		multi = multiAttached(pod, rp.podEvents(ctx, pod), scene.now)
	}
	why := diskStuck(pod, scene.now, after, multi)
	if why == "" {
		return repair{}, false
	}
	return repair{kind: repairDiskReplaced, pod: pod.Name, uid: pod.UID,
		ordinal: n, claim: claim, why: why}, true
}

// podEvents are the attach failures recorded about pod.
func (rp *repairer) podEvents(
	ctx context.Context, pod *corev1.Pod,
) []corev1.Event {
	ctx, cancel := context.WithTimeout(ctx, repairCallTimeout)
	defer cancel()
	list, err := rp.client.CoreV1().Events(rp.namespace).List(ctx,
		metav1.ListOptions{FieldSelector: fields.SelectorFromSet(
			fields.Set{"involvedObject.kind": "Pod",
				"involvedObject.name": pod.Name,
				"reason":              "FailedAttachVolume"}).String()})
	if err != nil {
		return nil
	}
	return list.Items
}

// run carries act out and records it.
func (rp *repairer) run(ctx context.Context, scene repairScene, act repair) {
	rp.last[act.ordinal] = scene.now
	var err error
	if act.kind == repairPodForceDeleted {
		err = rp.deletePod(ctx, act.pod, act.uid, true)
	} else {
		err = rp.replaceDisk(ctx, scene, act)
	}
	if err != nil {
		rp.failed(act, err)
		return
	}
	metrics.DefaultRegistry().IncReplicaRepair(act.kind)
	rp.record(ctx, scene, act)
	reportDuty(rp.health, repairComponent, "")
	klog.InfoS("repaired a stuck standby", "component", "replica",
		"operation", "repair", "action", act.kind, "pod", act.pod,
		"claim", act.claim, "why", act.why)
}

// replaceDisk deletes the claim, then the pod, and follows the pod the
// StatefulSet creates again until the old claim is gone (stepDisk).
func (rp *repairer) replaceDisk(
	ctx context.Context, scene repairScene, act repair,
) error {
	uid, err := rp.claimUID(ctx, act.claim)
	if err != nil {
		return err
	}
	if uid == "" {
		return apierrors.NewNotFound(
			corev1.Resource("persistentvolumeclaims"), act.claim)
	}
	callCtx, cancel := context.WithTimeout(ctx, repairCallTimeout)
	err = rp.client.CoreV1().PersistentVolumeClaims(rp.namespace).Delete(
		callCtx, act.claim, metav1.DeleteOptions{
			Preconditions: &metav1.Preconditions{UID: &uid}})
	cancel()
	if err != nil {
		return err
	}
	rp.job = &diskJob{pod: act.pod, claim: act.claim, claimUID: uid,
		deleted: map[types.UID]bool{}, until: scene.now.Add(diskJobLimit)}
	if err := rp.deletePod(ctx, act.pod, act.uid, false); err != nil {
		// The claim is going: stepDisk deletes the pod later.
		klog.V(2).InfoS("could not delete the standby after its claim",
			"component", "replica", "pod", act.pod, "err", err)
		return nil
	}
	rp.job.deleted[act.uid] = true
	return nil
}

// claimUID is the UID of the claim named name, "" when there is none.
// Listing by name needs only the list access kwatch has everywhere.
func (rp *repairer) claimUID(
	ctx context.Context, name string,
) (types.UID, error) {
	ctx, cancel := context.WithTimeout(ctx, repairCallTimeout)
	defer cancel()
	list, err := rp.client.CoreV1().PersistentVolumeClaims(rp.namespace).
		List(ctx, metav1.ListOptions{FieldSelector: fields.
			OneTermEqualSelector("metadata.name", name).String()})
	if err != nil {
		return "", err
	}
	for _, c := range list.Items {
		if c.Name == name {
			return c.UID, nil
		}
	}
	return "", nil
}

// deletePod deletes this very pod (uid), at once when force is set.
func (rp *repairer) deletePod(
	ctx context.Context, name string, uid types.UID, force bool,
) error {
	opts := metav1.DeleteOptions{
		Preconditions: &metav1.Preconditions{UID: &uid}}
	if force {
		zero := int64(0)
		opts.GracePeriodSeconds = &zero
	}
	ctx, cancel := context.WithTimeout(ctx, repairCallTimeout)
	defer cancel()
	return rp.client.CoreV1().Pods(rp.namespace).Delete(ctx, name, opts)
}

// failed reports a repair that did not happen: a refusal degrades the
// health once, anything else is logged.
func (rp *repairer) failed(act repair, err error) {
	if !apierrors.IsForbidden(err) {
		klog.V(2).InfoS("could not repair a stuck standby",
			"component", "replica", "operation", "repair",
			"action", act.kind, "pod", act.pod, "err", err)
		return
	}
	reportDuty(rp.health, repairComponent, reasonRepairForbidden)
	if !rp.refusedLogged {
		rp.refusedLogged = true
		klog.InfoS("the API refused to repair a stuck standby",
			"component", "replica", "operation", "repair",
			"action", act.kind, "pod", act.pod, "err", err)
	}
}
