package kubeclient

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Every kind of object an informer caches carries the mark, so a second
// pass of the reflector leaves it as the first one made it.
func TestSafeTransformAppliesOncePerObject(t *testing.T) {
	objects := map[string]any{
		"typed":    &corev1.ConfigMap{},
		"metadata": &metav1.PartialObjectMetadata{},
		"unstructured": &unstructured.Unstructured{
			Object: map[string]any{}},
	}
	for name, obj := range objects {
		t.Run(name, func(t *testing.T) {
			calls := 0
			transform := SafeTransform("test", name,
				func(o any) (any, error) { calls++; return o, nil },
				func(o any) any { return o })

			first, err := transform(obj)
			require.NoError(t, err)
			second, err := transform(first)
			require.NoError(t, err)

			assert.Same(t, first, second)
			assert.Equal(t, 1, calls)
		})
	}
}

// The stub a panic leaves is marked too: it is not transformed again.
func TestSafeTransformMarksPanicStub(t *testing.T) {
	calls := 0
	transform := SafeTransform("test", "stubbed",
		func(any) (any, error) { calls++; panic("malformed") },
		func(any) any { return &metav1.PartialObjectMetadata{} })

	stub, err := transform(&corev1.ConfigMap{})
	require.NoError(t, err)
	again, err := transform(stub)
	require.NoError(t, err)

	assert.Same(t, stub, again)
	assert.Equal(t, 1, calls)
}

// A selfLink from the server is not the mark.
func TestSafeTransformIgnoresForeignSelfLink(t *testing.T) {
	calls := 0
	transform := SafeTransform("test", "foreign",
		func(o any) (any, error) { calls++; return o, nil },
		func(o any) any { return o })

	_, err := transform(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		SelfLink: "kwatch:transformed:guess"}})
	require.NoError(t, err)

	assert.Equal(t, 1, calls)
}
