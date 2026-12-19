package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var restartBinding = inventory.CoreID(kube.KindRoleBinding, "shop",
	"api-config-reader")

// Deletions are kept across a restart for the kinds whose deletion can
// be a cause or a root, custom resources among them, but not for
// bookkeeping that comes and goes in bulk; and so are the edits of
// roles and bindings.
func TestPersistsDeletionsAndAccessEdits(t *testing.T) {
	deleted := func(kind inventory.Kind) inventory.Change {
		return inventory.Change{Deleted: true,
			Entity: inventory.CoreID(kind, "shop", "x")}
	}
	for _, kind := range []inventory.Kind{kube.KindRoleBinding,
		kube.KindSecret, kube.KindPVC, kube.KindDeployment,
		kube.KindValidatingHook, kube.KindCRD} {
		assert.True(t, persistsChange(deleted(kind)), kind)
	}
	custom := inventory.Change{Deleted: true, Entity: inventory.NewEntityID(
		"example.com", "widget", "shop", "x")}
	assert.True(t, persistsChange(custom))
	for _, kind := range []inventory.Kind{kube.KindPod,
		kube.KindReplicaSet, kube.KindControllerRevision, kube.KindLease,
		kube.KindVolumeAttachment, kube.KindEndpointSlice, kube.KindImage,
		"event"} {
		assert.False(t, persistsChange(deleted(kind)), kind)
	}
	edit := inventory.Change{
		Entity: inventory.CoreID(kube.KindClusterRole, "", "view"),
		Fields: []inventory.FieldChange{{Path: "rules"}}}
	assert.True(t, persistsChange(edit))
}

// saveDeletion plays the run before a restart: the binding is deleted
// with what it bound, and the history writer persists the deletion.
func saveDeletion(t *testing.T, store IncidentStore, at time.Time) {
	t.Helper()
	model := inventory.NewModel(inventory.Options{})
	_, err := model.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: at.Add(-time.Hour), Entity: restartBinding})
	require.NoError(t, err)
	_, err = model.Apply(inventory.Observation{Kind: inventory.Gone,
		Source: "test", At: at, Entity: restartBinding,
		Attributes: map[string]inventory.Value{
			kube.AttrRBACAccounts: inventory.Text("shop/api")}})
	require.NoError(t, err)
	w := newHistoryWriter(store.(HistoryStore), model, wallTimer,
		&workerStats{})
	h := newHistoryRecorder(Dependencies{Model: model}, &workerStats{})
	h.writer = w
	h.observed(inventory.Observation{Kind: inventory.Gone, At: at,
		Entity: restartBinding})
	w.flush()
}

// restoredModel is the model of a new run on store after its change
// history was restored.
func restoredModel(store IncidentStore) *inventory.Model {
	model := inventory.NewModel(inventory.Options{})
	h := newHistoryRecorder(Dependencies{Store: store, Model: model},
		&workerStats{})
	h.restoreChanges()
	return model
}

// A binding deleted before a restart is still known as deleted after
// it, with the accounts it bound, so a cause that names the deletion
// holds.
func TestRestartKeepsADeletedBindingsTombstone(t *testing.T) {
	store := NewIncidentStore(openTempStore(t))
	at := restartBase.Add(-time.Hour)
	saveDeletion(t, store, at)

	model := restoredModel(store)
	assert.False(t, model.Exists(restartBinding))
	changes := model.Changes(restartBinding, time.Time{})
	require.Len(t, changes, 1)
	assert.True(t, changes[0].Deleted)
	assert.Equal(t, at, changes[0].At)
	value, ok := model.GoneAttribute(restartBinding, kube.AttrRBACAccounts)
	require.True(t, ok)
	assert.Equal(t, "shop/api", value.AsText())
}

// A deletion saved without its attributes, as an older kwatch would
// save one, restores as a deletion with none.
func TestRestartKeepsADeletionSavedWithoutAttributes(t *testing.T) {
	store := NewIncidentStore(openTempStore(t))
	at := restartBase.Add(-time.Hour)
	require.NoError(t, store.(changeStore).AppendChanges([]changeRecord{{
		Change: inventory.Change{Entity: restartBinding, At: at,
			Deleted: true}}}))

	model := restoredModel(store)
	changes := model.Changes(restartBinding, time.Time{})
	require.Len(t, changes, 1)
	assert.True(t, changes[0].Deleted)
	_, ok := model.GoneAttribute(restartBinding, kube.AttrRBACAccounts)
	assert.False(t, ok)
}

// A custom resource's spec edit is kept across a restart: an operator's
// object that fails after the edit is its own cause. Its creations and
// status writes churn, so they are not kept, and neither is an edit of
// a built-in bookkeeping kind.
func TestPersistsCustomResourceEdits(t *testing.T) {
	id := inventory.NewEntityID("example.com", "widget", "shop", "x")
	specEdit := inventory.Change{Entity: id,
		Fields: []inventory.FieldChange{{Path: "spec"}}}
	assert.True(t, persistsChange(specEdit), "a spec edit is kept")
	created := inventory.Change{Entity: id, Created: true}
	assert.False(t, persistsChange(created), "a creation is not kept")
	status := inventory.Change{Entity: id}
	assert.False(t, persistsChange(status), "a status write is not kept")
	builtIn := inventory.Change{
		Entity: inventory.CoreID(kube.KindPod, "shop", "x"),
		Fields: []inventory.FieldChange{{Path: "spec"}}}
	assert.False(t, persistsChange(builtIn), "pod churn is not kept")
}
