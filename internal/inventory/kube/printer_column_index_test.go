package kube

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestColumnIndexReportsOnlyChangedColumns(t *testing.T) {
	var got []columnKey
	index := newColumnIndex()
	index.changed = func(k columnKey) { got = append(got, k) }
	index.set(crdWith(column("Phase", ".status.phase")))
	index.set(crdWith(column("Phase", ".status.phase")))
	assert.Len(t, got, 1, "an identical CRD change says nothing")
	index.set(crdWith(column("State", ".status.state")))
	assert.Len(t, got, 2)
	index.set(crdWith())
	assert.Len(t, got, 2, "removed columns leave nothing to apply")
}

// Objects cached before their CRD's columns arrived are described
// again, so they get the column health at once.
func TestColumnsArrivingLateReachCachedObjects(t *testing.T) {
	gvr := schema.GroupVersionResource{
		Group: "example.com", Version: "v1", Resource: "widgets"}
	d := NewDynamicSource(DynamicConfig{Now: time.Now})
	var submitted []inventory.Observation
	d.cfg.Submit = func(_ context.Context, o ...inventory.Observation) {
		submitted = append(submitted, o...)
	}
	s := NewUnstructuredSchema("example.com", "Widget")
	s.columns = d.columns.lookup
	store := cache.NewStore(cache.MetaNamespaceKeyFunc)
	obj := columnWidget(map[string]any{"phase": "Failed"})
	require.NoError(t, store.Add(obj))
	d.running[gvr] = &dynamicWatch{kind: KindFor("Widget"),
		store: store, translator: NewTranslator(s),
		parent: context.Background()}

	d.columns.set(crdWith(column("Phase", ".status.phase")))

	key := ConditionKey("Ready")
	var status string
	for _, o := range submitted {
		if v, ok := o.Attributes[key]; ok {
			status = v.AsText()
		}
	}
	assert.Equal(t, "False", status)
}
