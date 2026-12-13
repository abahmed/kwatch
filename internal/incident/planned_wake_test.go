package incident

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// wakeNodes is how many nodes join each morning.
const wakeNodes = 5

// morningAt is hh:mm of the day-th day after t0's.
func morningAt(day, hour, minute int) time.Time {
	d := t0.AddDate(0, 0, day)
	return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0,
		time.UTC)
}

// wakeNode names the i-th node that joined on day.
func wakeNode(day, i int) inventory.EntityID {
	return inventory.CoreID(kube.KindNode, "",
		fmt.Sprintf("pool-d%d-%d", day, i))
}

// startAfterWake is kwatch starting at 06:48 on day, in a cluster whose
// every node was replaced while it was down: they joined from 06:45,
// so kwatch never saw them join. It gets back the history saved.
func startAfterWake(
	t *testing.T, day int, saved []PlannedOp,
) *rig {
	t.Helper()
	r := newRig(t, Config{})
	r.m.RestorePlannedOps(saved)
	for i := range wakeNodes {
		joined := morningAt(day, 6, 45).Add(time.Duration(i) * time.Minute)
		r.setAttrs(wakeNode(day, i), map[string]inventory.Value{
			kube.AttrReady:   inventory.Bool(true),
			kube.AttrCreated: inventory.Time(joined),
		})
	}
	r.m.Apply(r.snapshot(morningAt(day, 6, 48)), nil, nil)
	return r
}

// scheduledWakeRig is kwatch starting on the fourth morning, after
// PlannedRuns mornings like it, each recorded at its own start.
func scheduledWakeRig(t *testing.T) *rig {
	t.Helper()
	var saved []PlannedOp
	for day := range PlannedRuns {
		r := startAfterWake(t, day, saved)
		saved = r.m.PlannedOps()
	}
	ups := 0
	for _, op := range saved {
		if !op.Down {
			ups++
		}
	}
	require.Equal(t, PlannedRuns, ups, "each start records the scale-up")
	return startAfterWake(t, PlannedRuns, saved)
}

// firstAnnounce ticks from from to until and returns when the first
// announcement came.
func firstAnnounce(r *rig, from, until time.Time) (time.Time, bool) {
	for now := from; now.Before(until); now = now.Add(10 * time.Second) {
		for _, d := range r.tick(now) {
			if d.Action == Announce {
				return now, true
			}
		}
	}
	return time.Time{}, false
}

// A cluster whose nodes are all switched off every night, kwatch's
// own included, and replaced at 06:45: kwatch starts each morning with
// the new nodes already there. From the fourth morning the scale-up is
// scheduled, and a node that cannot give its first pods an address for
// a few minutes while they all land on it is held like what a
// scheduled scale-down explains: it clears without a message.
func TestScheduledWakeLearnedAtStartHoldsWhatItExplains(t *testing.T) {
	r := scheduledWakeRig(t)
	node := wakeNode(PlannedRuns, 0)
	exhausted := sig(node, reasons.NodePodIPExhausted, detection.Critical)
	exhausted.Since = morningAt(PlannedRuns, 6, 56)
	r.raise(morningAt(PlannedRuns, 6, 56), exhausted)
	var told []Decision
	for now := morningAt(PlannedRuns, 6, 56); now.Before(
		morningAt(PlannedRuns, 7, 5)); now = now.Add(10 * time.Second) {
		told = append(told, r.tick(now)...)
	}
	r.clear(morningAt(PlannedRuns, 7, 5), exhausted)
	for now := morningAt(PlannedRuns, 7, 5); now.Before(
		morningAt(PlannedRuns, 9, 0)); now = now.Add(10 * time.Second) {
		told = append(told, r.tick(now)...)
	}
	for _, d := range told {
		assert.NotEqual(t, Announce, d.Action, "told %s: %s",
			d.Reason, d.Incident.Root)
	}
}

// The same node still out of addresses when the hold is over is told
// then: PlannedGrace after the wake-up was over.
func TestScheduledWakeToldWhatStillFailsAfterTheHold(t *testing.T) {
	r := scheduledWakeRig(t)
	node := wakeNode(PlannedRuns, 0)
	exhausted := sig(node, reasons.NodePodIPExhausted, detection.Critical)
	exhausted.Since = morningAt(PlannedRuns, 6, 56)
	r.raise(morningAt(PlannedRuns, 6, 56), exhausted)

	when, ok := firstAnnounce(r, morningAt(PlannedRuns, 6, 56),
		morningAt(PlannedRuns, 9, 0))

	require.True(t, ok, "never told")
	// The nodes joined 06:45 to 06:49: the wake-up is over at 06:59.
	end := morningAt(PlannedRuns, 6, 59).Add(PlannedGrace)
	assert.False(t, when.Before(end), "told at %s, before %s", when, end)
	assert.True(t, when.Before(end.Add(time.Minute)), "told at %s", when)
}

// A pod that crash-loops on a new node fails for itself: the scale-up
// explains no crash, and it is told as usual.
func TestScheduledWakeStillTellsACrash(t *testing.T) {
	r := scheduledWakeRig(t)
	crash := podSig("service-a")
	crash.Since = morningAt(PlannedRuns, 6, 50)
	r.relate(crash.Entity, inventory.RunsOn, wakeNode(PlannedRuns, 1))
	r.raise(morningAt(PlannedRuns, 6, 50), crash)

	when, ok := firstAnnounce(r, morningAt(PlannedRuns, 6, 50),
		morningAt(PlannedRuns, 9, 0))

	require.True(t, ok, "never told")
	assert.True(t, when.Before(morningAt(PlannedRuns, 6, 55)),
		"told at %s", when)
}

// With one earlier morning only, the scale-up is not scheduled yet:
// the node is told as before.
func TestUnscheduledWakeHoldsNothing(t *testing.T) {
	first := startAfterWake(t, 0, nil)
	r := startAfterWake(t, 1, first.m.PlannedOps())
	exhausted := sig(wakeNode(1, 0), reasons.NodePodIPExhausted,
		detection.Critical)
	exhausted.Since = morningAt(1, 6, 56)
	r.raise(morningAt(1, 6, 56), exhausted)

	when, ok := firstAnnounce(r, morningAt(1, 6, 56), morningAt(1, 9, 0))

	require.True(t, ok, "never told")
	assert.True(t, when.Before(morningAt(1, 7, 0)), "told at %s", when)
}
