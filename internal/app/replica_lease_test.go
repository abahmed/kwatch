package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	coordinationv1 "k8s.io/api/coordination/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// leaseHeld is a Lease of holder renewed at at, with a primary's marks.
func leaseHeld(holder string, term string, at time.Time) *coordinationv1.Lease {
	renewed := metav1.NewMicroTime(at)
	lease := &coordinationv1.Lease{
		Spec: coordinationv1.LeaseSpec{RenewTime: &renewed}}
	if holder != "" {
		lease.Spec.HolderIdentity = &holder
	}
	if term != "" {
		lease.Annotations = map[string]string{
			annotationReplicaTerm: term, annotationReplicaAddress: "a:1"}
	}
	return lease
}

// fakePeers answers for the other replicas of a test.
type fakePeers struct{ isAlone, isOutdated bool }

func (p fakePeers) alone(context.Context) bool    { return p.isAlone }
func (p fakePeers) outdated(context.Context) bool { return p.isOutdated }

func TestWhoMayTakeAFreeLease(t *testing.T) {
	start := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	died := start.Add(10 * time.Minute)
	noStandby := leaseHeld("old", "3", died)
	delete(noStandby.Annotations, annotationReplicaAddress)
	cases := map[string]struct {
		lease *coordinationv1.Lease
		held  copyState
		cut   time.Time
		// later is a pod beside the first one.
		later bool
		// fresh is the Create path: the Lease did not exist.
		fresh bool
		peers fakePeers
		// wait is how long it leaves the Lease to others.
		wait time.Duration
	}{
		"the first pod of a new installation": {
			lease: leaseHeld("", "", died), fresh: true},
		"a later pod of a new installation": {
			lease: leaseHeld("", "", died), fresh: true, later: true,
			wait: emptyWait},
		"the first pod at an unstamped Lease": {
			lease: leaseHeld("", "", died), wait: emptyWait},
		"made again under the holder's name": {
			lease: leaseHeld("me", "3", died), wait: emptyWait},
		"its own Lease before any term": {lease: leaseHeld("me", "", died)},
		"has everything": {lease: leaseHeld("old", "3", died),
			held: copyWhole},
		"has everything on an older revision": {
			lease: leaseHeld("old", "3", died), held: copyWhole,
			peers: fakePeers{isOutdated: true}, wait: revisionDefer},
		"cut as the primary died": {lease: leaseHeld("old", "3", died),
			held: copyWhole, cut: died.Add(-3 * time.Second)},
		"cut long before": {lease: leaseHeld("old", "3", died),
			held: copyWhole, cut: start, wait: partialWait},
		"has a part": {lease: leaseHeld("old", "3", died),
			held: copyPartial, wait: partialWait},
		"has nothing": {lease: leaseHeld("old", "3", died),
			wait: emptyWait},
		"has nothing and is alone": {lease: leaseHeld("old", "3", died),
			peers: fakePeers{isAlone: true}},
		"alone at an unstamped Lease": {lease: leaseHeld("", "", died),
			peers: fakePeers{isAlone: true}, wait: emptyWait},
		"a later pod the primary ran no standby for": {lease: noStandby,
			held: copyPartial, later: true, wait: partialWait},
		"the first pod without standbys": {lease: noStandby,
			held: copyWhole},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			now := died
			w := &leaseWatch{identity: "me", first: !tc.later,
				peers: tc.peers, now: func() time.Time { return now },
				held: func(uint64) (copyState, time.Time) {
					return tc.held, tc.cut
				}}
			w.see(tc.lease)
			now = now.Add(leaderLeaseDuration)
			ctx := context.Background()

			assert.Equal(t, tc.wait == 0, w.mayTake(ctx, tc.fresh) == nil)
			now = now.Add(tc.wait - time.Second)
			assert.Equal(t, tc.wait == 0, w.mayTake(ctx, tc.fresh) == nil)
			// Better an incomplete kwatch than none.
			now = now.Add(time.Second)
			assert.NoError(t, w.mayTake(ctx, tc.fresh))
		})
	}
}

// A primary that comes back in time starts the wait over.
func TestARenewalRestartsTheWait(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	w := &leaseWatch{identity: "me", now: func() time.Time { return now },
		held: func(uint64) (copyState, time.Time) {
			return copyPartial, time.Time{}
		}}
	w.see(leaseHeld("old", "3", now))
	assert.Error(t, w.mayTake(context.Background(), false))
	now = now.Add(partialWait - time.Second)
	w.see(leaseHeld("old", "3", now))
	now = now.Add(2 * time.Second)

	assert.Error(t, w.mayTake(context.Background(), false))
}

func TestAnOlderTermIsNeverStamped(t *testing.T) {
	now := time.Now()
	w := &leaseWatch{identity: "me", now: time.Now}
	lease := leaseHeld("me", "7", now)
	w.see(lease)
	w.lead("b:2", 6)

	w.stamp(lease)
	assert.Equal(t, "7", lease.Annotations[annotationReplicaTerm])

	w.lead("b:2", 8)
	w.stamp(lease)
	assert.Equal(t, "8", lease.Annotations[annotationReplicaTerm])
	assert.Equal(t, "b:2", lease.Annotations[annotationReplicaAddress])
}

// A pod made again under the name of the holder has the name, not the
// state: it leaves the Lease to a standby like any other replica. Once it
// wrote the Lease itself, it renews freely.
func TestTheHoldersNameIsNoProofOfItsState(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	state := copyEmpty
	w := &leaseWatch{identity: "me", now: func() time.Time { return now },
		held: func(uint64) (copyState, time.Time) {
			return state, time.Time{}
		}}
	ctx := context.Background()
	w.see(leaseHeld("me", "3", now))
	assert.Error(t, w.mayTake(ctx, false), "a new pod with an empty disk")

	state = copyWhole
	assert.NoError(t, w.mayTake(ctx, false), "a restart on its own disk")
	w.wrote(leaseHeld("me", "3", now))
	state = copyEmpty
	assert.NoError(t, w.mayTake(ctx, false), "it leads and renews")

	w.see(leaseHeld("other", "4", now))
	w.see(leaseHeld("me", "4", now))
	assert.Error(t, w.mayTake(ctx, false), "it lost the Lease since")
}
