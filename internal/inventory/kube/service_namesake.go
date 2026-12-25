package kube

import (
	"k8s.io/apimachinery/pkg/labels"

	"github.com/abahmed/kwatch/internal/inventory"
)

// MissesNamesake reports a Service that shares its name with a workload
// that runs pods, whose template has every label key the Service selects
// by but another value for one of them. The two were made for each other.
func MissesNamesake(r inventory.Reader, service inventory.Entity) bool {
	selector, err := labels.ConvertSelectorToLabelsMap(
		entityText(service, AttrSelector))
	if err != nil || len(selector) == 0 {
		return false
	}
	for _, kind := range WorkloadKinds {
		workload, ok := r.Entity(inventory.CoreID(
			kind, service.ID.Namespace, service.ID.Name))
		if !ok || !wantsPods(workload) {
			continue
		}
		set, err := labels.ConvertSelectorToLabelsMap(
			entityText(workload, AttrTemplateLabels))
		if err == nil && differsInValue(selector, set) {
			return true
		}
	}
	return false
}

// wantsPods reports a workload that asks for at least one pod.
func wantsPods(workload inventory.Entity) bool {
	replicas, ok := workload.Attributes[AttrReplicas]
	if !ok {
		return false
	}
	count, known := replicas.Value.AsNumber()
	return known && count > 0
}

// differsInValue reports that set has every key of selector, and another
// value for at least one of them.
func differsInValue(selector, set labels.Set) bool {
	differs := false
	for key, want := range selector {
		if !set.Has(key) {
			return false
		}
		differs = differs || set.Get(key) != want
	}
	return differs
}
