package detectors

import (
	"strconv"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// SlowRequests detects a Service whose requests stayed slow. It is told
// only beside a cause read directly (kube.SlowCauses); without one it
// is kept for the dashboard.
type SlowRequests struct{}

// Name implements detection.Detector.
func (SlowRequests) Name() string { return "slow-requests" }

// Kinds implements detection.Detector.
func (SlowRequests) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindService}
}

// Detect implements detection.Detector.
func (SlowRequests) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	since := timestamp(e, kube.AttrLatencySlowSince)
	if since.IsZero() || ctx.Model == nil {
		return nil
	}
	finding := detection.Finding{
		Reason:   reasons.ServiceSlowUnexplained,
		Severity: detection.Warning, Since: since, Symptom: true,
		Summary: "requests to it are slow",
	}
	if len(kube.SlowCauses(ctx.Model, e.ID)) > 0 {
		finding.Reason = reasons.ServiceSlow
	}
	total, ok := number(e, kube.AttrLatencyRequests)
	if ok {
		slow, _ := number(e, kube.AttrLatencySlow)
		bound, _ := number(e, kube.AttrLatencyBound)
		// Spelled out: a note rewrites "1s" as an age.
		limit := strconv.FormatFloat(bound, 'f', -1, 64) + " second"
		if bound != 1 {
			limit += "s"
		}
		count := itoa(slow) + " of " + itoa(total)
		finding.Summary += ": " + count + " took over " + limit
		finding.Evidence = []detection.Evidence{
			{Label: detection.EvidenceSlowRequests, Value: count},
			{Label: detection.EvidenceSlowBound, Value: limit},
			{Label: detection.EvidenceSlowSource,
				Value: text(e, kube.AttrLatencySource)},
		}
	}
	return []detection.Finding{finding}
}
