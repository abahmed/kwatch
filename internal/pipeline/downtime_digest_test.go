package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var digestTestKey = []byte("0123456789abcdef0123456789abcdef")

// cachedModel is the model of one ConfigMap after the informer transform
// ran on it passes times: twice for the initial list, once for a watch.
func cachedModel(
	t *testing.T, transform cache.TransformFunc, value string, passes int,
) (*inventory.Model, inventory.EntityID) {
	t.Helper()
	var obj any = &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "settings"},
		Data:       map[string]string{"mode": value},
	}
	for range passes {
		var err error
		obj, err = transform(obj)
		require.NoError(t, err)
	}
	desc, ok := kube.ConfigMapSchema{}.Describe(obj)
	require.True(t, ok)
	model := inventory.NewModel(inventory.Options{})
	_, err := model.Apply(inventory.Observation{
		Kind: inventory.Observed, Source: kube.ObservationSource,
		At: time.Unix(1, 0), Entity: desc.ID,
		Attributes: desc.Attributes,
	})
	require.NoError(t, err)
	return model, desc.ID
}

// A ConfigMap seen by the watch before a restart and listed after it is
// unchanged; an edit made while kwatch was down still is one.
func TestDowntimeChangesAfterRelistOfWatchedConfigMap(t *testing.T) {
	transform := kube.InformerTransform(digestTestKey)
	before, _ := cachedModel(t, transform, "a", 1)
	saved := savedFingerprints(t, before, time.Unix(2, 0))

	same, _ := cachedModel(t, transform, "a", 2)
	assert.Empty(t, DowntimeChanges(same, saved, nil, time.Unix(3, 0)))

	edited, id := cachedModel(t, transform, "b", 2)
	changes := DowntimeChanges(edited, saved, nil, time.Unix(3, 0))
	require.Len(t, changes, 1)
	assert.Equal(t, id, changes[0].Entity)
	assert.Equal(t, []inventory.FieldChange{{Path: "data", After: "changed"}},
		changes[0].Change.Fields)
}

// A state file of an older version holds digests that cannot be compared:
// the first start after the upgrade reports no edit from them.
func TestDowntimeChangesIgnoresOlderDigests(t *testing.T) {
	model, id := cachedModel(t, kube.InformerTransform(digestTestKey), "a", 1)
	saved := savedFingerprints(t, model, time.Unix(2, 0))
	saved[id.String()] = kube.AttrDataDigest + "=0011223344556677"

	assert.Empty(t, DowntimeChanges(model, saved, nil, time.Unix(3, 0)))
}
