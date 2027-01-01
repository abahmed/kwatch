package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// inheritedRig plays a failure first placed at config-a and revised to
// config-b (incident A), then, hours later, a failure of another app at
// config-a (incident B, a recurrence of A that carries config-b as a
// past root it never had). B is announced and resolves. It returns the
// rig, B's ID, config-b and when B resolved.
func inheritedRig(t *testing.T) (*rig, string, inventory.EntityID,
	time.Time) {
	t.Helper()
	r := newRig(t, Config{})
	first, second := cm("config-a"), cm("config-b")
	podA, _ := workload(r, "service-a")
	crashA := sig(podA, "CrashLoopBackOff", detection.Warning)
	r.cause(podA, first, "configmap config-a changed")
	announced(t, r, crashA)
	r.cause(podA, second, "configmap config-b changed")
	r.apply(at(2*time.Minute), detection.Changed, crashA)
	r.tick(at(2*time.Minute + DefaultReviseSettle))
	require.Equal(t, second, r.only().Root, "A moved to config-b")
	r.clear(at(10*time.Minute), crashA)
	r.tick(at(10 * time.Minute))
	r.tick(at(10*time.Minute + DefaultHold))

	podB, _ := workload(r, "service-b")
	crashB := sig(podB, "CrashLoopBackOff", detection.Warning)
	r.cause(podB, first, "configmap config-a changed")
	back := at(4 * time.Hour)
	r.raise(back, crashB)
	wantAction(t, r.tick(back.Add(DefaultSettle)), Announce, "settled")
	b := r.of(first)
	require.Contains(t, b.pastRoots, second, "B carries A's roots")
	r.clear(back.Add(5*time.Minute), crashB)
	r.tick(back.Add(5 * time.Minute))
	resolved := back.Add(5*time.Minute + DefaultHold)
	ds := r.tick(resolved)
	require.Len(t, ds, 1)
	require.Equal(t, Resolve, ds[0].Action)
	return r, b.ID, second, resolved
}

// failAt raises a crash of a third app at root soon after resolved and
// returns the decisions once it settled.
func failAt(r *rig, root inventory.EntityID, resolved time.Time) []Decision {
	podC, _ := workload(r, "service-c")
	crashC := sig(podC, "CrashLoopBackOff", detection.Warning)
	r.cause(podC, root, "configmap "+root.Name+" changed")
	back := resolved.Add(20 * time.Minute)
	r.raise(back, crashC)
	return append(r.tick(back), r.tick(back.Add(DefaultSettle))...)
}

// A root an incident only inherited from the one it recurred from is
// not where it failed: a failure there soon after it resolved is a new
// incident, linked to it for its history, not "failing again".
func TestFailureAtInheritedRootIsNotFailingAgain(t *testing.T) {
	r, id, second, resolved := inheritedRig(t)

	ds := failAt(r, second, resolved)
	for _, d := range ds {
		assert.NotEqual(t, ReasonFailingAgain, d.Reason)
	}
	got := r.of(second)
	assert.NotEqual(t, id, got.ID, "a new incident")
	assert.Equal(t, id, got.Previous, "linked to the one it recurs from")
}

// The inherited roots survive a restart.
func TestInheritedRootsSurviveRestore(t *testing.T) {
	r, id, second, resolved := inheritedRig(t)
	fresh := newRig(t, Config{})
	fresh.m.Restore(r.m.Export(), time.Time{})

	failAt(fresh, second, resolved)
	got := fresh.of(second)
	assert.NotEqual(t, id, got.ID, "a new incident")
	assert.Equal(t, id, got.Previous)
}
