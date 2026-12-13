package incident

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var plannedBase = time.Date(2026, 10, 10, 18, 0, 0, 0, time.UTC)

func plannedDown(day int, offset time.Duration) PlannedOp {
	at := plannedBase.AddDate(0, 0, day).Add(offset)
	return PlannedOp{Down: true, At: at, Last: at.Add(time.Minute),
		Scaled: 6}
}

// An operation is scheduled when the same kind began within the
// tolerance of its time of day on enough of the previous days.
func TestPlannedRecursOnEnoughEarlierDays(t *testing.T) {
	var h plannedHistory
	h = h.record(plannedDown(-3, 0), plannedBase)
	h = h.record(plannedDown(-1, 25*time.Minute), plannedBase)
	today := plannedDown(0, 0)

	seen, ok := h.scheduled(today)
	assert.Equal(t, 2, seen)
	assert.True(t, ok)

	up := today
	up.Down = false
	_, ok = h.scheduled(up)
	assert.False(t, ok, "a scale-up never matches a scale-down")

	early := plannedDown(0, -10*time.Minute)
	seen, ok = h.scheduled(early)
	assert.Equal(t, 1, seen, "35 minutes from the day before is "+
		"past the tolerance")
	assert.False(t, ok)
}

// The first sightings have no history: nothing is scheduled.
func TestPlannedFirstSightingIsNotScheduled(t *testing.T) {
	var h plannedHistory
	h = h.record(plannedDown(0, 0), plannedBase)
	_, ok := h.scheduled(h[0])
	assert.False(t, ok)
}

// Sightings of one operation merge; old ones are forgotten and the
// history stays bounded.
func TestPlannedHistoryMergesAndStaysBounded(t *testing.T) {
	var h plannedHistory
	first := plannedDown(0, 0)
	first.Workloads = []string{"deployment/shop/a"}
	h = h.record(first, plannedBase)
	later := plannedDown(0, 5*time.Minute)
	later.Workloads, later.Nodes = []string{"deployment/shop/b"}, 3
	h = h.record(later, plannedBase)
	require.Len(t, h, 1)
	assert.Equal(t, plannedBase, h[0].At)
	assert.Equal(t, 3, h[0].Nodes)
	assert.Equal(t, []string{"deployment/shop/a", "deployment/shop/b"},
		h[0].Workloads)

	now := plannedBase
	for i := range 3 * plannedMaxOps {
		at := plannedBase.Add(time.Duration(i) * time.Hour)
		now = at
		h = h.record(PlannedOp{Down: i%2 == 0, At: at}, now)
	}
	assert.Len(t, h, plannedMaxOps)
	h = h.prune(now.Add(plannedKeep + time.Hour))
	assert.Empty(t, h)
}

// A scale-down explains what it did until a grace after the scale-up
// that followed it, or for at most plannedMaxHold.
func TestPlannedEffectEndsAfterTheScaleUp(t *testing.T) {
	down := plannedDown(0, 0)
	h := plannedHistory{down}
	assert.Equal(t, down.At.Add(plannedMaxHold), h.effectEnd(down))

	upAt := plannedBase.Add(12*time.Hour + 45*time.Minute)
	h = append(h, PlannedOp{At: upAt, Last: upAt.Add(2 * time.Minute)})
	want := wakeEnd(h[1]).Add(PlannedGrace)
	assert.Equal(t, want, h.effectEnd(down))
}

// The digest line is for the newest scheduled operation that is over.
func TestLatestScheduledIsOverAndRecurs(t *testing.T) {
	var ops []PlannedOp
	for day := -2; day <= 0; day++ {
		ops = append(ops, plannedDown(day, 0))
	}
	today := ops[len(ops)-1]
	_, ok := LatestScheduled(ops, today.Last)
	assert.False(t, ok, "not over yet")
	got, ok := LatestScheduled(ops, today.Last.Add(time.Hour))
	require.True(t, ok)
	assert.Equal(t, today.At, got.At)
	assert.Equal(t, 2, got.Seen, fmt.Sprint(got))
}

// runUp is a scale-up begun at hh:mm on the day-th day after
// plannedBase's.
func runUp(day, hour, minute int) PlannedOp {
	d := plannedBase.AddDate(0, 0, day)
	at := time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0,
		time.UTC)
	return PlannedOp{At: at, Last: at.Add(2 * time.Minute), Nodes: 4}
}

// recordRuns records a scale-up at 06:45 on each of days, each at its
// own time.
func recordRuns(h plannedHistory, days ...int) plannedHistory {
	for _, day := range days {
		op := runUp(day, 6, 45)
		h = h.record(op, op.Last)
	}
	return h
}

// A cluster woken five days in a row and left off for two: the first
// two wake-ups after the days off are scheduled from the runs before
// them, not from the calendar days that had none.
func TestPlannedRunsSkipDaysWithout(t *testing.T) {
	h := recordRuns(nil, -7, -6, -5, -4, -3)
	first := runUp(0, 6, 50)
	seen, ok := h.scheduled(first)
	assert.True(t, ok, "the first wake-up after the days off")
	assert.Equal(t, PlannedRuns, seen)

	h = h.record(first, first.Last)
	second := runUp(1, 6, 40)
	seen, ok = h.scheduled(second)
	assert.True(t, ok, "the second wake-up after the days off")
	assert.Equal(t, PlannedRuns, seen)

	h = h.record(second, second.Last)
	got, ok := LatestScheduled(h, second.Last.Add(time.Hour))
	require.True(t, ok)
	assert.Equal(t, second.At, got.At)
	assert.Equal(t, 5, got.Days, "its oldest run compared was "+
		"five days before")

	oneOff := runUp(1, 14, 0)
	_, ok = h.scheduled(oneOff)
	assert.False(t, ok, "a scale-up at another time of day")
}

// One earlier run is never enough, however far back it is.
func TestPlannedOneEarlierRunIsNotEnough(t *testing.T) {
	h := recordRuns(nil, -6)
	today := runUp(0, 6, 45)
	seen, ok := h.scheduled(today)
	assert.False(t, ok)
	assert.Equal(t, 1, seen)

	h = recordRuns(h, -5)
	_, ok = h.scheduled(today)
	assert.True(t, ok, "a second run within the lookback")
}

// Runs older than PlannedDays days are not compared.
func TestPlannedRunsPastTheLookbackDoNotCount(t *testing.T) {
	today := runUp(0, 6, 45)
	h := recordRuns(nil, -9, -8)
	_, ok := h.scheduled(today)
	assert.False(t, ok, "both runs are past the lookback")

	h = recordRuns(h, -7)
	seen, ok := h.scheduled(today)
	assert.False(t, ok, "only one run is inside the lookback")
	assert.Equal(t, 1, seen)

	h = recordRuns(h, -6)
	seen, ok = h.scheduled(today)
	assert.True(t, ok, "two runs inside the lookback")
	assert.Equal(t, 2, seen)
}
