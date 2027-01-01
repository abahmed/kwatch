package pipeline

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/storage"
)

// capNoise is how many autoscaler edits of other workloads follow the
// blamed rollout: more than the changes cap of a small policy holds.
const capNoise = 4000

// restartAfterCap saves an open incident blaming a rollout 20 hours
// ago and capNoise later edits of other namespaces, optionally runs a
// compactor pass whose changes cap evicts the oldest records, and
// restarts on the same store.
func restartAfterCap(t *testing.T, compact bool) *harness {
	t.Helper()
	raw := openTempStore(t)
	store := NewIncidentStore(raw)
	blamed := rollout(restartBase.Add(-20*time.Hour), "app:2.2", "app:2.3")
	records := []changeRecord{{Change: blamed}}
	step := 19 * time.Hour / (capNoise + 1)
	for i := range capNoise {
		id := kube.EntityFor("apps/v1", "Deployment",
			fmt.Sprintf("team%02d", i%40), fmt.Sprintf("api-%02d", i%40))
		records = append(records, changeRecord{Change: inventory.Change{
			Entity: id, At: restartBase.Add(-19 * time.Hour).Add(
				time.Duration(i) * step),
			Actor: "horizontal-pod-autoscaler", Revision: "3",
			Fields: []inventory.FieldChange{
				{Path: "spec.replicas", Before: "4", After: "5"}}}})
	}
	require.NoError(t, store.(changeStore).AppendChanges(records))
	require.NoError(t, store.SaveIncidents(
		[]incident.Record{openIncidentOn(blamed)}))
	if compact {
		policy := storage.DefaultPolicy()
		policy.ChangesCap = 256 << 10
		_, err := storage.NewCompactor(raw, policy).Pass(
			context.Background())
		require.NoError(t, err)
	}
	h := newHarnessWith(t, restartBase, func(d *Dependencies) {
		d.Store = store
	})
	require.NoError(t, h.engine.restore())
	h.engine.startHistory()
	t.Cleanup(func() { h.engine.storage.history.askStop() })
	return h
}

// The changes cap evicts oldest first. The rollout an open incident
// blames is older than the rest, yet a restart puts it back.
func TestChangesCapKeepsOpenIncidentCause(t *testing.T) {
	for _, compact := range []bool{false, true} {
		h := restartAfterCap(t, compact)
		kept := h.engine.deps.Model.Changes(restartDeploy, time.Time{})
		assert.Len(t, kept, 1, "compacted=%v", compact)
	}
}

// The rollback that ends the incident is credited as a rollback, with
// or without the blamed rollout still on disk.
func TestChangesCapKeepsRollbackCredit(t *testing.T) {
	for _, compact := range []bool{false, true} {
		h := restartAfterCap(t, compact)
		h.add(kube.NodeSchema{}, node("n1", time.Time{}))
		d, rs := deployment("service-b")
		d.Status.ReadyReplicas, d.Status.AvailableReplicas = 2, 2
		h.add(kube.DeploymentSchema(), d)
		h.add(kube.ReplicaSetSchema(), rs)
		h.add(kube.PodSchema{}, pod("service-b-1", rs.Name, "n1", true, h.now))
		back := rollout(h.now.Add(30*time.Second), "app:2.3", "app:2.2")
		_, err := h.engine.deps.Model.Apply(inventory.Observation{
			Kind: inventory.Changed, Source: "test", At: back.At,
			Entity: restartDeploy, Change: back})
		require.NoError(t, err)
		var resolved *incident.Decision
		done := func() bool {
			for i := range h.decisions {
				if h.decisions[i].Action == incident.Resolve {
					resolved = &h.decisions[i]
					return true
				}
			}
			return false
		}
		require.True(t, h.runUntil(done, h.now.Add(2*time.Hour),
			10*time.Second))
		assert.Equal(t, incident.FixRollback, resolved.Incident.Fix,
			"compacted=%v", compact)
	}
}

// A restart restores the whole last day, more records than the change
// ring holds: an edit hours old is still in its object's history.
func TestRestartRestoresMoreThanTheChangeRing(t *testing.T) {
	n := inventory.DefaultMaxRecentChanges + 500
	var changes []inventory.Change
	start := restartBase.Add(-20 * time.Hour)
	for i := range n {
		at := start.Add(time.Duration(i) * time.Second)
		changes = append(changes,
			templateChange(fmt.Sprintf("api-%d", i), at))
	}
	h := restartWith(t, nil, changes...)
	first := changes[0].Entity
	assert.Len(t, h.engine.deps.Model.Changes(first, time.Time{}), 1,
		"the oldest edit of the day is restored")
}
