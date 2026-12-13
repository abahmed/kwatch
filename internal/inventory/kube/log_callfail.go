package kube

import (
	"regexp"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A workload whose log keeps reporting that a network call timed out or
// was refused while its pods stay Ready. The sample round notes the
// first such error line of each window; only a failure seen in several
// windows, spread over a while and seen in the newest one, is recorded,
// so one flake never counts. Who is at fault is not decided here.

// Attributes the log sample round writes for such a failure.
const (
	// AttrLogCallLine is an error line that showed it, clipped.
	AttrLogCallLine = "log.callfail.line"
	// AttrLogCallSamples is how many sample windows showed it.
	AttrLogCallSamples = "log.callfail.samples"
	// AttrLogCallSince is the first window that showed it.
	AttrLogCallSince = "log.callfail.since"
)

// Persistence of a failing call.
const (
	// minCallSamples is how many sample windows must show it.
	minCallSamples = 3
	// minCallSpan is how far apart the first and last must be.
	minCallSpan = 4 * time.Minute
	// minCleanBefore is how many windows without it must come before.
	minCleanBefore = 2
)

// callFailureHints are the words of a call that got no answer.
var callFailureHints = []string{"i/o timeout", "connection refused",
	"timed out", "no route to host", "network is unreachable"}

// callContext says the failure is a connection or a lookup.
var callContext = regexp.MustCompile(`dial |lookup |connect`)

// callFailureIn is the first error line of a window that reports a call
// that timed out or was refused.
func callFailureIn(lines []string) string {
	for _, line := range lines {
		lower := strings.ToLower(line)
		if !callContext.MatchString(lower) || !IsSampledErrorLine(line) {
			continue
		}
		for _, hint := range callFailureHints {
			if strings.Contains(lower, hint) {
				return clipEnds120(line)
			}
		}
	}
	return ""
}

// addCallFailure records the failing call on attrs when the windows,
// oldest first, end in a run of failing windows that is long enough and
// spread over enough time, after clean windows: a call that failed from
// the start, or that fails now and then, is not news.
func addCallFailure(
	attrs map[string]inventory.Value, windows []windowCount,
) {
	start := len(windows)
	for start > 0 && windows[start-1].callFailure != "" {
		start--
	}
	run := len(windows) - start
	if run < minCallSamples || start < minCleanBefore ||
		windows[len(windows)-1].at.Sub(windows[start].at) < minCallSpan {
		return
	}
	for _, w := range windows[start-minCleanBefore : start] {
		if w.callFailure != "" {
			return
		}
	}
	newest := windows[len(windows)-1]
	attrs[AttrLogCallLine] = inventory.Text(newest.callFailure)
	attrs[AttrLogCallSamples] = inventory.Number(float64(run))
	attrs[AttrLogCallSince] = inventory.Time(windows[start].at)
}

// clipEnds120 cuts a long line to maxQuotedLine runes from the middle:
// what failed is at the start, why it failed at the end.
func clipEnds120(line string) string {
	runes := []rune(strings.TrimSpace(line))
	if len(runes) <= maxQuotedLine {
		return string(runes)
	}
	head := maxQuotedLine / 2
	tail := maxQuotedLine - head - 1
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}
