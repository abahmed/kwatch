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
	minCallSamples = 2
	// minCallSpan is how far apart the first and last must be.
	minCallSpan = 2 * time.Minute
	// minCleanBefore is how many windows without it must come before.
	minCleanBefore = 3
)

// callFailureHints are the words of a call that got no answer.
var callFailureHints = []string{"i/o timeout", "connection refused",
	"timed out", "no route to host", "network is unreachable"}

// callContext says the failure is a connection, a lookup or a call to a
// store the program names in its own words ("redis error: timed out").
var callContext = regexp.MustCompile(`dial |lookup |connect|` +
	`upstream|\brpc\b|redis|postgres|mysql|mongo|kafka|amqp|memcached`)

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
				return clipCall(line, hint)
			}
		}
	}
	return ""
}

// markCallRun settles whether w, the newest window after earlier,
// continues a failing call that is news. A run that has been recognised
// is carried from window to window, so it outlasts the history the
// recognising needs; a clean window ends it. A run is first recognised
// when its failing windows are long enough and spread over enough time,
// after clean windows: a call that failed from the start, or fails now
// and then, is not news.
func markCallRun(earlier []windowCount, w *windowCount) {
	if w.callFailure == "" {
		return
	}
	if n := len(earlier); n > 0 && !earlier[n-1].callSince.IsZero() {
		w.callSince, w.callRun = earlier[n-1].callSince,
			earlier[n-1].callRun+1
		return
	}
	start := len(earlier)
	for start > 0 && earlier[start-1].callFailure != "" {
		start--
	}
	run := len(earlier) - start + 1
	if run < minCallSamples || start < minCleanBefore ||
		w.at.Sub(earlier[start].at) < minCallSpan {
		return
	}
	for _, c := range earlier[start-minCleanBefore : start] {
		if c.callFailure != "" {
			return
		}
	}
	w.callSince, w.callRun = earlier[start].at, run
}

// addCallFailure records the failing call on attrs when the newest
// window belongs to a recognised run.
func addCallFailure(
	attrs map[string]inventory.Value, windows []windowCount,
) {
	if len(windows) == 0 {
		return
	}
	newest := windows[len(windows)-1]
	if newest.callSince.IsZero() {
		return
	}
	attrs[AttrLogCallLine] = inventory.Text(newest.callFailure)
	attrs[AttrLogCallSamples] = inventory.Number(float64(newest.callRun))
	attrs[AttrLogCallSince] = inventory.Time(newest.callSince)
}

// clipCall is clipEnds120 for a line whose words for the failure, hint,
// may sit in the middle, as in a proxy's log: the part up to them and the
// end, where the address is, are kept.
func clipCall(line, hint string) string {
	short := clipEnds120(line)
	if strings.Contains(strings.ToLower(short), hint) {
		return short
	}
	line = strings.TrimSpace(line)
	at := strings.Index(strings.ToLower(line), hint)
	if at < 0 || at+len(hint) > len(line) {
		return short
	}
	head := []rune(line[:at+len(hint)])
	tail := []rune(line[at+len(hint):])
	head = head[max(0, len(head)-maxQuotedLine/2):]
	tail = tail[max(0, len(tail)-(maxQuotedLine/2-2)):]
	return "…" + string(head) + "…" + string(tail)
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
