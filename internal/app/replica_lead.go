package app

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/replica"
	"github.com/abahmed/kwatch/internal/safego"
	"github.com/abahmed/kwatch/internal/storage"
)

// handOverWait bounds the wait for a standby to have the last writes of a
// planned stop.
const handOverWait = 2 * time.Second

// openToLead claims the state file and starts serving it to standbys.
func openToLead(
	ctx context.Context, deps *serverDeps,
) (*storage.Store, error) {
	state, err := openStore(ctx, deps)
	if err != nil {
		deps.healthServer.SetComponentError("state", err)
		return nil, startFailure(fmt.Errorf("state: %w", err))
	}
	reportStoreReset(deps, state)
	if err := deps.replicas.lead(ctx, deps, state); err != nil {
		closeStore(state)
		return nil, startFailure(fmt.Errorf("replicas: %w", err))
	}
	return state, nil
}

// lead serves the claimed store to standbys until endLead, and says so on
// the Lease before anything is decided or sent. It outlives ctx: a planned
// stop still sends its last writes. Only an edition with standbys serves.
func (r *replicas) lead(
	ctx context.Context, deps *serverDeps, state *storage.Store,
) error {
	if r == nil {
		return nil
	}
	if !deps.has(feature.Standby) {
		r.alone.Store(true)
		r.watch.lead("", state.Epoch())
		return r.announce(ctx, deps)
	}
	source, err := state.NewSource(storage.StreamOptions{})
	if err != nil {
		return err
	}
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp",
		net.JoinHostPort("", strconv.Itoa(r.port)))
	if err != nil {
		source.Close()
		return fmt.Errorf("listen for standbys: %w", err)
	}
	r.source.Store(source)
	r.watch.lead(r.address, source.Term())
	serveCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	served := make(chan struct{})
	r.mu.Lock()
	r.endServing, r.served = cancel, served
	r.mu.Unlock()
	safego.Go("replica-serve", func() {
		defer close(served)
		err := replica.Serve(serveCtx, listener, r.id,
			func(ctx context.Context, conn net.Conn) error {
				return source.Serve(ctx, conn)
			}, r.web(deps))
		if err != nil {
			klog.ErrorS(err, "standbys can no longer connect",
				"component", "replica", "operation", "serve")
		}
	})
	safego.Go("replica-status", func() {
		r.report(serveCtx, deps, source)
	})
	return r.announce(ctx, deps)
}

// announce writes the address and term on the Lease now, instead of with
// the next renewal.
func (r *replicas) announce(ctx context.Context, deps *serverDeps) error {
	leases := watchedLeases{watch: r.watch,
		client: electionClient(deps.clients).CoordinationV1(),
	}.Leases(kubeclient.GetNamespace())
	err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		lease, err := leases.Get(ctx, electionLeaseName(),
			metav1.GetOptions{})
		if err != nil {
			return err
		}
		if viewOf(lease).holder != r.watch.identity {
			return errNotLeaseHolder
		}
		_, err = leases.Update(ctx, lease, metav1.UpdateOptions{})
		return err
	})
	if err != nil {
		return fmt.Errorf("write the term on the Lease: %w", err)
	}
	return nil
}

// Needed implements delivery.Barrier.
func (r *replicas) Needed() bool {
	source := r.source.Load()
	return source != nil && len(source.Followers()) > 0
}

// Confirm implements delivery.Barrier.
func (r *replicas) Confirm(ctx context.Context) bool {
	source := r.source.Load()
	return source == nil || source.Confirm(ctx) != storage.Late
}

// handOver waits until a standby has the last writes of this session.
func (r *replicas) handOver() {
	if r == nil {
		return
	}
	source := r.source.Swap(nil)
	if source == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), handOverWait)
	defer cancel()
	result := source.Confirm(ctx)
	klog.InfoS("leader session ended", "component", "replica",
		"operation", "hand_over",
		"standbyHasEverything", result == storage.Confirmed)
}

// endLead stops serving standbys.
func (r *replicas) endLead() {
	if r == nil {
		return
	}
	r.source.Store(nil)
	r.alone.Store(false)
	r.mu.Lock()
	cancel, served := r.endServing, r.served
	r.endServing, r.served = nil, nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
		<-served
	}
}
