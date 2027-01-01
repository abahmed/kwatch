package kube

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/failtext"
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
	// AttrLogCallFromStart says every window kwatch has read showed it,
	// so whether it is news depends on how new the workload is.
	AttrLogCallFromStart = "log.callfail.fromstart"
	// AttrLogCallWarned says the program logs the failure as a warning:
	// it gets by without the call.
	AttrLogCallWarned = "log.callfail.warned"
	// AttrLogCallMissing is the Service, as "name.namespace", a call
	// failed for because the cluster DNS knows no such name.
	AttrLogCallMissing = "log.callfail.missing"
)

// Persistence of a failing call.
const (
	// minCallSamples is how many sample windows must show it.
	minCallSamples = 2
	// minCallSpan is how far apart the first and last must be.
	minCallSpan = 2 * time.Minute
	// minCleanBefore is how many windows without it must come before.
	minCleanBefore = 3
	// minFromStart is how many windows must show a call that has no
	// clean window before it.
	minFromStart = 3
)

// callFailed are the words of a call that was refused, got no answer, was
// answered with an error of the other side or not let in.
var callFailed = regexp.MustCompile(failtext.Refused + `|` +
	failtext.Timeout + `|` + failtext.NoRoute + `|` + failtext.Erring + `|` +
	failtext.Denied)

// callContext says the failure is a connection, a lookup or a call to a
// store the program names in its own words ("redis error: timed out").
var callContext = regexp.MustCompile(`dial |lookup |connect|` +
	`://|upstream|\brpc\b|redis|postgres|mysql|mongo|kafka|amqp|` +
	`memcached|\b(?:get|post|put|patch|delete|head) \S+ failed|` +
	`\bdownload timed out`)

// selfTelling are words only a failed call to something else leaves: a
// store that refuses a login, a load balancer that found no instance, a
// Redis that refuses a command. A database's words are not among them: it
// writes the same line in its own log.
var selfTelling = regexp.MustCompile(failtext.Denied + `|` +
	failtext.NoInstance + `|` + failtext.StoreNoMemory + `|` +
	failtext.StoreCannotSave + `|` + failtext.StoreReplicaCut + `|` +
	failtext.StoreReplicaWrite)

// diskFailed is a read or write of the program's own files that failed or
// did not end: the disk under a Ready pod is stuck or broken.
var diskFailed = regexp.MustCompile(failtext.DiskFailed)

// callFailureIn is the first error line of a window that reports a call
// that timed out or was refused, or a read or write that did.
func callFailureIn(lines []string) string {
	for _, line := range lines {
		if call := callFailureOf(line); call != "" {
			return call
		}
	}
	return ""
}

// maxWindowCalls bounds the distinct failing calls one window keeps.
const maxWindowCalls = 3

// callFailuresIn are the distinct failing calls the error lines of a
// window report (callFailureOf), as first seen, at most maxWindowCalls.
func callFailuresIn(lines []string) []callRun {
	var out []callRun
	for _, line := range lines {
		call := callFailureOf(line)
		if call == "" {
			continue
		}
		run := newCallRun(call)
		if !slices.ContainsFunc(out, run.same) {
			out = append(out, run)
		}
		if len(out) == maxWindowCalls {
			break
		}
	}
	return out
}

// callFailureOf is an error line that reports a call that timed out or
// was refused, or a read or write that did, clipped; "" for any other.
func callFailureOf(line string) string {
	lower := strings.ToLower(line)
	if !IsSampledErrorLine(line) {
		return ""
	}
	if words := diskFailed.FindString(lower); words != "" {
		return clipCall(line, words)
	}
	if !callContext.MatchString(lower) && !selfTelling.MatchString(lower) {
		return ""
	}
	words := callFailed.FindString(lower)
	if words == "" {
		return ""
	}
	// A long line may say what it called far from how that failed; the
	// address is what leads to the cause.
	if called := callNamed.FindString(lower); called != "" {
		words = called
	}
	return clipCall(line, words)
}

// callNamed is a program's own sentence that a call to an address failed.
var callNamed = regexp.MustCompile(failtext.CallFailed)

// callRefusedText is a call that nothing listened to.
var callRefusedText = regexp.MustCompile(failtext.Refused)

// refusedWarningIn is the first warning of a window about a call to an
// address that was refused. A program that can do without the answer logs
// no error, yet a refusal is as certain as in one. A timeout is not: it
// may be the program's own short patience.
func refusedWarningIn(lines []string) string {
	for _, line := range lines {
		if !isWarning(levelWord(line)) {
			continue
		}
		lower := strings.ToLower(line)
		words := callRefusedText.FindString(lower)
		if words != "" && callContext.MatchString(lower) {
			return clipCall(line, words)
		}
	}
	return ""
}

// lookupFailed is a lookup that failed without saying why.
var lookupFailed = regexp.MustCompile(failtext.LookupFailed)

// unsaidLookupIn is the first error line of a window about a lookup that
// failed for a reason the program does not say.
func unsaidLookupIn(lines []string) string {
	for _, line := range lines {
		lower := strings.ToLower(line)
		words := lookupFailed.FindString(lower)
		if words != "" && IsSampledErrorLine(line) {
			return clipCall(line, words)
		}
	}
	return ""
}

// otherCallFailure looks, in a window whose error lines report no failed
// call, for what a detector has to check first: a warning about a refused
// call, or a name nothing answers to.
func (w *windowCount) otherCallFailure(lines []string) {
	if w.callFailure != "" {
		return
	}
	w.callFailure = w.otherCall(lines)
	if w.callFailure != "" {
		w.runs = []callRun{newCallRun(w.callFailure)}
	}
}

// otherCall is the warning or the name otherCallFailure looks for.
func (w *windowCount) otherCall(lines []string) string {
	if line := refusedWarningIn(lines); line != "" {
		w.callWarned = true
		return line
	}
	if len(w.unresolved) == 0 {
		return unsaidLookupIn(lines)
	}
	w.callMissing = sortedKeys(w.unresolved)[0]
	return w.unresolved[w.callMissing]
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
	if newest.callMissing != "" {
		attrs[AttrLogCallMissing] = inventory.Text(newest.callMissing)
	}
	if newest.callWarned {
		attrs[AttrLogCallWarned] = inventory.Bool(true)
	}
	if newest.callFromStart {
		attrs[AttrLogCallFromStart] = inventory.Bool(true)
	}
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

// IsCallFailure reports an error line about a call to something else that
// was refused, timed out or did not resolve.
func IsCallFailure(line string) bool {
	return callFailureIn([]string{line}) != "" ||
		callNamed.MatchString(strings.ToLower(line))
}
