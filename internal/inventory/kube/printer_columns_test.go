package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// crdWith is a CRD of widgets.example.com declaring the columns.
func crdWith(columns ...any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apiextensions.k8s.io/v1",
		"kind":       "CustomResourceDefinition",
		"metadata":   map[string]any{"name": "widgets.example.com"},
		"spec": map[string]any{
			"group": "example.com",
			"names": map[string]any{"kind": "Widget"},
			"versions": []any{map[string]any{
				"name": "v1", "additionalPrinterColumns": columns,
			}},
		},
	}}
}

func column(name, jsonPath string) any {
	return map[string]any{
		"name": name, "type": "string", "jsonPath": jsonPath,
	}
}

func columnWidget(status map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "example.com/v1", "kind": "Widget",
		"metadata": map[string]any{"name": "w", "namespace": "shop"},
		"status":   status,
	}}
}

// describeWithColumns describes the object with the columns of crd.
func describeWithColumns(
	t *testing.T, crd, obj *unstructured.Unstructured,
) (status, reason, message string) {
	t.Helper()
	index := newColumnIndex()
	index.set(crd)
	s := NewUnstructuredSchema("example.com", "Widget")
	s.columns = index.lookup
	d, ok := s.Describe(obj)
	require.True(t, ok)
	key := ConditionKey("Ready")
	return d.Attributes[key].AsText(),
		d.Attributes[key+AttrConditionReason].AsText(),
		d.Attributes[key+AttrConditionMessage].AsText()
}

func TestPrinterColumnFailureReadsAsFailingReady(t *testing.T) {
	tests := []struct {
		name    string
		columns []any
		status  map[string]any
		want    string
		reason  string
		message string
	}{
		{"phase failed", []any{column("Phase", ".status.phase")},
			map[string]any{"phase": "Failed"}, "False", "Failed",
			"status Phase is Failed"},
		{"case-insensitive name and value",
			[]any{column("STATE", ".status.state")},
			map[string]any{"state": "error"}, "False", "error",
			"status STATE is error"},
		{"nested path", []any{column("Health", ".status.ceph.health")},
			map[string]any{"ceph": map[string]any{
				"health": "HEALTH_ERR"}},
			"False", "HEALTH_ERR", "status Health is HEALTH_ERR"},
		{"message column", []any{column("Status", ".status.state"),
			column("Message", ".status.msg")},
			map[string]any{"state": "Degraded", "msg": "disk full"},
			"False", "Degraded", "disk full"},
		{"reason column when no message", []any{
			column("Status", ".status.state"),
			column("Reason", ".status.why")},
			map[string]any{"state": "red", "why": "ShardsUnassigned"},
			"False", "red", "ShardsUnassigned"},
		{"empty message falls back", []any{
			column("Status", ".status.state"),
			column("Message", ".status.msg")},
			map[string]any{"state": "Unhealthy", "msg": ""},
			"False", "Unhealthy", "status Status is Unhealthy"},
		{"second column fails", []any{column("Phase", ".status.phase"),
			column("Health", ".status.health")},
			map[string]any{"phase": "Running", "health": "Invalid"},
			"False", "Invalid", "status Health is Invalid"},
		{"healthy value", []any{column("Phase", ".status.phase")},
			map[string]any{"phase": "Running"}, "", "", ""},
		{"pending is not a failure",
			[]any{column("Phase", ".status.phase")},
			map[string]any{"phase": "Pending"}, "", "", ""},
		{"warning is not a failure",
			[]any{column("Health", ".status.health")},
			map[string]any{"health": "yellow"}, "", "", ""},
		{"word inside a sentence is not a failure",
			[]any{column("Status", ".status.state")},
			map[string]any{"state": "Error budget fine"}, "", "", ""},
		{"column name not read", []any{column("Age", ".status.phase")},
			map[string]any{"phase": "Failed"}, "", "", ""},
		{"path outside status", []any{column("Phase", ".spec.phase")},
			map[string]any{"phase": "Failed"}, "", "", ""},
		{"filter path skipped", []any{column("Status",
			`.status.conditions[?(@.type=="Ready")].reason`)},
			map[string]any{"conditions": []any{}}, "", "", ""},
		{"path without the leading dot skipped",
			[]any{column("Status", "status.phase")},
			map[string]any{"status": map[string]any{"phase": "Failed"}},
			"", "", ""},
		{"wildcard path skipped",
			[]any{column("Status", ".status.*.phase")},
			map[string]any{"x": map[string]any{"phase": "Failed"}},
			"", "", ""},
		{"index path skipped",
			[]any{column("Status", ".status.items[0].phase")},
			map[string]any{"items": []any{
				map[string]any{"phase": "Failed"}}}, "", "", ""},
		{"no columns declared", nil,
			map[string]any{"phase": "Failed"}, "", "", ""},
		{"value missing", []any{column("Phase", ".status.phase")},
			map[string]any{}, "", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, reason, message := describeWithColumns(
				t, crdWith(tc.columns...), columnWidget(tc.status))
			assert.Equal(t, tc.want, status)
			assert.Equal(t, tc.reason, reason)
			assert.Equal(t, tc.message, message)
		})
	}
}

func TestPrinterColumnsNeverOverrideConditionsOrHealthEntries(t *testing.T) {
	cols := []any{column("Phase", ".status.phase")}
	t.Run("real Ready condition wins", func(t *testing.T) {
		status, reason, _ := describeWithColumns(t, crdWith(cols...),
			columnWidget(map[string]any{"phase": "Failed",
				"conditions": []any{
					conditionMap("Ready", "True", "Fine", "")}}))
		assert.Equal(t, "True", status)
		assert.Equal(t, "Fine", reason)
	})
	t.Run("kind with a Health entry skips columns", func(t *testing.T) {
		crd := crdWith(column("Status", ".status.other"))
		spec := crd.Object["spec"].(map[string]any)
		spec["group"] = "mongodbcommunity.mongodb.com"
		spec["names"] = map[string]any{"kind": "MongoDBCommunity"}
		index := newColumnIndex()
		index.set(crd)
		s := NewUnstructuredSchema("mongodbcommunity.mongodb.com",
			"MongoDBCommunity")
		s.columns = index.lookup
		obj := healthObject("mongodbcommunity.mongodb.com/v1",
			"MongoDBCommunity", map[string]any{
				"phase": "Running", "other": "Failed"})
		d, ok := s.Describe(obj)
		require.True(t, ok)
		assert.Empty(t, d.Attributes[ConditionKey("Ready")].AsText())
	})
	t.Run("ended run is not a live failure", func(t *testing.T) {
		status, _, _ := describeWithColumns(t, crdWith(cols...),
			columnWidget(map[string]any{"phase": "Failed",
				"finishedAt": "2024-01-01T12:00:00Z"}))
		assert.Empty(t, status)
	})
}

func TestPrinterColumnIndexFollowsTheCRD(t *testing.T) {
	index := newColumnIndex()
	crd := crdWith(column("Phase", ".status.phase"))
	index.set(crd)
	assert.Len(t, index.lookup("example.com", "widget"), 1)

	index.set(crdWith())
	assert.Empty(t, index.lookup("example.com", "widget"),
		"a CRD that drops its columns is forgotten")

	index.set(crd)
	index.forget("widgets.example.com")
	assert.Empty(t, index.lookup("example.com", "widget"))
}

func TestCRDTransformKeepsOnlyReadableColumns(t *testing.T) {
	crd := crdWith(column("Phase", ".status.phase"),
		column("Age", ".metadata.creationTimestamp"),
		column("Age", ".status.age"),
		column("Status", `.status.a[?(@.x)]`))
	version := crd.Object["spec"].(map[string]any)["versions"].([]any)[0]
	version.(map[string]any)["schema"] = map[string]any{
		"openAPIV3Schema": map[string]any{"big": true}}

	got, err := crdTransform(crd)
	require.NoError(t, err)

	u := got.(*unstructured.Unstructured)
	group, kind, cols := crdColumns(u)
	assert.Equal(t, "example.com", group)
	assert.Equal(t, "Widget", kind)
	assert.Equal(t, []statusColumn{{"Phase", []string{"phase"}}}, cols)
	versions, _, _ := unstructured.NestedSlice(u.Object, "spec", "versions")
	assert.NotContains(t, versions[0], "schema")
	kept := versions[0].(map[string]any)["additionalPrinterColumns"]
	assert.Len(t, kept, 1)
}

func TestCRDWatchUsesTheCRDTransform(t *testing.T) {
	crd := crdWith(column("Phase", ".status.phase"))

	got, err := transformFor(crdResource)(crd)
	require.NoError(t, err)

	_, _, cols := crdColumns(got.(*unstructured.Unstructured))
	assert.Len(t, cols, 1, "the cache keeps the CRD's readable columns")
}

// A run that ended keeps its final state for ever: a Spark application
// that FAILED a month ago records its end in terminationTime, and other
// kinds in endTime or only in a Finish column. None is a live failure.
func TestFinishedRunColumnIsNotALiveFailure(t *testing.T) {
	ended := "2026-08-30T10:00:00Z"
	failed := map[string]any{"state": "FAILED",
		"errorMessage": "driver container failed with ExitCode: 1"}
	tests := []struct {
		name   string
		finish string
		status map[string]any
	}{
		{"terminationTime", ".status.terminationTime", map[string]any{
			"applicationState": failed, "terminationTime": ended}},
		{"endTime", ".status.endTime", map[string]any{
			"applicationState": failed, "endTime": ended}},
		{"finish column", ".status.run.finishedOn", map[string]any{
			"applicationState": failed,
			"run":              map[string]any{"finishedOn": ended}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			crd := crdWith(
				column("Status", ".status.applicationState.state"),
				column("Finish", tt.finish))

			status, _, _ := describeWithColumns(t, crd,
				columnWidget(tt.status))

			assert.NotEqual(t, "False", status)
		})
	}
	t.Run("still running", func(t *testing.T) {
		crd := crdWith(column("Status", ".status.applicationState.state"),
			column("Finish", ".status.terminationTime"))

		status, _, _ := describeWithColumns(t, crd, columnWidget(
			map[string]any{"applicationState": failed}))

		assert.Equal(t, "False", status)
	})
}
