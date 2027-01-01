package app

import (
	"context"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

// An upgrade stops the primary and a standby together. The one that ends
// up leading then stays until a new pod has a copy, so kwatch never stops
// watching and never loses what it knows.
const (
	// followerStay is how long a stopping standby watches whether the
	// primary is stopping as well.
	followerStay = 10 * time.Second
	stopPoll     = 200 * time.Millisecond
	// stopPeerPoll is how often a stopping leader lists the other pods.
	stopPeerPoll = 5 * time.Second
)

// stopWait is how long a stopping replica may stay for a successor: the
// part of the pod's grace period a normal stop does not need.
func stopWait() time.Duration {
	n, err := strconv.Atoi(os.Getenv("KWATCH_STOP_WAIT_SECONDS"))
	if err != nil || n < 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

// mayStop reports whether this replica, asked to stop waited ago, is no
// longer needed. A leader without a synced standby stops at once only
// when waiting could save nothing (replicaPeers.nobodyToWaitFor).
func (r *replicas) mayStop(ctx context.Context, waited time.Duration) bool {
	if r == nil || r.watch == nil ||
		waited >= stopWait() {
		return true
	}
	if waited == 0 {
		r.peers.refresh()
	}
	if source := r.source.Load(); source != nil {
		return syncedStandbys(source) > 0 ||
			waited%stopPeerPoll == 0 && r.peers.nobodyToWaitFor(ctx)
	}
	// Following, or between two roles. While somebody else leads it only
	// makes sure that this lasts.
	holder := r.watch.current().holder
	return waited >= followerStay && holder != "" &&
		holder != r.watch.identity
}

// stopGate turns a stop signal into the stop the application acts on.
type stopGate struct {
	stop     chan struct{}
	replicas atomic.Pointer[replicas]
}

// newStopGate watches signal until quit.
func newStopGate(signal, quit <-chan struct{}) *stopGate {
	g := &stopGate{stop: make(chan struct{})}
	go func() {
		select {
		case <-signal:
		case <-quit:
			return
		}
		defer close(g.stop)
		// Bounded by the longest stop wait and one API request.
		ctx, cancel := context.WithTimeout(context.Background(),
			stopWait()+peerReadTimeout)
		defer cancel()
		ticker := time.NewTicker(stopPoll)
		defer ticker.Stop()
		for waited := time.Duration(0); !g.replicas.Load().mayStop(
			ctx, waited); waited += stopPoll {
			select {
			case <-ticker.C:
			case <-quit:
				return
			}
		}
	}()
	return g
}

// joinReplicas prepares this generation's part among the replicas.
func (g generationEnv) joinReplicas(
	ctx context.Context, retry *rebuildRetry, deps *serverDeps,
) error {
	topo := resolveTopology(ctx, deps.clients.Kubernetes)
	deps.own = topo.ownWorkload()
	err := retry.do(ctx, "replicas", func() (err error) {
		deps.replicas, err = newReplicas(ctx, deps.clients, deps.runtime,
			topo, deps.healthServer)
		return err
	})
	if err != nil {
		return fail(retry, "failed to prepare for standbys", "replicas", err)
	}
	deps.replicas.forwardDashboard(deps)
	if g.gate != nil {
		g.gate.replicas.Store(deps.replicas)
	}
	return nil
}
