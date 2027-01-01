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

// baselineWindows are the earlier windows a window read at now is judged
// against.
//
// A window that was itself a burst is left out, so a storm that goes on
// cannot raise its own bar: the burst stays a burst for as long as the
// errors keep up. A permanently higher error rate is still learned:
// once the quiet windows read within logSampleHistory cover less than
// ErrorBaselineMin, the workload has been storming for most of that
// time, that rate is its new normal, and every window of that time
// counts again. The windows judged against it are then quiet, and they
// make the baseline from then on.
func baselineWindows(earlier []windowCount, now time.Time) []windowCount {
	quiet := make([]windowCount, 0, len(earlier))
	for _, w := range earlier {
		if !w.burst {
			quiet = append(quiet, w)
		}
	}
	if time.Duration(len(quiet))*logSampleWindow < ErrorBaselineMin ||
		quietCover(earlier, now) < ErrorBaselineMin {
		return withinHistory(earlier, now)
	}
	return quiet
}

// quietCover is how much of the time within logSampleHistory of now the
// quiet windows read in it stand for: each the time since the window
// before it within that time, at least logSampleWindow. A workload is
// read every window in a small cluster; in a large one its turn comes
// round less often, and each window stands for the whole turn.
func quietCover(earlier []windowCount, now time.Time) time.Duration {
	var cover time.Duration
	from := now.Add(-logSampleHistory)
	for i, w := range earlier {
		if w.burst || w.at.Before(from) {
			continue
		}
		since := logSampleWindow
		if i > 0 {
			since = max(since, w.at.Sub(laterOf(earlier[i-1].at, from)))
		}
		cover += since
	}
	return cover
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// judgeBurst reports whether last is a burst against earlier.
func judgeBurst(last windowCount, earlier []windowCount) bool {
	base := baselineWindows(earlier, last.at)
	errors := 0
	for _, w := range base {
		errors += w.errors
	}
	return IsErrorBurst(float64(last.errors), logSampleWindow.Seconds(),
		float64(errors), float64(len(base))*logSampleWindow.Seconds())
}

// minQuietWindows is how many quiet windows a workload keeps whatever
// their age: the ErrorBaselineMin a burst is judged against. In a large
// cluster a workload's turn comes round less often than an hour holds
// them (1000 workloads take about 12 minutes a turn), and without them
// no burst could be judged there.
const minQuietWindows = int(ErrorBaselineMin / logSampleWindow)

// recentWindows keeps the windows within logSampleHistory of now, and
// older quiet ones, the newest first, while fewer than minQuietWindows
// quiet windows are kept.
func recentWindows(windows []windowCount, now time.Time) []windowCount {
	keep := make([]bool, len(windows))
	quiet := 0
	for i := len(windows) - 1; i >= 0; i-- {
		w := windows[i]
		if now.Sub(w.at) > logSampleHistory &&
			(w.burst || quiet >= minQuietWindows) {
			continue
		}
		keep[i] = true
		if !w.burst {
			quiet++
		}
	}
	var out []windowCount
	for i, w := range windows {
		if keep[i] {
			out = append(out, w)
		}
	}
	return out
}

// withinHistory keeps the windows within logSampleHistory of now.
func withinHistory(windows []windowCount, now time.Time) []windowCount {
	var out []windowCount
	for _, w := range windows {
		if now.Sub(w.at) <= logSampleHistory {
			out = append(out, w)
		}
	}
	return out
}
