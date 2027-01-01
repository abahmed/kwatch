package pipeline

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// servedNames are the names of served revisions, oldest first.
func servedNames(served []inventory.ServedRevision) []string {
	var out []string
	for _, s := range served {
		out = append(out, s.Name)
	}
	return out
}

// A cluster with thousands of workloads keeps the served memory of the
// one with a failing rollout: its record stopped being refreshed when
// the rollout failed, so it is the oldest, yet it is restored, and the
// next sighting adds to the stored list rather than overwriting it.
func TestHealthyRestoreKeepsAStaleWorkloadsServedMemory(t *testing.T) {
	store := NewIncidentStore(openTempStore(t))
	hs := store.(healthyStore)
	records := map[string]healthyRecord{}
	for i := range 3000 {
		id := kube.EntityFor("apps/v1", "Deployment", "ns",
			fmt.Sprintf("app-%d", i))
		records[id.String()] = healthyRecord{Served: []inventory.ServedRevision{
			{Name: fmt.Sprintf("app-%d-rs", i),
				At: restartBase.Add(-time.Duration(i%50) * time.Minute)}}}
	}
	records[restartDeploy.String()] = healthyRecord{
		Served: []inventory.ServedRevision{
			{Name: "service-b-old", At: restartBase.Add(-30 * time.Hour)},
			{Name: "service-b-a", At: restartBase.Add(-2 * time.Hour)}}}
	require.NoError(t, hs.SaveHealthy(records))

	assert.Equal(t, []string{"service-b-old", "service-b-a"},
		restoredServed(t, store))

	// A run that sees only the current revision serve.
	_, w := servedRun(t, store)
	w.flush()
	all, err := hs.LoadHealthy(0)
	require.NoError(t, err)
	assert.Equal(t, []string{"service-b-old", "service-b-a"},
		servedNames(all[restartDeploy.String()].Served),
		"the sighting adds to the stored list")
}

// Past the bound, the workloads of open incidents are restored first,
// then the newest.
func TestBoundHealthyKeepsOpenIncidentsFirst(t *testing.T) {
	records := map[string]healthyRecord{}
	for i := range 5 {
		records[fmt.Sprintf("w%d", i)] = healthyRecord{
			Mark: inventory.HealthMark{
				At: restartBase.Add(-time.Duration(i) * time.Hour)}}
	}
	kept := boundHealthy(records, 2, func(key string) bool {
		return key == "w4"
	})
	assert.Len(t, kept, 2)
	assert.Contains(t, kept, "w4", "the open incident's workload")
	assert.Contains(t, kept, "w0", "then the newest")
}

// A list the model trimmed on purpose, or one that follows a deletion,
// is written over the stored one rather than merged into it.
func TestServedReplaceAndForgetAreNotMerged(t *testing.T) {
	store := NewIncidentStore(openTempStore(t))
	hs := store.(healthyStore)
	key := restartDeploy.String()
	old := []inventory.ServedRevision{
		{Name: "service-b-old", At: restartBase.Add(-30 * time.Hour)},
		{Name: "service-b-a", At: restartBase.Add(-2 * time.Hour)}}
	newer := []inventory.ServedRevision{
		{Name: "service-b-new", At: restartBase.Add(-time.Hour)}}
	for _, tc := range []struct {
		name  string
		queue []healthyRecord
	}{
		{"replace", []healthyRecord{{Served: newer, replace: true}}},
		{"forget then serve", []healthyRecord{{forget: true},
			{Served: newer}}},
		{"replace then serve", []healthyRecord{
			{Served: newer[:0], replace: true}, {Served: newer}}},
	} {
		require.NoError(t, hs.SaveHealthy(map[string]healthyRecord{
			key: {Served: old}}))
		var queued healthyRecord
		for _, r := range tc.queue {
			queued = mergeHealthy(queued, r)
		}
		require.NoError(t, hs.SaveHealthy(map[string]healthyRecord{
			key: queued}))
		all, err := hs.LoadHealthy(0)
		require.NoError(t, err)
		assert.Equal(t, []string{"service-b-new"},
			servedNames(all[key].Served), tc.name)
	}
}

// The merge keeps each revision at its latest sighting and the most
// recent inventory.MaxServedRevisions of them.
func TestMergeServedKeepsTheMostRecent(t *testing.T) {
	at := func(h int) time.Time {
		return restartBase.Add(time.Duration(h) * time.Hour)
	}
	var stored []inventory.ServedRevision
	for i := range inventory.MaxServedRevisions {
		stored = append(stored, inventory.ServedRevision{
			Name: fmt.Sprintf("r%d", i), At: at(i)})
	}
	got := mergeServed(stored, []inventory.ServedRevision{
		{Name: "r0", At: at(10)}, {Name: "r9", At: at(9)}})
	assert.Equal(t, []string{"r2", "r3", "r4", "r9", "r0"},
		servedNames(got))
}
