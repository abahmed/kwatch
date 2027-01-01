package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A node that comes back inside its recovery hold three times flaps on
// the third return. That return is one cycle: the steps after it, while
// the node stays down, count no other.
func TestReturnIntoFlappingCountsOneCycle(t *testing.T) {
	r, _ := pagedRig(t)
	returns := 0
	for _, back := range []time.Duration{6, 9, 12} {
		r.clear(at((back-1)*time.Minute), nodeDown())
		r.tick(at((back - 1) * time.Minute))
		r.raise(at(back*time.Minute), nodeDown())
		r.tick(at(back * time.Minute))
		returns++
	}
	require.Equal(t, Flapping, r.only().State)
	tickEvery(r, 12*time.Minute+10*time.Second, 20*time.Minute)
	p := r.only()
	assert.Len(t, p.Cycles, returns, "cycles %v", p.Cycles)
}
