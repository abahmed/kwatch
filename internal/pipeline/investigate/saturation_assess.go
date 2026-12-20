package investigate

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

// Samples a verdict needs: a baseline too short to know what normal is
// gives no verdict, and neither does a window without a sample.
const (
	minBaselinePoints = 5
	minWindowPoints   = 1
)

// verdictOf compares the incident window of a series, from split on,
// with the baseline before it. ok is false when either side is too
// short to compare. The verdict is a function of the points and the
// probe only, so the same samples always say the same.
func verdictOf(
	points []observe.Point, split time.Time, p probe,
) (kube.MetricEvidence, bool) {
	var peak, base float64
	var inWindow, inBase int
	for _, pt := range points {
		if pt.At.Before(split) {
			base = max(base, pt.Value)
			inBase++
			continue
		}
		peak = max(peak, pt.Value)
		inWindow++
	}
	if inBase < minBaselinePoints || inWindow < minWindowPoints {
		return kube.MetricEvidence{}, false
	}
	return kube.MetricEvidence{Signal: p.signal, Peak: peak, Base: base,
		State: stateOf(peak, base, p)}, true
}

// stateOf is saturated when the window reached the bound and was at
// least factor times the baseline's peak, noisy when the baseline had
// already reached the bound, and normal otherwise.
func stateOf(peak, base float64, p probe) kube.MetricState {
	switch {
	case base >= p.bound:
		return kube.MetricNoisy
	case peak >= p.bound && peak >= p.factor*base:
		return kube.MetricSaturated
	}
	return kube.MetricNormal
}
