package incident

import (
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
)

// LoneMemoryKill reports a finding that shows one memory kill alone:
// one restart in the pod's life, after a run of CrashLoopGap or longer,
// which no crash loop has between two kills. "Keeps running out of
// memory" would be false of it. A kill soon after starting is not one:
// a crash loop's restart count lags its kills, as Kubernetes counts a
// restart only once it restarts the container. Messages and the
// dashboard word the kill from this one judgement.
func LoneMemoryKill(f detection.Finding) bool {
	if f.Reason != reasons.OOMKilled {
		return false
	}
	restarts, err := strconv.Atoi(findingEvidence(f, "restarts"))
	if err != nil || restarts > 1 {
		return false
	}
	ran, err := time.ParseDuration(findingEvidence(f,
		detection.EvidenceRanFor))
	return err == nil && ran >= CrashLoopGap
}

// findingEvidence is the value of f's first evidence labelled label, or
// "".
func findingEvidence(f detection.Finding, label string) string {
	for _, e := range f.Evidence {
		if e.Label == label {
			return e.Value
		}
	}
	return ""
}
