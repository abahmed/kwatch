package kube

import (
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/labels"

	"github.com/abahmed/kwatch/internal/inventory"
)

// componentLabels name a tool's controller itself: the official charts
// and manifests set them to the project's name (cert-manager and
// External Secrets set name, Argo CD, Flux and Kyverno set part-of).
var componentLabels = []string{
	"app.kubernetes.io/part-of", "app.kubernetes.io/name",
}

// releaseLabel holds the Helm release name. Every component of a chart
// carries it, a webhook or a certificate helper as much as the
// controller, so it names the controller only when nothing else does.
const releaseLabel = "app.kubernetes.io/instance"

// partLabels name which of a project's workloads a pod belongs to
// (Tool.Components).
var partLabels = []string{
	"app.kubernetes.io/component", "app", "app.kubernetes.io/name",
}

// How a pod's labels name a tool's controller (ControllerMatch).
const (
	NoController = iota
	ReleaseController
	ComponentController
)

// Controller names the pods that run the controller of a kind: their
// labels name one of Names (ControllerMatch) and, when Components is
// set, they are one of the components (IsPart).
type Controller struct {
	Names, Components []string
}

// ControllerOf is the controller of a kind of an API group, from the
// tools that reconcile it (Tool.Controllers, Tool.Components).
func ControllerOf(group string, kind inventory.Kind) Controller {
	var out Controller
	for _, tool := range Tools {
		if tool.Group == group && (len(tool.Controls) == 0 ||
			slices.Contains(tool.Controls, kind)) {
			out.Names = append(out.Names, tool.Controllers...)
			out.Components = append(out.Components, tool.Components...)
		}
	}
	return out
}

// IsPart reports whether a pod with these labels (the format of
// AttrLabels), whose top owner is named owner, is the part of its
// project that runs the controller: any pod when Components is unset.
// A pod whose labels and owner name only the project, no part of it,
// runs every part: an older install runs all its controllers in one
// workload ("kyverno"). ControllerMatch says whether it is of the
// project at all.
func (c Controller) IsPart(labelText, owner string) bool {
	if len(c.Components) == 0 {
		return true
	}
	values, ok := partValues(labelText, owner)
	return ok && (namesComponent(c.Components, values) ||
		namesOnly(c.Names, values))
}

// ControllerMatch is how a pod with these labels (the format of
// AttrLabels) names one of names: ComponentController by part-of or
// name, ReleaseController by the release label alone, NoController
// otherwise.
func ControllerMatch(names []string, labelText string) int {
	set, err := labels.ConvertSelectorToLabelsMap(labelText)
	if err != nil {
		return NoController
	}
	named := func(key string) bool {
		return set[key] != "" && slices.Contains(names, set[key])
	}
	switch {
	case slices.ContainsFunc(componentLabels, named):
		return ComponentController
	case named(releaseLabel):
		return ReleaseController
	}
	return NoController
}

// partValues are the owner name and the part labels a pod sets, from
// labels in the format of AttrLabels.
func partValues(labelText, owner string) ([]string, bool) {
	set, err := labels.ConvertSelectorToLabelsMap(labelText)
	if err != nil {
		return nil, false
	}
	values := []string{owner}
	for _, key := range partLabels {
		if set[key] != "" {
			values = append(values, set[key])
		}
	}
	return values, true
}

// namesComponent reports a pod whose part labels or owner name is one of
// components, or ends in "-" and one ("kyverno-admission-controller").
func namesComponent(components, values []string) bool {
	for _, value := range values {
		for _, component := range components {
			if value != "" && (value == component ||
				strings.HasSuffix(value, "-"+component)) {
				return true
			}
		}
	}
	return false
}

// namesOnly reports a pod whose part labels and owner name are all one
// of the project's names: it names no part of its own.
func namesOnly(names, values []string) bool {
	for _, value := range values {
		if !slices.Contains(names, value) {
			return false
		}
	}
	return true
}
