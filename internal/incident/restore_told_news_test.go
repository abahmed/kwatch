package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// restoredNode restores an announced incident of node n1 not being
// ready, raises extra with its finding inside the restore grace and
// returns what the new run decides until 20 minutes.
func restoredNode(t *testing.T, extra ...detection.Finding) []Decision {
	t.Helper()
	node := inventory.CoreID(kube.KindNode, "", "n1")
	down := sig(node, "NodeNotReady", detection.Critical)
	old := newRig(t, Config{})
	old.observe(node)
	old.raise(at(0), down)
	require.NotEmpty(t, tickEvery(old, 0, 5*time.Minute))
	records := old.m.Export()

	r := newRig(t, Config{})
	r.observe(node)
	r.m.Restore(records, at(8*time.Minute))
	r.raise(at(6*time.Minute), append([]detection.Finding{down},
		extra...)...)
	var got []Decision
	for now := 6 * time.Minute; now <= 20*time.Minute; now += 10 *
		time.Second {
		got = append(got, r.tick(at(now))...)
	}
	return got
}

// A reason of the root that first appears inside the restore grace was
// never told: it is news once the grace allows, as it would be without
// the restart, though its object is one the incident was saved with.
func TestRestoredIncidentTellsNewReasonOfItsRoot(t *testing.T) {
	node := inventory.CoreID(kube.KindNode, "", "n1")
	pressure := sig(node, "NodeDiskPressure", detection.Critical)
	got := restoredNode(t, pressure)
	require.Len(t, got, 1, "%+v", got)
	assert.Equal(t, Update, got[0].Action)
	assert.Equal(t, ReasonMaterialChange, got[0].Reason)
}

// The failure people heard of coming back is no news.
func TestRestoredIncidentWithItsToldReasonsSaysNothing(t *testing.T) {
	assert.Empty(t, restoredNode(t))
}

// Once a restored incident decided a message of this run, what comes
// after it is news again, even inside the restore grace: adopting the
// fingerprint on would swallow it (more nodes, more workloads failing).
func TestRestoredIncidentToldThisRunAdoptsNoMore(t *testing.T) {
	node := inventory.CoreID(kube.KindNode, "", "n1")
	down := sig(node, "NodeNotReady", detection.Critical)
	old := newRig(t, Config{})
	old.observe(node)
	old.raise(at(0), down)
	require.NotEmpty(t, tickEvery(old, 0, 5*time.Minute))
	r := newRig(t, Config{})
	r.observe(node)
	r.m.Restore(old.m.Export(), at(time.Hour))
	r.raise(at(6*time.Minute), down)
	r.m.adoptFingerprints(at(6 * time.Minute))
	p := r.m.incidents[r.only().ID]
	p.Revision++ // a message of this run
	p.Digest = fingerprint(p)

	r.raise(at(7*time.Minute), sig(node, "NodeDiskPressure",
		detection.Critical))
	r.m.adoptFingerprints(at(7 * time.Minute))

	assert.NotEqual(t, fingerprint(p), p.Digest, "the new reason is news")
}

// A cause that blames a change from before the save is news only when a
// failure that joined since then led to it.
func TestFoundSinceNeedsANewFailureForAnOldChange(t *testing.T) {
	node := inventory.CoreID(kube.KindNode, "", "n1")
	p := &Incident{Root: inventory.CoreID(kube.KindDeployment, "shop",
		"api"), Cause: &rootcause.CauseRecord{Root: node, Score: 0.9,
		Rule:   "node-not-ready",
		Change: &inventory.Change{Entity: node, At: at(0)}}}
	view := toldView{savedAt: at(time.Minute)}

	assert.False(t, foundSince(p, view, false), "found again")
	assert.True(t, foundSince(p, view, true), "a failure joined")

	p.Cause.Change.At = at(2 * time.Minute)
	assert.True(t, foundSince(p, view, false), "changed since the save")
}
