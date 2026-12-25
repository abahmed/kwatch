package investigate

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

// Bounds of the log backend reads.
const (
	// backendLogLines is the most lines one pod gets.
	backendLogLines = 100
	// dependencyLogLines is the most failure lines of a dependency.
	dependencyLogLines = 30
	// logWindowBefore and logWindowAfter bracket the incident's opening.
	logWindowBefore = 10 * time.Minute
	logWindowAfter  = 2 * time.Minute
)

// backendChecks are the checks that read the metrics and log backends
// for p. A backend left out of Sources adds none.
func backendChecks(s Sources, p incident.Incident) []check {
	out := append(metricChecks(s, p), saturationChecks(s, p)...)
	out = append(out, queueChecks(s, p)...)
	out = append(out, trafficChecks(s, p)...)
	if s.BackendLogs != nil && len(logTargets(s, p)) > 0 {
		out = append(out, check{name: incident.CheckBackendLogs,
			title: "Logs, from the log backend", budget: apiReadBudget,
			quiet: true, read: readBackendLogs,
			applies: func(incident.Incident, inventory.Reader) bool {
				return true
			}})
	}
	return out
}

// logTarget is one pod to read and how.
type logTarget struct {
	ref        podRef
	container  string
	errorsOnly bool
	limit      int
	dependency bool
}

// logTargets are the pods whose lines the backend is asked for: the
// incident's pods that kwatch can no longer read (the pod is gone from
// the model and nothing was kept of its failed runs, or live reads are
// off), and the workload the incident names as its root when that is
// not one of the incident's own pods.
func logTargets(s Sources, p incident.Incident) []logTarget {
	var out []logTarget
	own := map[podRef]bool{}
	for _, m := range sortedMembers(p) {
		ref, ok := refOf(m.Entity)
		if !ok || own[ref] {
			continue
		}
		own[ref] = true
		if unreadable(s, ref) && len(out) < maxReportPods {
			t := logTarget{ref: ref, limit: backendLogLines}
			if m.Entity.Kind == kube.KindContainer {
				_, t.container = splitName(m.Entity.Name)
			}
			out = append(out, t)
		}
	}
	return append(out, dependencyTargets(s, p, own)...)
}

// unreadable reports a pod the investigation cannot read the log of.
func unreadable(s Sources, ref podRef) bool {
	id := inventory.CoreID(kube.KindPod, ref.ns, ref.pod)
	if s.Tail == nil {
		return true
	}
	return !s.Model.Exists(id) && len(keptLogs(s, id)) == 0
}

// dependencyTargets is the first pod of the root workload, for its
// failure lines.
func dependencyTargets(
	s Sources, p incident.Incident, own map[podRef]bool,
) []logTarget {
	if !incident.IsWorkload(p.Root.Kind) {
		return nil
	}
	for _, pod := range workloadPods(s.Model, p.Root) {
		ref := podRef{pod.Namespace, pod.Name}
		if !own[ref] {
			return []logTarget{{ref: ref, errorsOnly: true,
				limit: dependencyLogLines, dependency: true}}
		}
	}
	return nil
}

// readBackendLogs reads each target's lines, redacted and capped like a
// container log. A pod with no lines adds nothing.
func readBackendLogs(
	ctx context.Context, s Sources, p incident.Incident,
) []incident.Section {
	end := windowEnd(s, p)
	if end.IsZero() {
		return nil
	}
	var out []incident.Section
	for _, t := range logTargets(s, p) {
		lines, err := s.BackendLogs(ctx, observe.LogRequest{
			Namespace: t.ref.ns, Pod: t.ref.pod, Container: t.container,
			Start: end.Add(-logWindowBefore),
			End:   end.Add(logWindowAfter), Limit: t.limit,
			ErrorsOnly: t.errorsOnly})
		if err != nil {
			noteBackendFailure("logs", err)
			continue
		}
		if sec, ok := logSection(t, lines, end); ok {
			out = append(out, sec)
		}
	}
	return out
}

// logSection shows the lines like a container log, with the window.
func logSection(
	t logTarget, lines []observe.Line, end time.Time,
) (incident.Section, bool) {
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	clean := kube.CleanLogLines(texts)
	if len(clean) == 0 {
		return incident.Section{}, false
	}
	subject := t.ref.pod
	if t.dependency {
		subject += " (named as the root)"
	}
	sec := newSection(subject)
	sec.fact("Window", windowText(end.Add(logWindowAfter),
		logWindowBefore+logWindowAfter))
	for _, line := range clean {
		sec.line(line, kube.IsErrorLine(line))
	}
	return sec.done(), true
}
