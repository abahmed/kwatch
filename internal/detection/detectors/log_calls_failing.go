package detectors

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// LogCallsFailing detects a workload with every replica Ready whose log,
// sampled in several windows over a while, keeps reporting calls that
// time out or are refused (kube.AttrLogCallLine). Kubernetes has nothing
// to say about such pods; the finding states only what the log said and
// leaves the cause to the root-cause engine.
type LogCallsFailing struct{}

// Name implements detection.Detector.
func (LogCallsFailing) Name() string { return "log-calls-failing" }

// Kinds implements detection.Detector.
func (LogCallsFailing) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindDeployment, kube.KindStatefulSet,
		kube.KindDaemonSet}
}

// Detect implements detection.Detector.
func (LogCallsFailing) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	line := text(e, kube.AttrLogCallLine)
	if line == "" || !servingFully(e) {
		return nil
	}
	samples, _ := number(e, kube.AttrLogCallSamples)
	return []detection.Finding{{
		Reason: reasons.LogCallsFailing, Severity: detection.Warning,
		Since:   timestamp(e, kube.AttrLogCallSince),
		Summary: "its log keeps reporting calls that time out or are refused",
		Evidence: []detection.Evidence{
			{Label: detection.EvidenceLogLine, Value: line},
			{Label: detection.EvidenceLogSamples, Value: itoa(samples)},
		},
	}}
}
