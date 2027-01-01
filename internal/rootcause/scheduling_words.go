package rootcause

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// SchedulingWords words the blocker a virtual scheduling entity is
// named after, as a clause a reader understands: "no node has enough
// memory", "no node matches its node affinity". A blocker without
// plainer words is quoted after "the scheduler rejects every node".
// With others, the scheduler rejected some nodes for other reasons
// (OtherSchedulingBlockers): the blocker is not said of every node, but
// of those the others leave: "no node it may run on has enough cpu".
func SchedulingWords(reason string, others bool) string {
	reason = SchedulingReason(reason)
	lower := strings.ToLower(reason)
	switch {
	case strings.HasPrefix(reason, "Insufficient "):
		nodes := "no node"
		if others {
			nodes = "no node it may run on"
		}
		return nodes + " has enough " +
			strings.TrimPrefix(reason, "Insufficient ")
	case strings.Contains(lower, "node affinity/selector"):
		// Beside other blockers, explain names it only when no node
		// meets the pod's selector.
		return "no node matches its node affinity or node selector"
	case others:
		return "the scheduler rejects nodes (" + reason +
			", among other reasons)"
	case strings.Contains(lower, "nodeaffinity"),
		strings.Contains(lower, "node affinity"):
		return "no node matches its node affinity"
	}
	return "the scheduler rejects every node (" + reason + ")"
}

// OtherSchedulingBlockers reports findings whose scheduler message
// names a blocker other than reason: reason did not reject every node.
func OtherSchedulingBlockers(
	findings []detection.Finding, reason string,
) bool {
	reason = SchedulingReason(reason)
	for _, f := range findings {
		for _, e := range f.Evidence {
			if e.Label == schedulerLabel &&
				namesOtherBlocker(e.Value, reason) {
				return true
			}
		}
	}
	return false
}

// schedulerLabel is the evidence label of a pod's scheduler message.
const schedulerLabel = "scheduler"

// namesOtherBlocker reports a scheduler message with a blocker other
// than reason.
func namesOtherBlocker(message, reason string) bool {
	blockers, _ := kube.ParseSchedulerMessage(message)
	for _, b := range blockers {
		if !strings.EqualFold(SchedulingReason(b.Reason), reason) {
			return true
		}
	}
	return false
}

// SchedulingReason is a scheduler blocker without what newer schedulers
// write after it in the same item: "didn't satisfy plugin(s)
// [NodeAffinity]. no new claims to deallocate," is "didn't satisfy
// plugin(s) [NodeAffinity]". Dots inside a word (nvidia.com/gpu) stay.
func SchedulingReason(reason string) string {
	if before, _, found := strings.Cut(reason, ". "); found {
		reason = before
	}
	return strings.TrimSpace(strings.TrimRight(reason, ",. "))
}
