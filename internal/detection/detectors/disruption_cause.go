package detectors

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// disruptionNote is the newest recent note of e in which a tool says it
// removed e (kube.DisruptionEvents), with who it names.
func disruptionNote(
	ctx detection.Context, e inventory.Entity,
) (inventory.Note, string, bool) {
	var best inventory.Note
	var words string
	found := false
	if ctx.Model == nil {
		return best, words, found
	}
	for _, n := range ctx.Model.Notes(e.ID, ctx.Now.Add(-EventWindow)) {
		w, ok := kube.DisruptionOf(e.ID.Kind, n)
		if !ok || (found && !n.At.After(best.At)) {
			continue
		}
		best, words, found = n, w, true
	}
	return best, words, found
}

// disruptionEvidence quotes the note in which a tool says it removed e.
func disruptionEvidence(note inventory.Note) detection.Evidence {
	return detection.Evidence{Label: detection.EvidenceDisruptedBy,
		Value: quotedWhy(note.Reason, note.Message)}
}

// markedBy is the tool that marks e as taken away without an event: a
// node annotation (kube.NodeMarks) or the object of a tool that lists e
// among its targets (kube.Target), the first of them by identifier.
func markedBy(
	ctx detection.Context, e inventory.Entity,
) (string, bool) {
	if words := text(e, kube.AttrDisruptedBy); words != "" {
		return words, true
	}
	if ctx.Model == nil {
		return "", false
	}
	var best inventory.EntityID
	words := ""
	for _, id := range ctx.Model.Related(
		e.ID, inventory.Disrupts, inventory.Incoming) {
		w, ok := kube.DisruptorWords(id)
		if ok && (words == "" || id.String() < best.String()) {
			best, words = id, w
		}
	}
	return words, words != ""
}

// withNodeCause names who is removing a node in the drain finding, from
// the tool's own event, or from the mark it left on the node or in its
// status. It only words a drain kwatch already sees (a cordon, a removal
// taint, a deletion); a mark on a node that is not draining adds
// nothing, and a finding of another reason is untouched.
func withNodeCause(
	ctx detection.Context, e inventory.Entity, f detection.Finding,
) detection.Finding {
	if f.Reason != reasons.NodeDraining {
		return f
	}
	note, words, ok := disruptionNote(ctx, e)
	evidence := detection.Evidence{Label: detection.EvidenceDisruptedBy}
	if ok {
		evidence = disruptionEvidence(note)
	} else if words, ok = markedBy(ctx, e); ok {
		evidence.Value = words
	} else {
		return f
	}
	base, _, _ := strings.Cut(f.Summary, " (")
	f.Summary = base + " (" + words + ")"
	f.Evidence = append(f.Evidence, evidence)
	return f
}

// withPodCause adds, to every finding about a pod, the event in which a
// tool says it evicted the pod, or the object of a tool that says it is
// acting on the pod (a chaos experiment). Nothing is added for a pod
// without either, so a finding with another cause reads as before.
func withPodCause(
	ctx detection.Context, e inventory.Entity, out []detection.Finding,
) []detection.Finding {
	if len(out) == 0 {
		return out
	}
	evidence := detection.Evidence{Label: detection.EvidenceDisruptedBy}
	if note, words, ok := disruptionNote(ctx, e); ok {
		evidence = disruptionEvidence(note)
		evidence.Value = "by " + words + ": " + evidence.Value
	} else if words, ok := markedBy(ctx, e); ok {
		evidence.Value = "by " + words
	} else {
		return out
	}
	for i := range out {
		out[i].Evidence = append(out[i].Evidence, evidence)
	}
	return out
}
