package investigate

import (
	"context"
	"fmt"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

// The dependency saturation read measures the workloads behind the
// Services an incident's pods call, in the incident window and in the
// baseline before it. What it finds is recorded as metric evidence
// notes (kube.MetricEvidenceNote) through Sources.Evidence, so the root
// cause engine reads it from the model like any other occurrence and a
// recorded log replays it. It reads only with a metrics backend, and a
// signal the backend does not have adds nothing.
const (
	// saturationBaseline is how long before the incident window the
	// baseline reaches, and saturationLead how much of the lead-up
	// before the first failure belongs to the window.
	saturationBaseline = 2 * time.Hour
	saturationLead     = 5 * time.Minute
	saturationStep     = time.Minute
	// saturationBudget bounds the reads: one query per probe at most,
	// for each workload.
	saturationBudget = 6 * time.Second
	// maxSaturationQueries bounds the queries for one target workload,
	// so a first target that answers nothing cannot starve the next.
	maxSaturationQueries = 16
)

// checkMetricsSaturation names the report section of the read.
const checkMetricsSaturation = "metrics-saturation"

// saturationChecks is the check of the dependency saturation read, when
// a metrics backend is configured and the incident's pods call a
// Service of the cluster.
func saturationChecks(s Sources, p incident.Incident) []check {
	if s.Metrics == nil || s.Now == nil ||
		len(saturationTargets(s.Model, p)) == 0 {
		return nil
	}
	return []check{{name: checkMetricsSaturation,
		title:  "Dependency load, from metrics",
		budget: saturationBudget, quiet: true,
		applies: func(incident.Incident, inventory.Reader) bool {
			return true
		},
		read: readSaturation}}
}

// readSaturation measures each target, records the verdicts and words
// them for the report.
func readSaturation(
	ctx context.Context, s Sources, p incident.Incident,
) []incident.Section {
	end := s.Now()
	split := firstFailure(p).Add(-saturationLead)
	if !end.After(split) {
		return nil
	}
	var out []incident.Section
	for _, t := range saturationTargets(s.Model, p) {
		budget := maxSaturationQueries
		evidence := measure(ctx, s, t, split, end, &budget)
		if len(evidence) == 0 {
			continue
		}
		record(ctx, s, t, evidence)
		out = append(out, saturationSection(t, evidence, end))
	}
	return out
}

// measure runs the probes of one target and returns the verdict of each
// signal; the first probe of a signal that has data decides it.
func measure(
	ctx context.Context, s Sources, t saturationTarget,
	split, end time.Time, budget *int,
) []kube.MetricEvidence {
	var out []kube.MetricEvidence
	done := map[string]bool{}
	sel := podSelector(t.workload.Namespace, t.pods)
	for _, pr := range probeSet() {
		if done[pr.signal] {
			continue
		}
		if *budget <= 0 || ctx.Err() != nil {
			break
		}
		*budget--
		series, err := s.Metrics(ctx, pr.build(sel),
			split.Add(-saturationBaseline), end, saturationStep)
		noteBackendFailure("metrics", err)
		if ev, ok := verdictFrom(series, err, split, pr); ok {
			ev.At = end.UTC()
			done[pr.signal] = true
			out = append(out, ev)
		}
	}
	return out
}

// verdictFrom is the verdict of the one series a probe returned. A
// query that failed, or that returned several series, says nothing.
func verdictFrom(
	series []observe.Series, err error, split time.Time, pr probe,
) (kube.MetricEvidence, bool) {
	if err != nil || len(series) != 1 {
		return kube.MetricEvidence{}, false
	}
	return verdictOf(series[0].Points, split, pr)
}

// record hands the verdicts of t to the engine.
func record(
	ctx context.Context, s Sources, t saturationTarget,
	evidence []kube.MetricEvidence,
) {
	if s.Evidence == nil {
		return
	}
	notes := make([]inventory.Observation, 0, len(evidence))
	for _, ev := range evidence {
		notes = append(notes, kube.MetricEvidenceNote(t.workload, ev))
	}
	s.Evidence(ctx, notes...)
}

// saturationSection words what was measured about one workload.
func saturationSection(
	t saturationTarget, evidence []kube.MetricEvidence, end time.Time,
) incident.Section {
	sec := newSection(t.workload.Name)
	for _, ev := range evidence {
		sec.fact(ev.Signal, string(ev.State)+": peak "+
			signalText(ev.Signal, ev.Peak)+", before "+
			signalText(ev.Signal, ev.Base))
	}
	sec.fact("Window", windowText(end, saturationBaseline))
	return sec.done()
}

// signalText words a value of a signal: seconds for latency, a count
// for restarts and a share for the rest.
func signalText(signal string, v float64) string {
	switch signal {
	case kube.SignalLatency:
		return time.Duration(v * float64(time.Second)).Round(
			time.Millisecond).String()
	case kube.SignalRestarts:
		return fmt.Sprintf("%.0f", v)
	}
	return percent(v)
}
