package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

// A failure that flipped back to its superseded root, recovered, and
// fails again later with the same single flip is a fresh flip: its lapse
// count starts over, so it stays with the incident that took over, as a
// return that never flipped before does. It is no new announcement.
func TestReturnAfterRecoveryStartsItsLapseOver(t *testing.T) {
	r, serviceA, nodeID := supersededRig(t)
	delete(r.rule.causes, serviceA.Entity)
	r.apply(at(3*time.Minute), detection.Changed, serviceA)
	r.tick(at(3*time.Minute + DefaultSettle))
	assert.Equal(t, nodeID, r.m.byMember[serviceA.Key()],
		"the flip stays with the takeover")
	r.clear(at(4*time.Minute), serviceA)
	r.tick(at(4*time.Minute + time.Second))

	c, cA, cNode := supersededRig(t)
	c.clear(at(4*time.Minute), cA)
	c.tick(at(4*time.Minute + time.Second))
	delete(c.rule.causes, cA.Entity)
	c.raise(at(20*time.Minute), cA)
	c.tick(at(20*time.Minute + DefaultSettle))
	assert.Equal(t, cNode, c.m.byMember[cA.Key()],
		"control: a return that never flipped stays")

	r.raise(at(20*time.Minute), serviceA)
	ds := r.tick(at(20*time.Minute + DefaultSettle))

	assert.Equal(t, nodeID, r.m.byMember[serviceA.Key()],
		"the return after an earlier flip stays too")
	for _, d := range ds {
		assert.NotEqual(t, serviceA.Entity, d.Incident.Root,
			"no announcement of its own")
	}
}
