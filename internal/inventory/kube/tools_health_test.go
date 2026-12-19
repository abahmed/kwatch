package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/abahmed/kwatch/internal/inventory"
)

// healthObject is an object of a tool with the given status.
func healthObject(
	apiVersion, kind string, status map[string]any,
) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": "db", "namespace": "shop"},
		"status":   status,
	}}
}

// readyOf describes the object and returns what it says of Ready.
func readyOf(
	t *testing.T, obj *unstructured.Unstructured,
) (status, reason, message string) {
	t.Helper()
	gvk := obj.GroupVersionKind()
	d, ok := NewUnstructuredSchema(gvk.Group, gvk.Kind).Describe(obj)
	require.True(t, ok)
	key := ConditionKey("Ready")
	return d.Attributes[key].AsText(),
		d.Attributes[key+AttrConditionReason].AsText(),
		d.Attributes[key+AttrConditionMessage].AsText()
}

func TestHealthFieldsReadAsAFailingReadyCondition(t *testing.T) {
	tests := []struct {
		name       string
		apiVersion string
		kind       string
		status     map[string]any
		reason     string
		message    string
	}{
		{"cnpg unrecoverable", "postgresql.cnpg.io/v1", "Cluster",
			map[string]any{
				"phase": "Cluster is unrecoverable and needs manual " +
					"intervention",
				"phaseReason": "no primary left"},
			"Cluster is unrecoverable and needs manual intervention",
			"no primary left"},
		{"zalando sync failed", "acid.zalan.do/v1", "postgresql",
			map[string]any{"PostgresClusterStatus": "SyncFailed"},
			"SyncFailed", "status.PostgresClusterStatus is SyncFailed"},
		{"eck elasticsearch red", "elasticsearch.k8s.elastic.co/v1",
			"Elasticsearch", map[string]any{"health": "red"},
			"red", "status.health is red"},
		{"eck elasticsearch invalid", "elasticsearch.k8s.elastic.co/v1",
			"Elasticsearch",
			map[string]any{"health": "green", "phase": "Invalid"},
			"Invalid", "status.phase is Invalid"},
		{"eck kibana red", "kibana.k8s.elastic.co/v1", "Kibana",
			map[string]any{"health": "red"}, "red",
			"status.health is red"},
		{"percona xtradb error with messages", "pxc.percona.com/v1",
			"PerconaXtraDBCluster", map[string]any{"state": "error",
				"message": []any{"pxc: pod-0 crashed", "", "proxy: down"}},
			"error", "pxc: pod-0 crashed; proxy: down"},
		{"percona mongo error", "psmdb.percona.com/v1",
			"PerconaServerMongoDB", map[string]any{"state": "error",
				"message": "replset rs0 has no primary"},
			"error", "replset rs0 has no primary"},
		{"mongodb community failed", "mongodbcommunity.mongodb.com/v1",
			"MongoDBCommunity", map[string]any{"phase": "Failed",
				"message": "bad auth config"},
			"Failed", "bad auth config"},
		{"argo rollout degraded", "argoproj.io/v1alpha1", "Rollout",
			map[string]any{"phase": "Degraded",
				"message": "ReplicaSet has timed out progressing"},
			"Degraded", "ReplicaSet has timed out progressing"},
		{"flagger canary failed", "flagger.app/v1beta1", "Canary",
			map[string]any{"phase": "Failed"}, "Failed",
			"status.phase is Failed"},
		{"contour invalid proxy", "projectcontour.io/v1", "HTTPProxy",
			map[string]any{"currentStatus": "invalid",
				"description": "service api-service not found"},
			"invalid", "service api-service not found"},
		{"longhorn faulted volume", "longhorn.io/v1beta2", "Volume",
			map[string]any{"robustness": "faulted"}, "faulted",
			"status.robustness is faulted"},
		{"rook ceph health error", "ceph.rook.io/v1", "CephCluster",
			map[string]any{"ceph": map[string]any{"health": "HEALTH_ERR"},
				"message": "cluster failed"},
			"HEALTH_ERR", "cluster failed"},
		{"rook cluster state error", "ceph.rook.io/v1", "CephCluster",
			map[string]any{"state": "Error", "message": "mons lost"},
			"Error", "mons lost"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, reason, message := readyOf(t,
				healthObject(tt.apiVersion, tt.kind, tt.status))

			assert.Equal(t, "False", status)
			assert.Equal(t, tt.reason, reason)
			assert.Equal(t, tt.message, message)
		})
	}
}

func TestHealthFieldsLeaveOtherValuesAlone(t *testing.T) {
	tests := []struct {
		name       string
		apiVersion string
		kind       string
		status     map[string]any
	}{
		{"cnpg healthy", "postgresql.cnpg.io/v1", "Cluster",
			map[string]any{"phase": "Cluster in healthy state"}},
		{"cnpg waiting for the user", "postgresql.cnpg.io/v1", "Cluster",
			map[string]any{"phase": "Waiting for user action"}},
		{"cnpg of another kind", "postgresql.cnpg.io/v1", "Pooler",
			map[string]any{"phase": "Invalid cluster definition"}},
		{"zalando running", "acid.zalan.do/v1", "postgresql",
			map[string]any{"PostgresClusterStatus": "Running"}},
		{"zalando of another kind", "acid.zalan.do/v1", "operatorconfiguration",
			map[string]any{"PostgresClusterStatus": "SyncFailed"}},
		{"elasticsearch yellow is degraded, not failing",
			"elasticsearch.k8s.elastic.co/v1", "Elasticsearch",
			map[string]any{"health": "yellow", "phase": "Ready"}},
		{"elasticsearch unknown value",
			"elasticsearch.k8s.elastic.co/v1", "Elasticsearch",
			map[string]any{"health": "purple"}},
		{"kibana of the elasticsearch group",
			"elasticsearch.k8s.elastic.co/v1", "Kibana",
			map[string]any{"health": "red"}},
		{"percona ready", "pxc.percona.com/v1", "PerconaXtraDBCluster",
			map[string]any{"state": "ready"}},
		{"percona initializing", "psmdb.percona.com/v1",
			"PerconaServerMongoDB", map[string]any{"state": "initializing"}},
		{"mongodb community pending", "mongodbcommunity.mongodb.com/v1",
			"MongoDBCommunity", map[string]any{"phase": "Pending"}},
		{"rollout progressing", "argoproj.io/v1alpha1", "Rollout",
			map[string]any{"phase": "Progressing"}},
		{"argo cd application of the same group", "argoproj.io/v1alpha1",
			"Application", map[string]any{"phase": "Degraded"}},
		{"flagger progressing", "flagger.app/v1beta1", "Canary",
			map[string]any{"phase": "Progressing"}},
		{"contour orphaned", "projectcontour.io/v1", "HTTPProxy",
			map[string]any{"currentStatus": "orphaned"}},
		{"longhorn degraded still serves", "longhorn.io/v1beta2",
			"Volume", map[string]any{"robustness": "degraded"}},
		{"ceph warning", "ceph.rook.io/v1", "CephCluster",
			map[string]any{"ceph": map[string]any{
				"health": "HEALTH_WARN"}}},
		{"no status at all", "flagger.app/v1beta1", "Canary", nil},
		{"the value of another group", "example.com/v1", "Canary",
			map[string]any{"phase": "Failed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, reason, message := readyOf(t,
				healthObject(tt.apiVersion, tt.kind, tt.status))

			assert.Empty(t, status)
			assert.Empty(t, reason)
			assert.Empty(t, message)
		})
	}
}

// An object that reports its own Ready condition is read by it: the
// status string never contradicts it.
func TestHealthFieldYieldsToARealReadyCondition(t *testing.T) {
	obj := healthObject("flagger.app/v1beta1", "Canary", map[string]any{
		"phase": "Failed",
		"conditions": []any{map[string]any{
			"type": "Ready", "status": "True", "reason": "Fine"}},
	})

	status, reason, _ := readyOf(t, obj)

	assert.Equal(t, "True", status)
	assert.Equal(t, "Fine", reason)
}

// The watch cache keeps the whole status, so the field is still there
// when the object is described from the cache.
func TestHealthFieldSurvivesTheStatusTransform(t *testing.T) {
	obj := healthObject("argoproj.io/v1alpha1", "Rollout", map[string]any{
		"phase": "Degraded", "message": "pods unavailable"})
	obj.Object["spec"] = map[string]any{"replicas": int64(3)}

	out, err := statusTransform(obj)
	require.NoError(t, err)
	status, reason, message := readyOf(t, out.(*unstructured.Unstructured))

	assert.Equal(t, "False", status)
	assert.Equal(t, "Degraded", reason)
	assert.Equal(t, "pods unavailable", message)
}

// A failing value reads like the Ready condition a controller would
// set, so every reader of conditions treats the two alike.
func TestHealthFieldReadsLikeARealCondition(t *testing.T) {
	health := healthObject("argoproj.io/v1alpha1", "Rollout",
		map[string]any{"phase": "Degraded", "message": "pods down"})
	real := healthObject("example.com/v1", "Widget", map[string]any{
		"conditions": []any{map[string]any{
			"type": "Ready", "status": "False", "reason": "Degraded",
			"message": "pods down"}}})

	hs, hr, hm := readyOf(t, health)
	rs, rr, rm := readyOf(t, real)

	assert.Equal(t, []string{rs, rr, rm}, []string{hs, hr, hm})
	assert.True(t, ConditionFailing("Ready", hs))
}

// Argo Rollouts shares Argo CD's group: it is listed only when the
// cluster serves rollouts, Argo CD whenever it serves the group.
func TestToolStatesTellToolsOfOneGroupApart(t *testing.T) {
	appsOnly := []schema.GroupVersionResource{
		{Group: "argoproj.io", Resource: "applications"}}
	both := append([]schema.GroupVersionResource{
		{Group: "argoproj.io", Resource: "rollouts"}}, appsOnly...)

	assert.Equal(t, []ToolState{{Name: "Argo CD", State: ToolRead}},
		toolStates(appsOnly, nil))
	assert.Equal(t, []ToolState{
		{Name: "Argo CD", State: ToolRead},
		{Name: "Argo Rollouts", State: ToolNotReadable},
	}, toolStates(appsOnly, both[:1]))
	assert.Equal(t, []ToolState{
		{Name: "Argo CD", State: ToolRead},
		{Name: "Argo Rollouts", State: ToolRead},
	}, toolStates(both, nil))
}

// Lookups by group and kind find Argo CD's kinds and Argo Rollouts'
// next to each other.
func TestToolsOfOneGroupBothAnswerLookups(t *testing.T) {
	_, ok := deployHistoryOf("argoproj.io", inventory.Kind("application"))
	assert.True(t, ok)
	_, ok = deployHistoryOf("argoproj.io", inventory.Kind("rollout"))
	assert.False(t, ok)
}
