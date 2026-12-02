package kube

import "time"

// Error burst thresholds. They are constants, not settings: a burst is
// judged against the workload's own earlier windows, so one floor and
// one factor fit any service. The log-errors detector and the sampler
// both judge with IsErrorBurst, so a window the detector calls a burst
// is the window the sampler leaves out of later baselines.
const (
	// ErrorBurstFloor is the fewest error lines in one sample window
	// that can be a burst. Fewer are noise on any service.
	ErrorBurstFloor = 20
	// ErrorBurstFactor is how many times the workload's earlier error
	// rate per window the last window must reach.
	ErrorBurstFactor = 5.0
	// ErrorBaselineRateMin is the least earlier error rate per window
	// the factor is applied to. A quiet service has a rate near zero,
	// and 5x of nothing is nothing; 8 makes it need 40 lines in one
	// window (twice the floor), a jump no routine retry storm makes.
	ErrorBaselineRateMin = 8.0
	// ErrorBaselineMin is the least history a workload needs before a
	// burst is judged: without it, a service that always logs this many
	// errors would be flagged right after kwatch started.
	ErrorBaselineMin = 10 * time.Minute
)

// IsErrorBurst reports whether errors lines in a window of window
// seconds are a burst against baseline lines over span seconds of the
// workload's earlier windows.
func IsErrorBurst(errors, window, baseline, span float64) bool {
	if errors < ErrorBurstFloor || window <= 0 ||
		span < ErrorBaselineMin.Seconds() {
		return false
	}
	rate := baseline / (span / window)
	return errors >= ErrorBurstFactor*max(rate, ErrorBaselineRateMin)
}

// baselineWindows are the earlier windows a window is judged against.
//
// A window that was itself a burst is left out, so a storm that goes on
// cannot raise its own bar: the burst stays a burst for as long as the
// errors keep up. A permanently higher error rate is still learned:
// once the quiet windows left in the history cover less than
// ErrorBaselineMin, the workload has been storming for most of
// logSampleHistory, that rate is its new normal, and every window counts
// again. The windows judged against it are then quiet, and they make the
// baseline from then on.
func baselineWindows(earlier []windowCount) []windowCount {
	quiet := make([]windowCount, 0, len(earlier))
	for _, w := range earlier {
		if !w.burst {
			quiet = append(quiet, w)
		}
	}
	if time.Duration(len(quiet))*logSampleWindow < ErrorBaselineMin {
		return earlier
	}
	return quiet
}

// judgeBurst reports whether last is a burst against earlier.
func judgeBurst(last windowCount, earlier []windowCount) bool {
	base := baselineWindows(earlier)
	errors := 0
	for _, w := range base {
		errors += w.errors
	}
	return IsErrorBurst(float64(last.errors), logSampleWindow.Seconds(),
		float64(errors), float64(len(base))*logSampleWindow.Seconds())
}

// recentWindows keeps the windows within logSampleHistory of now.
func recentWindows(windows []windowCount, now time.Time) []windowCount {
	var out []windowCount
	for _, w := range windows {
		if now.Sub(w.at) <= logSampleHistory {
			out = append(out, w)
		}
	}
	return out
}
