package compose

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// minBuildUp is the shortest run whose memory is said to build up: a
// container that needs more than its limit as such dies sooner.
const minBuildUp = 30 * time.Second

// builtUpFor is how long the killed run lasted, "" when it died at once.
func builtUpFor(m detection.Finding) string {
	if ran := evidence(m, detection.EvidenceRanFor); ran != "" {
		return ran
	}
	quick := evidence(m, detection.EvidenceKilledAfter)
	if d, err := time.ParseDuration(quick); err != nil || d < minBuildUp {
		return ""
	}
	return quick
}

// buildUpSentences say how a container died that runs edited content (a
// script kept in a ConfigMap) and reached its memory limit only after a
// while: its log looks clean, and memory that builds up over a run is
// what the reader has to look for in the edit. A kill right after the
// start has its own words (memoryText). It has no factMemory: the
// readings before the kill, when there are any, are told beside it.
func buildUpSentences(f caseFacts) []sentence {
	if f.p.Cause == nil || f.p.Cause.Root.Kind != kube.KindConfigMap {
		return nil
	}
	for _, m := range f.members {
		ran := builtUpFor(m)
		if m.Reason != reasons.OOMKilled || ran == "" ||
			evidence(m, detection.EvidenceKilledByNode) != "" {
			continue
		}
		limit := ""
		if value := evidence(m, detection.EvidenceMemoryLimit); value != "" {
			limit = value + " "
		}
		return []sentence{{part: partProof, weight: weightChange - 0.02,
			extra: true,
			text: "It reached its " + limit + "memory limit " +
				spokenSeconds(ran) + " after it started and was killed " +
				"(OOMKilled, exit code 137): memory builds up while it " +
				"runs, as when the new content keeps data it never frees."}}
	}
	return nil
}
