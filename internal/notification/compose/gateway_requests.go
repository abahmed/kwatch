package compose

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// weightGateway ranks a counted failure above the generic proof.
const weightGateway = 0.85

// gatewaySentences quote what gateways counted: "At the gateway, 37 of
// 40 requests to Service orders in shop failed (5xx 37)."
func gatewaySentences(f caseFacts) []sentence {
	for _, m := range f.members {
		if m.Mode != detection.ModeRequestsFailing {
			continue
		}
		text := "At the gateway, " +
			evidence(m, detection.EvidenceGatewayCount) +
			" requests to Service " + m.Entity.Name + " in " +
			m.Entity.Namespace + " failed (" +
			evidence(m, detection.EvidenceGatewayKinds) + ")."
		return []sentence{proof(weightGateway, text)}
	}
	return nil
}

// onlyFailsRequests reports a Service whose one finding is that its
// requests fail at a gateway, or are slow: it still serves.
func onlyFailsRequests(f caseFacts, id inventory.EntityID) bool {
	only := false
	for _, m := range f.members {
		if m.Entity != id {
			continue
		}
		if m.Mode != detection.ModeRequestsFailing &&
			m.Mode != detection.ModeRequestsSlow {
			return false
		}
		only = true
	}
	return only
}
