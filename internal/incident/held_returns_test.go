package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
)

// returnsFor makes the failure of s, back after a told resolve, fail 6
// minutes and recover 10 minutes, over and over from start until end:
// every return lands inside its hold. It returns the decisions made on
// the way and when each was made.
func returnsFor(
	r *rig, s detection.Finding, start, end time.Time,
) ([]Decision, []time.Time) {
	var out []Decision
	var when []time.Time
	step := func(now time.Time) {
		for _, d := range r.tick(now) {
			out, when = append(out, d), append(when, now)
		}
	}
	for now := start; now.Before(end); {
		r.raise(now, s)
		for stop := now.Add(6 * time.Minute); now.Before(stop); {
			step(now)
			now = now.Add(30 * time.Second)
		}
		r.clear(now, s)
		for stop := now.Add(10 * time.Minute); now.Before(stop); {
			step(now)
			now = now.Add(30 * time.Second)
		}
	}
	return out, when
}

// stillReturning picks the daily digest lines out of decisions.
func stillReturning(ds []Decision) []Decision {
	var out []Decision
	for _, d := range ds {
		if d.Reason == ReasonStillReturning {
			out = append(out, d)
		}
	}
	return out
}

// A told notification whose failure keeps coming back inside its hold
// never resolves and says nothing for days; once a day its returns are
// counted in one line for the digest, and nothing else is decided.
func TestHeldReturnsAreCountedOnceADay(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	failOnce(r, serviceA, 0, 20*time.Minute)
	back := r.only().Resolved.Add(37 * time.Minute)

	ds, when := returnsFor(r, serviceA, back, back.Add(50*time.Hour))

	lines := stillReturning(ds)
	require.Len(t, lines, 2, "one line a day: %+v", ds)
	for _, d := range ds {
		if d.Reason != ReasonStillReturning {
			assert.Equal(t, ReasonFailingAgain, d.Reason,
				"only the first return is told on its own")
		}
	}
	first := when[indexOfReason(ds, ReasonStillReturning)]
	assert.GreaterOrEqual(t, first.Sub(back), ChronicRemindEvery)
	assert.Equal(t, Update, lines[0].Action)
	times, window := lines[0].Incident.HeldReturns()
	assert.InDelta(t, 90, times, 2, "a return every 16 minutes")
	assert.Equal(t, 24*time.Hour, window)
	assert.Equal(t, Notify, lines[0].Incident.Tier, "never lowered")
}

// indexOfReason is the position of the first decision for why, or -1.
func indexOfReason(ds []Decision, why Reason) int {
	for i, d := range ds {
		if d.Reason == why {
			return i
		}
	}
	return -1
}

// The count survives a restart, and a resolve clears it, so a later
// failure starts a count of its own.
func TestHeldReturnsSurviveRestoreAndResolve(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	failOnce(r, serviceA, 0, 20*time.Minute)
	back := r.only().Resolved.Add(37 * time.Minute)
	end := back.Add(3 * time.Hour)
	returnsFor(r, serviceA, back, end)
	id := r.only().ID
	r.m.mu.Lock()
	saved := r.m.incidents[id].marks
	r.m.mu.Unlock()
	require.Positive(t, saved.Returns)

	fresh := newRig(t, Config{})
	fresh.m.Restore(r.m.Export(), end)
	got := fresh.m.incidents[id]
	require.NotNil(t, got)
	assert.Equal(t, saved.Returns, got.marks.Returns)
	assert.True(t, saved.ReturnsSince.Equal(got.marks.ReturnsSince))

	p := r.m.incidents[id]
	r.m.resolve(p, end, "healthy for 1h0m0s")
	times, _ := p.HeldReturns()
	assert.Zero(t, times)
}

// Nothing reminds of an incident someone acknowledged, or when
// reminders are off; a digest-tier incident is listed by the digest as
// an ongoing problem instead.
func TestHeldReturnsRespectQuietIncidents(t *testing.T) {
	m := NewManager(Config{NoReminders: true}, nil)
	p := &Incident{Tier: Notify}
	p.sent.told = true
	p.marks.ReturnsSince = at(0)
	now := at(ChronicRemindEvery)
	assert.False(t, m.returnsDue(p, now), "reminders off")

	m = NewManager(Config{}, nil)
	assert.True(t, m.returnsDue(p, now))
	assert.False(t, m.returnsDue(p, now.Add(-time.Minute)), "too soon")
	p.Tier = Digest
	assert.False(t, m.returnsDue(p, now), "digest tier")
	p.Tier = Notify
	p.sent.told = false
	assert.False(t, m.returnsDue(p, now), "nobody heard of it")
}
