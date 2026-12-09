package pipeline

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/alertmanager"
	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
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
	r.engine.handleAlerts(alertmanager.Batch{
		Events: []alertmanager.Event{r.event("HighErrorRate", "firing")}})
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
