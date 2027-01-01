//go:build e2e

package harness

import (
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
)

func TestMetricValueSumsMatchingSamples(t *testing.T) {
	body := []byte(`# HELP kwatch_replica_repairs_total Repairs.
# TYPE kwatch_replica_repairs_total counter
kwatch_replica_repairs_total{action="disk_replaced"} 2
kwatch_replica_repairs_total{action="pod_force_deleted"} 1
kwatch_standbys_synced 1
kwatch_standbys_synced_total 7
`)
	value, ok := MetricValue(body, "kwatch_replica_repairs_total",
		`action="disk_replaced"`)
	require.True(t, ok)
	require.Equal(t, 2.0, value)
	value, ok = MetricValue(body, "kwatch_replica_repairs_total")
	require.True(t, ok)
	require.Equal(t, 3.0, value)
	value, ok = MetricValue(body, "kwatch_standbys_synced")
	require.True(t, ok)
	require.Equal(t, 1.0, value)
	_, ok = MetricValue(body, "kwatch_replica_repairs_total",
		`action="other"`)
	require.False(t, ok)
	_, ok = MetricValue(body, "kwatch_replicas_expected")
	require.False(t, ok)
}

func TestDegradedReasonsReadsTheDegradedMap(t *testing.T) {
	reasons, err := DegradedReasons([]byte(
		`{"status":"degraded","degraded":{"standby":"standby_missing",` +
			`"replica":"role_label_forbidden"}}`))
	require.NoError(t, err)
	require.Equal(t,
		[]string{"role_label_forbidden", "standby_missing"}, reasons)
	reasons, err = DegradedReasons([]byte(`{"status":"ok"}`))
	require.NoError(t, err)
	require.Empty(t, reasons)
	_, err = DegradedReasons([]byte("not json"))
	require.Error(t, err)
}

func TestRoleLabelProblemFollowsTheHolder(t *testing.T) {
	pod := func(name, role string) corev1.Pod {
		p := corev1.Pod{}
		p.Name = name
		p.Status.Phase = corev1.PodRunning
		if role != "" {
			p.Labels = map[string]string{"kwatch.dev/role": role}
		}
		return p
	}
	pending := pod("kwatch-2", "")
	pending.Status.Phase = corev1.PodPending
	tests := []struct {
		name   string
		pods   []corev1.Pod
		holder string
		ok     bool
	}{
		{"leader and standby",
			[]corev1.Pod{pod("kwatch-0", "standby"),
				pod("kwatch-1", "leader"), pending}, "kwatch-1", true},
		{"stale leader label",
			[]corev1.Pod{pod("kwatch-0", "leader"),
				pod("kwatch-1", "leader")}, "kwatch-1", false},
		{"standby without label",
			[]corev1.Pod{pod("kwatch-0", "leader"),
				pod("kwatch-1", "")}, "kwatch-0", false},
		{"holder not a replica",
			[]corev1.Pod{pod("kwatch-0", "standby")}, "kwatch-abc", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			problem := RoleLabelProblem(tc.pods, tc.holder,
				"kwatch.dev/role")
			require.Equal(t, tc.ok, problem == "", problem)
		})
	}
}
