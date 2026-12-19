package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var (
	hostedNode = inventory.CoreID(kube.KindNode, "", "n1")
	hostedRS   = inventory.CoreID(kube.KindReplicaSet, "shop",
		"api-service-7d9f")
)

// saveNodeRemoval plays the run before a restart: a pod of api-service
// runs on n1, is deleted, and then n1 is deleted. The history writer
// persists the node's deletion.
func saveNodeRemoval(t *testing.T, store IncidentStore, at time.Time) {
	t.Helper()
	model := inventory.NewModel(inventory.Options{})
	pod := inventory.CoreID(kube.KindPod, "shop", "api-service-7d9f-a")
	apply := func(o inventory.Observation) {
		o.Source = "test"
		_, err := model.Apply(o)
		require.NoError(t, err)
	}
	at0 := at.Add(-time.Hour)
	apply(inventory.Observation{Kind: inventory.Observed, At: at0,
		Entity: hostedNode})
	apply(inventory.Observation{Kind: inventory.Observed, At: at0,
		Entity: pod})
	apply(inventory.Observation{Kind: inventory.Related, At: at0,
		Entity: pod, Relation: inventory.RunsOn,
		Targets: []inventory.EntityID{hostedNode}})
	apply(inventory.Observation{Kind: inventory.Related, At: at0,
		Entity: pod, Relation: inventory.OwnedBy,
		Targets: []inventory.EntityID{hostedRS}})
	apply(inventory.Observation{Kind: inventory.Gone, At: at, Entity: pod})
	apply(inventory.Observation{Kind: inventory.Gone, At: at,
		Entity: hostedNode, Attributes: map[string]inventory.Value{
			kube.AttrNodeArch: inventory.Text("amd64")}})
	w := newHistoryWriter(store.(HistoryStore), model, wallTimer,
		&workerStats{})
	h := newHistoryRecorder(Dependencies{Model: model}, &workerStats{})
	h.writer = w
	h.observed(inventory.Observation{Kind: inventory.Gone, At: at,
		Entity: hostedNode})
	w.flush()
}

// A node removed before a restart still names the workloads whose pods
// ran on it, though the pods themselves are not kept, together with the
// CPU it handed over.
func TestRestartKeepsWhichWorkloadsARemovedNodeServed(t *testing.T) {
	store := NewIncidentStore(openTempStore(t))
	at := restartBase.Add(-time.Hour)
	saveNodeRemoval(t, store, at)

	model := restoredModel(store)

	assert.False(t, model.Exists(hostedNode))
	hosted, ok := model.GoneAttribute(hostedNode, kube.AttrNodeHosted)
	require.True(t, ok)
	assert.Equal(t, hostedRS.String(), hosted.AsText())
	arch, ok := model.GoneAttribute(hostedNode, kube.AttrNodeArch)
	require.True(t, ok)
	assert.Equal(t, "amd64", arch.AsText())
}

// A removed node no pod ran on hands over no workloads.
func TestRemovedNodeWithoutPodsHandsOverNoWorkloads(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	assert.Empty(t, hostedOwners(model, hostedNode))
}
