package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// A failure its detector kept through a hold ended when it cleared: the
// incident failed until then, not until the hold ended.
func TestFailedForCountsToWhenTheFailureCleared(t *testing.T) {
	opened := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time {
		return opened.Add(time.Duration(minutes) * time.Minute)
	}
	stall := detection.Finding{Entity: inventory.CoreID("node", "", "n1"),
		Reason: "NodePSIHigh", Clearing: at(8)}
	p := &Incident{Opened: opened}
	p.noteEnded(at(18), stall, true)
	p.RecoveringSince, p.Resolved = at(18), at(21)
	assert.Equal(t, 8*time.Minute, p.FailedFor())

	// A failure that ended later counts.
	p.noteEnded(at(12), detection.Finding{Reason: "Unhealthy"}, false)
	assert.Equal(t, 12*time.Minute, p.FailedFor())

	// One that still fails in another way ended when it left.
	q := &Incident{Opened: opened}
	q.noteEnded(at(18), stall, false)
	q.RecoveringSince, q.Resolved = at(18), at(21)
	assert.Equal(t, 18*time.Minute, q.FailedFor())
}

// Without a cleared moment, or with a failure still in the incident,
// the duration counts to when it began recovering, as before.
func TestFailedForWithoutClearedAt(t *testing.T) {
	opened := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	p := &Incident{Opened: opened,
		RecoveringSince: opened.Add(18 * time.Minute),
		Resolved:        opened.Add(21 * time.Minute)}
	assert.Equal(t, 18*time.Minute, p.FailedFor())

	p.ClearedAt = opened.Add(8 * time.Minute)
	key := detection.Key{Reason: "CrashLoop"}
	p.Members = map[detection.Key]detection.Finding{
		key: {Reason: "CrashLoop"}}
	assert.Equal(t, 18*time.Minute, p.FailedFor(), "a failure is left")
	p.keepClearedAt()
	assert.True(t, p.ClearedAt.IsZero())
}

// ClearedAt survives a restart, so a resolve after it says the same
// duration; an older record without it counts as before.
func TestClearedAtIsPersisted(t *testing.T) {
	opened := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	p := Incident{ID: "inc-1", Opened: opened, State: Recovering,
		RecoveringSince: opened.Add(18 * time.Minute),
		ClearedAt:       opened.Add(8 * time.Minute)}
	r := recordOf(p)
	assert.Equal(t, p.ClearedAt, restored(r).ClearedAt)
	r.ClearedAt = time.Time{}
	assert.True(t, restored(r).ClearedAt.IsZero())
}
