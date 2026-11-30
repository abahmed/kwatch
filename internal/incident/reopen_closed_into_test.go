package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// decisionsOf keeps the decisions about incident id.
func decisionsOf(ds []Decision, id string) []Decision {
	var out []Decision
	for _, d := range ds {
		if d.Incident.ID == id {
			out = append(out, d)
		}
	}
	return out
}

// noAnnounce fails on any announcement among ds.
func noAnnounce(t *testing.T, ds []Decision) {
	t.Helper()
	for _, d := range ds {
		assert.NotEqual(t, Announce, d.Action,
			"announced as new: %s", d.Incident.ID)
	}
}

// A failure whose told incident was closed into another one, and that
// leaves that one while it still fails, is not news: its own incident
// opens again under the same ID and its thread hears it is still
// failing and no longer part of the other incident.
func TestFailureLeavingTheTakeoverReopensItsOwnIncident(t *testing.T) {
	r, serviceA, nodeID := supersededRig(t)
	oldID := r.idOf(serviceA.Entity)
	require.NotEqual(t, nodeID, oldID)
	node := entity(kube.KindNode, "n1")
	assert.Equal(t, MovedReopenWindow, r.of(serviceA.Entity).ThreadKept(),
		"the Moved resolve keeps its thread")

	delete(r.rule.causes, serviceA.Entity)
	back := 3*time.Minute + RepageWindow
	r.apply(at(back), detection.Changed, serviceA)
	ds := tickEvery(r, back, back+DefaultSettle+DefaultReviseSettle)

	assert.Equal(t, oldID, r.m.byMember[serviceA.Key()], "same incident")
	noAnnounce(t, ds)
	mine := decisionsOf(ds, oldID)
	require.Len(t, mine, 1)
	assert.Equal(t, Update, mine[0].Action)
	assert.Equal(t, ReasonFailingAgain, mine[0].Reason)
	assert.Equal(t, node, mine[0].Incident.Pending.LeftFrom())
	assert.Empty(t, mine[0].Incident.SupersededBy)
	assert.Empty(t, mine[0].Incident.Moved.Into)
	assert.Zero(t, mine[0].Incident.RepeatCount, "it never stopped")
	assert.Len(t, mine[0].Incident.Occurrences, 1, "one occurrence")
	assert.LessOrEqual(t, mine[0].Incident.Revision, 5, "message budget")
}

// A failure that recovered for real and came back later is a new
// occurrence: the usual recurrence rules apply.
func TestRecoveredFailureOfAClosedIntoIncidentIsARecurrence(t *testing.T) {
	r, serviceA, _ := supersededRig(t)
	oldID := r.idOf(serviceA.Entity)

	r.clear(at(3*time.Minute), serviceA)
	tickEvery(r, 3*time.Minute, 3*time.Minute+DefaultHold+time.Minute)
	delete(r.rule.causes, serviceA.Entity)
	back := 3*time.Minute + RepageWindow + time.Hour
	r.raise(at(back), serviceA)
	tickEvery(r, back, back+DefaultSettle+DefaultReviseSettle)

	assert.NotEqual(t, oldID, r.m.byMember[serviceA.Key()])
}

// The same holds across a restart: the closed incident and the one it
// was closed into are saved, and the failure that comes back to its
// own root during the restore grace reopens its own incident.
func TestClosedIntoIncidentReopensAfterARestart(t *testing.T) {
	r, serviceA, _ := supersededRig(t)
	oldID := r.idOf(serviceA.Entity)
	recs := r.m.Export()

	back := 3*time.Minute + RepageWindow
	fresh := newRig(t, Config{})
	fresh.cause(entity(kube.KindPod, "api"), entity(kube.KindNode, "n1"),
		"node down")
	fresh.m.Restore(recs, at(back+DefaultSettle))
	fresh.raise(at(back), podSig("api"), serviceA)
	ds := tickEvery(fresh, back, back+DefaultSettle+DefaultReviseSettle)

	assert.Equal(t, oldID, fresh.m.byMember[serviceA.Key()])
	noAnnounce(t, ds)
	mine := decisionsOf(ds, oldID)
	require.Len(t, mine, 1)
	assert.Equal(t, ReasonFailingAgain, mine[0].Reason)
}

// The update owed by such a reopen says where the failure was after a
// restart too.
func TestOwedClosedIntoUpdateSurvivesARestart(t *testing.T) {
	r, serviceA, _ := supersededRig(t)
	oldID := r.idOf(serviceA.Entity)
	delete(r.rule.causes, serviceA.Entity)
	back := 3*time.Minute + RepageWindow
	r.apply(at(back), detection.Changed, serviceA)
	recs := r.m.Export()

	fresh := newRig(t, Config{})
	fresh.cause(entity(kube.KindPod, "api"), entity(kube.KindNode, "n1"),
		"node down")
	fresh.m.Restore(recs, at(back+DefaultSettle))
	fresh.raise(at(back+time.Second), podSig("api"), serviceA)
	ds := tickEvery(fresh, back+time.Second, back+2*DefaultSettle)

	mine := decisionsOf(ds, oldID)
	require.Len(t, mine, 1)
	assert.Equal(t, ReasonFailingAgain, mine[0].Reason)
	assert.Equal(t, entity(kube.KindNode, "n1"),
		mine[0].Incident.Pending.LeftFrom())
}
