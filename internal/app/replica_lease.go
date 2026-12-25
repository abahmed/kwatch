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
)

var (
	errIncompleteReplica = errors.New("this replica does not have the " +
		"whole state yet; leaving the Lease to one that has")
	errStandbyOff = errors.New(
		"the primary's edition runs no standby; not taking the Lease")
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
	// standby is true for the pods the chart adds beside the first one.
	standby bool

	mu   sync.Mutex
	view leaseView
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

// mayTake refuses a Lease that a replica with more of the state should
// get, for a bounded time.
func (w *leaseWatch) mayTake() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.view.holder == w.identity {
		return nil
	}
	state, cut := w.held(w.view.term)
	if state == copyWhole && !cut.IsZero() &&
		cut.Before(w.alive.Add(-cutSlack)) {
		state = copyPartial
	}
	wait := partialWait
	switch {
	case state == copyWhole:
		return nil
	case w.view.term == 0 && !w.standby:
		// No replica ever led with a standby: this is the first pod.
		return nil
	case w.view.term != 0 && w.view.address == "" && w.standby:
		return errStandbyOff
	case state == copyEmpty:
		wait = emptyWait
	}
	now := w.now()
	if w.free.IsZero() {
		w.free = now
	}
	if now.Sub(w.free) < wait {
		return errIncompleteReplica
	}
	klog.InfoS("leading without the whole state: no replica that has it "+
		"took the Lease; incidents and history since the last copy may "+
		"be missing", "component", "replica", "term", w.view.term)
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
	if err := l.watch.mayTake(); err != nil {
		return nil, err
	}
	written, err := l.LeaseInterface.Create(ctx, lease, options)
	if err == nil {
		l.watch.see(written)
	}
	return written, err
}

// Update refuses to take a Lease this replica should leave to another.
func (l watchedLease) Update(
	ctx context.Context, lease *coordinationv1.Lease,
	options metav1.UpdateOptions,
) (*coordinationv1.Lease, error) {
	if viewOf(lease).holder == l.watch.identity {
		if err := l.watch.mayTake(); err != nil {
			return nil, err
		}
	}
	l.watch.stamp(lease)
	written, err := l.LeaseInterface.Update(ctx, lease, options)
	if err == nil {
		l.watch.see(written)
	}
	return written, err
}
