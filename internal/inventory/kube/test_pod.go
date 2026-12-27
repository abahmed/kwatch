package kube

import "github.com/abahmed/kwatch/internal/inventory"

// TestPodLabel marks, with the value "true", a Pod that fails on purpose
// so the operator sees an alert arrive.
const TestPodLabel = "kwatch.dev/test"

// IsTestPod reports a Pod that carries TestPodLabel.
func IsTestPod(e inventory.Entity) bool {
	if e.ID.Kind != KindPod {
		return false
	}
	labels, ok := e.Attribute(AttrLabels)
	return ok && ParseLabels(labels.Value.AsText())[TestPodLabel] == "true"
}
