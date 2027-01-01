package app

import (
	"context"
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/safego"
	"github.com/abahmed/kwatch/internal/storage"
)

const (
	// readyEvery is how often a following replica tells health whether
	// its copy is caught up.
	readyEvery = 2 * time.Second
	// caughtUpWithin is how long a copy that was in sync stays caught
	// up while a burst of writes keeps it a few changes behind, so the
	// readiness of a standby does not flap.
	caughtUpWithin = 30 * time.Second
)

// standbyHealth hears whether this replica's copy is caught up.
type standbyHealth interface {
	SetStandby(caughtUp bool, behind uint64)
}

// startReady reports the copy's readiness every readyEvery until ctx
// ends; the returned group is done once it stopped. The follow
// goroutine waits for it, so stopFollowing does too.
func (r *replicas) startReady(ctx context.Context) *sync.WaitGroup {
	var group sync.WaitGroup
	if r.health == nil {
		return &group
	}
	ticker := time.NewTicker(readyEvery)
	group.Add(1)
	safego.Go("replica-ready", func() {
		defer group.Done()
		defer ticker.Stop()
		r.reportReady(ctx, ticker.C)
	})
	return &group
}

// reportReady pushes the copy's readiness at once and at every tick
// until ctx ends.
func (r *replicas) reportReady(ctx context.Context, tick <-chan time.Time) {
	for {
		status := r.copyStatus()
		r.health.SetStandby(caughtUp(status, r.now()), status.Lag())
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

// copyStatus is where the open copy stands; zero before it opens.
func (r *replicas) copyStatus() storage.FollowerStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.follower == nil {
		return storage.FollowerStatus{}
	}
	return r.follower.Status()
}

// caughtUp reports a copy connected to the leader that was in sync
// within caughtUpWithin.
func caughtUp(status storage.FollowerStatus, now time.Time) bool {
	return status.Connected && !status.CaughtUpAt.IsZero() &&
		now.Sub(status.CaughtUpAt) < caughtUpWithin
}
