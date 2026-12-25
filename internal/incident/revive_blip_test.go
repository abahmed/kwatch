package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A program that fails once as it starts, and crashes for good only
// after running well for longer than a settle, begins to fail then: its
// message waits for the cause as any other does. A loop that keeps
// coming back waits only that once.
func TestABlipAtTheStartDoesNotHurryTheRealFailure(t *testing.T) {
	r := newRig(t, Config{})
	p := &Incident{Occurrences: []time.Time{at(0)}, Tier: Notify,
		Opened:   at(0),
		Resolved: at(time.Second)}
	settle := r.m.settleFor(p)

	assert.False(t, r.m.startBlip(p, at(settle/2)), "back at once")
	assert.True(t, r.m.startBlip(p, at(2*settle)), "ran well first")

	p.Opened = at(-30 * time.Second)
	assert.False(t, r.m.startBlip(p, at(2*settle)), "a real failure")

	p.Opened = at(0)
	p.Occurrences = append(p.Occurrences, at(2*settle))
	assert.False(t, r.m.startBlip(p, at(9*settle)), "it keeps coming back")
}
