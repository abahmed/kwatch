package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func alertEv(name, fp string) AlertEvidence {
	return AlertEvidence{Fingerprint: fp, Alertname: name,
		Status: AlertFiring, StartsAt: at(time.Minute)}
}

func TestManagerAttachAlertIsEvidenceNotANewIncident(t *testing.T) {
	r := newRig(t, Config{})
	pod, deploy := workload(r, "api")
	r.raise(at(0), sig(pod, reasons.CrashLoopBackOff, detection.Warning))
	chain := []inventory.EntityID{pod, deploy}

	id, first, ok := r.m.AttachAlert(alertEv("A", "f1"), chain, at(time.Minute))
	if !ok || !first || id != r.of(deploy).ID {
		t.Fatalf("first attach: %q %v %v", id, first, ok)
	}
	before := fingerprint(&Incident{Root: deploy, Alerts: nil})
	got := r.of(deploy)
	if len(r.m.Export()) != 1 || got.Source() != SourceBoth ||
		fingerprint(&got) == before {
		t.Fatalf("incident: %+v", got)
	}
	digest := fingerprint(&got)
	_, first, _ = r.m.AttachAlert(alertEv("A", "f1"), chain, at(2*time.Minute))
	_, second, _ := r.m.AttachAlert(alertEv("B", "f2"), chain, at(3*time.Minute))
	got = r.of(deploy)
	if first || second || len(got.Alerts) != 2 ||
		fingerprint(&got) != digest {
		t.Fatalf("later attaches must not be news: %+v", got.Alerts)
	}
}

func TestManagerAttachAlertWithoutIncidentFindsNothing(t *testing.T) {
	r := newRig(t, Config{})
	_, deploy := workload(r, "api")
	if _, _, ok := r.m.AttachAlert(
		alertEv("A", "f1"), []inventory.EntityID{deploy}, at(0)); ok {
		t.Fatal("no incident covers the object")
	}
}

func TestManagerOpenFromAlertSkipsSettlingAndHoldsWhileFiring(t *testing.T) {
	r := newRig(t, Config{})
	_, deploy := workload(r, "api")
	cause := &rootcause.CauseRecord{Rule: "alert-investigation",
		Root: deploy, Summary: "config changed", Score: 0.9}
	id := r.m.OpenFromAlert(AlertOpen{Root: deploy,
		Alert: alertEv("A", "f1"), Cause: cause}, at(0))
	if id == "" {
		t.Fatal("not opened")
	}
	got := r.of(deploy)
	if !got.FromAlert || !got.AlertOnly() || got.Source() != SourceAlertmanager ||
		got.Tier != Notify {
		t.Fatalf("incident: %+v", got)
	}
	decisions, _ := r.m.Tick(at(time.Second))
	if len(decisions) != 1 || decisions[0].Action != Announce {
		t.Fatalf("decisions: %+v", decisions)
	}
	if _, ok := r.m.ResolveAlert("f1", at(time.Minute), at(time.Minute)); !ok {
		t.Fatal("alert not found")
	}
	got = r.of(deploy)
	if got.FiringAlerts() != 0 || len(got.Members) != 0 {
		t.Fatalf("after the last alert resolved: %+v", got)
	}
}

func TestManagerUnclearAlertIncidentIsDigest(t *testing.T) {
	r := newRig(t, Config{})
	_, deploy := workload(r, "api")
	r.m.OpenFromAlert(AlertOpen{Root: deploy,
		Alert: alertEv("A", "f1")}, at(0))
	got := r.of(deploy)
	if got.Tier != Digest || !got.CauseUnclear {
		t.Fatalf("incident: %+v", got)
	}
}

func TestManagerResolvedAlertKeepsAnIncidentKwatchStillSees(t *testing.T) {
	r := newRig(t, Config{})
	pod, deploy := workload(r, "api")
	r.raise(at(0), sig(pod, reasons.CrashLoopBackOff, detection.Warning))
	r.m.AttachAlert(alertEv("A", "f1"), []inventory.EntityID{pod, deploy},
		at(time.Minute))
	r.m.ResolveAlert("f1", at(2*time.Minute), at(2*time.Minute))
	got := r.of(deploy)
	if len(got.Members) == 0 || got.State == Resolved ||
		got.Alerts[0].Status != AlertResolved {
		t.Fatalf("incident: %+v", got)
	}
}
