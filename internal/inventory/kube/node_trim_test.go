package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func trimBaseNode() *corev1.Node {
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-1",
			Labels: map[string]string{"pool": "general"}},
		Spec: corev1.NodeSpec{Unschedulable: true},
		Status: corev1.NodeStatus{
			Allocatable: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("3920m")},
			Conditions: []corev1.NodeCondition{{
				Type: corev1.NodeDiskPressure, Status: corev1.ConditionTrue}},
			NodeInfo: corev1.NodeSystemInfo{KubeletVersion: "v1.31.0"},
			Images: []corev1.ContainerImage{
				{Names: []string{"registry.example/app:1", "app@sha256:aa"},
					SizeBytes: 1 << 20},
				{Names: []string{"registry.example/db:2"}, SizeBytes: 1 << 24},
			},
		},
	}
}

func TestTransformDropsTheImageListOfANode(t *testing.T) {
	out, err := testTransform(trimBaseNode())

	require.NoError(t, err)
	assert.Empty(t, out.(*corev1.Node).Status.Images)
}

// What the model learns of a node is the same with or without the list.
func TestTrimmedNodeDescribesTheSame(t *testing.T) {
	whole := trimBaseNode()
	out, err := testTransform(trimBaseNode())
	require.NoError(t, err)

	want, ok := NodeSchema{}.Describe(whole)
	require.True(t, ok)
	got, ok := NodeSchema{}.Describe(out)
	require.True(t, ok)

	assert.Equal(t, want, got)
	assert.Empty(t, NodeSchema{}.Diff(whole, out))
}
