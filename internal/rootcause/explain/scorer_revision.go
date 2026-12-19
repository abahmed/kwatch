package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// scoreRevision checks a rollout blamed for its pods: if only one
// revision (ReplicaSet) fails while another keeps healthy pods, the
// new revision is the difference. If every revision fails alike, or a
// pod of the previous revision fails on its own (previousFails), the
// rollout is not what broke. A rollout whose new revision runs on other
// nodes while only its pods on a failing node fail is vetoed
// (revisionRunsElsewhere).
func scoreRevision(v *view, c *candidate) outcome {
	if c.bestMatch().match.row.Name != RuleRollout {
		return outcome{}
	}
	if v.revisionRunsElsewhere(c) {
		return outcome{veto: "its new revision runs on other nodes; " +
			"only its pods on a failing node fail"}
	}
	if v.rolloutPreviousFails(c) {
		return outcome{weight: -RevisionPenalty,
			code: rootcause.ProofEveryRevisionFails,
			text: "the previous revision fails too"}
	}
	failingRevisions, healthyRevisions := v.revisionHealth(c.id)
	switch {
	case failingRevisions == 1 && healthyRevisions > 0:
		if v.splitsWithConfig(c.id, inventory.EntityID{}) {
			// The pods differ in config too: not evidence for the
			// rollout over the edit.
			return outcome{}
		}
		revision, edits := v.revisionEdits(c.id)
		return outcome{weight: RevisionWeight, count: revision,
			code: rootcause.ProofNewRevisionFails, edits: edits,
			text: "only the new revision fails; the previous one " +
				"stays healthy" + editsText(edits)}
	case failingRevisions > 1 && healthyRevisions == 0:
		return outcome{weight: -RevisionPenalty,
			code: rootcause.ProofEveryRevisionFails,
			text: "every revision fails alike"}
	}
	return outcome{}
}

// revisionHealth counts the ReplicaSets of a Deployment with a failing
// pod and those whose pods are all healthy.
func (v *view) revisionHealth(id inventory.EntityID) (failing, healthy int) {
	for _, revision := range v.s.Model.Related(
		id, inventory.OwnedBy, inventory.Incoming,
	) {
		if revision.Kind != kube.KindReplicaSet {
			continue
		}
		pods := rootcause.OwnedPods(v.s.Model, revision)
		switch {
		case len(pods) == 0:
		case v.anyFailing(pods):
			failing++
		default:
			healthy++
		}
	}
	return failing, healthy
}

// anyFailing reports whether one of the pods fails.
func (v *view) anyFailing(pods []inventory.EntityID) bool {
	for _, pod := range sampleIDs(pods) {
		if v.unitFailing(pod) {
			return true
		}
	}
	return false
}

// editsText says, for the trace, what the new revision changed.
func editsText(edits []inventory.FieldChange) string {
	if len(edits) == 0 {
		return ""
	}
	return "; it changed " + describeChange(inventory.Change{Fields: edits})
}
