package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/alertmanager"
	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/pipeline/investigate"
)

var alertStart = time.Date(2026, 9, 29, 3, 0, 0, 0, time.UTC)

type alertRig struct {
	engine *Engine
	lines  []audit.AlertLine
	notes  []alertmanager.Activity
	deploy inventory.EntityID
}

func newAlertRig(t *testing.T) *alertRig {
	t.Helper()
	log := &sinkLog{}
	e := newTestEngine(t, &fakeClock{now: alertStart}, log.sink, nil)
	r := &alertRig{engine: e,
		deploy: inventory.CoreID(kube.KindDeployment, "shop", "api")}
	e.AlertSink(func(l audit.AlertLine) { r.lines = append(r.lines, l) },
		func(a alertmanager.Activity) { r.notes = append(r.notes, a) })
	return r
}

func (r *alertRig) event(name string, status string) alertmanager.Event {
	return alertmanager.Event{Fingerprint: name + "-fp", Alertname: name,
		Status: status, StartsAt: alertStart, Object: r.deploy,
		Chain: []inventory.EntityID{r.deploy}}
}

func (r *alertRig) results() []string {
	var out []string
	for _, l := range r.lines {
		out = append(out, l.Result)
	}
	return out
}

func TestAlertHealthyObjectIsRecordedNotAnnounced(t *testing.T) {
	r := newAlertRig(t)
	r.engine.finishAlerts(&alertJob{root: r.deploy,
		events: []alertmanager.Event{r.event("HighErrorRate", "firing")}},
		&testResult{}, alertStart)
	if len(r.engine.Incidents()) != 0 {
		t.Fatal("a healthy object must not open an incident")
	}
	if len(r.notes) != 1 || r.notes[0].Reason != checkedHealthy {
		t.Fatalf("notes: %+v", r.notes)
	}
	if got := r.results(); len(got) != 1 || got[0] != "investigated" {
		t.Fatalf("audit: %v", got)
	}
}

func TestAlertWithoutAPlanIsNotSaidToBeChecked(t *testing.T) {
	r := newAlertRig(t)
	r.engine.handleAlerts(alertmanager.Batch{
		Events: []alertmanager.Event{r.event("A", "firing")}})
	if len(r.notes) != 1 || r.notes[0].Reason != notCheckedNoPlan {
		t.Fatalf("notes: %+v", r.notes)
	}
}

func TestAlertConfirmedCauseOpensAnIncidentOnce(t *testing.T) {
	r := newAlertRig(t)
	job := &alertJob{root: r.deploy, events: []alertmanager.Event{
		r.event("A", "firing"), r.event("B", "firing")}}
	res := testResult{Correlation: &incident.Correlation{
		Confirmed: "ConfigMap api-config changed"}}
	r.engine.finishAlerts(job, &res, alertStart)
	list := r.engine.Incidents()
	if len(list) != 1 || list[0].Cause == nil ||
		len(list[0].Alerts) != 2 || list[0].Tier != incident.Notify {
		t.Fatalf("incidents: %+v", list)
	}
	if got := r.results(); len(got) != 2 || got[0] != "opened" {
		t.Fatalf("audit: %v", got)
	}
}

func TestAlertOnAKnownIncidentAttaches(t *testing.T) {
	r := newAlertRig(t)
	r.engine.deps.Incidents.OpenFromAlert(incident.AlertOpen{
		Root: r.deploy, Alert: incident.AlertEvidence{Fingerprint: "x",
			Alertname: "X", Status: "firing", StartsAt: alertStart}},
		alertStart)
	r.engine.handleAlerts(alertmanager.Batch{
		Events: []alertmanager.Event{r.event("HighErrorRate", "firing")}})
	if got := r.results(); len(got) != 1 || got[0] != "attached" {
		t.Fatalf("audit: %v", got)
	}
	if n := len(r.engine.Incidents()); n != 1 {
		t.Fatalf("%d incidents", n)
	}
}

func TestAlertSeenFailureWithoutCauseOpensADigestIncident(t *testing.T) {
	r := newAlertRig(t)
	r.engine.findings[r.deploy] = []detection.Finding{{Entity: r.deploy,
		Reason: "X", Severity: detection.Warning,
		Health: detection.Failing}}
	r.engine.finishAlerts(&alertJob{root: r.deploy,
		events: []alertmanager.Event{r.event("A", "firing")}}, nil,
		alertStart)
	list := r.engine.Incidents()
	if len(list) != 1 || list[0].Tier != incident.Digest ||
		!list[0].CauseUnclear {
		t.Fatalf("incidents: %+v", list)
	}
}

func TestAlertRootIsInvestigatedOncePerFiveMinutes(t *testing.T) {
	r := newAlertRig(t)
	r.engine.alerts.last[r.deploy] = alertStart.Add(-time.Minute)
	r.engine.investigateAlerts(&alertJob{root: r.deploy,
		events: []alertmanager.Event{r.event("A", "firing")}}, alertStart)
	if len(r.engine.alerts.pending) != 0 || len(r.notes) != 1 {
		t.Fatalf("pending %d notes %d", len(r.engine.alerts.pending),
			len(r.notes))
	}
	if r.notes[0].Reason != notCheckedRecent ||
		r.notes[0].Reason == checkedHealthy {
		t.Fatalf("a throttled alert was not checked: %q", r.notes[0].Reason)
	}
	if got := r.results(); len(got) != 1 || got[0] != "skipped" {
		t.Fatalf("audit: %v", got)
	}
}

// withPool gives the rig an investigator and an unstarted pool, so a
// submitted job stays queued.
func (r *alertRig) withPool() {
	r.engine.deps.Investigator = funcInvestigator(func(
		context.Context, incident.Incident,
	) testResult {
		return testResult{}
	})
	r.engine.announcer.pool = newInvestigationPool(&workerStats{})
}

func TestAlertLastIsPruned(t *testing.T) {
	r := newAlertRig(t)
	r.withPool()
	old := inventory.CoreID(kube.KindDeployment, "shop", "old")
	r.engine.alerts.last[old] = alertStart.Add(-time.Hour)
	r.engine.investigateAlerts(&alertJob{root: r.deploy,
		events: []alertmanager.Event{r.event("A", "firing")}}, alertStart)
	if len(r.engine.alerts.pending) != 1 {
		t.Fatalf("pending: %d", len(r.engine.alerts.pending))
	}
	if _, ok := r.engine.alerts.last[old]; ok {
		t.Fatal("stale root was not pruned")
	}
}

func TestAlertPoolRefusalReleasesTheAlerts(t *testing.T) {
	r := newAlertRig(t)
	r.withPool()
	pool := r.engine.announcer.pool
	pool.inFlight = cap(pool.results)
	var released []string
	job := &alertJob{root: r.deploy,
		events: []alertmanager.Event{r.event("A", "firing")},
		release: func(ev alertmanager.Event) {
			released = append(released, ev.Fingerprint)
		}}
	r.engine.investigateAlerts(job, alertStart)
	if len(released) != 1 || len(r.engine.alerts.pending) != 0 {
		t.Fatalf("released %v", released)
	}
}

func TestAlertResolvedAfterFiringMarksTheAlert(t *testing.T) {
	r := newAlertRig(t)
	r.engine.finishAlerts(&alertJob{root: r.deploy,
		events: []alertmanager.Event{r.event("A", "firing")}},
		&testResult{Correlation: &incident.Correlation{Confirmed: "c"}},
		alertStart)
	r.engine.handleAlerts(alertmanager.Batch{
		Events: []alertmanager.Event{r.event("A", "resolved")}})
	got := r.engine.Incidents()[0]
	if got.FiringAlerts() != 0 || got.Alerts[0].Status != "resolved" {
		t.Fatalf("alerts: %+v", got.Alerts)
	}
}

func TestAlertSinkDropsWhenTheQueueIsFull(t *testing.T) {
	r := newAlertRig(t)
	sink := alertSink{r.engine.alerts}
	b := alertmanager.Batch{Events: []alertmanager.Event{
		r.event("A", "firing")}}
	for range alertQueue {
		if sink.Submit(b) != 1 {
			t.Fatal("queue refused early")
		}
	}
	if sink.Submit(b) != 0 {
		t.Fatal("a full queue must refuse, not block")
	}
}

func TestAlertIncompleteCheckIsNeverSaidToBeHealthy(t *testing.T) {
	for name, res := range map[string]investigationResult{
		"empty": {id: "a1"},
		"incomplete": {id: "a1", incomplete: true,
			result: investigate.Result{Output: []string{"x"}}},
	} {
		r := newAlertRig(t)
		r.engine.announcer.pool = newInvestigationPool(&workerStats{})
		r.engine.announcer.pool.inFlight = 1
		released := 0
		r.engine.alerts.pending = map[string]*alertJob{"a1": {root: r.deploy,
			release: func(alertmanager.Event) { released++ },
			events:  []alertmanager.Event{r.event("A", "firing")}}}
		r.engine.finishAlertJob(res)
		if len(r.notes) != 1 || r.notes[0].Reason != notCheckedIncomplete {
			t.Fatalf("%s: notes: %+v", name, r.notes)
		}
		if got := r.results(); len(got) != 1 || got[0] == "investigated" {
			t.Fatalf("%s: audit: %v", name, got)
		}
		if released != 1 {
			t.Fatalf("%s: a not-checked alert must be re-evaluable", name)
		}
	}
}
