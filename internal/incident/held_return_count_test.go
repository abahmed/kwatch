package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A return inside the hold of an incident that already came back is a
// real failure: it counts in RepeatCount, so the next told return says
// the true "Nth time". Before the first told return there is no run of
// returns to count, and nothing is counted.
func TestHeldReturnCountsOnceTheIncidentCameBack(t *testing.T) {
	m := NewManager(Config{}, nil)
	first := &Incident{Tier: Notify}
	m.heldReturn(first, at(0))
	assert.Zero(t, first.RepeatCount, "no run of returns yet")

	back := &Incident{Tier: Notify, RepeatCount: 2}
	for range 3 {
		m.heldReturn(back, at(time.Hour))
	}
	assert.Equal(t, 5, back.RepeatCount)
}

// A failure told, resolved and back soon is told "2nd time"; two more
// returns inside its hold are silent; once it resolves and comes back
// again, that return is the 5th time (not the 3rd), over the three
// hours and more they took.
func TestToldReturnCountsTheSilentOnes(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	failOnce(r, serviceA, 0, 20*time.Minute)
	back := r.only().Resolved.Add(37 * time.Minute)
	end := back.Add(3 * 16 * time.Minute)
	ds, _ := returnsFor(r, serviceA, back, end)
	require.Len(t, ds, 1, "only the first return is told: %+v", ds)
	assert.Equal(t, 2, ds[0].Incident.RepeatCount)
	require.Equal(t, 4, r.only().RepeatCount, "two silent returns")

	resolved := end.Add(returnWait)
	wantAction(t, r.tick(resolved), Resolve, "healthy for 1h0m0s")
	again := resolved.Add(20 * time.Minute)
	r.raise(again, serviceA)
	r.tick(again)
	ds = r.tick(again.Add(DefaultReviseSettle))
	wantAction(t, ds, Update, ReasonFailingAgain)
	assert.Equal(t, 5, ds[0].Incident.RepeatCount)
	assert.Equal(t, 4*time.Hour, LatestRepeatWindow(ds[0].Incident))
}

// The window of the count reaches the latest return inside the hold:
// the 6th time over five hours is never told "in 2h".
func TestLatestRepeatWindowReachesTheLastReturn(t *testing.T) {
	p := Incident{Opened: at(45 * time.Minute),
		History: []Occurrence{told(0, 20*time.Minute)}}
	assert.Equal(t, RepageWindow, LatestRepeatWindow(p))

	p.Cycles = []time.Time{at(4*time.Hour + 10*time.Minute)}
	assert.Equal(t, 5*time.Hour, LatestRepeatWindow(p))
}

// Three silent returns inside the hold, then a return that fails
// another way: it is told as the 6th time, and its timeline note gives
// the window from the first time to this one, past two hours.
func TestNewFailureAfterSilentReturnsTellsTheTrueCount(t *testing.T) {
	r := newRig(t, Config{})
	crash := podSig("service-a")
	end := returnInHold(t, r, crash)
	for range 3 {
		back := end.Add(40 * time.Minute)
		r.raise(back, crash)
		wantNone(t, r.tick(back))
		end = back.Add(5 * time.Minute)
		r.clear(end, crash)
		wantNone(t, r.tick(end))
	}

	pull := sig(entity(kube.KindPod, "service-a"),
		reasons.ImagePullBackOff, detection.Warning)
	back := end.Add(40 * time.Minute)
	r.raise(back, pull)
	ds := r.tick(back)
	wantAction(t, ds, Update, ReasonFailingAgain)
	p := ds[0].Incident
	assert.Equal(t, 6, p.RepeatCount)
	assert.Equal(t, 4*time.Hour, LatestRepeatWindow(p))
	last := p.Timeline[len(p.Timeline)-1].Text
	assert.Equal(t, "failing again: 6th time in 4h", last)
}
