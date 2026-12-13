package kube_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestDeploymentSchemaDescribe(t *testing.T) {
	d := deployment("d1")
	schema := kube.DeploymentSchema()
	desc, ok := schema.Describe(d)

	assert.True(t, ok)
	assert.Equal(t, inventory.Kind("deployment"), desc.ID.Kind)
	assert.Equal(t, "d1", desc.ID.Name)

	// Check generation attribute
	gen, ok := desc.Attributes["generation"]
	assert.True(t, ok)
	num, _ := gen.AsNumber()
	assert.Equal(t, 5.0, num)

	// Check template hash
	hash, ok := desc.Attributes["template.hash"]
	assert.True(t, ok)
	assert.NotEmpty(t, hash.AsText())
}

// A workload at zero replicas carries the time of its latest spec write,
// so how long it has been parked is known from the first sight.
func TestDeploymentAtZeroReplicasRecordsTheLatestSpecWrite(t *testing.T) {
	d := deployment("d1")
	zero := int32(0)
	d.Spec.Replicas = &zero
	wrote := fixedTime().Add(-72 * time.Hour)
	d.ManagedFields = []metav1.ManagedFieldsEntry{{
		Manager: "argocd-controller", Time: timePtr(wrote),
		Operation: metav1.ManagedFieldsOperationUpdate,
	}}

	desc, ok := kube.DeploymentSchema().Describe(d)

	assert.True(t, ok)
	got, found := desc.Attributes[kube.AttrSpecWritten]
	assert.True(t, found)
	assert.True(t, wrote.Equal(got.AsTime()))
}

func TestDeploymentWithReplicasRecordsNoSpecWrite(t *testing.T) {
	desc, _ := kube.DeploymentSchema().Describe(deployment("d1"))

	_, found := desc.Attributes[kube.AttrSpecWritten]

	assert.False(t, found)
}

// A Deployment's progress deadline is kept when the spec sets it, so a
// deadline shorter than the workload's starts can be told apart from a
// rollout that does not progress.
func TestDeploymentRecordsItsProgressDeadline(t *testing.T) {
	d := deployment("d1")
	deadline := int32(60)
	d.Spec.ProgressDeadlineSeconds = &deadline

	desc, _ := kube.DeploymentSchema().Describe(d)

	got, ok := desc.Attributes[kube.AttrProgressDeadlineSeconds].AsNumber()
	assert.True(t, ok)
	assert.Equal(t, 60.0, got)
	desc, _ = kube.DeploymentSchema().Describe(deployment("d2"))
	_, found := desc.Attributes[kube.AttrProgressDeadlineSeconds]
	assert.False(t, found, "an unset deadline is not invented")
}

func TestStatefulSetSchemaDescribe(t *testing.T) {
	ss := statefulSet("ss1")
	schema := kube.StatefulSetSchema()
	desc, ok := schema.Describe(ss)

	assert.True(t, ok)
	assert.Equal(t, inventory.Kind("statefulset"), desc.ID.Kind)
	assert.Equal(t, "ss1", desc.ID.Name)

	// Check replicas
	replicas, ok := desc.Attributes["replicas"]
	assert.True(t, ok)
	num, _ := replicas.AsNumber()
	assert.Equal(t, 3.0, num)
}

func TestDaemonSetSchemaDescribe(t *testing.T) {
	ds := daemonSet("ds1")
	schema := kube.DaemonSetSchema()
	desc, ok := schema.Describe(ds)

	assert.True(t, ok)
	assert.Equal(t, inventory.Kind("daemonset"), desc.ID.Kind)

	// DaemonSet shouldn't have replica spec
	_, hasReplicas := desc.Attributes["replicas"]
	assert.False(t, hasReplicas)
}

func TestJobSchemaDescribe(t *testing.T) {
	j := job("j1")
	schema := kube.JobSchema()
	desc, ok := schema.Describe(j)

	assert.True(t, ok)
	assert.Equal(t, inventory.Kind("job"), desc.ID.Kind)
	assert.Equal(t, "j1", desc.ID.Name)

	// Check template hash
	hash, ok := desc.Attributes["template.hash"]
	assert.True(t, ok)
	assert.NotEmpty(t, hash.AsText())
}

func TestJobSuspendDiff(t *testing.T) {
	old := job("j1")
	new := job("j1")
	suspend := true
	new.Spec.Suspend = &suspend

	schema := kube.JobSchema()
	changes := schema.Diff(old, new)

	found := false
	for _, c := range changes {
		if c.Path == "spec.suspend" {
			found = true
			assert.Equal(t, "false", c.Before)
			assert.Equal(t, "true", c.After)
		}
	}
	assert.True(t, found, "suspend change not found")
}

func TestWorkloadReferences(t *testing.T) {
	d := deployment("d1")
	d.Spec.Template.Spec.ServiceAccountName = "app-sa"

	schema := kube.DeploymentSchema()
	desc, ok := schema.Describe(d)
	assert.True(t, ok)

	refs := desc.Relations[inventory.References]
	found := false
	for _, ref := range refs {
		if ref.Kind == inventory.Kind("serviceaccount") &&
			ref.Name == "app-sa" {
			found = true
		}
	}
	assert.True(t, found,
		"service account reference not found")
}

func TestStatefulSetTemplateChange(t *testing.T) {
	old := statefulSet("ss1")
	new := statefulSet("ss1")
	new.Spec.Template.Spec.Containers[0].Image = "app:2.0"

	schema := kube.StatefulSetSchema()
	changes := schema.Diff(old, new)

	found := false
	for _, c := range changes {
		if c.Path == "containers[app].image" {
			found = true
			assert.Equal(t, "app:1.0", c.Before)
			assert.Equal(t, "app:2.0", c.After)
		}
	}
	assert.True(t, found, "image change not found")
}

func TestWorkloadGeneration(t *testing.T) {
	tt := []struct {
		name   string
		schema kube.Schema
		obj    any
	}{
		{
			name:   "deployment",
			schema: kube.DeploymentSchema(),
			obj:    deployment("d1"),
		},
		{
			name:   "replicaset",
			schema: kube.ReplicaSetSchema(),
			obj:    replicaSet("rs1"),
		},
		{
			name:   "statefulset",
			schema: kube.StatefulSetSchema(),
			obj:    statefulSet("ss1"),
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			desc, ok := tc.schema.Describe(tc.obj)
			assert.True(t, ok)

			// Workloads should have generation
			gen, ok := desc.Attributes["generation"]
			assert.True(t, ok)
			assert.NotNil(t, gen)
		})
	}
}

// The DaemonSet status says how many nodes run its pod although it is not
// meant to run there.
func TestDaemonSetSchemaDescribesMisscheduledNodes(t *testing.T) {
	ds := daemonSet("ds1")
	ds.Status.NumberMisscheduled = 2

	desc, ok := kube.DaemonSetSchema().Describe(ds)

	assert.True(t, ok)
	got, _ := desc.Attributes[kube.AttrMisscheduled].AsNumber()
	assert.Equal(t, 2.0, got)
}
