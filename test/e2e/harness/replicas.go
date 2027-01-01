//go:build e2e

package harness

import (
	"context"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
)

// LeaseHolder is the Pod that holds the Lease. A StatefulSet Pod keeps its
// name when it is replaced, so the name alone cannot tell a restarted
// holder from the old one: the UID of the Pod behind the name and the
// Lease times can.
type LeaseHolder struct {
	Name     string
	UID      types.UID
	Acquired time.Time
	Renewed  time.Time
}

// ReadLeaseHolder reads the Lease and the Pod its holder names. It fails
// when the Lease has no holder or the holder's Pod does not exist.
func (e *Environment) ReadLeaseHolder(
	ctx context.Context, namespace, lease string,
) (LeaseHolder, error) {
	object, err := e.Client.CoordinationV1().Leases(namespace).Get(
		ctx, lease, metav1.GetOptions{})
	if err != nil {
		return LeaseHolder{}, err
	}
	holder := holderOf(object)
	if holder.Name == "" {
		return LeaseHolder{}, fmt.Errorf("Lease %s has no holder", lease)
	}
	pod, err := e.Client.CoreV1().Pods(namespace).Get(
		ctx, holder.Name, metav1.GetOptions{})
	if err != nil {
		return LeaseHolder{}, err
	}
	holder.UID = pod.UID
	return holder, nil
}

// WaitForNewLeaseHolder waits until a Pod other than old holds the Lease:
// another Pod name, or the same name with a new Pod behind it that has
// renewed the Lease since it was created.
func (e *Environment) WaitForNewLeaseHolder(
	ctx context.Context, namespace, lease string, old LeaseHolder,
) (LeaseHolder, error) {
	var holder LeaseHolder
	err := wait.PollUntilContextCancel(ctx, 250*time.Millisecond, true,
		func(ctx context.Context) (bool, error) {
			object, err := e.Client.CoordinationV1().Leases(namespace).Get(
				ctx, lease, metav1.GetOptions{})
			if err != nil {
				return false, nil
			}
			name := holderOf(object).Name
			if name == "" {
				return false, nil
			}
			pod, err := e.Client.CoreV1().Pods(namespace).Get(
				ctx, name, metav1.GetOptions{})
			if err != nil {
				return false, nil
			}
			var ok bool
			holder, ok = holderReplaced(old, object, pod)
			return ok, nil
		})
	if err != nil {
		return holder, fmt.Errorf("wait for a new holder of Lease %s "+
			"after %s: %w", lease, old.Name, err)
	}
	return holder, nil
}

func holderOf(lease *coordinationv1.Lease) LeaseHolder {
	var holder LeaseHolder
	if lease.Spec.HolderIdentity != nil {
		holder.Name = *lease.Spec.HolderIdentity
	}
	if lease.Spec.AcquireTime != nil {
		holder.Acquired = lease.Spec.AcquireTime.Time
	}
	if lease.Spec.RenewTime != nil {
		holder.Renewed = lease.Spec.RenewTime.Time
	}
	return holder
}

// holderReplaced reports whether pod, the Pod the Lease names, holds it in
// place of old. The Pod must be another one than old's and must have
// renewed the Lease since it was created: right after a StatefulSet
// replaced the holder, the Lease still names it with the old Pod's last
// renewal, and it takes the Lease again without a new acquire time when
// the old Pod did not release it.
func holderReplaced(
	old LeaseHolder, lease *coordinationv1.Lease, pod *corev1.Pod,
) (LeaseHolder, bool) {
	holder := holderOf(lease)
	if holder.Name == "" || pod == nil || pod.Name != holder.Name ||
		pod.DeletionTimestamp != nil || pod.UID == old.UID {
		return holder, false
	}
	holder.UID = pod.UID
	return holder, !holder.Renewed.Before(pod.CreationTimestamp.Time)
}

// WaitForStatefulSet waits until the StatefulSet runs exactly replicas
// Pods of its current revision, all available, and none is left over or
// terminating.
func (e *Environment) WaitForStatefulSet(
	ctx context.Context, namespace, name string, replicas int32,
) error {
	sets := e.Client.AppsV1().StatefulSets(namespace)
	return wait.PollUntilContextCancel(ctx, time.Second, true,
		func(ctx context.Context) (bool, error) {
			set, err := sets.Get(ctx, name, metav1.GetOptions{})
			if err != nil || !statefulSetRolledOut(set, replicas) {
				return false, nil
			}
			pods, err := e.Client.CoreV1().Pods(namespace).List(ctx,
				metav1.ListOptions{
					LabelSelector: metav1.FormatLabelSelector(
						set.Spec.Selector),
				})
			if err != nil {
				return false, nil
			}
			return podsSettled(pods.Items, set.UID, replicas), nil
		})
}

// statefulSetRolledOut is true only for the current generation and
// revision, so a wait cannot pass on the previous rollout or scale.
func statefulSetRolledOut(set *appsv1.StatefulSet, replicas int32) bool {
	desired := int32(1)
	if set.Spec.Replicas != nil {
		desired = *set.Spec.Replicas
	}
	status := set.Status
	return desired == replicas &&
		status.ObservedGeneration >= set.Generation &&
		status.Replicas == replicas &&
		status.ReadyReplicas == replicas &&
		status.AvailableReplicas == replicas &&
		status.UpdatedReplicas == replicas &&
		status.CurrentRevision == status.UpdateRevision
}

// podsSettled reports whether exactly replicas Pods are controlled by the
// StatefulSet with the given UID and none of them is terminating.
func podsSettled(pods []corev1.Pod, owner types.UID, replicas int32) bool {
	var count int32
	for i := range pods {
		ref := metav1.GetControllerOf(&pods[i])
		if ref == nil || ref.UID != owner {
			continue
		}
		if pods[i].DeletionTimestamp != nil {
			return false
		}
		count++
	}
	return count == replicas
}

// Kubectl runs kubectl against the scenario cluster and returns its
// combined output. Scenarios use it for the documented operator steps
// (apply, patch, scale, delete) so they run as an operator types them.
func (e *Environment) Kubectl(
	ctx context.Context, args ...string,
) ([]byte, error) {
	output, err := kubectl(ctx, e.Config, args...)
	if err != nil {
		return output, fmt.Errorf("kubectl %v: %w: %s", args, err, output)
	}
	return output, nil
}
