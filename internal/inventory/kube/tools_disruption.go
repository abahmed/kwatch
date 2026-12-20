package kube

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Tools that take pods and nodes away on purpose. Each says so in a
// Normal event on the object it acts on; the event is evidence for the
// incident it caused (a restart, an eviction, a drained node), never an
// alert of its own. The rows are data: the event reasons here are also
// the Normal reasons the event source keeps (keptNormalReasons).

// A DisruptionEvent is an event a tool writes when it removes an object.
type DisruptionEvent struct {
	// Source is the event source of the tool. Empty matches any source.
	Source string
	// Reason is the event reason.
	Reason string
	// On is the kind of the object the event is about.
	On inventory.Kind
	// Prefix starts the message; what follows it is the detail, which
	// Details words. Empty means the whole message is the detail.
	Prefix string
	// Words says who removed the object, in plain English.
	Words string
	// Details maps the detail to words that follow Words. A detail that
	// is not listed is left out rather than guessed.
	Details map[string]string
}

// karpenterDetails are the disruption reasons Karpenter writes, as
// its events spell them.
var karpenterDetails = map[string]string{
	"Underutilized":        "consolidation, node underutilized",
	"Empty":                "consolidation, node empty",
	"Drifted":              "drift replacement",
	"Unhealthy":            "node repair",
	"Forceful Termination": "forceful termination, not consolidation",
}

// DisruptionEvents are the events kwatch reads as who removed an
// object, one row per tool and kind.
var DisruptionEvents = append(toolDisruptions, deschedulerRows()...)

// deschedulerSource is the event source of the Descheduler, the
// reporting controller of its events.
const deschedulerSource = "sigs.k8s.io.descheduler"

// deschedulerStrategies are the strategy plugins of the Descheduler. Its
// eviction event is a Normal event on the pod, whose reason is the name
// of the strategy that chose the pod and whose message is "pod eviction
// from <node> node by sigs.k8s.io/descheduler". The reason is open to
// plugins this list does not know; an eviction by one is not worded.
var deschedulerStrategies = []string{
	"HighNodeUtilization", "LowNodeUtilization", "PodLifeTime",
	"RemoveDuplicates", "RemoveFailedPods",
	"RemovePodsHavingTooManyRestarts",
	"RemovePodsViolatingInterPodAntiAffinity",
	"RemovePodsViolatingNodeAffinity", "RemovePodsViolatingNodeTaints",
	"RemovePodsViolatingTopologySpreadConstraint",
}

// deschedulerRows are the eviction events of the Descheduler, one row
// per strategy, each naming its strategy.
func deschedulerRows() []DisruptionEvent {
	rows := make([]DisruptionEvent, 0, len(deschedulerStrategies))
	for _, strategy := range deschedulerStrategies {
		rows = append(rows, DisruptionEvent{
			Source: deschedulerSource, Reason: strategy, On: KindPod,
			Prefix: "pod eviction from ",
			Words:  "the Descheduler, strategy " + strategy,
		})
	}
	return rows
}

// toolDisruptions are the rows written out one by one.
var toolDisruptions = []DisruptionEvent{
	// Karpenter: the node and its pods, from the disruption queue and
	// the eviction queue.
	{Source: "karpenter", Reason: "DisruptionTerminating", On: KindNode,
		Prefix: "Disrupting Node: ", Words: "Karpenter",
		Details: karpenterDetails},
	{Source: "karpenter", Reason: "Evicted", On: KindPod,
		Prefix: "Evicted pod: ", Words: "Karpenter",
		Details: karpenterDetails},
	// Vertical Pod Autoscaler updater: evicts a pod to apply new
	// resource requests.
	{Reason: "EvictedByVPA", On: KindPod,
		Words: "the Vertical Pod Autoscaler, to apply new resource requests"},
	// Cluster Autoscaler: evicts the pods of a node it is removing.
	{Source: "cluster-autoscaler", Reason: "ScaleDown", On: KindPod,
		Words: "the Cluster Autoscaler, scaling a node down"},
}

// AttrDisruptedBy is the attribute of a node that a tool marked, by an
// annotation, as being taken away: the tool, in words.
const AttrDisruptedBy = "disrupted.by"

// A NodeMark is an annotation a tool puts on a node while it takes the
// node away. It is opt-in for the tool, and it is evidence for the
// drain of that node, never an alert of its own.
type NodeMark struct {
	// Annotation is the annotation key.
	Annotation string
	// Words says who put it, in plain English.
	Words string
}

// NodeMarks are the annotations kwatch reads as a tool taking a node
// away. The kured annotation is set when the node needs a reboot and
// kured is about to cordon and drain it, only with its --annotate-nodes
// flag, and removed when no reboot is needed any more.
var NodeMarks = []NodeMark{
	{Annotation: "weave.works/kured-reboot-in-progress",
		Words: "kured, rebooting the node for pending updates"},
}

// nodeMark says who marked a node by its annotations, in words, or "".
func nodeMark(annotations map[string]string) string {
	for _, mark := range NodeMarks {
		if _, ok := annotations[mark.Annotation]; ok {
			return mark.Words
		}
	}
	return ""
}

// DisruptionOf says who removed the object a note is about, in words,
// when the note is one of DisruptionEvents for that kind of object.
func DisruptionOf(
	on inventory.Kind, note inventory.Note,
) (string, bool) {
	for _, row := range DisruptionEvents {
		if row.On != on || row.Reason != note.Reason ||
			(row.Source != "" && row.Source != note.Source) {
			continue
		}
		detail, ok := strings.CutPrefix(note.Message, row.Prefix)
		if !ok {
			continue
		}
		detail, _, _ = strings.Cut(detail, ",")
		if more := row.Details[strings.TrimSpace(detail)]; more != "" {
			return row.Words + " " + more, true
		}
		return row.Words, true
	}
	return "", false
}

// disruptionReasons are the event reasons of DisruptionEvents.
func disruptionReasons() []string {
	var out []string
	for _, row := range DisruptionEvents {
		out = append(out, row.Reason)
	}
	return out
}
