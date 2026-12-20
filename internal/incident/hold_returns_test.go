package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// told is an occurrence people heard of, opened at from and resolved at
// to.
func told(from, to time.Duration) Occurrence {
	return Occurrence{Opened: at(from), Resolved: at(to), Heard: true}
}

// A notification back within ReopenWindow of a told resolve waits as
// a recurring incident does (twice MaxHold, at most ReopenWindow)
// before its next resolve, even when the gap was too long to be a flap
// cycle; a page waits MaxHold. A one-off failure keeps the base hold.
func TestHoldIsMaxAfterAReturnSoonAfterAResolve(t *testing.T) {
	m := NewManager(Config{}, nil)
	now := at(4*time.Hour + 20*time.Minute)

	oneOff := &Incident{Opened: at(4 * time.Hour),
		Occurrences: []time.Time{at(4 * time.Hour)}}
	assert.False(t, returnedSoon(oneOff, now))
	assert.Equal(t, DefaultHold, m.holdFor(oneOff, now))

	once := &Incident{Opened: at(4 * time.Hour), Tier: Notify,
		History: []Occurrence{told(3*time.Hour, 3*time.Hour+20*time.Minute)}}
	assert.True(t, returnedSoon(once, now))
	assert.Equal(t, returnWait, m.holdFor(once, now))

	page := &Incident{Opened: at(4 * time.Hour), Tier: Page,
		History: once.History}
	assert.Equal(t, DefaultMaxHold, m.holdFor(page, now))
}

// Only a told return of the same failure, soon after its resolve,
// counts: a gap longer than ReopenWindow or an occurrence nobody heard
// of does not.
func TestReturnedSoonNeedsAToldQuickReturn(t *testing.T) {
	m := NewManager(Config{}, nil)
	now := at(4*time.Hour + 20*time.Minute)
	slow := &Incident{Opened: at(4 * time.Hour), History: []Occurrence{
		told(2*time.Hour, 2*time.Hour+20*time.Minute)}}
	assert.False(t, returnedSoon(slow, now))
	assert.Equal(t, DefaultHold, m.holdFor(slow, now))

	unheard := told(3*time.Hour, 3*time.Hour+20*time.Minute)
	unheard.Heard = false
	blip := &Incident{Opened: at(4 * time.Hour),
		History: []Occurrence{unheard}}
	assert.False(t, returnedSoon(blip, now))
}

// A failure that came back soon once but then stayed down for a day
// recovers with the usual hold: it counts only while the failure keeps
// coming back.
func TestReturnedSoonEndsWhenTheFailureStaysDown(t *testing.T) {
	m := NewManager(Config{}, nil)
	day := &Incident{Opened: at(time.Hour),
		RecoveringSince: at(25 * time.Hour),
		History:         []Occurrence{told(0, 40*time.Minute)}}
	assert.False(t, returnedSoon(day, at(25*time.Hour)))
	assert.Equal(t, DefaultHold, m.holdFor(day, at(25*time.Hour)))

	day.Cycles = []time.Time{at(24*time.Hour + 30*time.Minute)}
	assert.True(t, returnedSoon(day, at(25*time.Hour)),
		"a return inside the hold keeps it coming back")
}

// returnWait is how long a notification that came back soon after a
// told resolve stays healthy before it resolves (Manager.returnHold).
const returnWait = 2 * DefaultMaxHold

// A failure told, resolved and back 37 minutes later (no flap cycle)
// for 20 minutes holds returnWait before it resolves, not 3: the two
// openings are more than ChronicWindow apart by then, so before this
// the chronic factor never applied either.
func TestReturnAfterFlapWindowHoldsLonger(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	failOnce(r, serviceA, 0, 20*time.Minute)
	resolved := r.only().Resolved

	back := resolved.Add(37 * time.Minute)
	r.raise(back, serviceA)
	r.tick(back)
	require.Equal(t, 2, r.only().RepeatCount, "reopened")
	wantAction(t, r.tick(back.Add(DefaultReviseSettle)), Update,
		ReasonFailingAgain)
	end := back.Add(20 * time.Minute)
	r.clear(end, serviceA)
	r.tick(end)
	hold := returnWait
	wantNone(t, r.tick(end.Add(hold-time.Second)))
	wantAction(t, r.tick(end.Add(hold)), Resolve, "healthy for 1h0m0s")
}

// The hold reads only what a restart keeps: a restored incident that
// reopened holds as long as the one that was saved.
func TestQuickReturnHoldSurvivesRestore(t *testing.T) {
	old := newRig(t, Config{})
	serviceA := podSig("service-a")
	old.observe(serviceA.Entity)
	failOnce(old, serviceA, 0, 20*time.Minute)
	back := old.only().Resolved.Add(37 * time.Minute)
	old.raise(back, serviceA)
	old.tick(back)
	id := old.only().ID
	now := back.Add(20 * time.Minute)
	want := old.m.holdFor(old.m.incidents[id], now)
	require.Equal(t, returnWait, want)

	fresh := newRig(t, Config{})
	fresh.m.Restore(old.m.Export(), now)
	got := fresh.m.incidents[id]
	require.NotNil(t, got)
	assert.Equal(t, want, fresh.m.holdFor(got, now))
}
