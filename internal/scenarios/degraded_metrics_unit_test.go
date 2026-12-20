package scenarios

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// metricsNote is a metric evidence entry for the degraded pod's owner.
func metricsNote(at replay.Entry) replay.Entry {
	obs := kube.MetricEvidenceNote(degradedPod, kube.MetricEvidence{
		Signal: kube.SignalThrottle, State: kube.MetricSaturated,
		Peak: 0.7, Base: 0.1, At: at.At})
	return replay.Entry{At: at.At, Observation: obs}
}

func TestMetricEvidenceIsNotAKubernetesEvent(t *testing.T) {
	t.Parallel()
	metric := metricsNote(noteAt(judgeAt(1), "x", "x"))
	if isNote(metric) {
		t.Error("metric evidence must not be dropped as an event")
	}
	if !isNote(noteAt(judgeAt(1), "Failed", "x")) {
		t.Error("a Kubernetes event is a note")
	}
	if metric.Observation.Kind != inventory.Noted {
		t.Errorf("kind %v: want a noted observation",
			metric.Observation.Kind)
	}
}

func TestWatchGapKeepsMetricEvidence(t *testing.T) {
	t.Parallel()
	entries := []replay.Entry{
		noteAt(judgeAt(2), "Failed", "lost"),
		metricsNote(noteAt(judgeAt(3), "x", "x")),
	}
	ed := gapEntries(entries, judgeAt(1), judgeAt(10))
	var kept int
	for _, en := range ed.entries {
		if en.Observation.Source == kube.MetricsSource {
			kept++
		}
	}
	if kept != 1 {
		t.Errorf("kept %d metric entries in %+v, want 1", kept, ed.entries)
	}
}
