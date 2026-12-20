package investigate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

// run builds a series of one point a minute: base values before split,
// then window values from it.
func run(split time.Time, base, window []float64) []observe.Point {
	var out []observe.Point
	at := split.Add(-time.Duration(len(base)) * time.Minute)
	for _, v := range base {
		out = append(out, observe.Point{At: at, Value: v})
		at = at.Add(time.Minute)
	}
	for _, v := range window {
		out = append(out, observe.Point{At: at, Value: v})
		at = at.Add(time.Minute)
	}
	return out
}

func throttleProbe() probe {
	return probe{signal: kube.SignalThrottle, bound: throttleBound,
		factor: 3}
}

func TestVerdictSeparatesSaturatedNoisyAndNormal(t *testing.T) {
	quiet := []float64{0.01, 0.02, 0.01, 0.02, 0.01, 0.02}
	loud := []float64{0.6, 0.7, 0.65, 0.6, 0.7, 0.65}
	tests := []struct {
		name         string
		base, window []float64
		want         kube.MetricState
	}{
		{"saturated", quiet, []float64{0.1, 0.7}, kube.MetricSaturated},
		{"baseline already high", loud, []float64{0.7, 0.72},
			kube.MetricNoisy},
		{"stays low", quiet, []float64{0.02, 0.03}, kube.MetricNormal},
		{"high but not above baseline's own drift",
			[]float64{0.2, 0.24, 0.2, 0.22, 0.2, 0.2},
			[]float64{0.3, 0.3}, kube.MetricNormal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			split := investigatedAt
			ev, ok := verdictOf(run(split, tt.base, tt.window), split,
				throttleProbe())
			assert.True(t, ok)
			assert.Equal(t, tt.want, ev.State)
		})
	}
}

func TestVerdictNeedsABaselineAndAWindow(t *testing.T) {
	split := investigatedAt
	short := run(split, []float64{0.01, 0.01}, []float64{0.9})
	_, ok := verdictOf(short, split, throttleProbe())
	assert.False(t, ok, "two baseline points do not say what is normal")

	noWindow := run(split, []float64{0, 0, 0, 0, 0, 0}, nil)
	_, ok = verdictOf(noWindow, split, throttleProbe())
	assert.False(t, ok, "no sample in the window")
}

func TestVerdictIsAFunctionOfTheSamples(t *testing.T) {
	split := investigatedAt
	points := run(split, []float64{0, 0, 0, 0, 0, 0}, []float64{0.8})
	first, _ := verdictOf(points, split, throttleProbe())
	for range 3 {
		again, _ := verdictOf(points, split, throttleProbe())
		assert.Equal(t, first, again)
	}
}
