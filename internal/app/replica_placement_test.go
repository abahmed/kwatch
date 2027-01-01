package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	k8stesting "k8s.io/client-go/testing"

	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/status"
	"github.com/abahmed/kwatch/internal/storage"
)

func TestAssessPlacementWarnsOnlyWhenOneZoneHoldsThemAll(t *testing.T) {
	cases := map[string]struct {
		desired int
		pods    []string
		cluster []string
		warning string
	}{
		"one replica": {1, []string{"a"}, []string{"a"}, ""},
		"spread":      {2, []string{"a", "b"}, []string{"a", "b"}, ""},
		"one-zone cluster": {2, []string{"a", "a"}, []string{"a"},
			"All 2 replicas run in zone a, the cluster's only zone; " +
				"a zone outage stops kwatch."},
		"together in a three-zone cluster": {3, []string{"b", "b", "b"},
			[]string{"a", "b", "c"},
			"All 3 replicas run in zone b of the cluster's 3 zones; " +
				"a zone outage stops kwatch."},
		"a zone unknown":    {2, []string{"a", ""}, []string{"a"}, ""},
		"no zone labels":    {2, []string{"", ""}, nil, ""},
		"one placed of two": {2, []string{"a"}, []string{"a"}, ""},
		"two placed of three": {3, []string{"a", "a"}, []string{"a", "b"},
			"All 2 scheduled replicas run in zone a of the cluster's " +
				"2 zones; a zone outage stops kwatch."},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := assessPlacement(c.desired, c.pods, c.cluster)
			assert.Equal(t, c.warning, got.warning)
			assert.Equal(t, c.desired, got.desired)
		})
	}
	got := assessPlacement(3, []string{"b", "a", "b"}, []string{"c", "a",
		"b", "a", ""})
	assert.Equal(t, []string{"a", "b"}, got.zones)
	assert.Equal(t, 3, got.clusterZones)
}

func TestZoneTrackerReadsEachNodeOnceAndTheClusterRarely(t *testing.T) {
	pods := []corev1.Pod{setPod(0), setPod(1),
		setPod(2, unschedulable(dutyNow))}
	client := dutyClient(nil, dutyNode("node-0", "a", true, dutyNow),
		dutyNode("node-1", "a", true, dutyNow),
		dutyNode("node-9", "b", true, dutyNow))
	z := newZoneTracker(client.CoreV1().Nodes())
	ctx := context.Background()

	got := z.assess(ctx, dutyNow, 3, pods)
	assert.Equal(t, []string{"a"}, got.zones)
	assert.Equal(t, 2, got.clusterZones)
	assert.Contains(t, got.warning,
		"All 2 scheduled replicas run in zone a")
	lists := actions(client, "list", "nodes")
	require.Len(t, lists, 1)
	opts := lists[0].(k8stesting.ListActionImpl).ListOptions
	assert.Equal(t, "0", opts.ResourceVersion, "served from the cache")

	z.assess(ctx, dutyNow.Add(time.Minute), 3, pods)
	assert.Len(t, actions(client, "get", "nodes"), 2, "kept per node")
	assert.Len(t, actions(client, "list", "nodes"), 1)

	z.assess(ctx, dutyNow.Add(clusterZonesEvery), 3, pods[1:])
	assert.Len(t, actions(client, "list", "nodes"), 2)
	assert.Equal(t, map[string]string{"node-1": "a"}, z.byNode,
		"a node no replica runs on is forgotten")
}

func TestZoneTrackerSaysNothingOfANodeItCannotRead(t *testing.T) {
	pods := []corev1.Pod{setPod(0), setPod(1)}
	client := dutyClient(nil, dutyNode("node-0", "a", true, dutyNow))
	z := newZoneTracker(client.CoreV1().Nodes())
	got := z.assess(context.Background(), dutyNow, 2, pods)
	assert.Empty(t, got.warning, "node-1 is unknown")
	assert.NotContains(t, z.byNode, "node-1", "read again next pass")
}

func TestStatusShowsTheReplicasOnlyWhileLeading(t *testing.T) {
	var none *replicas
	report := none.withReplicas(func() status.Report {
		return status.Report{Cluster: "c"}
	})()
	assert.Nil(t, report.Replicas)

	r := &replicas{watch: &leaseWatch{identity: "kwatch-0"}}
	assert.Nil(t, r.statusReplicas(), "not leading")
	r.duties.where.Store(&placement{desired: 2, zones: []string{"a"},
		clusterZones: 1, warning: "w"})
	assert.Nil(t, r.statusReplicas(), "no stream served")

	state, err := storage.Open(t.TempDir()+"/state.db",
		storage.Options{Now: func() time.Time { return dutyNow },
			DeferRepair: true})
	require.NoError(t, err)
	defer closeStore(state)
	_, err = state.ClaimAbove(0)
	require.NoError(t, err)
	source, err := state.NewSource(storage.StreamOptions{})
	require.NoError(t, err)
	defer source.Close()
	r.source.Store(source)

	report = r.withReplicas(func() status.Report { return status.Report{} })()
	assert.Equal(t, &status.Replicas{Leader: "kwatch-0", Expected: 1,
		Zones: []string{"a"}, ClusterZones: 1, Warning: "w"},
		report.Replicas)
}

func TestDashboardStandbysSayWhereTheReplicasRun(t *testing.T) {
	r := &replicas{}
	out := dashboard.Standbys{Configured: 1}
	r.placeStandbys(&out)
	assert.Empty(t, out.Zones, "nothing until the leader looked")
	r.duties.where.Store(&placement{zones: []string{"a"}, warning: "w"})
	r.placeStandbys(&out)
	assert.Equal(t, []string{"a"}, out.Zones)
	assert.Equal(t, "w", out.Warning)
}
