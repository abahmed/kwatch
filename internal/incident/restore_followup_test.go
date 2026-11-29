package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// savedAttempt announces a failing rollout, tells its fix attempt at
// three minutes and returns the records saved at four.
func savedAttempt(t *testing.T) ([]Record, inventory.EntityID,
	detection.Finding,
) {
	t.Helper()
	r, serviceA, failing := openedRollout(t)
	r.change(serviceA, 3*time.Minute, rollout("15"))
	r.touch(at(3*time.Minute), serviceA)
	wantAction(t, r.tick(at(3*time.Minute)), Update, ReasonFixAttempt)
	wantNone(t, r.tick(at(4*time.Minute)))
	return r.m.Export(), serviceA, failing
}

// restoredAttempt restores records into a new run that sees service-a fail
// again and the rollout in its change history, and returns what it
// decides until 20 minutes.
func restoredAttempt(
	t *testing.T, records []Record, serviceA inventory.EntityID,
	failing detection.Finding,
) []Decision {
	t.Helper()
	r := newRig(t, Config{})
	r.observe(serviceA)
	r.change(serviceA, 3*time.Minute, rollout("15"))
	r.m.Restore(records, at(6*time.Minute))
	r.raise(at(4*time.Minute), failing)
	var got []Decision
	for now := 4 * time.Minute; now <= 20*time.Minute; now += 10 *
		time.Second {
		got = append(got, r.tick(at(now))...)
	}
	return got
}

// A restart inside FixWatch keeps the fix attempt: the "still failing"
// update is sent once, as without the restart, and the attempt is not
// told again.
func TestRestartKeepsTheFixAttemptWatch(t *testing.T) {
	records, serviceA, failing := savedAttempt(t)
	require.NotNil(t, records[0].Attempt)
	got := restoredAttempt(t, records, serviceA, failing)
	require.Len(t, got, 1)
	assert.Equal(t, ReasonFixStillFailing, got[0].Reason)
}

// A record saved before the attempt was kept restores with no attempt
// watched, as before: nothing is said about it.
func TestRestartWithAnOlderRecordWatchesNoAttempt(t *testing.T) {
	records, serviceA, failing := savedAttempt(t)
	records[0].Attempt, records[0].AttemptLate = nil, false
	for _, d := range restoredAttempt(t, records, serviceA, failing) {
		assert.NotEqual(t, ReasonFixStillFailing, d.Reason)
	}
}

// What joins a restored incident after the restart is news: workloads
// the incident had not reached before are told in one update once the
// restore grace is over, as without the restart.
func TestRestoredIncidentTellsWhatJoinedAfterTheRestart(t *testing.T) {
	node := inventory.CoreID(kube.KindNode, "", "n1")
	down := sig(node, "NodeNotReady", detection.Critical)
	old := newRig(t, Config{})
	old.observe(node)
	old.raise(at(0), down)
	require.NotEmpty(t, tickEvery(old, 0, 5*time.Minute))
	records := old.m.Export()

	r := newRig(t, Config{})
	r.observe(node)
	r.m.Restore(records, at(8*time.Minute))
	r.raise(at(6*time.Minute), down)
	var pods []detection.Finding
	for _, name := range []string{"cart", "orders", "search", "api"} {
		pod := r.ownedPod("shop", name)
		r.relate(pod, inventory.RunsOn, node)
		r.cause(pod, node, "node n1 is not ready")
		pods = append(pods, sig(pod, "PodNotReady", detection.Warning))
	}
	r.raise(at(6*time.Minute), pods...)
	var got []Decision
	for now := 6 * time.Minute; now <= 20*time.Minute; now += 10 *
		time.Second {
		got = append(got, r.tick(at(now))...)
	}
	require.Len(t, got, 1, "%+v", got)
	assert.Equal(t, Update, got[0].Action)
	assert.Equal(t, ReasonMaterialChange, got[0].Reason)
}
