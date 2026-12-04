package kube

import (
	"k8s.io/apimachinery/pkg/labels"

	"github.com/abahmed/kwatch/internal/inventory"
)

// ServicesSelecting returns the Services in the workload's namespace
// whose selector matches the labels of its pod template. Unlike the
// Selects links, which go through the pods that exist, it works for a
// workload with no pods at all, such as one scaled to zero.
func ServicesSelecting(
	r inventory.Reader, workload inventory.Entity,
) []inventory.EntityID {
	podLabels, err := labels.ConvertSelectorToLabelsMap(
		entityText(workload, AttrTemplateLabels))
	if err != nil || len(podLabels) == 0 || workload.ID.Namespace == "" {
		return nil
	}
	var out []inventory.EntityID
	for _, id := range r.EntitiesIn(KindService, workload.ID.Namespace) {
		selector, _ := r.Attribute(id, AttrSelector)
		if selectorMatches(selector.Value.AsText(), podLabels) {
			out = append(out, id)
		}
	}
	return out
}

// WorkloadsSelectedBy returns the Deployments and StatefulSets in the
// Service's namespace whose pod template its selector matches, the
// reverse of ServicesSelecting: they are found with no pod running.
func WorkloadsSelectedBy(
	r inventory.Reader, service inventory.EntityID,
) []inventory.EntityID {
	selector, ok := r.Attribute(service, AttrSelector)
	if !ok {
		return nil
	}
	var out []inventory.EntityID
	for _, kind := range []inventory.Kind{KindDeployment, KindStatefulSet} {
		for _, id := range r.EntitiesIn(kind, service.Namespace) {
			template, _ := r.Attribute(id, AttrTemplateLabels)
			podLabels, err := labels.ConvertSelectorToLabelsMap(
				template.Value.AsText())
			if err == nil && len(podLabels) > 0 &&
				selectorMatches(selector.Value.AsText(), podLabels) {
				out = append(out, id)
			}
		}
	}
	return out
}

// selectorMatches reports a non-empty Service selector that matches
// the labels. A Service with no selector has no pods of its own.
func selectorMatches(text string, set labels.Set) bool {
	if text == "" || text == "<none>" {
		return false
	}
	selector, err := labels.Parse(text)
	return err == nil && selector.Matches(set)
}
