package kube

import (
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/labels"

	"github.com/abahmed/kwatch/internal/inventory"
)

// SelectedPodsOf returns the pods the object's selector matches now, in
// its namespace, sorted: a Service's backends, the pods a budget or a
// policy covers. Selects is not stored as an edge, only resolved from
// the selector attribute, so Related(id, Selects, ...) is always empty;
// read the pods here, or through Links, the same answer. An object with
// no selector attribute selects nothing, and costs one attribute read.
func SelectedPodsOf(
	r inventory.Reader, id inventory.EntityID,
) []inventory.EntityID {
	selector, ok := r.Attribute(id, AttrSelector)
	if !ok {
		return nil
	}
	return podsMatching(r, id.Namespace, selector.Value.AsText())
}

// SelectingServices returns the Services of the pod's namespace whose
// selector matches the pod's labels now, sorted: the reverse of
// SelectedPodsOf for Services. The Services of one namespace are read in
// one pass from the kind index, never the Services of the cluster.
func SelectingServices(
	r inventory.Reader, pod inventory.EntityID,
) []inventory.EntityID {
	if pod.Kind != KindPod || pod.Group != "" || pod.Namespace == "" {
		return nil
	}
	text, ok := r.Attribute(pod, AttrLabels)
	if !ok {
		return nil
	}
	set, err := labels.ConvertSelectorToLabelsMap(text.Value.AsText())
	if err != nil {
		return nil
	}
	var out []inventory.EntityID
	for id, selector := range r.AttributeIn(
		KindService, pod.Namespace, AttrSelector) {
		if id.Group == "" && serviceSelects(selector.AsText(), set) {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b inventory.EntityID) int {
		return strings.Compare(a.String(), b.String())
	})
	return out
}

// serviceSelects is the match podsMatching makes for a Service's
// selector, read from the pod's side: no selector selects nothing, an
// unparsable one selects nothing.
func serviceSelects(text string, set labels.Set) bool {
	if text == "" {
		return false
	}
	if text == "<none>" {
		return true
	}
	selector, err := labels.Parse(text)
	return err == nil && selector.Matches(set)
}
