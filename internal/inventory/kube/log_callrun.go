package kube

import (
	"regexp"
	"strings"
	"time"
)

// A window may show more than one failing call: a program that lost its
// database may also fail to export its traces. Each call has a run of
// its own, told apart by its folded line or by the address it names, so
// a call that failed all along neither hides a new one nor lends it its
// start.

// callRun is one failing call a window showed, with the run it belongs
// to (markCallRun).
type callRun struct {
	// line is the call as the window showed it, clipped.
	line string
	// fold and target tell calls apart: the line's folded form
	// (foldLine) and the address it names (addressOf).
	fold, target string
	// since and run say when the run began and how many windows long it
	// is; since is zero while the run is not recognised. fromStart is set
	// when no window was read before the run.
	since     time.Time
	run       int
	fromStart bool
}

func newCallRun(line string) callRun {
	return callRun{line: line, fold: foldLine(line), target: addressOf(line)}
}

// same reports the same failing call: the same folded line, or the same
// address.
func (c callRun) same(o callRun) bool {
	return c.fold == o.fold || c.target != "" && c.target == o.target
}

// callAddress finds "host:port" in a lower-case line: group 1 is the
// host, group 2 the port.
var callAddress = regexp.MustCompile(
	`(?:^|[\s"'(=/@,\[>])([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?):(\d{2,5})\b`)

// notAddress is a host that is a time, a date or a source file.
var notAddress = regexp.MustCompile(`^(?:\d+|\d{4}-\d\d-\d\d.*|` +
	`.*\.(?:go|py|js|ts|java|rb|rs|cs|kt|php))$`)

// addressOf is the address a call line names, "" without one. Of a
// connection it is the far end ("10.0.0.1:43210->10.0.0.9:5432").
func addressOf(line string) string {
	lower := strings.ToLower(line)
	for _, m := range callAddress.FindAllStringSubmatchIndex(lower, -1) {
		host, port := lower[m[2]:m[3]], lower[m[4]:m[5]]
		if !notAddress.MatchString(host) &&
			!strings.HasPrefix(lower[m[1]:], "->") {
			return host + ":" + port
		}
	}
	return ""
}

// showing is the call of w that is c, if w showed it.
func (w windowCount) showing(c callRun) (callRun, bool) {
	for _, r := range w.runs {
		if r.same(c) {
			return r, true
		}
	}
	return callRun{}, false
}

// markCallRun settles, for each failing call w shows after earlier,
// whether it continues a run that is news, and which call w tells. A
// run that has been recognised is carried from window to window while
// they show the call, so it outlasts the history the recognising needs;
// a window without the call ends it. A run is first recognised when its
// windows are long enough and spread over enough time, after windows
// without the call. A call that failed in every window read is marked:
// it is news only of a workload that has just been deployed. One that
// fails now and then is not news.
func markCallRun(earlier []windowCount, w *windowCount) {
	if len(w.runs) == 0 && w.callFailure != "" {
		w.runs = []callRun{newCallRun(w.callFailure)}
	}
	for i := range w.runs {
		w.runs[i] = callRunOf(earlier, w.at, w.runs[i])
	}
	var before callRun
	if n := len(earlier); n > 0 && !earlier[n-1].callSince.IsZero() {
		before, _ = earlier[n-1].showing(newCallRun(
			earlier[n-1].callFailure))
	}
	told, ok := toldRun(w.runs, before)
	if !ok {
		return
	}
	w.callFailure, w.callSince, w.callRun, w.callFromStart =
		told.line, told.since, told.run, told.fromStart
}

// callRunOf is the run of c, a call shown by the window at at after earlier.
func callRunOf(earlier []windowCount, at time.Time, c callRun) callRun {
	n := len(earlier)
	if n > 0 {
		if prev, ok := earlier[n-1].showing(c); ok && !prev.since.IsZero() {
			c.since, c.run, c.fromStart = prev.since, prev.run+1,
				prev.fromStart
			return c
		}
	}
	start := n
	for start > 0 {
		if _, ok := earlier[start-1].showing(c); !ok {
			break
		}
		start--
	}
	run := n - start + 1
	if run < minCallSamples || at.Sub(earlier[start].at) < minCallSpan {
		return c
	}
	if start == 0 && run >= minFromStart {
		c.since, c.run, c.fromStart = earlier[0].at, run, true
		return c
	}
	if cleanBefore(earlier[:start], run, c) {
		c.since, c.run = earlier[start].at, run
	}
	return c
}

// toldRun is the recognised run a window tells: news before a call that
// failed from the start, then the one that began last, then the one told
// before.
func toldRun(runs []callRun, before callRun) (callRun, bool) {
	var told callRun
	found := false
	for _, r := range runs {
		if !r.since.IsZero() && (!found || r.ahead(told, before)) {
			told, found = r, true
		}
	}
	return told, found
}

// ahead reports whether c is told before o (toldRun).
func (c callRun) ahead(o, before callRun) bool {
	switch {
	case c.fromStart != o.fromStart:
		return !c.fromStart
	case !c.since.Equal(o.since):
		return c.since.After(o.since)
	}
	return before.line != "" && c.same(before) && !o.same(before)
}

// cleanBefore reports enough windows without c right before a run of it.
// A longer run makes up for few of them, when the windows kwatch has read
// before it are all without c, or all but the first: a program that
// started before what it calls logs that once, and it says nothing of
// what comes later.
func cleanBefore(before []windowCount, run int, c callRun) bool {
	clean := 0
	for i := len(before) - 1; i >= 0; i-- {
		if _, ok := before[i].showing(c); ok {
			break
		}
		clean++
	}
	if clean >= minCleanBefore {
		return true
	}
	failed := len(before) - clean
	return run >= minFromStart && (failed == 0 && clean > 0 ||
		failed == 1 && clean == minCleanBefore-1)
}
