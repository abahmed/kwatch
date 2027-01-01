package app

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	coordinationclient "k8s.io/client-go/kubernetes/typed/coordination/v1"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/replica"
	"github.com/abahmed/kwatch/internal/safego"
	"github.com/abahmed/kwatch/internal/storage"
)

const (
	defaultReplicaPort = 8063
	// copyRetry is the wait before opening a held state file again.
	copyRetry = time.Second
)

// replicas is this pod's part in keeping copies of the state: it follows
// the primary while it waits, and serves standbys while it leads. A nil
// *replicas is an installation without standbys: every method then does
// nothing.
type replicas struct {
	id      *replica.Identity
	runtime config.RuntimeConfig
	path    string
	address string // what other replicas dial
	port    int
	now     func() time.Time
	watch   *leaseWatch
	// topo is where this pod sits; peers counts the other replicas.
	topo  replicaTopology
	peers *replicaPeers
	// health hears whether the copy is caught up while it follows; nil
	// leaves it unreported.
	health standbyHealth

	mu       sync.Mutex
	follower *storage.Follower
	stop     context.CancelFunc
	done     chan struct{}
	// forwarding is the ports a standby passes on. bareDashboard is true
	// when no dashboard server of its own holds that one.
	forwarding    sync.WaitGroup
	bareDashboard bool
	// last is the follower's status when it was closed.
	last storage.FollowerStatus
	// cut is when the connection to the primary last ended.
	cut time.Time

	source atomic.Pointer[storage.Source]
	// alerts answers Alertmanager while this replica leads.
	alerts atomic.Pointer[http.Handler]
	// endServing cuts the standbys off and frees the port; served closes
	// after it. Both are nil while this replica does not serve.
	endServing context.CancelFunc
	served     chan struct{}
	// duties are the role labels, repairs and placement
	// (replica_duty_lead.go).
	duties replicaDuties
}

// replicaMode reports whether this pod runs among replicas: the
// manifests give it POD_IP and the replica port. KWATCH_STANDBYS is only
// a count of last resort (replicaPeers.expected).
func replicaMode() bool {
	return os.Getenv("POD_IP") != ""
}

// reasonCAUnavailable: the replica CA could not be read or written, and
// no standby should run, so this pod runs alone without replicas.
const reasonCAUnavailable = "replica_ca_unavailable"

// newReplicas prepares this pod's part; nil outside replica mode, or
// when the CA is unavailable and no standby should run. hs may be nil.
func newReplicas(
	ctx context.Context, clients kubeclient.ClientSet,
	runtime config.RuntimeConfig, topo replicaTopology,
	hs *health.HealthServer,
) (*replicas, error) {
	if !replicaMode() {
		return nil, nil
	}
	peers := newReplicaPeers(clients.Kubernetes, clients.Clock.Now, topo)
	ca, err := replicaCA(ctx, clients.Kubernetes,
		kubeclient.GetNamespace(), clients.Clock.Now())
	if err != nil {
		if peers.expected(ctx) > 0 {
			return nil, err
		}
		klog.ErrorS(err, "running without standbys: the replica CA is "+
			"unavailable and none should run", "component", "replica")
		if hs != nil {
			hs.SetComponentStatus(standbyComponent, "degraded",
				reasonCAUnavailable, false)
		}
		return nil, nil
	}
	id, err := replica.NewIdentity(ca, clients.Clock)
	if err != nil {
		return nil, err
	}
	port := defaultReplicaPort
	if n, err := strconv.Atoi(os.Getenv("KWATCH_REPLICA_PORT")); err == nil {
		port = n
	}
	r := &replicas{id: id, runtime: runtime, port: port,
		now: clients.Clock.Now, topo: topo, peers: peers,
		path: filepath.Join(dataDir(), "state.db"),
		address: net.JoinHostPort(os.Getenv("POD_IP"),
			strconv.Itoa(port))}
	if hs != nil {
		r.health = hs
	}
	return r, nil
}

// leases is the Lease client of the election.
func (r *replicas) leases(
	client coordinationclient.LeasesGetter, identity string,
) coordinationclient.LeasesGetter {
	if r == nil {
		return client
	}
	r.watch = &leaseWatch{identity: identity, now: r.now,
		held: r.held, first: r.topo.first(), peers: r.peers}
	return watchedLeases{client: client, watch: r.watch}
}

// leaseTerm is the highest term the Lease names.
func (r *replicas) leaseTerm() uint64 {
	if r == nil || r.watch == nil {
		return 0
	}
	return r.watch.current().term
}

// follow keeps a copy of the primary's state until stopFollowing.
func (r *replicas) follow(ctx context.Context) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stop != nil {
		return
	}
	var err error
	if r.follower, err = storage.OpenFollower(r.path, r.now); err != nil {
		klog.InfoS("the state file cannot be opened yet; trying again",
			"component", "replica", "operation", "follow",
			"reason", err.Error())
	}
	ctx, r.stop = context.WithCancel(ctx)
	r.done = make(chan struct{})
	done := r.done
	if r.health != nil {
		// Not available before the copy says it is caught up.
		r.health.SetStandby(false, 0)
	}
	safego.Go("replica-follow", func() {
		defer close(done)
		ready := r.startReady(ctx)
		defer ready.Wait()
		if follower := r.openCopy(ctx); follower != nil {
			r.keepCopy(ctx, follower)
		}
	})
	r.forwardPorts(ctx)
}

// openCopy returns the follower once its file opens: a pod replaced on
// the same volume starts while the one before it still holds the file.
func (r *replicas) openCopy(ctx context.Context) *storage.Follower {
	for {
		r.mu.Lock()
		follower := r.follower
		r.mu.Unlock()
		if follower != nil {
			return follower
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(copyRetry):
		}
		follower, err := storage.OpenFollower(r.path, r.now)
		if err != nil {
			continue
		}
		r.mu.Lock()
		r.follower = follower
		r.mu.Unlock()
	}
}

// keepCopy follows whoever leads until ctx ends.
func (r *replicas) keepCopy(
	ctx context.Context, follower *storage.Follower,
) {
	replica.Follow(ctx, r.id, r.primary,
		func(ctx context.Context, conn net.Conn) error {
			err := follower.Follow(ctx, conn)
			r.mu.Lock()
			r.cut = r.now()
			r.mu.Unlock()
			return err
		})
}

// primary is the address of the replica that leads, "" when that is this
// one or nobody.
func (r *replicas) primary() string {
	view := r.watch.current()
	if view.holder == "" || view.holder == r.watch.identity {
		return ""
	}
	return view.address
}

// stopFollowing closes the copy, so that it can be opened to lead.
func (r *replicas) stopFollowing() {
	if r == nil {
		return
	}
	r.mu.Lock()
	stop, done := r.stop, r.done
	r.mu.Unlock()
	if stop == nil {
		return
	}
	stop()
	<-done
	r.forwarding.Wait()
	r.mu.Lock()
	follower := r.follower
	r.follower, r.stop = nil, nil
	r.mu.Unlock()
	if follower == nil {
		return
	}
	status := follower.Status()
	if err := follower.Close(); err != nil {
		klog.ErrorS(err, "close the standby file",
			"component", "replica", "operation", "follow")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last = status
}

// held reports how much of the state of term this replica's copy has, and
// since when it is no longer connected.
func (r *replicas) held(term uint64) (copyState, time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	status := r.last
	if r.follower != nil {
		status = r.follower.Status()
	}
	switch {
	case status.Led && status.Term >= term:
		// A primary without standbys may have led on without the Lease
		// hearing of it.
		return copyWhole, time.Time{}
	case status.Term == 0:
		return copyEmpty, time.Time{}
	case status.Term != term:
		return copyPartial, time.Time{}
	case status.Synced:
		return copyWhole, time.Time{}
	case status.Complete:
		return copyWhole, r.cut
	}
	return copyPartial, time.Time{}
}
