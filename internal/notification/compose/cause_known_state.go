package compose

import (
	"sort"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
)

// ownStateKnown reports a message that already tells what is wrong
// with the failing object itself: its lead says the kubelet keeps
// killing it for a failing liveness check or names the setting that
// holds a wrong address, its image lacks the command it runs, a
// readiness gate holds its pods out of service (gateSentences), or the
// numbers of the quota or limit range that refuses its pods are told
// (refusalSentences). A "Cause not found yet" sentence would read as if
// nothing were known, so checkedSentences leave it out and the known
// kill or condition leads.
func ownStateKnown(f caseFacts) bool {
	if f.ok && (f.lead.Reason == reasons.LivenessKilled ||
		f.lead.Reason == reasons.ServiceAddressWrong ||
		cannotRunCommand(f)) {
		return true
	}
	gates, _ := unmetGates(f.members)
	return len(gates) > 0 || len(refusalSentences(f)) > 0
}

// gateSentences say which readiness gate the pods wait on: a pod is
// not ready until every gate in its spec.readinessGates is True, even
// with all its containers ready, and a controller outside the pod sets
// the gate's condition. A gate whose condition was not read is said to
// be not seen True, not to be unset: kwatch does not read every gate's
// condition. "Two pods are not ready and their readiness gate
// lb.example/ready is not seen True: a pod is not ready until every
// readiness gate is True."
func gateSentences(f caseFacts) []sentence {
	gates, pods := unmetGates(f.members)
	if len(gates) == 0 {
		return nil
	}
	subject := upperFirst(numberWord(pods)) + " pods are not ready and " +
		"their readiness "
	if pods == 1 {
		subject = "One pod is not ready and its readiness "
	}
	noun := verb(len(gates), "gate ", "gates ")
	return []sentence{{part: partCause, text: subject + noun +
		joinWords(gates) + " " + verb(len(gates), "is", "are") +
		" not seen True: a pod is not ready until every readiness gate " +
		"is True."}}
}

// unmetGates words the unmet readiness gates the members carry, each
// once and sorted (gateWords), and counts the members that carry one.
func unmetGates(members []detection.Finding) ([]string, int) {
	seen := map[string]bool{}
	var gates []string
	pods := 0
	for _, m := range members {
		carries := false
		for _, e := range m.Evidence {
			if e.Label != detection.EvidenceReadinessGate {
				continue
			}
			carries = true
			if word := gateWords(e.Value); !seen[word] {
				seen[word] = true
				gates = append(gates, word)
			}
		}
		if carries {
			pods++
		}
	}
	sort.Strings(gates)
	return gates, pods
}

// gateWords turns "type=status (reason)" into "type (status, reason)";
// a gate whose condition was not read ("Missing") is its type alone.
func gateWords(value string) string {
	gate, status, _ := strings.Cut(value, "=")
	if status == "Missing" || status == "" {
		return gate
	}
	status, reason, _ := strings.Cut(status, " (")
	if reason = strings.TrimSuffix(reason, ")"); reason != "" {
		status += ", " + reason
	}
	return gate + " (" + status + ")"
}
