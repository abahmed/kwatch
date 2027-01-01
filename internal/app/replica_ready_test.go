package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/storage"
)

// readyPush is one SetStandby call.
type readyPush struct {
	caughtUp bool
	behind   uint64
}

// readyRecorder hears every SetStandby call on a channel.
type readyRecorder chan readyPush

func (r readyRecorder) SetStandby(caughtUp bool, behind uint64) {
	r <- readyPush{caughtUp, behind}
}

func TestCaughtUpNeedsAConnectionAndARecentSync(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		status storage.FollowerStatus
		want   bool
	}{
		"never connected": {},
		"connected, never in sync": {
			status: storage.FollowerStatus{Connected: true}},
		"in sync now": {status: storage.FollowerStatus{Connected: true,
			Synced: true, CaughtUpAt: now}, want: true},
		"a burst of writes behind": {status: storage.FollowerStatus{
			Connected: true, CaughtUpAt: now.Add(-caughtUpWithin +
				time.Second)}, want: true},
		"behind for too long": {status: storage.FollowerStatus{
			Connected: true, CaughtUpAt: now.Add(-caughtUpWithin)}},
		"cut off": {status: storage.FollowerStatus{
			CaughtUpAt: now}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, caughtUp(tc.status, now))
		})
	}
}

// The reporter pushes at once and at every tick, and returns when its
// context ends.
func TestReadyReporterPushesUntilCanceled(t *testing.T) {
	health := make(readyRecorder, 8)
	r := &replicas{health: health, now: time.Now}
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.reportReady(ctx, tick)
	}()

	assert.Equal(t, readyPush{}, <-health, "no copy yet")
	tick <- time.Now()
	assert.Equal(t, readyPush{}, <-health)
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the reporter did not stop")
	}
}

func TestReadyReporterStopsWithItsGroup(t *testing.T) {
	health := make(readyRecorder, 8)
	r := &replicas{health: health, now: time.Now}
	ctx, cancel := context.WithCancel(context.Background())
	group := r.startReady(ctx)
	<-health
	cancel()
	stopped := make(chan struct{})
	go func() {
		group.Wait()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("the reporter did not stop")
	}

	(&replicas{}).startReady(ctx).Wait()
}

// A standby is not available until its copy has the leader's state;
// stopFollowing waits for the reporter.
func TestStandbyReportsItsCopyCaughtUp(t *testing.T) {
	client := fake.NewClientset()
	primary := newReplicaPod(t, client, "one")
	standby := newReplicaPod(t, client, "two")
	health := make(readyRecorder, 64)
	standby.health = health
	hold(t, client, "one")
	primary.readLease(t, client)
	store := primary.claim(t)
	standby.readLease(t, client)

	standby.follow(context.Background())
	require.Equal(t, readyPush{}, <-health, "not available at first")
	timeout := time.After(30 * time.Second)
	for push := (readyPush{}); !push.caughtUp; {
		select {
		case push = <-health:
		case <-timeout:
			t.Fatal("the copy never caught up")
		}
	}
	standby.stopFollowing()
	primary.handOver()
	closeStore(store)
	primary.endLead()
}
