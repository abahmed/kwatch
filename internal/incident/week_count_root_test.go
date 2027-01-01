package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A recurrence carries the history of the incidents it is linked to,
// and they may have failed at another root: one revised away from it,
// or one it only inherited. "Nth time this week" counts the times of
// the incident's own root alone; the others stay linked, uncounted.
// inheritedRig: A failed at config-a and ended at config-b, B failed
// at config-a, and C now fails at config-b.
func TestWeekCountKeepsToTheRoot(t *testing.T) {
	r, id, second, resolved := inheritedRig(t)
	assert.Equal(t, 1, r.m.incidents[id].TimesThisWeek(resolved),
		"A ended at config-b, not where B failed")

	failAt(r, second, resolved)
	got := r.of(second)
	assert.Equal(t, id, got.Previous, "linked to B")
	now := resolved.Add(20 * time.Minute)
	assert.Equal(t, 2, got.TimesThisWeek(now),
		"A ended at config-b; B failed at config-a")
	assert.Contains(t, got.Timeline[0].Text, "2nd time this week")
}

// The same root is the same object: a node or a cluster-wide root has
// no namespace, and a failure signature is its error text.
func TestWeekCountSameRoot(t *testing.T) {
	node := inventory.CoreID(kube.KindNode, "", "n1")
	signature := inventory.CoreID(explain.KindFailureSignature, "",
		"error: connection refused")
	other := inventory.CoreID(explain.KindFailureSignature, "",
		"error: connection reset")
	now := at(48 * time.Hour)
	told := func(root inventory.EntityID, h time.Duration) Occurrence {
		return Occurrence{Opened: at(h), Resolved: at(h + time.Minute),
			Heard: true, Mode: "NotReady",
			Fingerprint: FingerprintOf(root, TriggerNode, "NotReady"),
			Trigger:     TriggerNode}
	}
	for _, tc := range []struct {
		root inventory.EntityID
		want int
	}{{node, 2}, {signature, 3}, {other, 1}} {
		p := Incident{Root: tc.root, History: []Occurrence{
			told(node, 1), told(signature, 2), told(signature, 3),
			{Opened: at(4 * time.Hour), Heard: true},
		}}
		// An older record without a fingerprint counts, as before.
		assert.Equal(t, tc.want+1, p.TimesThisWeek(now), tc.root)
	}
}
