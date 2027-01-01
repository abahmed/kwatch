//go:build e2e

package scenarios

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/retry"

	"github.com/abahmed/kwatch/test/e2e/harness"
)

// The names below are fixed by the manifests in deploy/: one StatefulSet
// "kwatch" whose Pods are kwatch-0, kwatch-1, ..., each with its own claim
// data-kwatch-N, a headless Service for the replica port, and the role
// label kwatch keeps on its own Pods.
const (
	kwatchStatefulSet = "kwatch"
	replicasService   = "kwatch-replicas"
	roleLabel         = "kwatch.dev/role"
	// replicaWait bounds a scale or a rollout: a new standby starts,
	// copies the state and is ready only once it has caught up.
	replicaWait = 5*time.Minute + slackTime
	// roleLabelWait covers the leader's 30 second relabel round.
	roleLabelWait = 30*time.Second + slackTime
)

func kwatchPodName(ordinal int) string {
	return fmt.Sprintf("%s-%d", kwatchStatefulSet, ordinal)
}

func claimName(ordinal int) string {
	return "data-" + kwatchPodName(ordinal)
}

// LeaseHolder waits until the Lease names an existing Pod and returns it.
func (s *Scenario) LeaseHolder() harness.LeaseHolder {
	s.T.Helper()
	var holder harness.LeaseHolder
	s.Must(wait.PollUntilContextTimeout(s.Ctx, 250*time.Millisecond,
		5*time.Minute, true, func(ctx context.Context) (bool, error) {
			var err error
			holder, err = s.Env.ReadLeaseHolder(
				ctx, kwatchNamespace, leaderLease)
			return err == nil, nil
		}))
	return holder
}

// ExpectLeaderKept checks that the same Pod still holds the Lease.
func (s *Scenario) ExpectLeaderKept(old harness.LeaseHolder) {
	s.T.Helper()
	if now := s.LeaseHolder(); now.UID != old.UID {
		s.T.Fatalf("the Lease moved from %s to %s", old.Name, now.Name)
	}
}

// ScaleKwatch sets the replica count of the Kwatch StatefulSet as
// `kubectl scale` does and waits until every replica is ready. A count
// above one is put back to one when the test ends.
func (s *Scenario) ScaleKwatch(replicas int32) {
	s.T.Helper()
	s.Must(s.scaleKwatch(s.Ctx, replicas))
	if replicas != 1 {
		s.T.Cleanup(s.restoreOneReplica)
	}
	s.WaitForKwatchReplicas(replicas)
}

func (s *Scenario) scaleKwatch(ctx context.Context, replicas int32) error {
	sets := s.Env.Client.AppsV1().StatefulSets(kwatchNamespace)
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		scale, err := sets.GetScale(
			ctx, kwatchStatefulSet, metav1.GetOptions{})
		if err != nil {
			return err
		}
		scale.Spec.Replicas = replicas
		_, err = sets.UpdateScale(
			ctx, kwatchStatefulSet, scale, metav1.UpdateOptions{})
		return err
	})
}

// WaitForKwatchReplicas waits until the Kwatch StatefulSet runs exactly
// replicas ready Pods of its current revision.
func (s *Scenario) WaitForKwatchReplicas(replicas int32) {
	s.T.Helper()
	ctx, cancel := context.WithTimeout(s.Ctx, replicaWait)
	defer cancel()
	s.Must(s.Env.WaitForStatefulSet(
		ctx, kwatchNamespace, kwatchStatefulSet, replicas))
}

// restoreOneReplica scales Kwatch back to one replica when a test ends,
// so the next scenario finds the install it expects: kwatch-0 alone,
// holding the Lease and healthy.
func (s *Scenario) restoreOneReplica() {
	ctx, cancel := context.WithTimeout(context.Background(), replicaWait)
	defer cancel()
	err := s.scaleKwatch(ctx, 1)
	if err == nil {
		err = s.Env.WaitForStatefulSet(
			ctx, kwatchNamespace, kwatchStatefulSet, 1)
	}
	if err == nil {
		err = s.deleteStandbyClaims(ctx)
	}
	if err == nil {
		err = s.waitForHolder(ctx, kwatchPodName(0))
	}
	if err == nil {
		err = s.Env.AssertHealthy(ctx)
	}
	if err != nil {
		s.T.Errorf("restore one Kwatch replica: %v", err)
	}
}

// waitForHolder waits until the Lease names the Pod.
func (s *Scenario) waitForHolder(ctx context.Context, name string) error {
	return wait.PollUntilContextCancel(ctx, time.Second, true,
		func(ctx context.Context) (bool, error) {
			holder, err := s.Env.ReadLeaseHolder(
				ctx, kwatchNamespace, leaderLease)
			return err == nil && holder.Name == name, nil
		})
}

// KwatchPods lists the Pods of the Kwatch StatefulSet.
func (s *Scenario) KwatchPods() []corev1.Pod {
	s.T.Helper()
	pods, err := s.listKwatchPods(s.Ctx)
	s.Must(err)
	return pods
}

func (s *Scenario) listKwatchPods(ctx context.Context) ([]corev1.Pod, error) {
	set, err := s.Env.Client.AppsV1().StatefulSets(kwatchNamespace).Get(
		ctx, kwatchStatefulSet, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	pods, err := s.Env.Client.CoreV1().Pods(kwatchNamespace).List(ctx,
		metav1.ListOptions{
			LabelSelector: metav1.FormatLabelSelector(set.Spec.Selector),
		})
	if err != nil {
		return nil, err
	}
	var owned []corev1.Pod
	for _, pod := range pods.Items {
		ref := metav1.GetControllerOf(&pod)
		if ref != nil && ref.UID == set.UID {
			owned = append(owned, pod)
		}
	}
	return owned, nil
}

// KwatchPod returns the Kwatch Pod with the given name.
func (s *Scenario) KwatchPod(name string) corev1.Pod {
	s.T.Helper()
	pod, err := s.Env.Client.CoreV1().Pods(kwatchNamespace).Get(
		s.Ctx, name, metav1.GetOptions{})
	s.Must(err)
	return *pod
}

// StandbyPod returns a running replica that does not hold the Lease.
func (s *Scenario) StandbyPod() corev1.Pod {
	s.T.Helper()
	holder := s.LeaseHolder()
	for _, pod := range s.KwatchPods() {
		if pod.Name != holder.Name && pod.DeletionTimestamp == nil &&
			pod.Status.Phase == corev1.PodRunning {
			return pod
		}
	}
	s.T.Fatal("no running Kwatch standby")
	return corev1.Pod{}
}

// ExpectRoleLabels waits until the Lease holder carries
// kwatch.dev/role=leader and every other running replica
// kwatch.dev/role=standby.
func (s *Scenario) ExpectRoleLabels() {
	s.T.Helper()
	problem := ""
	err := wait.PollUntilContextTimeout(s.Ctx, time.Second, roleLabelWait,
		true, func(ctx context.Context) (bool, error) {
			holder, err := s.Env.ReadLeaseHolder(
				ctx, kwatchNamespace, leaderLease)
			if err != nil {
				problem = err.Error()
				return false, nil
			}
			pods, err := s.listKwatchPods(ctx)
			if err != nil {
				problem = err.Error()
				return false, nil
			}
			problem = harness.RoleLabelProblem(pods, holder.Name, roleLabel)
			return problem == "", nil
		})
	if err != nil {
		s.T.Fatalf("role labels: %s: %v", problem, err)
	}
}

// RemoveRoleLabel deletes the role label from a Kwatch Pod, as a person
// or another controller might.
func (s *Scenario) RemoveRoleLabel(pod string) {
	s.T.Helper()
	patch := []byte(`{"metadata":{"labels":{"` + roleLabel + `":null}}}`)
	_, err := s.Env.Client.CoreV1().Pods(kwatchNamespace).Patch(s.Ctx,
		pod, types.MergePatchType, patch, metav1.PatchOptions{})
	s.Must(err)
}

// RollKwatch changes the Pod template of the Kwatch StatefulSet, which
// replaces every replica one at a time, and waits for the rollout to
// finish. The annotation stays; it changes nothing else.
func (s *Scenario) RollKwatch() {
	s.T.Helper()
	sets := s.Env.Client.AppsV1().StatefulSets(kwatchNamespace)
	set, err := sets.Get(s.Ctx, kwatchStatefulSet, metav1.GetOptions{})
	s.Must(err)
	patch := fmt.Appendf(nil, `{"spec":{"template":{"metadata":`+
		`{"annotations":{"kwatch.e2e/rolled-at":%q}}}}}`,
		time.Now().UTC().Format(time.RFC3339Nano))
	_, err = sets.Patch(s.Ctx, kwatchStatefulSet, types.MergePatchType,
		patch, metav1.PatchOptions{})
	s.Must(err)
	replicas := int32(1)
	if set.Spec.Replicas != nil {
		replicas = *set.Spec.Replicas
	}
	s.WaitForKwatchReplicas(replicas)
}

// ExpectNoKwatchIncident checks that Kwatch announced nothing about its
// own namespace since the scenario started: its own rollout, scale or a
// standby's first copy is not news.
func (s *Scenario) ExpectNoKwatchIncident() {
	s.T.Helper()
	entries, err := s.Env.Audit.Matching(s.Ctx, harness.AuditMatch{
		Namespace: kwatchNamespace, Action: "create",
	})
	s.Must(err)
	for _, entry := range entries {
		if !entry.Timestamp.Before(s.started) {
			s.T.Fatalf("Kwatch announced its own replicas: %+v", entry)
		}
	}
}
