package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// The told root failed until 1m, then lapsed between two tries of the
// kubelet. At 3m a cause of the same root that states less arrives: it
// is held off for toldRootHold whether or not kwatch restarted between,
// as the moment the told root last failed is saved with the incident.
func TestToldRootHoldSurvivesARestart(t *testing.T) {
	for _, restart := range []bool{false, true} {
		r, p, _ := stickyRig(t)
		r.m.keepToldCause(at(time.Minute), p, p.Root,
			placement{root: p.Root})
		if restart {
			q := restored(recordOf(p.Snapshot()))
			q.Members = p.Members
			p = q
		}
		clear(p.Members)
		clear(r.m.toldFails)
		got := r.m.keepToldCause(at(3*time.Minute), p, p.Root,
			placement{root: p.Root, cause: weaker(p)})
		assert.Nil(t, got.cause, "restart %v: the step-down waits",
			restart)
		assert.True(t, got.toldGone, "restart %v", restart)
	}
}
