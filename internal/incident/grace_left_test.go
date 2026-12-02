package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
