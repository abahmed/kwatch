package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

var (
	restoredClaim = inventory.CoreID(kube.KindPVC, "shop", "restore-data")
	heldSnapshot  = inventory.EntityID{
		Kind:      "volumesnapshot.snapshot.storage.k8s.io",
		Namespace: "shop", Name: "nightly"}
)

// restoredClaimDecision is an incident rooted at a claim restored from
// a snapshot whose deletion waits for it, with the given members.
func restoredClaimDecision(
	score float64, found ...detection.Finding,
) incident.Decision {
	p := incident.Incident{ID: "snap-1", Root: restoredClaim,
		Tier: incident.Digest, State: incident.Open, Opened: writerNow,
		Cause: &rootcause.CauseRecord{
			Rule: explain.RuleClaimRestoresFromSnapshot,
			Root: restoredClaim, Score: score,
			Chain: []inventory.EntityID{restoredClaim, heldSnapshot}},
		Members: members(found...)}
	return incident.Decision{Incident: p, Action: incident.Announce}
}

var (
	stuckSnapshot = detection.Finding{Entity: heldSnapshot,
		Reason: reasons.StuckDeleting, Mode: detection.ModeStuckDeleting,
		Severity: detection.Warning, Since: writerNow,
		Summary: "Deletion is blocked by finalizers"}
	pendingClaim = detection.Finding{Entity: restoredClaim,
		Reason:   reasons.PersistentVolumeClaim,
		Severity: detection.Warning, Since: writerNow,
		Summary: "Volume claim has been waiting for a volume for 2m"}
)

func digestNote(d incident.Decision) string {
	return NewWriter("", nil).Digest(
		[]incident.Decision{d}, nil, nil, writerNow).Note
}

// A digest line says a cause once: when the lead already says why,
// the own-root cause is not added after it again.
func TestDigestLineSaysTheOwnRootCauseOnce(t *testing.T) {
	note := digestNote(restoredClaimDecision(rootcause.Likely,
		stuckSnapshot))

	assert.Equal(t, 1, strings.Count(note, "restored from"), note)
}

// A lead that says no cause was confirmed is not followed by the
// cause as a fact.
func TestDigestLineNeverAddsAnUnconfirmedOwnCause(t *testing.T) {
	note := digestNote(restoredClaimDecision(0, stuckSnapshot))

	assert.Contains(t, note, "could not confirm a cause", note)
	assert.NotContains(t, note, "restored from", note)
}

// The root's own state as the lead leaves its cause out: the digest
// line adds it, once.
func TestDigestLineAddsTheCauseTheLeadLeavesOut(t *testing.T) {
	note := digestNote(restoredClaimDecision(rootcause.Likely,
		pendingClaim, stuckSnapshot))

	assert.Contains(t, note, "waiting for a volume for two minutes; it "+
		"is restored from a snapshot whose deletion waits for it.", note)
	assert.Equal(t, 1, strings.Count(note, "restored from"), note)
}
