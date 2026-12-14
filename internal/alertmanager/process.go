package alertmanager

import (
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/redact"
)

// maxAlerts is how many alerts of one request are processed; the rest
// count as skipped.
const maxAlerts = 100

const (
	maxSummary = 400
	maxName    = 120
)

// Counts is the body of a 200 reply. It carries no cluster data.
type Counts struct {
	Accepted  int `json:"accepted"`
	Matched   int `json:"matched"`
	Unmatched int `json:"unmatched"`
	Skipped   int `json:"skipped"`
}

// Options configure a Processor.
type Options struct {
	Labels     map[string][]string
	Namespaces []string
}

// Processor turns one webhook request into a batch for the pipeline.
type Processor struct {
	opts     Options
	labels   Labels
	resolver *Resolver
	sink     Sink
	store    *store
	tracker  *Tracker
	audit    func(audit.AlertLine)
	now      func() time.Time
}

// NewProcessor builds a processor. audit may be nil.
func NewProcessor(
	opts Options, resolver *Resolver, sink Sink, tracker *Tracker,
	record func(audit.AlertLine), now func() time.Time,
) *Processor {
	return &Processor{opts: opts, labels: NewLabels(opts.Labels),
		resolver: resolver, sink: sink, store: newStore(),
		tracker: tracker, audit: record, now: now}
}

// Process handles one group.
func (p *Processor) Process(pl Payload) Counts {
	now := p.now()
	pl.GroupKey = clip(pl.GroupKey, maxGroupKey)
	p.tracker.heartbeat()
	var c Counts
	batch := Batch{At: now, TruncatedAlerts: pl.TruncatedAlerts,
		Release: p.release}
	for i, a := range pl.Alerts {
		if i >= maxAlerts {
			c.Skipped += len(pl.Alerts) - maxAlerts
			break
		}
		if a.Labels["alertname"] == "Watchdog" {
			c.Accepted++
			continue
		}
		ev, outcome := p.one(pl, a, now)
		switch outcome {
		case outMatched:
			c.Accepted++
			c.Matched++
			batch.Events = append(batch.Events, ev)
		case outForwarded:
			c.Accepted++
			batch.Events = append(batch.Events, ev)
		case outRepeat:
			c.Accepted++
			c.Matched++
		case outUnmatched:
			c.Accepted++
			c.Unmatched++
		case outSkipped:
			c.Skipped++
		}
	}
	if len(batch.Events) > 0 || batch.TruncatedAlerts > 0 {
		taken := p.sink.Submit(batch)
		if over := len(batch.Events) - taken; over > 0 {
			// Not taken: forget them so the next resend delivers.
			for _, ev := range batch.Events[max(taken, 0):] {
				p.release(ev)
				if len(ev.Chain) > 0 {
					c.Matched--
				}
			}
			c.Accepted -= over
			c.Skipped += over
		}
	}
	return c
}

type outcome int

const (
	outMatched outcome = iota
	outUnmatched
	outSkipped
	// outRepeat is a matched alert seen before with the same status:
	// only its last-seen time moved.
	outRepeat
	// outForwarded is a resolved alert of an unknown key, passed on so
	// an incident that has it (restored after a restart) can close.
	outForwarded
)

// release forgets an event's key, so the next resend of the alert counts
// as new and is delivered again.
func (p *Processor) release(ev Event) { p.store.forget(ev.Key) }

// one resolves and records a single alert.
func (p *Processor) one(
	pl Payload, a Alert, now time.Time,
) (Event, outcome) {
	key := identity(pl.GroupKey, a)
	fp := fingerprintOf(a)
	status := strings.ToLower(a.Status)
	if status != StatusResolved {
		status = StatusFiring
	}
	target := p.labels.Extract(a.Labels, pl.CommonLabels)
	name := clip(redact.Evidence(a.Labels["alertname"]), maxName)
	if !p.allowed(target.Namespace) {
		p.tracker.note(false, true)
		p.activity(now, name, fp, ReasonOutside)
		p.line(fp, status, "", ResultSkipped, "")
		return Event{}, outSkipped
	}
	unknown := status == StatusResolved && !p.store.has(key, now)
	res := p.resolver.Resolve(target)
	fresh, _ := p.store.observe(key, status, a.StartsAt, now, res.Matched())
	if unknown {
		// After a restart the store is empty: pass the notice on, the
		// incident manager matches it by fingerprint or ignores it, and
		// the loop writes the audit line.
		p.tracker.note(false, false)
		return p.event(pl, a, key, fp, status, name, res), outForwarded
	}
	p.tracker.note(!res.Matched(), false)
	if !res.Matched() {
		if fresh {
			p.unmatched(now, name, fp, status, res.Reason)
		}
		return Event{}, outUnmatched
	}
	if !fresh {
		// Same fingerprint and status: only "last seen" moved.
		return Event{}, outRepeat
	}
	return p.event(pl, a, key, fp, status, name, res), outMatched
}

func (p *Processor) unmatched(
	now time.Time, name, fp, status, reason string,
) {
	p.activity(now, name, fp, reason)
	result := ResultNoWorkload
	if reason != ReasonNoLabels {
		result = ResultNotFound
	}
	p.line(fp, status, "", result, "")
}

func (p *Processor) event(
	pl Payload, a Alert, key, fp, status, name string, res Resolution,
) Event {
	return Event{
		Key: key, Fingerprint: fp, GroupKey: pl.GroupKey, Alertname: name,
		Severity: clip(redact.Evidence(a.Labels["severity"]), maxName),
		Status:   status,
		Summary: clip(redact.Evidence(firstOf(a.Annotations["summary"],
			a.Annotations["description"], a.Annotations["message"],
			pl.CommonAnnotations["summary"])), maxSummary),
		StartsAt: a.StartsAt, EndsAt: a.EndsAt,
		GeneratorHost: generatorHost(a.GeneratorURL),
		Object:        res.Object, Chain: res.Chain,
	}
}

func (p *Processor) allowed(namespace string) bool {
	if len(p.opts.Namespaces) == 0 || namespace == "" {
		return true
	}
	for _, n := range p.opts.Namespaces {
		if n == namespace {
			return true
		}
	}
	return false
}

func (p *Processor) activity(now time.Time, name, fp, reason string) {
	p.tracker.AddActivity(Activity{At: now, Alertname: name,
		Reason: reason, Fingerprint: fp})
}

func (p *Processor) line(fp, status, object, result, incident string) {
	if p.audit == nil {
		return
	}
	l := audit.AlertLine{Timestamp: p.now(), Fingerprint: fp,
		Status: status, Result: result}
	if object != "" {
		l.Object = &object
	}
	if incident != "" {
		l.Incident = &incident
	}
	p.audit(l)
}

// generatorHost is the host of the generator URL only: no scheme, path,
// query or user info. kwatch never calls it.
func generatorHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return redact.Evidence(u.Hostname())
}

func firstOf(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
