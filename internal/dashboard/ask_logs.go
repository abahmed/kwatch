package dashboard

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// LiveLogs reads the last lines of one run of a container now, oldest
// first, redacted and bounded (kube.LogReader).
type LiveLogs func(
	ctx context.Context, container inventory.EntityID, previous bool,
) ([]string, error)

const (
	// liveLogBudget bounds the reads of one answer; with the wait for a
	// turn it stays inside the server's write timeout.
	liveLogBudget = 2500 * time.Millisecond
	maxLiveLines  = 10
	maxLiveLine   = 300
)

var (
	previousWords = regexp.MustCompile(`\b(?:previous|last run|before ` +
		`(?:it|the) (?:crash|restart|died)|last crash)`)
	errorsOnly = regexp.MustCompile(
		`\b(?:errors?|exceptions?|panics?)\b`)
)

// SetLiveLogs lets the question box read a container's log when it is
// asked for; nil leaves only the lines kept with an issue.
func (s *Server) SetLiveLogs(read LiveLogs) {
	if s == nil {
		return
	}
	if read == nil {
		s.sources.logs.Store(nil)
		return
	}
	s.sources.logs.Store(&read)
}

// logs answers with the container's lines as they are now, else with
// the line kwatch captured with an issue.
func (q asked) logs(out *AskResponse) []incident.Incident {
	kept, about := q.keptLogs()
	if q.period.Kind == question.PeriodDated {
		out.Answer = kept
		return about
	}
	note, ok := q.liveLogs(out, about)
	switch {
	case ok:
	case note == "":
		out.Answer = kept
	case len(about) > 0 && q.capturedLine(about[0]) != "":
		out.Answer = note + " " + kept
	default:
		out.Answer = note
	}
	return about
}

// liveLogs reads the log of the subject's most telling container. When
// it can't, note says why; an empty note means there was nothing to try.
func (q asked) liveLogs(
	out *AskResponse, about []incident.Incident,
) (note string, ok bool) {
	read := q.s.sources.logs.Load()
	rows := q.containers(about)
	if read == nil || len(rows) == 0 {
		return "", false
	}
	c := logContainer(rows, q.subject.name)
	id := kube.ContainerID(c.Namespace, c.Pod, c.Container)
	of := "container " + c.Container + " of pod " + c.Namespace + "/" + c.Pod
	if notStarted(c) {
		why := ""
		if c.StateReason != "" {
			why = " (" + c.StateReason + ")"
		}
		return sentence("There is no log: " + of + " has not started" +
			why), false
	}
	ctx, cancel := context.WithTimeout(q.ctx, liveLogBudget)
	defer cancel()
	// A container that waits for its next restart has its last words in
	// the run that ended.
	previous := c.Restarts > 0 && (previousWords.MatchString(q.text) ||
		!strings.EqualFold(c.State, "running"))
	lines, err := (*read)(ctx, id, previous)
	if (err != nil || len(lines) == 0) && c.Restarts > 0 {
		if other, e := (*read)(ctx, id, !previous); e == nil &&
			len(other) > 0 {
			lines, err, previous = other, nil, !previous
		}
	}
	switch {
	case apierrors.IsForbidden(err):
		return "kwatch is not allowed to read pod logs in this cluster.",
			false
	case err != nil:
		return "kwatch could not read the log of " + of + " now.", false
	case len(lines) == 0:
		return sentence(upperFirst(of) + " has printed nothing"), false
	}
	what := "Last lines"
	if errorsOnly.MatchString(q.text) {
		found := slices.DeleteFunc(slices.Clone(lines),
			func(l string) bool { return !kube.IsErrorLine(l) })
		if len(found) == 0 {
			return "No error in the last " + plural(len(lines), "lines") +
				" of " + of + ".", false
		}
		what, lines = "Last errors", countRepeats(found)
	}
	for _, l := range lines[max(len(lines)-maxLiveLines, 0):] {
		l, _ = shortText(l, maxLiveLine)
		out.Lines = append(out.Lines, l)
	}
	if previous {
		of += ", from the run before its last restart"
	}
	if more := len(rows) - 1; more > 0 {
		of += " (one of " + plural(len(rows), "containers") + ")"
	}
	out.Answer = what + " of " + of + ":"
	return "", true
}

// notStarted reports a container that waits for its first run, or whose
// pod still waits for a node and has no state at all.
func notStarted(c ContainerRow) bool {
	return c.Restarts == 0 && c.LastFinished.IsZero() &&
		(c.State == "" || strings.EqualFold(c.State, "waiting"))
}

// countRepeats writes the same line in a row once, with its count.
func countRepeats(lines []string) []string {
	var out []string
	for i := 0; i < len(lines); {
		n := 1
		for i+n < len(lines) && lines[i+n] == lines[i] {
			n++
		}
		line := lines[i]
		if n > 1 {
			line = fmt.Sprintf("%s (%d times)", line, n)
		}
		out, i = append(out, line), i+n
	}
	return out
}

// containers are the subject's containers, or those of the one issue a
// question without a name is about; most restarted first.
func (q asked) containers(about []incident.Incident) []ContainerRow {
	m := q.s.sources.model.Load()
	if m == nil {
		return nil
	}
	if q.subject.name == "" {
		if len(about) == 0 || len(q.open()) != 1 {
			return nil
		}
		rows, _ := containersOf(*m, about[0])
		return rows
	}
	for _, id := range q.subject.ids {
		states, _ := incident.ContainersOf(*m, id, nil, maxContainers)
		if len(states) > 0 {
			return toContainerRows(states)
		}
	}
	return nil
}

// logContainer is the container to read: one that is not ready, else
// the one named like the workload, else the first.
func logContainer(rows []ContainerRow, name string) ContainerRow {
	for _, c := range rows {
		if c.Ready != nil && !*c.Ready {
			return c
		}
	}
	for _, c := range rows {
		if c.Container == name {
			return c
		}
	}
	return rows[0]
}
