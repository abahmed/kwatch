package app

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The guard sheds at 85% of the limit, resumes only below 70%, and
// stays put in between, so a heap hovering near one line does not flap.
func TestHeapGuardThresholdsAndHysteresis(t *testing.T) {
	const limit = 1000
	var g heapGuard
	steps := []struct {
		used int64
		want heapMove
	}{
		{500, heapStay},
		{849, heapStay},
		{850, heapShed},
		{900, heapStay},
		{800, heapStay},
		{700, heapStay},
		{699, heapResume},
		{800, heapStay},
		{850, heapShed},
	}
	for _, s := range steps {
		require.Equal(t, s.want, g.observe(s.used, limit), "used %d", s.used)
	}
}

func TestHeapGuardWithoutALimitJudgesNothing(t *testing.T) {
	var g heapGuard
	require.Equal(t, heapStay, g.observe(1<<40, 0))
	require.False(t, g.shed)
}
