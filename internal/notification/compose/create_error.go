package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// createErrorSentences name the state the kubelet shows for pods whose
// Secret or ConfigMap does not exist: it is what "kubectl get pods"
// prints, and there is no log to look for.
func createErrorSentences(f caseFacts) []sentence {
	if f.p.Cause == nil || f.p.Cause.Mode != explain.ModeMissing ||
		strings.HasPrefix(leadState(f), "cannot start") {
		return nil
	}
	for _, m := range failing(f.members) {
		if m.Reason == reasons.CreateConfigError {
			return []sentence{{part: partProof, weight: weightError,
				extra: true, text: "The kubelet cannot create the container " +
					"(CreateContainerConfigError), so it has no log."}}
		}
	}
	return nil
}
