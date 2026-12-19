package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
)

// A risk the restored incident was saved with rejoins it inside the
// restore grace without a second timeline note, which the first update
// after the restart would read as news.
func TestRestoredRiskRejoinsWithoutANote(t *testing.T) {
	failing := podSig("service-a")
	risk := sig(failing.Entity, "Risk.NoMemoryLimit", detection.Info)
	risk.Advisory = true
	old := newRig(t, Config{})
	announced(t, old, failing)
	old.raise(at(DefaultSettle+time.Second), risk)
	records := old.m.Export()
	require.Len(t, records, 1)
	require.NotEmpty(t, records[0].AdvisoryKeys, "the risk is saved")
	saved := len(records[0].Timeline)

	r := newRig(t, Config{})
	r.m.Restore(records, at(10*time.Minute))
	r.raise(at(5*time.Minute), failing, risk)
	got := r.of(failing.Entity)
	assert.Contains(t, got.Members, risk.Key())
	assert.Len(t, got.Timeline, saved, "no note for what rejoined")
}

// A second restart inside the restore grace, before any member is back,
// saves the risks again: they are part of the record as much as the
// members, and what rejoins later is still not news.
func TestRestoredRiskIsSavedAgainBeforeItRejoins(t *testing.T) {
	failing := podSig("service-a")
	risk := sig(failing.Entity, "Risk.NoMemoryLimit", detection.Info)
	risk.Advisory = true
	old := newRig(t, Config{})
	announced(t, old, failing)
	old.raise(at(DefaultSettle+time.Second), risk)
	records := old.m.Export()
	require.NotEmpty(t, records[0].AdvisoryKeys)

	r := newRig(t, Config{})
	r.m.Restore(records, at(10*time.Minute))
	again := r.m.Export()

	require.Len(t, again, 1)
	assert.Equal(t, records[0].AdvisoryKeys, again[0].AdvisoryKeys)
}
