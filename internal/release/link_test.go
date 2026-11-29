package release

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// otherRoot is a controller of another namespace that fails on the same
// node at the same time as the released workload.
var otherRoot = inventory.CoreID(kube.KindDeployment, "secrets", "ctrl")

// releasedWithPeer is a release of api whose one pod is not ready, and a
// told incident rooted at root that holds the pod among its members.
func releasedWithPeer(root inventory.EntityID) *world {
	w := newWorld(kube.KindDeployment, "api")
	w.status(1, 0, 1, "")
	w.change(t0, "", image("api:1", "api:2"))
	pod := inventory.CoreID(kube.KindPod, "shop", "api-1")
	w.m.Apply(inventory.Observation{Kind: inventory.Related,
		Source: "test", At: t0, Entity: pod,
		Relation: inventory.OwnedBy, Targets: []inventory.EntityID{w.id}})
	w.incidents = []incident.Incident{{ID: "inc-1", Root: root,
		Tier: incident.Page, Opened: t0.Add(time.Minute),
		Members: map[detection.Key]detection.Finding{
			{Entity: pod, Reason: reasons.NotReady}: {}}}}
	return w
}

// An incident rooted in another namespace never speaks against the
// release, even with the workload's pod among its members: they failed
// at the same time, which is no causal link.
func TestIncidentOfAnotherNamespaceDoesNotFailARelease(t *testing.T) {
	w := releasedWithPeer(otherRoot)
	var b Book
	w.look(&b, t0.Add(2*time.Minute))
	require.Len(t, b.Records, 1)
	assert.False(t, b.Records[0].Verdict.Bad(), b.Records[0].Verdict)
	assert.Empty(t, b.Records[0].Incident)
}

// A shared, cluster-wide root that holds the pod links the release; once
// its cause is revised to an object of another namespace, the link and
// the verdict it set are dropped.
func TestRevisedIncidentIsUnlinkedFromTheRelease(t *testing.T) {
	wait := inventory.CoreID("scheduling", "", "no node")
	w := releasedWithPeer(wait)
	var b Book
	w.look(&b, t0.Add(2*time.Minute))
	require.Equal(t, "inc-1", b.Records[0].Incident)
	require.Equal(t, Down, b.Records[0].Verdict)

	w.incidents[0].Root = otherRoot
	w.look(&b, t0.Add(3*time.Minute))

	assert.Empty(t, b.Records[0].Incident)
	assert.False(t, b.Records[0].Verdict.Bad(), b.Records[0].Verdict)
}
