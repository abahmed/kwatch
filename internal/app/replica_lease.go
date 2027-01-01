package app

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	coordinationclient "k8s.io/client-go/kubernetes/typed/coordination/v1"
	"k8s.io/klog/v2"
)

// The Lease also says where the primary's copy of the state is served and
// the highest term any replica led with. Both travel with the reads and
// writes the election makes anyway.
const (
	annotationReplicaAddress = "kwatch.dev/replica-address"
	annotationReplicaTerm    = "kwatch.dev/replica-term"
)

const (
	// partialWait is how long a replica that lacks the newest part of the
	// state leaves a free Lease to one that has it all.
	partialWait = time.Minute
	// emptyWait is the same for one that has nothing: leading would throw
	// away the history of a primary whose volume is slow to attach.
	emptyWait = 10 * time.Minute
	// cutSlack is how long before the primary's last sign of life a
	// standby may have lost its connection and still be complete.
	cutSlack = 3 * leaderRetryPeriod
	// revisionDefer is how long a standby on an older revision of its
	// StatefulSet leaves a free Lease to one on the newest, so a
	// rolling update moves the lead fewer times.
	revisionDefer = 15 * time.Second
)

var (
	errIncompleteReplica = errors.New("this replica does not have the " +
		"whole state yet; leaving the Lease to one that has")
	errOlderRevision = errors.New("this replica runs an older revision; " +
		"leaving the Lease to one on the newest for a moment")
)

// copyState is how much of the primary's state this replica holds.
type copyState int

const (
	copyEmpty copyState = iota
	copyPartial
	copyWhole
)

// leaseView is what the last read or write of the Lease said.
type leaseView struct {
	holder, address string
	term            uint64
	renewed         time.Time // by the holder's clock
}

func viewOf(lease *coordinationv1.Lease) leaseView {
	v := leaseView{address: lease.Annotations[annotationReplicaAddress]}
	v.term, _ = strconv.ParseUint(
		lease.Annotations[annotationReplicaTerm], 10, 64)
	if lease.Spec.HolderIdentity != nil {
		v.holder = *lease.Spec.HolderIdentity
	}
	if lease.Spec.RenewTime != nil {
		v.renewed = lease.Spec.RenewTime.Time
	}
	return v
}

// leaseWatch follows the Lease through the election's own requests.
type leaseWatch struct {
	identity string
	now      func() time.Time
	// held is what this replica has of the state of term. cut is when its
	// connection ended, zero while it lasts.
	held func(term uint64) (state copyState, cut time.Time)
	// first is true for the pod that may take a Lease nobody ever held
	// (replicaTopology.first).
	first bool
	// peers answers about the other replicas; nil knows none.
	peers leasePeers

	mu   sync.Mutex
	view leaseView
	// mine is true while this process holds the Lease. The holder's name
	// does not say so: a pod made again keeps its name, not its state.
	mine bool
	// alive is when, by this replica's clock, the holder last renewed.
	alive time.Time
	// free is when this replica first found the Lease free to take.
	free time.Time
	// address and term are this replica's own while it leads.
	address string
	term    uint64
}

// see records what the Lease says.
func (w *leaseWatch) see(lease *coordinationv1.Lease) {
	w.mu.Lock()
	defer w.mu.Unlock()
	next := viewOf(lease)
	if next.holder != w.view.holder || !next.renewed.Equal(w.view.renewed) {
		if next.holder != "" {
			w.alive = w.now()
			w.free = time.Time{}
		}
	}
	w.view = next
	if next.holder != w.identity {
		w.mine = false
	}
}

// wrote records a Lease this process wrote.
func (w *leaseWatch) wrote(lease *coordinationv1.Lease) {
	w.see(lease)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.mine = w.view.holder == w.identity
}

func (w *leaseWatch) current() leaseView {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.view
}

// lead makes every write of the Lease from now on say where this
// replica serves its state.
func (w *leaseWatch) lead(address string, term uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.address, w.term = address, term
}

// leasePeers is what taking the Lease asks about the other replicas
// (replicaPeers).
type leasePeers interface {
	// alone reports that no other kwatch pod can have a copy.
	alone(ctx context.Context) bool
	// outdated reports that this pod runs an older revision than its
	// StatefulSet's newest.
	outdated(ctx context.Context) bool
}

// mayTake refuses, for a bounded time, a Lease that a replica with more
// of the state or on the newest revision should get. fresh is true on
// the Create path: the Lease did not exist.
// A Lease in this pod's name that no replica led with a term hides no
// newer state.
func (w *leaseWatch) mayTake(ctx context.Context, fresh bool) error {
	w.mu.Lock()
	view, alive, mine := w.view, w.alive, w.mine
	w.mu.Unlock()
	if view.holder == w.identity && (mine || view.term == 0) {
		return nil
	}
	state, cut := w.held(view.term)
	if state == copyWhole && !cut.IsZero() &&
		cut.Before(alive.Add(-cutSlack)) {
		state = copyPartial
	}
	return w.waited(w.waitFor(ctx, view.term, state, fresh), state,
		view.term)
}

// waitFor is how long this replica leaves a free Lease to others.
func (w *leaseWatch) waitFor(
	ctx context.Context, term uint64, state copyState, fresh bool,
) time.Duration {
	switch {
	case term == 0 && fresh && w.first:
		// Nobody ever held the Lease: this is the first pod.
		return 0
	case state == copyWhole:
		if w.peers != nil && w.peers.outdated(ctx) {
			return revisionDefer
		}
		return 0
	case term != 0 && w.peers != nil && w.peers.alone(ctx):
		// Nobody else can have more of the state.
		return 0
	case state == copyEmpty:
		return emptyWait
	}
	return partialWait
}

// waited reports whether wait has passed since the Lease was first
// found free.
func (w *leaseWatch) waited(
	wait time.Duration, state copyState, term uint64,
) error {
	if wait == 0 {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	if w.free.IsZero() {
		w.free = now
	}
	switch {
	case now.Sub(w.free) >= wait:
	case state == copyWhole:
		return errOlderRevision
	default:
		return errIncompleteReplica
	}
	if state != copyWhole {
		klog.InfoS("leading without the whole state: no replica that "+
			"has it took the Lease; incidents and history since the "+
			"last copy may be missing", "component", "replica",
			"term", term)
	}
	return nil
}

// stamp writes this replica's address and term on a Lease it holds. A
// Lease keeps the highest term, whoever writes it.
func (w *leaseWatch) stamp(lease *coordinationv1.Lease) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.term == 0 || w.term < w.view.term {
		return
	}
	if lease.Annotations == nil {
		lease.Annotations = map[string]string{}
	}
	lease.Annotations[annotationReplicaAddress] = w.address
	lease.Annotations[annotationReplicaTerm] =
		strconv.FormatUint(w.term, 10)
}

// watchedLeases is the Lease client the election uses with standbys.
type watchedLeases struct {
	client coordinationclient.LeasesGetter
	watch  *leaseWatch
}

func (l watchedLeases) Leases(
	namespace string,
) coordinationclient.LeaseInterface {
	return watchedLease{l.client.Leases(namespace), l.watch}
}

type watchedLease struct {
	coordinationclient.LeaseInterface
	watch *leaseWatch
}

func (l watchedLease) Get(
	ctx context.Context, name string, options metav1.GetOptions,
) (*coordinationv1.Lease, error) {
	lease, err := l.LeaseInterface.Get(ctx, name, options)
	if err == nil {
		l.watch.see(lease)
	}
	return lease, err
}

// Create is the first write of a Lease that does not exist.
func (l watchedLease) Create(
	ctx context.Context, lease *coordinationv1.Lease,
	options metav1.CreateOptions,
) (*coordinationv1.Lease, error) {
	if err := l.watch.mayTake(ctx, true); err != nil {
		return nil, err
	}
	written, err := l.LeaseInterface.Create(ctx, lease, options)
	if err == nil {
		l.watch.wrote(written)
	}
	return written, err
}

// Update refuses to take a Lease this replica should leave to another.
func (l watchedLease) Update(
	ctx context.Context, lease *coordinationv1.Lease,
	options metav1.UpdateOptions,
) (*coordinationv1.Lease, error) {
	if viewOf(lease).holder == l.watch.identity {
		if err := l.watch.mayTake(ctx, false); err != nil {
			return nil, err
		}
	}
	l.watch.stamp(lease)
	written, err := l.LeaseInterface.Update(ctx, lease, options)
	if err == nil {
		l.watch.wrote(written)
	}
	return written, err
}
