package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

func exportObject(to map[string]any) *unstructured.Unstructured {
	return toolObject("services.k8s.aws/v1alpha1", "FieldExport",
		map[string]any{"to": to, "from": map[string]any{
			"path": ".status.endpoint.address"}})
}

func TestFieldExportMakesTheObjectItsSpecNames(t *testing.T) {
	made := func(kind inventory.Kind, ns, name string) []inventory.EntityID {
		return []inventory.EntityID{inventory.CoreID(kind, ns, name)}
	}
	tests := []struct {
		name string
		to   map[string]any
		want []inventory.EntityID
	}{
		{"secret", map[string]any{"name": "db-endpoint", "kind": "secret"},
			made(KindSecret, "shop", "db-endpoint")},
		{"config map", map[string]any{
			"name": "db-endpoint", "kind": "configmap"},
			made(KindConfigMap, "shop", "db-endpoint")},
		{"another namespace", map[string]any{"name": "db-endpoint",
			"kind": "secret", "namespace": "backend"},
			made(KindSecret, "backend", "db-endpoint")},
		{"empty namespace", map[string]any{"name": "db-endpoint",
			"kind": "secret", "namespace": ""},
			made(KindSecret, "shop", "db-endpoint")},
		{"no name falls back to the object's", map[string]any{
			"kind": "secret"}, made(KindSecret, "shop", "db")},
		{"a kind kwatch does not make", map[string]any{
			"name": "x", "kind": "deployment"}, nil},
		{"no kind", map[string]any{"name": "x"}, nil},
		{"no target", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := describeRoute(t, exportObject(tt.to))
			assert.Equal(t, tt.want, d.Relations[inventory.Produces])
		})
	}
}

func TestFieldExportOfAnotherGroupMakesNothing(t *testing.T) {
	obj := toolObject("example.com/v1", "FieldExport", map[string]any{
		"to": map[string]any{"name": "x", "kind": "secret"}})
	d := describeRoute(t, obj)
	assert.Empty(t, d.Relations[inventory.Produces])
}

// The watch keeps the three fields that name what an export makes,
// even beside a field it would drop.
func TestStatusTransformKeepsWhatAnExportMakes(t *testing.T) {
	obj := exportObject(map[string]any{"name": "db-endpoint",
		"kind": "secret", "namespace": "backend",
		"extra": map[string]any{"deep": "value"}})

	out, err := statusTransform(obj)
	require.NoError(t, err)
	d := describeRoute(t, out.(*unstructured.Unstructured))

	assert.Equal(t, []inventory.EntityID{
		inventory.CoreID(KindSecret, "backend", "db-endpoint")},
		d.Relations[inventory.Produces])
}

func TestServiceAccountKeyMakesASecretOfItsOwnName(t *testing.T) {
	tests := []struct {
		name       string
		apiVersion string
		kind       string
		want       []inventory.EntityID
	}{
		{"key", "iam.cnrm.cloud.google.com/v1beta1",
			"IAMServiceAccountKey", []inventory.EntityID{
				inventory.CoreID(KindSecret, "shop", "db")}},
		{"another kind of the group", "iam.cnrm.cloud.google.com/v1beta1",
			"IAMPolicy", nil},
		{"another group", "example.com/v1", "IAMServiceAccountKey", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := describeRoute(t, toolObject(tt.apiVersion, tt.kind,
				map[string]any{}))
			assert.Equal(t, tt.want, d.Relations[inventory.Produces])
		})
	}
}

func ackObject(conditions ...any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "rds.services.k8s.aws/v1alpha1", "kind": "DBInstance",
		"metadata": map[string]any{"name": "db", "namespace": "shop"},
		"status":   map[string]any{"conditions": conditions},
	}}
}

func ackCondition(typ, status, message string) map[string]any {
	return map[string]any{"type": typ, "status": status,
		"message": message, "lastTransitionTime": "2026-12-14T12:00:00Z"}
}

func TestACKConditionsAreReadWhenThereIsNoReady(t *testing.T) {
	d := describeRoute(t, ackObject(
		ackCondition("ACK.Terminal", "True", "InvalidParameterValue"),
		ackCondition("ACK.Recoverable", "True", "throttled"),
		ackCondition("ACK.ResourceSynced", "False", "not synced"),
		ackCondition("example.com/ready", "True", "gate")))

	assert.Equal(t, "True",
		d.Attributes[ConditionKey("ACKTerminal")].AsText())
	message := ConditionKey("ACKTerminal") + AttrConditionMessage
	assert.Equal(t, "InvalidParameterValue",
		d.Attributes[message].AsText())
	assert.Equal(t, "True",
		d.Attributes[ConditionKey("ACKRecoverable")].AsText())
	for _, ignored := range []string{"ACK.ResourceSynced",
		"ACKResourceSynced", "example.com/ready"} {
		_, found := d.Attributes[ConditionKey(ignored)]
		assert.False(t, found, ignored)
	}
}

// A controller that sets Ready mirrors its terminal and recoverable
// errors into it, so they are not read twice.
func TestACKConditionsAreNotReadTwiceBesideReady(t *testing.T) {
	d := describeRoute(t, ackObject(
		ackCondition("Ready", "False", "InvalidParameterValue"),
		ackCondition("ACK.Terminal", "True", "InvalidParameterValue")))

	assert.Equal(t, "False", d.Attributes[ConditionKey("Ready")].AsText())
	_, found := d.Attributes[ConditionKey("ACKTerminal")]
	assert.False(t, found)
}

func TestACKConditionRows(t *testing.T) {
	assert.True(t, ConditionFailing("ACKTerminal", "True"))
	assert.True(t, ConditionFailing("ACKRecoverable", "True"))
	assert.False(t, ConditionFailing("ACKTerminal", "False"))
	assert.False(t, ConditionFailing("ACKReferencesResolved", "True"))
	assert.True(t, ConditionFailing("ACKReferencesResolved", "False"))
}
