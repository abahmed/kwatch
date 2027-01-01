package app

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
)

// diskJob is a disk replacement under way: the old claim (claimUID) is
// going away, and a pod the StatefulSet creates before it is gone would
// wait on it, so that pod is deleted again.
type diskJob struct {
	pod      string
	claim    string
	claimUID types.UID
	// deleted are the pod UIDs this job deleted.
	deleted map[types.UID]bool
	retries int
	until   time.Time
}

type diskStep int

const (
	diskWait diskStep = iota
	diskDone
	diskDeletePod
	diskGiveUp
)

// nextDiskStep is what the job does now: claim is the UID of the claim
// of that name now ("" when there is none) and pod the pod of that name
// (nil when there is none).
func nextDiskStep(
	job *diskJob, claim types.UID, pod *corev1.Pod, now time.Time,
) diskStep {
	switch {
	case claim != job.claimUID:
		return diskDone
	case now.After(job.until):
		return diskGiveUp
	case pod == nil || pod.DeletionTimestamp != nil ||
		job.deleted[pod.UID]:
		return diskWait
	case job.retries >= diskRetries:
		return diskGiveUp
	}
	return diskDeletePod
}

// stepDisk moves the disk replacement under way on by one step.
func (rp *repairer) stepDisk(ctx context.Context, scene repairScene) {
	job := rp.job
	claim, err := rp.claimUID(ctx, job.claim)
	if err != nil {
		claim = job.claimUID
	}
	pod := rp.currentPod(ctx, job.pod)
	switch nextDiskStep(job, claim, pod, scene.now) {
	case diskDone:
		rp.job = nil
	case diskGiveUp:
		klog.InfoS("stopped following a disk replacement",
			"component", "replica", "operation", "repair",
			"pod", job.pod, "claim", job.claim, "retries", job.retries)
		rp.job = nil
	case diskDeletePod:
		job.retries++
		err := rp.deletePod(ctx, pod.Name, pod.UID, false)
		if err == nil || apierrors.IsNotFound(err) {
			job.deleted[pod.UID] = true
			return
		}
		if apierrors.IsForbidden(err) {
			rp.failed(repair{kind: repairDiskReplaced, pod: job.pod}, err)
		}
	case diskWait:
	}
}

// currentPod is the pod named name, nil when there is none or it cannot
// be read now.
func (rp *repairer) currentPod(ctx context.Context, name string) *corev1.Pod {
	ctx, cancel := context.WithTimeout(ctx, repairCallTimeout)
	defer cancel()
	pod, err := rp.client.CoreV1().Pods(rp.namespace).Get(ctx, name,
		metav1.GetOptions{})
	if err != nil {
		return nil
	}
	return pod
}

// Event reasons of the repairs, recorded on the StatefulSet.
const (
	eventDiskReplaced    = "ReplicaDiskReplaced"
	eventPodForceDeleted = "ReplicaPodForceDeleted"
)

// repairMessage is the Event text of act.
func repairMessage(act repair) (reason, message string) {
	if act.kind == repairPodForceDeleted {
		return eventPodForceDeleted, "Force-deleted standby " + act.pod +
			": " + act.why + "."
	}
	return eventDiskReplaced, "Replaced the disk of standby " + act.pod +
		": " + act.why + ". Deleted claim " + act.claim +
		" and the pod; the StatefulSet creates both again."
}

// record records act as an Event on the StatefulSet. A failure is
// logged and dropped: the Event is a courtesy, not state.
func (rp *repairer) record(
	ctx context.Context, scene repairScene, act repair,
) {
	reason, message := repairMessage(act)
	ns := rp.namespace
	now := metav1.NewTime(scene.now)
	ev := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{GenerateName: scene.set + ".",
			Namespace: ns},
		InvolvedObject: corev1.ObjectReference{Kind: "StatefulSet",
			APIVersion: "apps/v1", Namespace: ns, Name: scene.set,
			UID: scene.owner},
		Type: corev1.EventTypeNormal, Reason: reason, Message: message,
		Source:         corev1.EventSource{Component: "kwatch"},
		FirstTimestamp: now, LastTimestamp: now, Count: 1,
	}
	ctx, cancel := context.WithTimeout(ctx, repairCallTimeout)
	defer cancel()
	_, err := rp.client.CoreV1().Events(ns).Create(ctx, ev,
		metav1.CreateOptions{})
	if err != nil {
		klog.V(2).InfoS("could not record the repair event",
			"component", "replica", "reason", reason, "err", err)
	}
}
