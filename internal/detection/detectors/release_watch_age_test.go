package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A release reported inside its window is followed past it while it
// keeps restarting. Its count then holds every restart since its pods
// started, 40 minutes ago, so the summary says 40 minutes, not the
// window's 15.
func TestReleaseSummaryPastTheWindowStatesTheRealAge(t *testing.T) {
	steady := make([]float64, 12)
	steady[3] = 2
	m, dep := buildRelease(t, releaseCase{history: steady,
		restarts: [2]float64{2, 2}, age: 40 * time.Minute})
	r := detection.NewRegistry(nil, ReleaseWatch{})
	first := r.Evaluate(m, t0.Add(-26*time.Minute), dep)
	require.Len(t, first.Findings, 1)
	assert.Contains(t, first.Findings[0].Summary,
		"restarted 4 times in its first 14 minutes")
	for _, name := range []string{"api-new-a", "api-new-b"} {
		c := newID(kube.KindContainer, "shop", name+"/app")
		put(m, c, t0.Add(-40*time.Minute), map[string]inventory.Value{
			kube.AttrRestarts:     inventory.Number(4),
			kube.AttrLastFinished: inventory.Time(t0.Add(-2 * time.Minute)),
		})
	}
	got := r.Evaluate(m, t0, dep)
	require.Len(t, got.Findings, 1)
	summary := got.Findings[0].Summary
	assert.NotContains(t, summary, "in its first 15 minutes")
	assert.Contains(t, summary, "restarted 8 times in its first 40 minutes")
}

func TestReleaseAgeWords(t *testing.T) {
	for age, want := range map[time.Duration]string{
		30 * time.Second:                "minute",
		14*time.Minute + 50*time.Second: "14 minutes",
		time.Hour:                       "hour",
		65 * time.Minute:                "hour and 5 minutes",
		2*time.Hour + time.Minute:       "2 hours and 1 minute",
		3 * time.Hour:                   "3 hours",
	} {
		assert.Equal(t, want, release{revisionAge: age}.age(), age)
	}
}
