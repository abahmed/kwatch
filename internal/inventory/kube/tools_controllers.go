package kube

import (
	"slices"

	"k8s.io/apimachinery/pkg/labels"

	"github.com/abahmed/kwatch/internal/inventory"
)

// controllerLabels are the pod labels a tool's controller is found by.
// The official charts and manifests set them to the project's name:
// cert-manager and External Secrets set name, Argo CD, Flux and
// Kyverno set part-of, and a release set instance.
var controllerLabels = []string{
	"app.kubernetes.io/part-of", "app.kubernetes.io/name",
	"app.kubernetes.io/instance",
}

// ControllerNames are the names the controller pods that reconcile a kind
// of an API group are labelled with (Tool.Controllers).
func ControllerNames(group string, kind inventory.Kind) []string {
	var out []string
	for _, tool := range Tools {
		if tool.Group == group && (len(tool.Controls) == 0 ||
			slices.Contains(tool.Controls, kind)) {
			out = append(out, tool.Controllers...)
		}
	}
	return out
}

// IsControllerPod reports whether a pod with these labels (the format
// of AttrLabels) carries one of names in a controller label.
func IsControllerPod(names []string, labelText string) bool {
	set, err := labels.ConvertSelectorToLabelsMap(labelText)
	if err != nil {
		return false
	}
	for _, key := range controllerLabels {
		if slices.Contains(names, set[key]) && set[key] != "" {
			return true
		}
	}
	return false
}
