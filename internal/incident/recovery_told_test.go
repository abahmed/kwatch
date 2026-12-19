package incident

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

func noChange(*rig, inventory.EntityID) {}

// A told recovery that held is handed over once, so its thread hears the
// confirmation once.
func TestToldRecoveryIsConfirmedOnce(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute, noChange)
	r.m.NoteResolveTold(p.ID)
	resolved := p.Resolved.Sub(t0)

	r.tick(at(resolved + ConfirmWindow - time.Minute))
	assert.Empty(t, r.m.TakeConfirmed(), "window not over")

	r.tick(at(resolved + ConfirmWindow))
	got := r.m.TakeConfirmed()
	require.Len(t, got, 1)
	assert.Equal(t, p.ID, got[0].ID)
	assert.True(t, got[0].Recovery.Confirmed())

	r.tick(at(resolved + ConfirmWindow + time.Minute))
	assert.Empty(t, r.m.TakeConfirmed(), "said once")
}

// A recovery whose resolve no thread heard is marked confirmed (the
// dashboard shows it) but never handed over.
func TestUntoldRecoveryIsNotHandedOver(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute, noChange)
	r.tick(at(p.Resolved.Sub(t0) + ConfirmWindow))

	assert.True(t, r.of(p.Root).Recovery.Confirmed())
	assert.Empty(t, r.m.TakeConfirmed())
}

// A failure inside the window reopens the incident: nothing is handed
// over, even for a told recovery.
func TestReturnInsideTheWindowIsNotConfirmedToTheThread(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute, noChange)
	r.m.NoteResolveTold(p.ID)
	back := p.Resolved.Sub(t0) + 12*time.Minute
	r.raise(at(back), podSig("service-a"))
	tickEvery(r, back, back+ConfirmWindow+time.Minute)

	assert.Empty(t, r.m.TakeConfirmed())
	assert.False(t, r.of(p.Root).Recovery.Told, "a new occurrence")
}

// The told mark and the confirmation are saved: a restart after the
// confirmation was made does not hand it over again, and one before it
// still does.
func TestConfirmationIsNotRepeatedAfterARestart(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute, noChange)
	r.m.NoteResolveTold(p.ID)
	resolved := p.Resolved.Sub(t0)

	before := restartedFrom(t, r)
	before.tick(at(resolved + ConfirmWindow))
	assert.Len(t, before.m.TakeConfirmed(), 1, "told survives a restart")

	r.tick(at(resolved + ConfirmWindow))
	require.Len(t, r.m.TakeConfirmed(), 1)
	after := restartedFrom(t, r)
	after.tick(at(resolved + ConfirmWindow + time.Minute))
	assert.Empty(t, after.m.TakeConfirmed(), "not made twice")
}

// restartedFrom is a fresh manager restored from r's saved records.
func restartedFrom(t *testing.T, r *rig) *rig {
	t.Helper()
	data, err := json.Marshal(r.m.Export())
	require.NoError(t, err)
	var back []Record
	require.NoError(t, json.Unmarshal(data, &back))
	fresh := newRig(t, Config{})
	fresh.m.Restore(back, time.Time{})
	return fresh
}

// Only a recovery can be told: noting the resolve of anything else is
// ignored.
func TestOnlyARecoveryTakesTheToldMark(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute, noChange)
	r.m.mu.Lock()
	r.m.incidents[p.ID].Recovery.Watching = false
	r.m.mu.Unlock()
	r.m.NoteResolveTold(p.ID)
	assert.False(t, r.of(p.Root).Recovery.Told)
	r.m.NoteResolveTold("missing")
}

func TestFixWordsNamesTheChangeTheRecoveryFollowed(t *testing.T) {
	_, p := recoveredRig(t, 4*time.Minute,
		func(r *rig, pod inventory.EntityID) {
			r.change(pod, 3*time.Minute, inventory.Change{
				Commit: "952c55b", Fields: image("a:v1", "a:v2").Fields})
		})
	assert.Equal(t, "deploy of commit 952c55b to service-a", p.FixWords())
	_, none := recoveredRig(t, 4*time.Minute, noChange)
	assert.Empty(t, none.FixWords())
}
