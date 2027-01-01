package dashboard

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// errorLine matches a log line that reports a failure, including an
// application that says its own health check fails ("unhealthy", "not
// ready", a 5xx status it answered).
var errorLine = regexp.MustCompile(`(?i)\b(error|err|panic|fatal|` +
	`exception|fail(ed|ure)?|refused|denied|timeout|timed out|` +
	`cannot|can't|unable|traceback|killed|unhealthy|not ready)\b|` +
	`\w(error|exception)\b|` +
	`\b(status|code|http)[ =:/]*5\d\d\b`)

// scaffoldLine matches the lines a stack trace is made of around the
// line that states the error: frames ("at x", `File "x"`), the
// markers between exceptions (".NET: --- End of inner exception stack
// trace ---"), the Python and Go headers and Java's "... 3 more".
var scaffoldLine = regexp.MustCompile(`^(at\s|---(\s|$)|-{4,}|` +
	`Traceback \(|File "|goroutine \d|\.{3}\s*\d+ (more|common)|` +
	`\[?stack ?trace)`)

// causeLine matches a line that names the exception an outer one
// wraps: .NET "---> Inner: message", Java "Caused by: x".
var causeLine = regexp.MustCompile(`^(--->\s*|Caused by:\s*)`)

// lastErrorText labels a log proof.
const lastErrorText = "Last error in the logs"

// logProof lists the captured log lines that report a failure and
// are not placed in another workload's logs, best first: a line the
// inventory places in the root's own containers, the innermost cause
// of a wrapped exception, the line that names the error rather than
// the stack trace around it, then the newest of the rest. A line of
// another workload is otherLogProof's.
func logProof(d *IncidentDetail) []SummaryProof {
	var out []SummaryProof
	for _, l := range failureLines(d) {
		if l.from == "" {
			out = append(out, SummaryProof{Kind: "log",
				Text: lastErrorText, Detail: l.text})
		}
	}
	return out
}

// otherLogProof lists the lines that come from another workload's
// logs, saying whose: Of names it.
func otherLogProof(d *IncidentDetail) []SummaryProof {
	var out []SummaryProof
	for _, l := range failureLines(d) {
		if l.from != "" {
			out = append(out, SummaryProof{Kind: "log",
				Text:   lastErrorText + " of " + l.from,
				Detail: l.text, Of: l.from})
		}
	}
	return out
}

// failureLine is one captured line that reports a failure: its text,
// the workload it comes from ("" for the root's own or unknown), and
// whether the inventory places it in the root's own containers.
type failureLine struct {
	text, from string
	own, cause bool
}

// failureLines are the captured lines that report a failure, newest
// first, then ordered as logProof says.
func failureLines(d *IncidentDetail) []failureLine {
	var out []failureLine
	oom := d.memoryKill || slices.ContainsFunc(containerRowsOf(d),
		func(c ContainerRow) bool {
			return cmp.Or(c.LastReason, c.StateReason) == reasons.OOMKilled
		})
	for _, line := range slices.Backward(d.CapturedLogLines) {
		line = strings.TrimSpace(line)
		if line == "" || scaffoldLine.MatchString(line) ||
			!reportsFailure(line) || (oom && kube.BelowError(line)) {
			continue
		}
		l := failureLine{text: line, cause: causeLine.MatchString(line)}
		if l.cause {
			l.text = causeLine.ReplaceAllString(line, "")
		}
		var placed bool
		l.from, placed = d.logs.of(line)
		l.own = placed && l.from == ""
		out = append(out, l)
	}
	slices.SortStableFunc(out, func(a, b failureLine) int {
		return lineRank(a) - lineRank(b)
	})
	return out
}

// lineRank orders failure lines: the root's own, then causes.
func lineRank(l failureLine) int {
	rank := 0
	if !l.own {
		rank += 2
	}
	if !l.cause {
		rank++
	}
	return rank
}

// memoryKillOf reports a member killed out of memory.
func memoryKillOf(p incident.Incident) bool {
	for _, m := range p.Members {
		if m.Reason == reasons.OOMKilled {
			return true
		}
	}
	return false
}

// reportsFailure reports a line that can stand as the last error: one
// at warning level or worse, or one without a level that names a
// failure. An info line is none, whatever its words say.
func reportsFailure(line string) bool {
	if level := kube.LineLevel(line); level != "" {
		return kube.AtLeastWarning(level)
	}
	return errorLine.MatchString(line)
}
