package kube

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Kept lines belong to their pod only, expire, and are bounded: the
// oldest read go first.
func TestLogKeepIsPerPodAndBounded(t *testing.T) {
	k := NewLogKeep()
	at := fixedNow()
	k.keep(ContainerID("ns", "a", "app"), false, at, []string{"x"})
	k.keep(ContainerID("ns", "ab", "app"), false, at, []string{"y"})
	k.keep(ContainerID("ns", "a", "quiet"), false, at, nil)
	podA := inventory.CoreID(KindPod, "ns", "a")

	got := k.OfPod(podA, at)
	require.Len(t, got, 1, "not pod ab's, nor a run that printed nothing")
	assert.Equal(t, []string{"x"}, got[0].Lines)
	assert.Empty(t, k.OfPod(podA, at.Add(keptLogTTL+time.Second)))

	for i := range maxKeptLogs {
		k.keep(ContainerID("ns", fmt.Sprintf("p%d", i), "app"), false,
			at.Add(time.Duration(i+1)*time.Second), []string{"z"})
	}
	assert.Equal(t, maxKeptLogs, k.size())
	assert.Empty(t, k.OfPod(podA, at), "the oldest went first")
}

// Many lines keep the start of the trouble and the newest lines.
func TestLogKeepBoundsTheLinesOfARun(t *testing.T) {
	k := NewLogKeep()
	lines := []string{"starting", "panic: boom"}
	for i := range 200 {
		lines = append(lines, fmt.Sprintf("frame %d", i))
	}
	k.keep(ContainerID("ns", "a", "app"), true, fixedNow(), lines)

	got := k.OfPod(inventory.CoreID(KindPod, "ns", "a"), fixedNow())

	require.Len(t, got, 1)
	assert.Len(t, got[0].Lines, keptLogLines)
	assert.Equal(t, "panic: boom", got[0].Lines[0])
	assert.Equal(t, "frame 199", got[0].Lines[keptLogLines-1])
}
