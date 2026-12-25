package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
)

// slowSentences quote how slow requests are: "Requests to Service
// orders in shop are slow: 90 of 140 took over 1 second."
func slowSentences(f caseFacts) []sentence {
	for _, m := range f.members {
		count := evidence(m, detection.EvidenceSlowRequests)
		if m.Mode != detection.ModeRequestsSlow || count == "" {
			continue
		}
		text := "Requests to Service " + m.Entity.Name + " in " +
			m.Entity.Namespace + " are slow: " + count + " took over " +
			evidence(m, detection.EvidenceSlowBound) + "."
		return []sentence{proof(weightGateway, text)}
	}
	return nil
}

// onlySlow reports an incident of slow requests: the workload serves, so
// it is said to be slow and not to be failing.
func onlySlow(p incident.Incident) bool {
	return p.Mode == detection.ModeRequestsSlow ||
		p.Cause != nil && strings.HasPrefix(p.Cause.Rule, "slow-")
}
