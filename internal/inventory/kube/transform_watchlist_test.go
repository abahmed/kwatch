package kube

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/tools/cache"
)

var watchListKey = []byte("0123456789abcdef0123456789abcdef")

// informed runs a real informer with kwatch's transform over a server
// that streams listed as its initial list (watch-list) and then adds
// watched, and returns what the cache holds under each name.
func informed(
	t *testing.T, listed, watched *corev1.ConfigMap,
) (*corev1.ConfigMap, *corev1.ConfigMap) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	watcher := watch.NewFakeWithChanSize(8, false)
	bookmark := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		ResourceVersion: "2", Annotations: map[string]string{
			metav1.InitialEventsAnnotationKey: "true"}}}
	watcher.Add(listed.DeepCopy())
	watcher.Action(watch.Bookmark, bookmark)
	informer := cache.NewSharedIndexInformer(&cache.ListWatch{
		ListFunc: func(metav1.ListOptions) (runtime.Object, error) {
			return &corev1.ConfigMapList{}, nil
		},
		WatchFunc: func(metav1.ListOptions) (watch.Interface, error) {
			return watcher, nil
		},
	}, &corev1.ConfigMap{}, 0, cache.Indexers{})
	require.NoError(t, informer.SetTransform(InformerTransform(watchListKey)))
	go informer.RunWithContext(ctx)
	require.True(t, cache.WaitForCacheSync(ctx.Done(), informer.HasSynced))
	watcher.Add(watched.DeepCopy())
	get := func(name string) *corev1.ConfigMap {
		var out any
		require.Eventually(t, func() bool {
			out, _, _ = informer.GetStore().GetByKey("shop/" + name)
			return out != nil
		}, 10*time.Second, 10*time.Millisecond)
		return out.(*corev1.ConfigMap)
	}
	return get(listed.Name), get(watched.Name)
}

func watchListConfigMap(name string) *corev1.ConfigMap {
	created := metav1.NewTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	edited := metav1.NewTime(created.Add(time.Hour))
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "shop", Name: name, CreationTimestamp: created,
			ResourceVersion: "1",
			ManagedFields: []metav1.ManagedFieldsEntry{{
				Manager: "kubectl", Time: &edited,
				Operation:  metav1.ManagedFieldsOperationUpdate,
				FieldsType: "FieldsV1",
				FieldsV1:   &metav1.FieldsV1{Raw: []byte(`{"f:data":{}}`)},
			}},
		},
		Data: map[string]string{"url": "http://db.example.com:5432"},
	}
}

// The reflector transforms an object of the initial list twice, and one
// seen by a watch once. Both must be cached the same way, or a restart
// reads every object created in between as edited.
func TestInformerTransformSameForListedAndWatched(t *testing.T) {
	listed, watched := informed(t,
		watchListConfigMap("listed"), watchListConfigMap("watched"))

	assert.Equal(t, watched.Data, listed.Data)
	assert.Equal(t, watched.Annotations, listed.Annotations)
	assert.False(t, editTimeOf(listed, dataFields).IsZero(), "edit time kept")
}
