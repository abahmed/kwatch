package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A restored incident whose finding comes back inside the restore grace
// and then clears recovered when it cleared: its hold counts from
// there, as without a restart, not from the end of the grace.
func TestRestoredRecoveryInGraceCountsFromWhenSeen(t *testing.T) {
	r := restoredQuiet(t, Config{})
	r.m.SettleGrace(at(4 * time.Minute))
	r.raise(at(time.Minute), podSig("service-a"))
	r.clear(at(2*time.Minute), podSig("service-a"))

	wantNone(t, r.tick(at(3*time.Minute)))
	assert.Equal(t, Open, r.only().State, "the grace holds the state")
	wantNone(t, r.tick(at(4*time.Minute)))
	got := r.only()
	assert.Equal(t, Recovering, got.State)
	assert.Equal(t, at(2*time.Minute), got.RecoveringSince,
		"counted from when it cleared")
	ds := r.tick(at(2*time.Minute + DefaultHold))
	require.Len(t, ds, 1)
	assert.Equal(t, Resolve, ds[0].Action)
}

// A finding that clears and comes back inside the grace leaves no
// recovery time behind.
func TestRestoredReturnInGraceForgetsTheRecovery(t *testing.T) {
	r := restoredQuiet(t, Config{})
	r.m.SettleGrace(at(4 * time.Minute))
	r.raise(at(time.Minute), podSig("service-a"))
	r.clear(at(2*time.Minute), podSig("service-a"))
	r.raise(at(3*time.Minute), podSig("service-a"))
	r.clear(at(5*time.Minute), podSig("service-a"))

	wantNone(t, r.tick(at(5*time.Minute)))
	got := r.only()
	assert.Equal(t, Recovering, got.State)
	assert.Equal(t, at(5*time.Minute), got.RecoveringSince)
}

// A wait for missing data restarts the hold, not the failure: the
// incident was failing until its last failure was seen to leave, also
// when it left while the object could not be observed.
func TestMissingDataHoldDoesNotLengthenTheFailure(t *testing.T) {
	for name, lostFirst := range map[string]bool{
		"sight lost while recovering": false,
		"left while unobserved":       true,
	} {
		t.Run(name, func(t *testing.T) {
			sight := &kindSight{}
			r := newRig(t, Config{Verifiable: sight.verifiable})
			announced(t, r, podSig("service-a"))
			lose := func() {
				sight.hidden = map[inventory.Kind]bool{kube.KindPod: true}
			}
			if lostFirst {
				lose()
			}
			r.clear(at(2*time.Minute), podSig("service-a"))
			r.tick(at(2 * time.Minute))
			lose()
			r.tick(at(3 * time.Minute))
			r.tick(at(20 * time.Minute))
			sight.hidden = nil
			r.tick(at(21 * time.Minute))
			r.tick(at(30 * time.Minute))

			got := r.only()
			require.Equal(t, Resolved, got.State)
			assert.Equal(t, at(2*time.Minute), got.RecoveredAt())
		})
	}
}
