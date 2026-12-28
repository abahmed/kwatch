package incident

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// recoveredRig fails service-a from 0 for failFor, with the change set
// up by setup, and returns the rig and the resolved incident.
func recoveredRig(
	t *testing.T, failFor time.Duration,
	setup func(r *rig, pod inventory.EntityID),
) (*rig, Incident) {
	t.Helper()
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	setup(r, serviceA.Entity)
	failOnce(r, serviceA, 0, failFor)
	return r, r.of(serviceA.Entity)
}

func TestResolveRecordsWhatTheRecoveryFollowed(t *testing.T) {
	tests := []struct {
		name    string
		failFor time.Duration
		setup   func(r *rig, pod inventory.EntityID)
		want    string
	}{
		{"a plain edit is left to the existing fix record", 4 * time.Minute,
			func(r *rig, pod inventory.EntityID) {
				r.change(pod, 3*time.Minute, image("a:v1", "a:v2"))
			}, ""},
		{"an object created", 4 * time.Minute,
			func(r *rig, pod inventory.EntityID) {
				secret := entity("secret", "db-creds")
				r.observe(secret)
				r.relate(pod, inventory.References, secret)
				r.change(secret, 3*time.Minute,
					inventory.Change{Created: true})
			}, "creation of Secret db-creds"},
		{"a commit its tool deployed", 4 * time.Minute,
			func(r *rig, pod inventory.EntityID) {
				r.change(pod, 3*time.Minute, inventory.Change{
					Commit: "952c55b", Fields: image("a:v1", "a:v2").Fields})
			}, "deploy of commit 952c55b to service-a"},
		{"no change at all", 4 * time.Minute,
			func(*rig, inventory.EntityID) {}, ""},
		{"a change before the failures began", 4 * time.Minute,
			func(r *rig, pod inventory.EntityID) {
				r.change(pod, -time.Minute, image("a:v1", "a:v2"))
			}, ""},
		{"a creation too long before the recovery", 30 * time.Minute,
			func(r *rig, pod inventory.EntityID) {
				secret := entity("secret", "db-creds")
				r.observe(secret)
				r.relate(pod, inventory.References, secret)
				r.change(secret, 5*time.Minute,
					inventory.Change{Created: true})
			}, ""},
		{"a creation before the failures began", 4 * time.Minute,
			func(r *rig, pod inventory.EntityID) {
				secret := entity("secret", "db-creds")
				r.observe(secret)
				r.relate(pod, inventory.References, secret)
				r.change(secret, -time.Minute,
					inventory.Change{Created: true})
			}, ""},
		{"only a scale, which reacts to the failure", 4 * time.Minute,
			func(r *rig, pod inventory.EntityID) {
				r.change(pod, 3*time.Minute, inventory.Change{
					Fields: []inventory.FieldChange{{
						Path: "spec.replicas", Before: "2", After: "4"}}})
			}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, p := recoveredRig(t, tt.failFor, tt.setup)
			if tt.want == "" {
				assert.Nil(t, p.Recovery.After)
				return
			}
			require.NotNil(t, p.Recovery.After)
			assert.Equal(t, tt.want, p.Recovery.After.What)
			assert.True(t, p.Recovery.After.At.Before(p.Resolved))
		})
	}
}

// A recovery that stays healthy for ConfirmWindow is marked, with no
// message of its own.
func TestRecoveryIsConfirmedAfterTheWindow(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute, func(*rig, inventory.EntityID) {})
	require.True(t, p.Recovery.Watching)
	resolved := p.Resolved.Sub(t0)
	revision := p.Revision

	wantNone(t, r.tick(at(resolved+ConfirmWindow-time.Minute)))
	assert.False(t, r.of(p.Root).Recovery.Confirmed(), "window not over")

	wantNone(t, r.tick(at(resolved+ConfirmWindow)))
	got := r.of(p.Root)
	assert.True(t, got.Recovery.Confirmed())
	assert.Equal(t, at(resolved+ConfirmWindow), got.Recovery.ConfirmedAt)
	assert.Contains(t, timelineOf(got), "fix confirmed: healthy for 30m")
	assert.Equal(t, revision, got.Revision, "nothing was announced for it")
}

// A failure inside the window reopens the incident: the recovery did not
// hold, so nothing is confirmed, and the earlier recovery stays in its
// history with what it followed.
func TestRecoveryIsNotConfirmedWhenItReturnsInTheWindow(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute,
		func(r *rig, pod inventory.EntityID) {
			r.change(pod, 3*time.Minute, inventory.Change{Commit: "952c55b",
				Fields: image("a:v1", "a:v2").Fields})
		})
	back := p.Resolved.Sub(t0) + 12*time.Minute
	r.raise(at(back), podSig("service-a"))
	tickEvery(r, back, back+ConfirmWindow+time.Minute)

	got := r.of(p.Root)
	assert.NotEqual(t, Resolved, got.State)
	assert.False(t, got.Recovery.Confirmed())
	assert.Nil(t, got.Recovery.After, "the new occurrence has not ended")
	require.NotEmpty(t, got.History)
	last := got.History[len(got.History)-1]
	assert.Equal(t, p.Resolved, last.Resolved)
	assert.NotEmpty(t, last.FixWhat, "the earlier recovery is worded")
}

// A failure that returns after the window but inside ReopenWindow finds
// a recovery that held, and links to what it followed.
func TestRecoveryThatHeldIsRememberedWhenItReturns(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute,
		func(r *rig, pod inventory.EntityID) {
			r.change(pod, 3*time.Minute, image("a:v1", "a:v2"))
		})
	resolved := p.Resolved.Sub(t0)
	tickEvery(r, resolved, resolved+ConfirmWindow+time.Minute)
	require.True(t, r.of(p.Root).Recovery.Confirmed())
	back := resolved + ConfirmWindow + 5*time.Minute
	r.raise(at(back), podSig("service-a"))
	tickEvery(r, back, back+time.Minute)

	got := r.of(p.Root)
	assert.False(t, got.Recovery.Confirmed(), "a new occurrence")
	last := got.History[len(got.History)-1]
	assert.Greater(t, got.Opened.Sub(last.Resolved), ConfirmWindow)
}

// What is not a recovery is never confirmed.
func TestOnlyARecoveryIsWatchedForConfirmation(t *testing.T) {
	tests := []struct {
		why  Reason
		want bool
	}{
		{"healthy for 3m0s", true},
		{ReasonDeletedWhileFailing, false},
		{ReasonSuperseded, false},
		{ReasonRecoveredUnheard, false},
		{Reason(StoppedTrackingPrefix + "2h"), false},
	}
	for _, tt := range tests {
		t.Run(string(tt.why), func(t *testing.T) {
			assert.Equal(t, tt.want, isRecovery(tt.why))
		})
	}
}

// An incident that recovered while settling was told to no one: its
// quiet end is neither confirmed nor reopened as "failing again".
func TestSilentRecoveryIsNotConfirmed(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.raise(at(0), serviceA)
	r.clear(at(10*time.Second), serviceA)
	r.tick(at(10 * time.Second))
	wantNone(t, r.tick(at(ConfirmWindow+time.Minute)))

	assert.False(t, r.of(serviceA.Entity).Recovery.Confirmed())
	wantNone(t, r.tick(at(ConfirmWindow+2*time.Minute)))
}

// The recovery and its confirmation survive a restart, and a record
// written before they existed restores without them.
func TestRecoveryRoundTripsThroughTheStoredRecord(t *testing.T) {
	r, p := recoveredRig(t, 4*time.Minute,
		func(r *rig, pod inventory.EntityID) {
			r.change(pod, 3*time.Minute, inventory.Change{Commit: "952c55b",
				Fields: image("a:v1", "a:v2").Fields})
		})
	r.tick(at(p.Resolved.Sub(t0) + ConfirmWindow))
	records := r.m.Export()
	require.Len(t, records, 1)

	data, err := json.Marshal(records)
	require.NoError(t, err)
	var back []Record
	require.NoError(t, json.Unmarshal(data, &back))
	fresh := newRig(t, Config{})
	fresh.m.Restore(back, time.Time{})

	got := fresh.of(p.Root)
	require.NotNil(t, got.Recovery.After)
	assert.Equal(t, "deploy of commit 952c55b to service-a",
		got.Recovery.After.What)
	assert.True(t, got.Recovery.Watching)
	assert.True(t, got.Recovery.Confirmed())
}

func TestRecordWithoutARecoveryRestoresWithout(t *testing.T) {
	old := `[{"ID":"inc-1","Root":{"Kind":"pod","Namespace":"shop",` +
		`"Name":"service-a"},"State":3,"Tier":1,` +
		`"History":[{"Opened":"2026-01-05T12:00:00Z",` +
		`"Resolved":"2026-01-05T12:07:00Z","Fix":"rollback"}]}]`
	var records []Record
	require.NoError(t, json.Unmarshal([]byte(old), &records))

	p := restored(records[0])

	assert.Equal(t, Recovery{}, p.Recovery)
	require.Len(t, p.History, 1)
}

// An incident that did not recover (not watched) is never confirmable.
func TestOnlyAWatchedRecoveryIsConfirmable(t *testing.T) {
	p := &Incident{State: Resolved, Resolved: t0, Tier: Notify}
	p.sent.told = true
	assert.False(t, confirmable(p), "resolved but not a recovery")
	p.Recovery.Watching = true
	assert.True(t, confirmable(p))
	p.Recovery.ConfirmedAt = t0
	assert.False(t, confirmable(p), "already confirmed")
}

// What the existing fix record lacked is worded into FixWhat, which the
// "Last recovered after" recurrence line reads: a deploy with its commit, and
// a change to an object the failure depends on. A root that never
// changed and has no such change says nothing.
func TestOccurrenceWordsWhatTheFixRecordLacked(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig, pod inventory.EntityID)
		want  string
	}{
		{"a deploy with its commit", func(r *rig, pod inventory.EntityID) {
			r.change(pod, 3*time.Minute, inventory.Change{
				Commit: "952c55b", Fields: image("a:v1", "a:v2").Fields})
		}, "deploy of commit 952c55b to service-a"},
		{"a dependency created", func(r *rig, pod inventory.EntityID) {
			secret := entity("secret", "db-creds")
			r.observe(secret)
			r.relate(pod, inventory.References, secret)
			r.change(secret, 3*time.Minute, inventory.Change{Created: true})
		}, "creation of Secret db-creds"},
		{"nothing changed", func(*rig, inventory.EntityID) {}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, p := recoveredRig(t, 4*time.Minute, tt.setup)
			// Past RepageWindow, so the return is a new incident that
			// carries the occurrence.
			r.raise(at(p.Resolved.Sub(t0)+3*time.Hour), podSig("service-a"))
			got := r.of(p.Root)
			rec := got.RecurrenceAt(at(p.Resolved.Sub(t0) + 3*time.Hour))
			if tt.want == "" {
				assert.Nil(t, rec.LastFix)
				return
			}
			require.NotNil(t, rec.LastFix)
			assert.Equal(t, tt.want, rec.LastFix.What)
		})
	}
}
