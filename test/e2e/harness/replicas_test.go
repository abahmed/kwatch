//go:build e2e

package harness

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func leaseHeldBy(name string, renewed time.Time) *coordinationv1.Lease {
	lease := &coordinationv1.Lease{}
	lease.Spec.HolderIdentity = &name
	renew := metav1.NewMicroTime(renewed)
	lease.Spec.RenewTime = &renew
	lease.Spec.AcquireTime = &renew
	return lease
}

func podNamed(name string, uid types.UID, created time.Time) *corev1.Pod {
	pod := &corev1.Pod{}
	pod.Name, pod.UID = name, uid
	pod.CreationTimestamp = metav1.NewTime(created)
	return pod
}

func TestHolderReplacedNeedsAnotherPodThatRenewed(t *testing.T) {
	start := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	old := LeaseHolder{Name: "kwatch-0", UID: "old", Acquired: start}
	later := start.Add(time.Minute)
	gone := metav1.NewTime(later)
	tests := []struct {
		name  string
		lease *coordinationv1.Lease
		pod   *corev1.Pod
		want  bool
	}{
		{"same pod still holds",
			leaseHeldBy("kwatch-0", later),
			podNamed("kwatch-0", "old", start), false},
		{"new pod behind the name, old renewal",
			leaseHeldBy("kwatch-0", start.Add(time.Second)),
			podNamed("kwatch-0", "new", later), false},
		{"new pod behind the name renewed",
			leaseHeldBy("kwatch-0", later.Add(2*time.Second)),
			podNamed("kwatch-0", "new", later), true},
		{"another replica took it",
			leaseHeldBy("kwatch-1", later),
			podNamed("kwatch-1", "other", start), true},
		{"released",
			leaseHeldBy("", later), nil, false},
		{"holder pod terminating",
			leaseHeldBy("kwatch-1", later),
			func() *corev1.Pod {
				pod := podNamed("kwatch-1", "other", start)
				pod.DeletionTimestamp = &gone
				return pod
			}(), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			holder, ok := holderReplaced(old, tc.lease, tc.pod)
			require.Equal(t, tc.want, ok)
			if ok {
				require.Equal(t, tc.pod.UID, holder.UID)
			}
		})
	}
}

func TestStatefulSetRolledOutRequiresCurrentRevision(t *testing.T) {
	ready := func() *appsv1.StatefulSet {
		set := &appsv1.StatefulSet{}
		set.Generation = 3
		set.Spec.Replicas = int32Ptr(2)
		set.Status = appsv1.StatefulSetStatus{
			ObservedGeneration: 3, Replicas: 2, ReadyReplicas: 2,
			AvailableReplicas: 2, UpdatedReplicas: 2,
			CurrentRevision: "r2", UpdateRevision: "r2",
		}
		return set
	}
	tests := []struct {
		name   string
		mutate func(*appsv1.StatefulSet)
		want   bool
	}{
		{"complete", func(*appsv1.StatefulSet) {}, true},
		{"stale generation", func(s *appsv1.StatefulSet) {
			s.Status.ObservedGeneration = 2
		}, false},
		{"rolling update running", func(s *appsv1.StatefulSet) {
			s.Status.CurrentRevision = "r1"
		}, false},
		{"standby not caught up", func(s *appsv1.StatefulSet) {
			s.Status.ReadyReplicas = 1
			s.Status.AvailableReplicas = 1
		}, false},
		{"other count asked", func(s *appsv1.StatefulSet) {
			s.Spec.Replicas = int32Ptr(3)
		}, false},
		{"unset count is one", func(s *appsv1.StatefulSet) {
			s.Spec.Replicas = nil
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			set := ready()
			tc.mutate(set)
			require.Equal(t, tc.want, statefulSetRolledOut(set, 2))
		})
	}
}

func TestPodsSettledCountsOwnedLivePods(t *testing.T) {
	owned := func(name string) corev1.Pod {
		pod := corev1.Pod{}
		pod.Name = name
		yes := true
		pod.OwnerReferences = []metav1.OwnerReference{
			{UID: "sts", Controller: &yes}}
		return pod
	}
	foreign := owned("kwatch-abc")
	foreign.OwnerReferences[0].UID = "rs"
	pods := []corev1.Pod{owned("kwatch-0"), owned("kwatch-1"), foreign}
	require.True(t, podsSettled(pods, "sts", 2))
	require.False(t, podsSettled(pods, "sts", 1))
	now := metav1.Now()
	pods[1].DeletionTimestamp = &now
	require.False(t, podsSettled(pods, "sts", 2))
}
