package kube

import (
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
)

// ReleaseDiff is what changed between the pod templates of two
// ReplicaSets, in the words of a change seen live: the image, variable,
// limit or probe that differs. It reads the informer's own cache, so it
// costs no request and no memory. ok is false when either is not cached.
func (s *Source) ReleaseDiff(
	before, after inventory.EntityID,
) ([]inventory.FieldChange, bool) {
	indexer := s.factory.Apps().V1().ReplicaSets().Informer().GetIndexer()
	old, ok1 := cachedReplicaSet(indexer, before)
	next, ok2 := cachedReplicaSet(indexer, after)
	if !ok1 || !ok2 {
		return nil, false
	}
	return releaseDiff(old, next), true
}

func cachedReplicaSet(
	indexer cache.Store, id inventory.EntityID,
) (*appsv1.ReplicaSet, bool) {
	obj, found, err := indexer.GetByKey(id.Namespace + "/" + id.Name)
	if err != nil || !found {
		return nil, false
	}
	set, ok := obj.(*appsv1.ReplicaSet)
	return set, ok
}

// releaseDiff compares two ReplicaSets' templates without the hash label
// the Deployment controller adds to each: it always differs and says
// nothing.
func releaseDiff(before, after *appsv1.ReplicaSet) []inventory.FieldChange {
	old, next := before.Spec.Template.DeepCopy(),
		after.Spec.Template.DeepCopy()
	delete(old.Labels, appsv1.DefaultDeploymentUniqueLabelKey)
	delete(next.Labels, appsv1.DefaultDeploymentUniqueLabelKey)
	return boundFields(templateDiff(old, next))
}
