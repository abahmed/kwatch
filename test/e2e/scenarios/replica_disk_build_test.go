//go:build e2e

package scenarios

import (
	"context"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
)

const (
	// repairAfter is KWATCH_REPLICA_DISK_REPLACE_AFTER and
	// KWATCH_REPLICA_FORCE_DELETE_AFTER as scripts/test-kind-scenarios.sh
	// sets them for the run.
	repairAfter = time.Minute
	// repairWait is how long a repair may take once its threshold passed:
	// the leader's next round, the delete, and a new claim and Pod.
	repairWait = repairAfter + slackTime
	// volumeConflict is the scheduler's word for a Pod whose volume is on
	// a node it cannot use.
	volumeConflict = "volume node affinity conflict"
)

// Claim returns the data claim of a Kwatch Pod: data-<pod>.
func (s *Scenario) Claim(pod string) *corev1.PersistentVolumeClaim {
	s.T.Helper()
	claim, err := s.Env.Client.CoreV1().PersistentVolumeClaims(
		kwatchNamespace).Get(s.Ctx, "data-"+pod, metav1.GetOptions{})
	s.Must(err)
	return claim
}

// ExpectClaimsBound waits until replicas 0 to count-1 each have a bound
// claim of their own.
func (s *Scenario) ExpectClaimsBound(count int) {
	s.T.Helper()
	claims := s.Env.Client.CoreV1().PersistentVolumeClaims(kwatchNamespace)
	for ordinal := range count {
		s.Must(wait.PollUntilContextTimeout(s.Ctx, time.Second,
			replicaWait, true, func(ctx context.Context) (bool, error) {
				claim, err := claims.Get(
					ctx, claimName(ordinal), metav1.GetOptions{})
				return err == nil &&
					claim.Status.Phase == corev1.ClaimBound, nil
			}))
	}
}

// ExpectClaimsGone waits until the claims of the ordinals from to to-1
// are deleted, as the StatefulSet's whenScaled: Delete asks.
func (s *Scenario) ExpectClaimsGone(from, to int) {
	s.T.Helper()
	claims := s.Env.Client.CoreV1().PersistentVolumeClaims(kwatchNamespace)
	for ordinal := from; ordinal < to; ordinal++ {
		s.Must(wait.PollUntilContextTimeout(s.Ctx, time.Second,
			replicaWait, true, func(ctx context.Context) (bool, error) {
				_, err := claims.Get(
					ctx, claimName(ordinal), metav1.GetOptions{})
				return apierrors.IsNotFound(err), nil
			}))
	}
}

// ExpectClaimKept checks that a claim is still the same object.
func (s *Scenario) ExpectClaimKept(old *corev1.PersistentVolumeClaim) {
	s.T.Helper()
	claim, err := s.Env.Client.CoreV1().PersistentVolumeClaims(
		kwatchNamespace).Get(s.Ctx, old.Name, metav1.GetOptions{})
	s.Must(err)
	if claim.UID != old.UID {
		s.T.Fatalf("claim %s was replaced", old.Name)
	}
}

// ExpectClaimReplaced waits until the claim was deleted and made again
// (a new UID) and the new one is bound.
func (s *Scenario) ExpectClaimReplaced(
	old *corev1.PersistentVolumeClaim, timeout time.Duration,
) {
	s.T.Helper()
	claims := s.Env.Client.CoreV1().PersistentVolumeClaims(kwatchNamespace)
	s.Must(wait.PollUntilContextTimeout(s.Ctx, time.Second, timeout, true,
		func(ctx context.Context) (bool, error) {
			claim, err := claims.Get(ctx, old.Name, metav1.GetOptions{})
			return err == nil && claim.UID != old.UID &&
				claim.Status.Phase == corev1.ClaimBound, nil
		}))
}

// CordonNode marks the node unschedulable, as `kubectl cordon` does, and
// returns a function that undoes it. The test's end undoes it too.
func (s *Scenario) CordonNode(name string) (uncordon func()) {
	s.T.Helper()
	s.Must(s.setUnschedulable(s.Ctx, name, true))
	uncordon = func() {
		_ = s.setUnschedulable(context.Background(), name, false)
	}
	s.T.Cleanup(uncordon)
	return uncordon
}

func (s *Scenario) setUnschedulable(
	ctx context.Context, name string, value bool,
) error {
	patch := []byte(`{"spec":{"unschedulable":null}}`)
	if value {
		patch = []byte(`{"spec":{"unschedulable":true}}`)
	}
	_, err := s.Env.Client.CoreV1().Nodes().Patch(ctx, name,
		types.MergePatchType, patch, metav1.PatchOptions{})
	return err
}

// DeleteKwatchPod deletes a Kwatch Pod without waiting for it to go.
func (s *Scenario) DeleteKwatchPod(name string) {
	s.T.Helper()
	s.Must(s.Env.Client.CoreV1().Pods(kwatchNamespace).Delete(
		s.Ctx, name, metav1.DeleteOptions{}))
}

// waitForNewKwatchPod waits until a Pod named name, other than the one
// with the old UID, passes check.
func (s *Scenario) waitForNewKwatchPod(
	name string, old types.UID, timeout time.Duration,
	check func(*corev1.Pod) bool,
) {
	s.T.Helper()
	pods := s.Env.Client.CoreV1().Pods(kwatchNamespace)
	s.Must(wait.PollUntilContextTimeout(s.Ctx, time.Second, timeout, true,
		func(ctx context.Context) (bool, error) {
			pod, err := pods.Get(ctx, name, metav1.GetOptions{})
			return err == nil && pod.UID != old && check(pod), nil
		}))
}

// WaitForVolumeConflict waits until the Pod that replaced old is Pending
// because no node it may use can reach its volume.
func (s *Scenario) WaitForVolumeConflict(old corev1.Pod) {
	s.T.Helper()
	s.waitForNewKwatchPod(old.Name, old.UID, slackTime,
		func(pod *corev1.Pod) bool {
			return pod.Status.Phase == corev1.PodPending &&
				unschedulableFor(pod, volumeConflict)
		})
}

// ExpectPodReplaced waits until the Pod old is gone from the API and the
// StatefulSet made a new one of that name. old cannot finish on a stopped
// node, so only a force delete removes it.
func (s *Scenario) ExpectPodReplaced(old corev1.Pod, timeout time.Duration) {
	s.T.Helper()
	s.waitForNewKwatchPod(old.Name, old.UID, timeout,
		func(*corev1.Pod) bool { return true })
}

// WaitForTerminating waits until Kubernetes marks the Pod for deletion,
// as it does for a Pod on an unreachable node once its toleration ends.
func (s *Scenario) WaitForTerminating(pod corev1.Pod, timeout time.Duration) {
	s.T.Helper()
	ctx, cancel := context.WithTimeout(s.Ctx, timeout)
	defer cancel()
	s.Must(s.Env.WaitForPod(ctx, kwatchNamespace, pod.Name,
		func(current *corev1.Pod) bool {
			return current.UID == pod.UID &&
				current.DeletionTimestamp != nil
		}))
}

func unschedulableFor(pod *corev1.Pod, message string) bool {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodScheduled &&
			condition.Status == corev1.ConditionFalse &&
			strings.Contains(condition.Message, message) {
			return true
		}
	}
	return false
}
