package incident

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The on-call acknowledges the node page while its recovery hold runs
// (the node came back, nobody trusts it yet). It resolves, then fails
// again inside ReopenWindow: the same incident, in the same thread. The
// ack was written for this incident, after it first opened, so the
// reopened incident is acknowledged and its held page does not page
// again, as when the ack was set while it was open.
func TestAckSetDuringTheRecoveryHoldOutlivesTheReopen(t *testing.T) {
	for _, whileOpen := range []bool{true, false} {
		r, _ := pagedRig(t)
		if whileOpen {
			setAckAt(t, r, nodeID(), "replacing the node", at(2*time.Minute))
			r.tick(at(2 * time.Minute))
		}
		r.clear(at(5*time.Minute), nodeDown())
		r.tick(at(5 * time.Minute))
		if !whileOpen {
			setAckAt(t, r, nodeID(), "replacing the node", at(6*time.Minute))
		}
		resolved := resolveTick(r, 5*time.Minute+10*time.Second, time.Hour)
		if resolved == 0 {
			t.Fatalf("whileOpen=%v: never resolved", whileOpen)
		}
		raiseAt := resolved + 10*time.Minute
		r.raise(at(raiseAt), nodeDown())
		for now := raiseAt; now < raiseAt+2*time.Hour; now += 10 * time.Second {
			for _, d := range r.tick(at(now)) {
				if d.Incident.Tier == Page {
					t.Errorf("whileOpen=%v: acknowledged node paged "+
						"again at %v after its reopen (%s)", whileOpen,
						now, d.Reason)
				}
			}
		}
	}
}

// resolveTick ticks r every 10 seconds from from to to and returns when
// an incident resolved; zero when none did.
func resolveTick(r *rig, from, to time.Duration) time.Duration {
	for now := from; now < to; now += 10 * time.Second {
		for _, d := range r.tick(at(now)) {
			if d.Action == Resolve {
				return now
			}
		}
	}
	return 0
}

// A reopened incident saves when it first opened, so the floor of its
// acks outlives a restart. A record saved before FirstOpened existed
// restores with its Opened as the floor, as before.
func TestFirstOpeningIsSavedAndOlderRecordsLoad(t *testing.T) {
	r, _ := pagedRig(t)
	opened := r.only().Opened
	r.clear(at(5*time.Minute), nodeDown())
	resolved := resolveTick(r, 5*time.Minute, time.Hour)
	require.NotZero(t, resolved)
	reopenAt := at(resolved + 10*time.Minute)
	r.raise(reopenAt, nodeDown())
	r.tick(reopenAt)
	recs := r.m.Export()
	require.Len(t, recs, 1)
	require.Equal(t, reopenAt, recs[0].Opened)
	assert.Equal(t, opened, recs[0].FirstOpened)

	raw, err := json.Marshal(recs[0])
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	require.Contains(t, fields, "FirstOpened")
	delete(fields, "FirstOpened")
	raw, err = json.Marshal(fields)
	require.NoError(t, err)
	var old Record
	require.NoError(t, json.Unmarshal(raw, &old))

	grace := reopenAt.Add(5 * time.Minute)
	saved, older := newRig(t, Config{}), newRig(t, Config{})
	saved.m.Restore(recs, grace)
	older.m.Restore([]Record{old}, grace)
	got := saved.only()
	assert.Equal(t, opened, firstOpening(&got))
	got = older.only()
	assert.Equal(t, reopenAt, firstOpening(&got))
}
