package pipeline

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A finding whose numbers alone grow after its announcement (a restart
// count, a pod age) updates the copy the incident holds, so a later
// reminder quotes them, and sends no message by itself.
func TestEngineGrowingCountsReachTheIncident(t *testing.T) {
	start := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	probe := &probeDetector{evidence: []detection.Evidence{
		{Label: "restarts", Value: "3"},
		{Label: detection.EvidenceRestartSpan, Value: "1h"}}}
	h := newHarnessWith(t, start, func(d *Dependencies) {
		d.Detectors = detection.NewRegistry(nil, probe)
	})
	h.add(kube.NodeSchema{}, node("n1", time.Time{}))
	d, rs := deployment("reports")
	h.add(kube.DeploymentSchema(), d)
	h.add(kube.ReplicaSetSchema(), rs)
	crashing := crashingPod("reports-a", rs.Name, "n1", start)
	h.add(kube.PodSchema{}, crashing)
	h.run(start.Add(10*time.Minute), 10*time.Second)
	if len(h.messages) != 1 {
		t.Fatalf("messages = %d, want the announcement only",
			len(h.messages))
	}

	probe.evidence = []detection.Evidence{
		{Label: "restarts", Value: "41"},
		{Label: detection.EvidenceRestartSpan, Value: "7h"}}
	next := crashing.DeepCopy()
	next.ResourceVersion = "2"
	h.engine.Submit(ctxBackground(),
		kube.NewTranslator(kube.PodSchema{}).Updated(crashing, next, h.now)...)
	h.run(h.now.Add(2*time.Minute), 10*time.Second)

	if len(h.messages) != 1 {
		t.Fatalf("messages = %d, growing counts must not send one",
			len(h.messages))
	}
	incidents := h.engine.deps.Incidents.Incidents()
	if len(incidents) != 1 {
		t.Fatalf("incidents = %d, want 1", len(incidents))
	}
	for _, f := range incidents[0].Members {
		if got := f.Evidence[0].Value; got != "41" {
			t.Fatalf("member restarts = %q, want the latest count", got)
		}
	}
}
