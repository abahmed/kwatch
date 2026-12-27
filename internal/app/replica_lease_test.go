package app

import (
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

func TestWhoMayTakeAFreeLease(t *testing.T) {
	start := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	died := start.Add(10 * time.Minute)
	noStandby := leaseHeld("old", "3", died)
	delete(noStandby.Annotations, annotationReplicaAddress)
	const never = -1
	cases := map[string]struct {
		lease   *coordinationv1.Lease
		held    copyState
		cut     time.Time
		standby bool
		// wait is how long it leaves the Lease to others.
		wait time.Duration
	}{
		"the first pod of an installation": {
			lease: leaseHeld("", "", died)},
		"a standby of a new installation": {
			lease: leaseHeld("", "", died), standby: true,
			wait: emptyWait},
		"it holds the Lease": {lease: leaseHeld("me", "3", died)},
		"has everything": {lease: leaseHeld("old", "3", died),
			held: copyWhole},
		"cut as the primary died": {lease: leaseHeld("old", "3", died),
			held: copyWhole, cut: died.Add(-3 * time.Second)},
		"cut long before": {lease: leaseHeld("old", "3", died),
			held: copyWhole, cut: start, wait: partialWait},
		"has a part": {lease: leaseHeld("old", "3", died),
			held: copyPartial, wait: partialWait},
		"has nothing": {lease: leaseHeld("old", "3", died),
			wait: emptyWait},
		"a standby the primary does not run": {lease: noStandby,
			held: copyPartial, standby: true, wait: never},
		"the first pod without standbys": {lease: noStandby,
			held: copyWhole},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			now := died
			w := &leaseWatch{identity: "me", standby: tc.standby,
				now: func() time.Time { return now },
				held: func(uint64) (copyState, time.Time) {
					return tc.held, tc.cut
				}}
			w.see(tc.lease)
			now = now.Add(leaderLeaseDuration)

			assert.Equal(t, tc.wait == 0, w.mayTake() == nil)
			if tc.wait == never {
				now = now.Add(24 * time.Hour)
				assert.Error(t, w.mayTake())
				return
			}
			now = now.Add(tc.wait - time.Second)
			assert.Equal(t, tc.wait == 0, w.mayTake() == nil)
			// Better an incomplete kwatch than none.
			now = now.Add(time.Second)
			assert.NoError(t, w.mayTake())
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
	assert.Error(t, w.mayTake())
	now = now.Add(partialWait - time.Second)
	w.see(leaseHeld("old", "3", now))
	now = now.Add(2 * time.Second)

	assert.Error(t, w.mayTake())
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
