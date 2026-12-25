package explain

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// throughUnrelatedGate reports a chain that passes a webhook or an API
// service the effect's failure has nothing to do with. The backend of a
// webhook explains only creates its webhook stopped, and the backend of
// an aggregated API only what cannot read that API: a quota's refusal, or
// an autoscaler whose target is gone, is not theirs.
func (v *view) throughUnrelatedGate(
	r reach, effect inventory.EntityID,
) bool {
	if len(r.chain) < 3 {
		return false
	}
	for _, id := range r.chain[1 : len(r.chain)-1] {
		switch id.Kind {
		case kube.KindValidatingHook, kube.KindMutatingWebhook:
			if v.admitsElsewhere(id, effect) || v.refusedByOther(effect) {
				return true
			}
		case kube.KindAPIService:
			if effect.Kind == kube.KindHPA && v.lacksOnlyTarget(effect) {
				return true
			}
		}
	}
	return false
}

// refusedByOther reports a create the API server refused in words that
// name no webhook: its own checks (a quota, a missing priority class)
// answer "forbidden: <why>".
func (v *view) refusedByOther(effect inventory.EntityID) bool {
	text := strings.ToLower(v.text(effect))
	return !strings.Contains(text, "webhook") &&
		(hasSignal(SignalQuota, text) || strings.Contains(text, "forbidden: "))
}

// lacksOnlyTarget reports an autoscaler whose only failure is that the
// workload it scales cannot be read.
func (v *view) lacksOnlyTarget(hpa inventory.EntityID) bool {
	modes := findingModes(v.s.Findings[hpa])
	return len(modes) > 0 && !slices.ContainsFunc(modes,
		func(m modeHealth) bool {
			return m.mode != detection.ModeScalingTargetMissing
		})
}
