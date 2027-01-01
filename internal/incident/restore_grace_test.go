package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
)

// An incident opened after a restart is not a restored one: when it
// recovers it resolves after the hold, not after the restore grace of the
// incidents loaded from the state file.
func TestManagerRestoreGraceSparesIncidentsOpenedAfterRestart(t *testing.T) {
	old := newRig(t, Config{})
	announced(t, old, podSig("old"))
	fresh := newRig(t, Config{})
	fresh.m.Restore(old.m.Export(), at(10*time.Minute))

	serviceA := podSig("service-a")
	fresh.raise(at(time.Minute), serviceA)
	wantAction(t, fresh.tick(at(time.Minute+DefaultSettle)),
		Announce, "settled")
	fresh.clear(at(2*time.Minute), serviceA)
	wantNone(t, fresh.tick(at(2*time.Minute+time.Second)))

	ds := fresh.tick(
		at(2*time.Minute + time.Second + DefaultHold))
	wantAction(t, ds, Resolve, Reason("healthy for "+DefaultHold.String()))
}

// A restored recovering incident whose findings come back during the
// grace is the same failure continuing, not a new flap: a restart must
// not add a cycle to its flap count. Its findings are read again by the
// restart, and a finding read again keeps the start it had, before the
// recovery. A failure that began after the recovery, with a start read
// before the restart (the detection clocks were saved after it), came
// back while the incident recovered: that is one more cycle, as it is
// without the restart. A start after the save can be only when this run
// first saw an older failure again, so it adds no cycle either.
func TestRestoredRecoveringReturnIsNotAFlapCycle(t *testing.T) {
	recovered := at(2 * time.Minute)
	for _, c := range []struct {
		name  string
		began time.Time
		cycle bool
	}{
		{"read again", t0, false},
		{"back after the recovery", recovered.Add(30 * time.Second), true},
		{"start not known before the restart", at(3 * time.Minute), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			serviceA := podSig("service-a")
			old := newRig(t, Config{})
			announced(t, old, serviceA)
			old.clear(recovered, serviceA)
			old.tick(recovered)
			require.Equal(t, Recovering, old.only().State)
			before := len(old.only().Cycles)

			fresh := newRig(t, Config{})
			fresh.m.Restore(old.m.Export(), at(12*time.Minute))
			fresh.m.RestoredStarts(recovered.Add(45 * time.Second))
			back := serviceA
			back.Since = c.began
			fresh.raise(at(3*time.Minute), back)
			fresh.tick(at(3*time.Minute + time.Second))

			got := fresh.only()
			assert.Equal(t, Open, got.State, "the failure is back")
			want := before
			if c.cycle {
				want++
			}
			assert.Len(t, got.Cycles, want)
		})
	}
}

// flappingAt is an announced incident that flapped and began recovering
// again at recovered, with the cycles it counted.
func flappingAt(
	t *testing.T, sig detection.Finding, recovered time.Time,
) (*rig, int) {
	t.Helper()
	old := newRig(t, Config{})
	announced(t, old, sig)
	for back := 3 * time.Minute; back <= 7*time.Minute; back += 2 *
		time.Minute {
		old.clear(at(back-time.Minute), sig)
		old.tick(at(back - time.Minute))
		old.raise(at(back), sig)
		old.tick(at(back))
	}
	require.Equal(t, Flapping, old.only().State)
	old.clear(recovered, sig)
	old.tick(recovered)
	require.Equal(t, recovered, old.only().RecoveringSince)
	return old, len(old.only().Cycles)
}

// The same holds for a restored flapping incident that was recovering:
// a finding the restart only reads again inside the grace adds no
// cycle; a failure known to have begun after the recovery, before the
// clocks were saved, adds one, as it does without the restart.
func TestRestoredFlappingReturnIsNotAFlapCycle(t *testing.T) {
	recovered := at(8 * time.Minute)
	for _, c := range []struct {
		name  string
		began time.Time
		cycle bool
	}{
		{"read again", t0, false},
		{"back after the recovery", recovered.Add(30 * time.Second), true},
		{"start not known before the restart", at(9 * time.Minute), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			serviceA := podSig("service-a")
			old, before := flappingAt(t, serviceA, recovered)

			fresh := newRig(t, Config{})
			fresh.m.Restore(old.m.Export(), at(20*time.Minute))
			fresh.m.RestoredStarts(recovered.Add(45 * time.Second))
			back := serviceA
			back.Since = c.began
			fresh.raise(at(9*time.Minute), back)
			fresh.tick(at(9*time.Minute + time.Second))

			got := fresh.only()
			assert.Equal(t, Flapping, got.State)
			want := before
			if c.cycle {
				want++
			}
			assert.Len(t, got.Cycles, want)
		})
	}
}
