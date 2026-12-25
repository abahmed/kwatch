package investigate

import (
	"context"
	"time"
	"unicode/utf8"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
	"github.com/abahmed/kwatch/internal/redact"
)

// Investigation is one planned read about an incident. Plan builds it on
// the decision loop without I/O; Run does the reads on a pool worker
// under a deadline of Budget.
type Investigation struct {
	// Kind names the investigator, such as "crash" or "node".
	Kind string
	// Budget is how long Run may take. Zero takes MaxBudget.
	Budget time.Duration
	Run    func(context.Context) Result
}

// Result is what an investigation found. Output and Evidence are the
// bounded summary channel messages quote; Report is every section the
// checks read, for the dashboard, and Correlation what kwatch concluded
// across them. Everything is redacted.
type Result struct {
	// Output is the application's own recent output, shown as a quote.
	Output []string
	// Evidence holds the facts writers quote as proof.
	Evidence []incident.Fact
	// Report holds one section per check, in priority order.
	Report []incident.Section
	// Correlation is nil when nothing could be correlated.
	Correlation *incident.Correlation
}

// Investigator plans the investigation of an incident. Plan reports
// false when no check applies to it.
type Investigator interface {
	Plan(p incident.Incident) (Investigation, bool)
}

// ContainerOutput reads a container's recent output, redacted and
// oldest first.
type ContainerOutput func(context.Context, inventory.EntityID) []string

// LogTail reads one run of a container's output for the report; the
// error says why a read failed.
type LogTail func(
	ctx context.Context, container inventory.EntityID, previous bool,
) ([]string, error)

// ServiceEndpoints counts the ready endpoints of a Service. ok is false
// when the count could not be read.
type ServiceEndpoints func(
	ctx context.Context, service inventory.EntityID,
) (ready int, ok bool)

// Sources are what checks read. Model is the live model; it is safe to
// read from pool workers. Every other source does API reads and is
// optional: a missing one leaves its section denied or out.
type Sources struct {
	Model inventory.Reader
	Logs  ContainerOutput
	// CurrentLogs reads only the container's current run, for one that
	// is still running.
	CurrentLogs ContainerOutput
	Endpoints   ServiceEndpoints
	// Tail reads the long log tails of the report.
	Tail LogTail
	// Kept returns the lines of a pod's failed runs that were read when
	// the failure was seen; the report shows them when the live read
	// finds nothing (the pod is gone). Nil keeps none.
	Kept func(pod inventory.EntityID, now time.Time) []kube.KeptLog
	// Usual, when set, knows the errors healthy pods write too.
	Usual *kube.UsualLines
	// Readyz reads the API server's /readyz?verbose lines.
	Readyz func(context.Context) ([]string, error)
	// Now stamps when each check returned; nil leaves sections
	// unstamped.
	Now func() time.Time
	// CloseCall checks one external endpoint, read-only, to settle a
	// close call between two causes. Nil leaves the check out.
	CloseCall func(ctx context.Context, endpoint string) kube.CloseCallResult
	// ServicePath tests the way to a Service from kwatch's pod
	// (kube.ServicePath). Nil leaves the check out.
	ServicePath func(
		ctx context.Context, service inventory.EntityID, port int,
	) (kube.ServicePathResult, bool)
	// Pages reads a pod's own metrics page, and Wait pauses between two
	// readings. Nil leaves the application check out.
	Pages PageRead
	Wait  func(context.Context, time.Duration) error
	// Metrics runs a range query on the metrics backend of the cluster
	// (a Prometheus-compatible API). Nil leaves the metric checks out.
	Metrics observe.RangeQuery
	// Evidence submits the observations a check read from a backend
	// (kube.MetricEvidenceNote) to the engine, through the recorder of
	// the sources, so a recorded log carries them. Nil leaves them out.
	Evidence func(context.Context, ...inventory.Observation)
	// BackendLogs reads a pod's lines from the log backend of the
	// cluster. Nil leaves the check out.
	BackendLogs observe.LogQuery
	// LogsOff is set when log capture is turned off
	// (investigation.logs: false): no log is read at all.
	LogsOff bool
}

// RootInvestigator runs every check that applies to an incident, in
// parallel, under the plan's budget. The first applicable check that
// can lead (the root-kind investigators, in priority order) gives the
// channel summary; every check adds its sections to the report.
type RootInvestigator struct {
	sources Sources
	// slots bounds the API reads in flight across all investigations.
	slots chan struct{}
}

// maxAPIReads bounds the API reads checks make at once, across all
// investigations, so a storm of incidents cannot flood the API server.
const maxAPIReads = 4

// NewInvestigator returns the investigator over sources. With LogsOff
// the log sources are dropped, so no code path can read a log.
func NewInvestigator(sources Sources) *RootInvestigator {
	if sources.LogsOff {
		sources.Logs, sources.CurrentLogs, sources.Tail = nil, nil, nil
		sources.Kept, sources.BackendLogs = nil, nil
	}
	return &RootInvestigator{sources: sources,
		slots: make(chan struct{}, maxAPIReads)}
}

// Plan implements Investigator.
func (r *RootInvestigator) Plan(p incident.Incident) (Investigation, bool) {
	if r.sources.Model == nil {
		return Investigation{}, false
	}
	checks := applicable(p, r.sources.Model)
	if len(checks) == 0 {
		return Investigation{}, false
	}
	checks = append(checks, backendChecks(r.sources, p)...)
	lead := leadOf(p, r.sources.Model, checks)
	kind := checks[0].name
	if lead >= 0 {
		kind = checks[lead].name
	}
	sources := r.gated()
	return Investigation{Kind: kind, Budget: MaxBudget,
		Run: func(ctx context.Context) Result {
			out := runChecks(ctx, sources, p, checks, lead)
			out.Correlation = correlate(sources.Model, p, out.Report)
			return annotateResult(out, sources.Model)
		}}, true
}

// Recorrelate concludes again across a report read earlier, for p as it
// is now. Confirmation needs a cause or a failing root (correlate), and
// an investigation started when the incident opened may have run before
// either was known: what it read then can confirm the cause found later.
func (r *RootInvestigator) Recorrelate(
	p incident.Incident, report []incident.Section,
) *incident.Correlation {
	return boundCorrelation(correlate(r.sources.Model, p, report))
}

// Evidence bounds. A message quotes one or two facts; the rest is noise.
const (
	maxEvidence     = 4
	maxEvidenceText = 200
	maxOutputLines  = 5
)

// Bounded caps a result's size and redacts credentials once more, so a
// buggy check can never leak a secret or flood a message. The summary
// gets the message caps and the report the larger report caps. Private
// addresses stay: they are no secret and help whoever debugs.
func Bounded(r Result) Result {
	out := Result{Report: boundReport(r.Report),
		Correlation: boundCorrelation(r.Correlation)}
	for _, line := range r.Output {
		if len(out.Output) == maxOutputLines {
			break
		}
		out.Output = append(out.Output, clip(redact.Credentials(line)))
	}
	for _, e := range r.Evidence {
		if len(out.Evidence) == maxEvidence {
			break
		}
		e.Text = clip(redact.Credentials(e.Text))
		e.Subject = clip(e.Subject)
		if e.Text != "" {
			out.Evidence = append(out.Evidence, e)
		}
	}
	return out
}

// clip cuts text to maxEvidenceText bytes on a rune boundary.
func clip(text string) string {
	if len(text) <= maxEvidenceText {
		return text
	}
	cut := maxEvidenceText
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}
