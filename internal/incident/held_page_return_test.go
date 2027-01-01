package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A held repeat that recovers for a moment, comes back inside its hold
// and then stays down for hours is a real outage: it pages once more,
// as the same return without the brief recovery does.
func TestHeldRepeatThatReturnsInsideItsHoldPagesOnceMore(t *testing.T) {
	for _, blip := range []bool{false, true} {
		r, _ := pagedRig(t)
		resolved := resolvePage(t, r, 5*time.Minute)
		_, raiseAt := failAgain(t, r, resolved, 10*time.Minute)
		from := raiseAt + 2*time.Minute
		if blip {
			r.clear(at(raiseAt+time.Minute), nodeDown())
			r.tick(at(raiseAt + time.Minute + 10*time.Second))
			r.raise(at(from), nodeDown())
		}
		paged := false
		for now := from; now < raiseAt+3*time.Hour; now += 10 * time.Second {
			for _, d := range r.tick(at(now)) {
				paged = paged || d.Incident.Tier == Page
			}
		}
		if !paged {
			p := r.only()
			t.Errorf("blip=%v: down for 3h after its return, never paged "+
				"(state %v, recovering since %v)", blip, p.State,
				p.RecoveringSince)
		}
	}
}

// The same held repeat, recovering when kwatch restarts: its failure
// comes back inside the restore grace, which counts no cycle, and then
// stays down for hours. The restart only hid the failure, so it pages
// once more, as without the restart.
func TestHeldRepeatBackInsideTheRestoreGracePagesOnceMore(t *testing.T) {
	r, _ := pagedRig(t)
	resolved := resolvePage(t, r, 5*time.Minute)
	_, raiseAt := failAgain(t, r, resolved, 10*time.Minute)
	r.clear(at(raiseAt+time.Minute), nodeDown())
	r.tick(at(raiseAt + time.Minute + 10*time.Second))
	require.Equal(t, Recovering, r.only().State)

	from := raiseAt + 2*time.Minute
	fresh := newRig(t, Config{})
	fresh.m.Restore(r.m.Export(), at(from+10*time.Minute))
	fresh.raise(at(from), nodeDown())
	paged := false
	for now := from; now < raiseAt+3*time.Hour; now += 10 * time.Second {
		for _, d := range fresh.tick(at(now)) {
			paged = paged || d.Incident.Tier == Page
		}
	}
	if !paged {
		p := fresh.only()
		t.Errorf("down for 3h after its return in the grace, never "+
			"paged (state %v, recovering since %v)", p.State,
			p.RecoveringSince)
	}
}
