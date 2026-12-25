package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"k8s.io/client-go/kubernetes/fake"
)

// The rolling restart of an upgrade: both pods are told to stop.
func TestStoppingReplicasLeaveOnlyWhenOneCanGoOn(t *testing.T) {
	t.Setenv("KWATCH_STOP_WAIT_SECONDS", "90")
	client := fake.NewClientset()
	one := newReplicaPod(t, client, "one")
	two := newReplicaPod(t, client, "two")
	hold(t, client, "one")
	one.readLease(t, client)
	store := one.claim(t)

	assert.False(t, one.mayStop(time.Second), "nobody has a copy")
	assert.True(t, one.mayStop(90*time.Second), "its time is up")

	two.readLease(t, client)
	two.follow(context.Background())
	waitForStandby(t, one)
	assert.True(t, one.mayStop(0), "a standby has everything")
	assert.False(t, two.mayStop(time.Second), "the primary may stop too")
	assert.True(t, two.mayStop(followerStay), "the primary goes on")

	one.handOver()
	closeStore(store)
	one.endLead()
	hold(t, client, "")
	two.readLease(t, client)
	assert.False(t, two.mayStop(followerStay), "nobody leads")
	two.stopFollowing()
}

func TestAPodWithoutStandbysStopsAtOnce(t *testing.T) {
	var r *replicas
	assert.True(t, r.mayStop(0))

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
