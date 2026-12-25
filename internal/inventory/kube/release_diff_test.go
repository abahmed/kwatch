package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
)

func releaseSet(name, host string) *appsv1.ReplicaSet {
	set := &appsv1.ReplicaSet{ObjectMeta: metav1.ObjectMeta{
		Namespace: "shop", Name: name}}
	set.Spec.Template = corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{
			appsv1.DefaultDeploymentUniqueLabelKey: name}},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{
			Name: "app", Image: "app:1",
			Env: []corev1.EnvVar{{Name: "DB_HOST", Value: host}}}}},
	}
	return set
}

func TestReleaseDiffNamesTheVariableThatChanged(t *testing.T) {
	fields := releaseDiff(releaseSet("a", "db-old"), releaseSet("b", "db-new"))
	assert.Len(t, fields, 1)
	assert.Equal(t, "containers[app].env.DB_HOST", fields[0].Path)
	assert.Equal(t, "db-new", fields[0].After)
}

func TestReleaseDiffIgnoresTheControllersOwnLabel(t *testing.T) {
	assert.Empty(t, releaseDiff(releaseSet("a", "db"), releaseSet("b", "db")))
}

func TestCachedReplicaSetIsFoundByItsID(t *testing.T) {
	store := cache.NewStore(cache.MetaNamespaceKeyFunc)
	assert.NoError(t, store.Add(releaseSet("a", "db")))
	id := inventory.CoreID(KindReplicaSet, "shop", "a")
	_, ok := cachedReplicaSet(store, id)
	assert.True(t, ok)
	_, ok = cachedReplicaSet(store, inventory.CoreID(
		KindReplicaSet, "shop", "gone"))
	assert.False(t, ok)
}
