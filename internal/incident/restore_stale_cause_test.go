package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// refutableCause is a cause of the root's own settings that a later
// reading can contradict (explain.RefutableRow).
func refutableCause(root inventory.EntityID) *rootcause.CauseRecord {
	return &rootcause.CauseRecord{Rule: "probe-port-mismatch", Root: root,
		Score: 0.8}
}

// savedWithRefutableCause announces a failing workload, blames its own
// probe port and returns the records a restart would find.
func savedWithRefutableCause(t *testing.T) []Record {
	t.Helper()
	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 2, 1, 1)
	r.raise(at(0), crashSig(pod))
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	r.m.mu.Lock()
	r.m.lookup(deploy).Cause = refutableCause(deploy)
	r.m.mu.Unlock()
	return r.m.Export()
}

// A restored incident keeps a cause the rebuilt model cannot confirm
// yet. The events and logs a refutable cause was read from are not in
// the model right after a restart, so a solve that finds none does not
// withdraw it while the restore grace lasts, as the uninterrupted run
// would not have.
func TestRestoredCauseSurvivesTheGraceWithoutItsEvidence(t *testing.T) {
	records := savedWithRefutableCause(t)

	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 2, 1, 1)
	r.m.Restore(records, at(10*time.Minute))
	r.raise(at(time.Minute), crashSig(pod))

	got := r.of(deploy)
	require.NotNil(t, got.Cause, "the saved cause stays in the grace")
	assert.Equal(t, "probe-port-mismatch", got.Cause.Rule)
}

// Without a restart the same solve withdraws the cause: the hold is for
// restored incidents in the grace only.
func TestRefutableCauseIsWithdrawnWhenNotRestored(t *testing.T) {
	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 2, 1, 1)
	r.raise(at(0), crashSig(pod))
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	r.m.mu.Lock()
	r.m.lookup(deploy).Cause = refutableCause(deploy)
	r.m.mu.Unlock()

	r.raise(at(DefaultSettle+time.Minute), notReadySig(pod))

	assert.Nil(t, r.of(deploy).Cause)
}
