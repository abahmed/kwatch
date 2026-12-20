package kube_test

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestMetricEvidenceNoteRoundTrips(t *testing.T) {
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	id := inventory.CoreID(kube.KindDeployment, "shop", "ledger")
	want := kube.MetricEvidence{Signal: kube.SignalThrottle,
		State: kube.MetricSaturated, Peak: 0.62, Base: 0.03, At: at}
	obs := kube.MetricEvidenceNote(id, want)
	if obs.Kind != inventory.Noted || obs.Entity != id {
		t.Fatalf("observation = %+v", obs)
	}
	got := kube.MetricEvidenceOf([]inventory.Note{obs.Note})
	if len(got) != 1 || got[0] != want {
		t.Fatalf("read back %+v, want %+v", got, want)
	}
}

func TestMetricEvidenceOfSkipsOtherNotesAndBadText(t *testing.T) {
	notes := []inventory.Note{
		{Source: "kubernetes", Reason: "Unhealthy", Message: "state=x"},
		{Source: kube.MetricsSource, Reason: kube.MetricEvidenceReason,
			Topic: "errors", Message: "state=saturated peak=NaN base=0"},
		{Source: kube.MetricsSource, Reason: kube.MetricEvidenceReason,
			Topic: "errors", Message: "state=odd peak=1 base=0"},
		{Source: kube.MetricsSource, Reason: kube.MetricEvidenceReason,
			Message: "state=normal peak=1 base=0"},
	}
	if got := kube.MetricEvidenceOf(notes); len(got) != 0 {
		t.Fatalf("read %+v from notes that are not evidence", got)
	}
}

func TestMetricEvidenceOfRejectsInfAndRepeatedKeys(t *testing.T) {
	for _, message := range []string{
		"state=saturated peak=+Inf base=0",
		"state=saturated peak=1 peak=2 base=0",
		"state=saturated peak=1 base=0 base=0",
	} {
		notes := []inventory.Note{{Source: kube.MetricsSource,
			Reason: kube.MetricEvidenceReason, Topic: "errors",
			Message: message}}
		if got := kube.MetricEvidenceOf(notes); len(got) != 0 {
			t.Errorf("read %+v from %q", got, message)
		}
	}
}
