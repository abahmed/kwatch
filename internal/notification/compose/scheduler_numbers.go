package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// casePhrase is causePhrase for a cause of the case: a scheduling
// blocker the scheduler gave beside others is said of the nodes those
// leave, not of every node (rootcause.SchedulingWords).
func casePhrase(
	f caseFacts, cause *rootcause.CauseRecord, subject inventory.EntityID,
) string {
	if root := cause.Root; root.Kind == rootcause.KindScheduling {
		return rootcause.SchedulingWords(root.Name,
			rootcause.OtherSchedulingBlockers(f.members, root.Name))
	}
	return causePhrase(cause, subject)
}

// weightSchedulerNumbers puts the numbers before the scheduler's quote:
// they say what is missing, the quote only repeats that it is.
const weightSchedulerNumbers = weightScheduler + 0.1

// noSchedulableNode is the "most free" value when no node can run pods.
const noSchedulableNode = "no schedulable node"

// schedulerNumbers say what an unschedulable pod needs and the most any
// node has free: "It needs 3 CPU; the most any node has free is 1.5 CPU,
// on n1." Nothing when the finding carries no quantities. The nodes the
// pod cannot use for another reason do not count ("the most any eligible
// node has free"), when the scheduler names such a reason.
func schedulerNumbers(f caseFacts) []sentence {
	for _, s := range f.members {
		if text := needsText(s); text != "" {
			return []sentence{{part: partProof,
				weight: weightSchedulerNumbers, text: text}}
		}
	}
	return nil
}

// oversizedSentence is the cause of a pod that asks for more than the
// largest node has: "Cause: it asks for 64 CPU, more than any node it can
// use has (the largest has 6 CPU)." Nothing when a node could hold the pod.
func oversizedSentence(f caseFacts) []sentence {
	if f.p.Cause != nil && !onlyScheduling(f.p.Cause) {
		return nil
	}
	largest := fitValues(f, detection.EvidenceLargestNode)
	if len(largest) == 0 {
		return nil
	}
	for _, s := range f.members {
		if evidence(s, detection.EvidenceLargestNode) != largest[0] {
			continue
		}
		return []sentence{{part: partCause, weight: 1,
			reason: reasonCause, text: "Cause: it asks for " +
				evidence(s, detection.EvidenceExceedsNodes) +
				", more than any node it can use has (the largest has " +
				"" + largest[0] + ")."}}
	}
	return nil
}

// onlyScheduling reports a cause that says no more than the scheduler
// does: no node has room. What the pod itself asks for says why.
func onlyScheduling(cause *rootcause.CauseRecord) bool {
	return cause.Root.Kind == rootcause.KindScheduling && cause.Place == nil
}

// needsText reads the finding's "needs" and "most free" evidence pairs,
// CPU first and memory second, in the order they were recorded.
func needsText(s detection.Finding) string {
	var needs, free []string
	for _, e := range s.Evidence {
		switch value := strings.TrimSpace(e.Value); {
		case value == "":
		case e.Label == "needs":
			needs = append(needs, value)
		case e.Label == "most free":
			free = append(free, value)
		}
	}
	if len(needs) == 0 || len(needs) != len(free) {
		return ""
	}
	text := "It needs " + strings.Join(needs, " and ")
	for _, value := range free {
		if value == noSchedulableNode {
			return text + "; no node can take it, none are schedulable."
		}
	}
	nodes := "any node"
	if otherThanResources(s) {
		nodes = "any eligible node"
	}
	return text + "; the most " + nodes + " has free is " +
		freeWords(free) + "."
}

// otherThanResources reports a pod the scheduler also rejects for a
// reason other than resources: a taint, a selector, a volume's zone.
// The most free is counted on the nodes left (detectors.mostFree).
func otherThanResources(s detection.Finding) bool {
	blockers, _ := kube.ParseSchedulerMessage(evidence(s, "scheduler"))
	for _, b := range blockers {
		if !strings.HasPrefix(b.Reason, "Insufficient ") {
			return true
		}
	}
	return false
}

// freeWords words each "1.5 CPU on n1" as "1.5 CPU, on n1" and joins
// pairs with "and".
func freeWords(free []string) string {
	words := make([]string, 0, len(free))
	for _, value := range free {
		if i := strings.LastIndex(value, " on "); i >= 0 {
			value = value[:i] + ", on " + value[i+len(" on "):]
		}
		words = append(words, value)
	}
	return strings.Join(words, " and ")
}
