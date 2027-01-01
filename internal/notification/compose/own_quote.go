package compose

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/redact"
)

// This file quotes what a failing object said about itself where no
// other sentence gives a reason: the error of a list line, and the text
// of a warning event.

// ownError is the error the object wrote or reported, without the
// kubelet's back-off notes and log-reading failures.
func ownError(m detection.Finding) string {
	for _, label := range []string{detection.EvidenceError, "message"} {
		said := evidence(m, label)
		if said != "" && !restartNoise.MatchString(said) &&
			!pullNoise.MatchString(said) &&
			!kube.IsRuntimeLogFailure(said) {
			return said
		}
	}
	return ""
}

// podError is the error of the lead pod's container, for a pod whose
// own finding says nothing, or of a container of the lead workload.
func podError(f caseFacts) string {
	if !f.ok || f.p.Cause != nil && !selfCause(f.p.Cause) &&
		!failingCallee(f) || f.possible != nil {
		return ""
	}
	within := f.lead.Entity.Name + "/"
	switch {
	case incident.IsWorkload(f.lead.Entity.Kind):
		within = f.lead.Entity.Name + "-"
	case f.lead.Entity.Kind != kube.KindPod:
		return ""
	}
	for _, m := range failing(f.members) {
		id := m.Entity
		if id.Kind == kube.KindContainer &&
			id.Namespace == f.lead.Entity.Namespace &&
			strings.HasPrefix(id.Name, within) {
			if said := ownError(m); said != "" {
				return said
			}
			if said := missingImageSaid(m); said != "" {
				return said
			}
		}
	}
	return ""
}

// failingCallee reports a message about a called workload that fails by
// itself: its own error says why, the callers' only that it is gone.
func failingCallee(f caseFacts) bool {
	return calledServiceRule(f.p.Cause) && f.lead.Entity == f.p.Root &&
		f.lead.Mode != detection.ModeLogCallFailing
}

// withOwnQuote adds to a list line of an incident without a cause the
// error its own pod or container gave. A line that already quotes
// something stays as it is.
func withOwnQuote(
	title string, d incident.Decision, now time.Time,
) string {
	if d.Incident.Cause != nil || d.Action == incident.Resolve ||
		len(segmentsOf(title)) > 1 {
		return title
	}
	f := gatherFacts(d, now, nil)
	if !f.ok {
		return title
	}
	for _, m := range append([]detection.Finding{f.lead},
		failing(f.members)...) {
		kind := m.Entity.Kind
		if kind != kube.KindPod && kind != kube.KindContainer {
			continue
		}
		if said := ownError(m); said != "" {
			// A list keeps one line each: a stack trace gives its
			// first.
			said, _, _ = strings.Cut(said, "\n")
			return strings.TrimSuffix(title, ".") + ": " +
				quoted(said) + "."
		}
	}
	return title
}

// eventSentences quote a warning event when no other sentence of the
// announcement gives a reason. The text is the cluster's, so it is never
// read for a likely cause.
func eventSentences(f caseFacts, told []sentence) []sentence {
	if said := rootEvent(f, told); said != "" {
		return kubernetesSays(said)
	}
	if !f.ok || f.p.Cause != nil || ownStateKnown(f) ||
		givesReason(told) {
		return nil
	}
	for _, m := range append([]detection.Finding{f.lead},
		failing(f.members)...) {
		if said := eventText(m); said != "" {
			return kubernetesSays(said)
		}
	}
	return nil
}

func kubernetesSays(said string) []sentence {
	return []sentence{{part: partProof, weight: weightError,
		reason: reasonWords,
		text:   "Kubernetes says " + quotedEnd(said) + "."}}
}

// rootEvent is the warning event of a failing volume or node the message
// is about, unless a sentence quotes it already. Its cause may be that
// object, and then the event is the evidence.
func rootEvent(f caseFacts, told []sentence) string {
	switch f.p.Root.Kind {
	case kube.KindNode, kube.KindPVC, kube.KindPV:
	default:
		return ""
	}
	m := rootFinding(f.p, f.members)
	if !f.ok || m == nil {
		return ""
	}
	said := eventText(*m)
	if said == "" || quotesAlready(told, said) {
		return ""
	}
	return said
}

func quotesAlready(told []sentence, said string) bool {
	return slices.ContainsFunc(told, func(s sentence) bool {
		return slices.ContainsFunc(segmentsOf(s.text),
			func(seg quoteSegment) bool {
				text := strings.Trim(seg.text, "… .")
				return seg.quoted && text != "" &&
					(strings.Contains(said, text) ||
						strings.Contains(text, said))
			})
	})
}

// givesReason reports a sentence that quotes something or names a
// likely cause.
func givesReason(told []sentence) bool {
	return slices.ContainsFunc(told, func(s sentence) bool {
		return strings.HasPrefix(s.text, LikelyCausePrefix) ||
			slices.ContainsFunc(segmentsOf(s.text),
				func(seg quoteSegment) bool { return seg.quoted })
	})
}

// eventText is the warning event text of a finding, empty when it says
// nothing by itself.
func eventText(m detection.Finding) string {
	said := evidence(m, "event")
	switch {
	case !strings.Contains(said, " "), restartNoise.MatchString(said),
		pullNoise.MatchString(said), emptyTimeout(said),
		// The controller says it will replace the pod, not why, and
		// the kubelet that it frees memory, not why it ran short.
		strings.HasPrefix(said, "Found failed daemon pod"),
		strings.HasPrefix(said, "Attempting to reclaim "):
		return ""
	}
	return said
}

// waitTimedOut ends a kubelet note that only says a wait ran out.
const waitTimedOut = "timed out waiting for the condition"

// emptyTimeout reports a timeout that names nothing beyond the volumes
// that were waited for.
func emptyTimeout(said string) bool {
	rest, ok := strings.CutSuffix(said, waitTimedOut)
	return ok && (rest == "" ||
		strings.HasPrefix(rest, "Unable to attach or mount volumes"))
}

// quotedEnd quotes event text at the usual length. Its reason comes
// last, so whole leading clauses are dropped before the end is cut.
// Credentials go first, so a cut never splits one.
func quotedEnd(said string) string {
	text := strings.TrimSpace(redact.Credentials(dropQuoteRunes(said)))
	cut := ""
	for len([]rune(text))+len([]rune(cut)) > maxQuote {
		_, rest, ok := strings.Cut(text, ": ")
		if !ok {
			return quoted(cut + text)
		}
		text, cut = rest, "…"
	}
	return markQuote(cut + text)
}
