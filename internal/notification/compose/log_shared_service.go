package compose

import (
	"github.com/abahmed/kwatch/internal/detection"
)

// sharedBackend is the root's own finding when it is a new workload that
// answers part of another one's requests with errors.
func sharedBackend(f caseFacts) *detection.Finding {
	own := rootFinding(f.p, f.members)
	if own == nil || own.Mode != detection.ModeSharedBackendErrors {
		return nil
	}
	return own
}

// sharedBackendLead says which requests fail and where: "shop-api in
// shop answers part of the requests to service api with errors".
func sharedBackendLead(f caseFacts) (string, bool) {
	own := sharedBackend(f)
	if own == nil {
		return "", false
	}
	return f.leadName(own.Entity) + " answers part of the requests to " +
		"service " + evidence(*own, detection.EvidenceSharedService) +
		" and logs errors", true
}

// sharedBackendSentences say why it gets those requests and what it
// logs, beside the healthy workload that served them first.
func sharedBackendSentences(f caseFacts) []sentence {
	own := sharedBackend(f)
	if own == nil {
		return nil
	}
	peer := evidence(*own, detection.EvidenceSharedPeer)
	return []sentence{
		{part: partCause, weight: 100, text: "Its pods carry the labels the " +
			"service selects (" +
			evidence(*own, detection.EvidenceSharedSelector) +
			"), as " + peer + " does, which logs no errors."},
		{part: partProof, weight: weightLogBurst, text: "It has logged " +
			quoted(evidence(*own, detection.EvidenceLogLine)) +
			" since it started."},
	}
}
