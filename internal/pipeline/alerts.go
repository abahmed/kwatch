package pipeline

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/alertmanager"
	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/pipeline/investigate"
	"github.com/abahmed/kwatch/internal/rootcause"
)

const (
	// alertQueue bounds the request batches waiting for the loop.
	alertQueue = 200
	// alertJobPrefix marks the pool jobs of on-demand investigations.
	alertJobPrefix = "alert:"
	// alertInvestigateEvery is the most often one root is investigated
	// on request.
	alertInvestigateEvery = 5 * time.Minute
	// alertRule names the cause an on-demand investigation confirmed.
	alertRule = "alert-investigation"
	// alertCauseScore is the confidence of a cause the investigation
	// confirmed with its own evidence.
	alertCauseScore = 0.9
)

// alertWork holds what the loop keeps about alerts: the queue the
// receiver fills, the investigations in flight and when each root was
// last investigated.
type alertWork struct {
	queue   chan alertmanager.Batch
	seq     int
	pending map[string]*alertJob
	last    map[inventory.EntityID]time.Time
	// record writes the audit line of an alert; optional.
	record func(audit.AlertLine)
	// note records an alert kwatch checked and found nothing for;
	// optional.
	note func(alertmanager.Activity)
}

// alertJob is one on-demand investigation and the alerts waiting for it.
type alertJob struct {
	root   inventory.EntityID
	events []alertmanager.Event
	// release makes a dropped alert deliverable again on its next resend.
	release func(alertmanager.Event)
	// skipped says why no investigation ran; empty when one did.
	skipped string
}

func newAlertWork() *alertWork {
	return &alertWork{queue: make(chan alertmanager.Batch, alertQueue),
		pending: map[string]*alertJob{},
		last:    map[inventory.EntityID]time.Time{}}
}

// alertSink is what the receiver submits to.
type alertSink struct{ work *alertWork }

// Submit queues the batch without blocking. It returns how many events
// were accepted: all of them, or none when the queue is full.
func (s alertSink) Submit(b alertmanager.Batch) int {
	select {
	case s.work.queue <- b:
		return len(b.Events)
	default:
		return 0
	}
}

// AlertSink returns the sink the Alertmanager receiver submits to.
// record and note are optional.
func (e *Engine) AlertSink(
	record func(audit.AlertLine), note func(alertmanager.Activity),
) alertmanager.Sink {
	e.alerts.record, e.alerts.note = record, note
	return alertSink{e.alerts}
}

// handleAlerts folds one request into the incidents. It runs on the
// loop, so it reads the manager and the model without a lock of its own.
func (e *Engine) handleAlerts(b alertmanager.Batch) {
	now := e.deps.Clock.Now()
	roots := map[inventory.EntityID]*alertJob{}
	var order []inventory.EntityID
	for _, ev := range b.Events {
		if ev.Status == incident.AlertResolved {
			e.resolveAlert(ev, now)
			continue
		}
		if id, _, ok := e.deps.Incidents.AttachAlert(
			evidenceOf(ev), ev.Chain, now); ok {
			e.alertLine(ev, alertmanager.ResultAttached, id, now)
			continue
		}
		root := ev.Chain[len(ev.Chain)-1]
		if roots[root] == nil {
			roots[root] = &alertJob{root: root, release: b.Release}
			order = append(order, root)
		}
		roots[root].events = append(roots[root].events, ev)
	}
	for _, root := range order {
		e.investigateAlerts(roots[root], now)
	}
	notify(e.inbox.wake)
}

func (e *Engine) resolveAlert(ev alertmanager.Event, now time.Time) {
	id, ok := e.deps.Incidents.ResolveAlert(ev.Fingerprint, ev.EndsAt, now)
	result := alertmanager.ResultSkipped
	if ok {
		result = alertmanager.ResultAttached
	}
	e.alertLine(ev, result, id, now)
}

// investigateAlerts runs one investigation for the alerts of one root,
// at most once per alertInvestigateEvery. Without a free pool slot or an
// investigator the alerts are recorded as checked.
func (e *Engine) investigateAlerts(job *alertJob, now time.Time) {
	pool := e.announcer.pool
	plan, ok := e.alertPlan(job)
	last, seen := e.alerts.last[job.root]
	switch {
	case seen && now.Sub(last) < alertInvestigateEvery:
		job.skipped = notCheckedRecent
	case pool == nil || !ok:
		job.skipped = notCheckedNoPlan
	}
	if job.skipped != "" {
		e.finishAlerts(job, nil, now)
		return
	}
	e.alerts.seq++
	id := alertJobPrefix + strconv.Itoa(e.alerts.seq)
	if !pool.submit(investigationJob{id: id, plan: plan}) {
		for _, ev := range job.events {
			e.alertLine(ev, alertmanager.ResultSkipped, "", now)
			if job.release != nil {
				job.release(ev)
			}
		}
		return
	}
	for r, t := range e.alerts.last {
		if now.Sub(t) >= alertInvestigateEvery {
			delete(e.alerts.last, r)
		}
	}
	e.alerts.last[job.root] = now
	e.alerts.pending[id] = job
}

// alertPlan plans the investigation of the root as if it were an
// incident: the same read-only checks kwatch runs for a detected failure.
func (e *Engine) alertPlan(job *alertJob) (
	plan investigate.Investigation, ok bool,
) {
	inv := e.deps.Investigator
	if inv == nil {
		return plan, false
	}
	probe := incident.Incident{ID: "alert", Root: job.root,
		State: incident.Open, Impact: []inventory.EntityID{job.root}}
	return inv.Plan(probe)
}

// ownsResult reports a pool result that belongs to an alert.
func (e *Engine) ownsResult(r investigationResult) bool {
	_, ok := e.alerts.pending[r.id]
	return ok && strings.HasPrefix(r.id, alertJobPrefix)
}

// finishAlertJob takes the result of an on-demand investigation.
func (e *Engine) finishAlertJob(r investigationResult) {
	e.announcer.pool.received()
	job := e.alerts.pending[r.id]
	delete(e.alerts.pending, r.id)
	res := r.result
	if r.incomplete || emptyResult(res) {
		// A check that did not finish proves nothing: never "healthy".
		job.skipped = notCheckedIncomplete
		e.finishAlerts(job, nil, e.deps.Clock.Now())
		notify(e.inbox.wake)
		return
	}
	e.finishAlerts(job, &res, e.deps.Clock.Now())
	notify(e.inbox.wake)
}

// finishAlerts decides what the alerts of one root become: an incident
// rooted on the confirmed cause, an incident with an unclear cause when
// kwatch sees a failure on the object, or a record that nothing was
// found. res is nil when no investigation ran.
func (e *Engine) finishAlerts(
	job *alertJob, res *investigate.Result, now time.Time,
) {
	first := job.events[0]
	open := incident.AlertOpen{Root: job.root, Alert: evidenceOf(first)}
	switch {
	case res != nil && res.Correlation != nil &&
		res.Correlation.Confirmed != "":
		open.Cause = &rootcause.CauseRecord{Rule: alertRule,
			Root: job.root, Summary: res.Correlation.Confirmed,
			Score: alertCauseScore}
	case e.seesFailure(first.Chain):
	default:
		for _, ev := range job.events {
			e.recordUnopened(job, ev, res != nil, now)
		}
		return
	}
	id := e.deps.Incidents.OpenFromAlert(open, now)
	for i, ev := range job.events {
		if id == "" {
			e.recordUnopened(job, ev, res != nil, now)
			continue
		}
		if i > 0 {
			e.deps.Incidents.AttachAlert(evidenceOf(ev), ev.Chain, now)
		}
		e.alertLine(ev, alertmanager.ResultOpened, id, now)
	}
}

// emptyResult reports a result with nothing in it: no read succeeded.
func emptyResult(r investigate.Result) bool {
	return len(r.Output) == 0 && len(r.Evidence) == 0 &&
		len(r.Report) == 0 && r.Correlation == nil
}

// seesFailure reports a failing, non-advisory finding on the chain.
func (e *Engine) seesFailure(chain []inventory.EntityID) bool {
	for _, id := range chain {
		for _, f := range e.findings[id] {
			if !f.Advisory && f.Health == detection.Failing {
				return true
			}
		}
	}
	return false
}

const checkedHealthy = "kwatch checked pod, node, image and config: " +
	"healthy and unchanged."

const (
	notCheckedRecent = "Not checked again: kwatch checked this " +
		"workload less than 5 minutes ago."
	notCheckedIncomplete = "Not checked: the check did not finish " +
		"(timed out or could not read the workload)."
	notCheckedNoPlan = "Not checked: kwatch could not start a check " +
		"for this workload."
)

// recordUnopened notes an alert that opened no incident. Only an
// investigation that ran may say "checked"; otherwise it names why none
// ran, or attaches when an incident has since been opened for the root.
func (e *Engine) recordUnopened(
	job *alertJob, ev alertmanager.Event, ran bool, now time.Time,
) {
	why := job.skipped
	if ran {
		e.recordChecked(ev, now)
		return
	}
	if id, _, ok := e.deps.Incidents.AttachAlert(
		evidenceOf(ev), ev.Chain, now); ok {
		e.alertLine(ev, alertmanager.ResultAttached, id, now)
		return
	}
	if e.alerts.note != nil {
		e.alerts.note(alertmanager.Activity{At: now,
			Alertname: ev.Alertname, Reason: why,
			Fingerprint: ev.Fingerprint})
	}
	if job.release != nil {
		// Not checked: forget the alert so a later resend is looked at
		// again. The per-root check interval bounds the work.
		job.release(ev)
	}
	e.alertLine(ev, alertmanager.ResultSkipped, "", now)
}

// recordChecked notes an alert whose object kwatch checked and found
// healthy and unchanged: the dashboard says so, no message is sent.
func (e *Engine) recordChecked(ev alertmanager.Event, now time.Time) {
	if e.alerts.note != nil {
		e.alerts.note(alertmanager.Activity{At: now,
			Alertname: ev.Alertname, Reason: checkedHealthy,
			Fingerprint: ev.Fingerprint})
	}
	e.alertLine(ev, alertmanager.ResultInvestigated, "", now)
}

func (e *Engine) alertLine(
	ev alertmanager.Event, result, id string, now time.Time,
) {
	if e.alerts.record == nil {
		return
	}
	object := ev.Object.String()
	l := audit.AlertLine{Timestamp: now, Fingerprint: ev.Fingerprint,
		Status: ev.Status, Object: &object, Result: result}
	if id != "" {
		l.Incident = &id
	}
	e.alerts.record(l)
}

func evidenceOf(ev alertmanager.Event) incident.AlertEvidence {
	return incident.AlertEvidence{Fingerprint: ev.Fingerprint,
		Alertname: ev.Alertname, Severity: ev.Severity, Status: ev.Status,
		Summary: ev.Summary, GeneratorHost: ev.GeneratorHost,
		StartsAt: ev.StartsAt, EndsAt: ev.EndsAt}
}
