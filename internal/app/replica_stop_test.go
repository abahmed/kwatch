package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/kubeclient"
)

// The rolling restart of an upgrade: both pods are told to stop.
func TestStoppingReplicasLeaveOnlyWhenOneCanGoOn(t *testing.T) {
	t.Setenv("KWATCH_STOP_WAIT_SECONDS", "90")
	ctx := context.Background()
	client := fake.NewClientset()
	one := newReplicaPod(t, client, "one")
	two := newReplicaPod(t, client, "two")
	hold(t, client, "one")
	one.readLease(t, client)
	store := one.claim(t)

	assert.False(t, one.mayStop(ctx, time.Second), "nobody has a copy")
	assert.True(t, one.mayStop(ctx, 90*time.Second), "its time is up")

	two.readLease(t, client)
	two.follow(ctx)
	waitForStandby(t, one)
	assert.True(t, one.mayStop(ctx, 0), "a standby has everything")
	assert.False(t, two.mayStop(ctx, time.Second), "the primary may stop too")
	assert.True(t, two.mayStop(ctx, followerStay), "the primary goes on")

	one.handOver()
	closeStore(store)
	one.endLead()
	hold(t, client, "")
	two.readLease(t, client)
	assert.False(t, two.mayStop(ctx, followerStay), "nobody leads")
	two.stopFollowing()
}

func TestAPodWithoutStandbysStopsAtOnce(t *testing.T) {
	var r *replicas
	assert.True(t, r.mayStop(context.Background(), 0))

	signal, quit := make(chan struct{}), make(chan struct{})
	defer close(quit)
	gate := newStopGate(signal, quit)
	assert.False(t, stopRequested(gate.stop))
	close(signal)
	select {
	case <-gate.stop:
	case <-time.After(10 * time.Second):
		t.Fatal("the stop did not go through")
	}
}

// A leader that no standby should run beside has nobody to wait for.
func TestALeaderAloneStopsAtOnce(t *testing.T) {
	t.Setenv("KWATCH_STOP_WAIT_SECONDS", "90")
	client := fake.NewClientset()
	withReplicas(t, client, 1)
	one := newReplicaPod(t, client, "one")
	hold(t, client, "one")
	one.readLease(t, client)
	store := one.claim(t)
	defer closeStore(store)
	defer one.endLead()

	assert.True(t, one.mayStop(context.Background(), 0))

	// Scaled up since: the next stop reads the StatefulSet again.
	withReplicas(t, client, 2)
	assert.False(t, one.mayStop(context.Background(), 0))
}

// Scaled from two to one, the leader that goes waits for the pod that
// stays; the leader that stays comes back on its own claim.
func TestALeaderScaledAwayWaitsForThePodThatStays(t *testing.T) {
	ctx := context.Background()
	client := fake.NewClientset()
	withReplicas(t, client, 1)
	topo := replicaTopology{namespace: kubeclient.GetNamespace(),
		pod: testSet + "-1", set: testSet, setUID: "set-uid", ordinal: 1,
		instance: "kwatch"}
	pods := client.CoreV1().Pods(topo.namespace)
	_, err := pods.Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name:   testSet + "-0",
		Labels: map[string]string{instanceLabel: "kwatch"},
	}}, metav1.CreateOptions{})
	require.NoError(t, err)

	assert.False(t, newReplicaPeers(client, time.Now, topo).
		nobodyToWaitFor(ctx), "the other pod may still copy")

	stays := topo
	stays.pod, stays.ordinal = testSet+"-0", 0
	assert.True(t, newReplicaPeers(client, time.Now, stays).
		nobodyToWaitFor(ctx), "it returns on its own claim")

	require.NoError(t, pods.Delete(ctx, testSet+"-0", metav1.DeleteOptions{}))
	assert.True(t, newReplicaPeers(client, time.Now, topo).
		nobodyToWaitFor(ctx), "nobody else is left")
}
