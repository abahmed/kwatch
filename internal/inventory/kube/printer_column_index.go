package kube

import (
	"reflect"
	"sync"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
)

// columnIndex holds the readable printer columns of every CRD seen, by
// the group and kind the CRD defines. It is filled from the CRD watch.
type columnIndex struct {
	// changed, when set, is told the kind whose columns a CRD set or
	// replaced, so objects already cached get them (see recolumn).
	changed func(columnKey)
	mu      sync.RWMutex
	byKind  map[columnKey][]statusColumn
	byCRD   map[string]columnKey
}

type columnKey struct {
	group string
	kind  inventory.Kind
}

func newColumnIndex() *columnIndex {
	return &columnIndex{
		byKind: map[columnKey][]statusColumn{},
		byCRD:  map[string]columnKey{},
	}
}

// lookup is the columns of a kind; nil when its CRD declares none.
func (x *columnIndex) lookup(
	group string, kind inventory.Kind,
) []statusColumn {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.byKind[columnKey{GroupFor(group), kind}]
}

// set records the columns of a CRD, replacing what it declared before.
func (x *columnIndex) set(u *unstructured.Unstructured) {
	group, kind, cols := crdColumns(u)
	x.mu.Lock()
	before := x.byKind[columnKey{GroupFor(group), KindFor(kind)}]
	x.forgetLocked(u.GetName())
	if kind == "" || len(cols) == 0 {
		x.mu.Unlock()
		return
	}
	key := columnKey{GroupFor(group), KindFor(kind)}
	same := reflect.DeepEqual(before, cols)
	x.byKind[key] = cols
	x.byCRD[u.GetName()] = key
	x.mu.Unlock()
	if !same && x.changed != nil {
		x.changed(key)
	}
}

func (x *columnIndex) forget(name string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.forgetLocked(name)
}

func (x *columnIndex) forgetLocked(name string) {
	if key, ok := x.byCRD[name]; ok {
		delete(x.byKind, key)
		delete(x.byCRD, name)
	}
}

// handler keeps the index current from the CRD watch.
func (x *columnIndex) handler() cache.ResourceEventHandler {
	apply := func(obj any) {
		if u, ok := obj.(*unstructured.Unstructured); ok {
			x.set(u)
		}
	}
	return cache.ResourceEventHandlerFuncs{
		AddFunc:    apply,
		UpdateFunc: func(_, obj any) { apply(obj) },
		DeleteFunc: func(obj any) {
			if tomb, ok := obj.(cache.DeletedFinalStateUnknown); ok {
				obj = tomb.Obj
			}
			if u, ok := obj.(*unstructured.Unstructured); ok {
				x.forget(u.GetName())
			}
		},
	}
}

// recolumn describes the cached objects of a kind again once its CRD's
// printer columns are known, so an object that was cached before the
// columns arrived gets its column health now and not at the next
// resync. A repeated description of an unchanged object is harmless:
// the model holds what the object says.
func (d *DynamicSource) recolumn(key columnKey) {
	type target struct {
		w     *dynamicWatch
		store cache.Store
	}
	var targets []target
	d.mu.Lock()
	for gvr, w := range d.running {
		if GroupFor(gvr.Group) == key.group && w.kind == key.kind &&
			w.store != nil && w.translator != nil {
			targets = append(targets, target{w, w.store})
		}
	}
	d.mu.Unlock()
	for _, t := range targets {
		for _, obj := range t.store.List() {
			if isCappedStub(obj) {
				continue
			}
			observations := t.w.translator.Added(obj, true, d.cfg.Now())
			if len(observations) > 0 {
				d.cfg.Submit(t.w.parent, observations...)
			}
		}
	}
}
