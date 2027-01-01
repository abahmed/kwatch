package kube

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A component label names the controller itself; the release label,
// which every component of a chart carries, ranks below it.
func TestControllerMatchRanksComponentAboveRelease(t *testing.T) {
	names := []string{"external-secrets"}
	tests := []struct {
		name, labels string
		want         int
	}{
		{"named controller",
			"app.kubernetes.io/name=external-secrets," +
				"app.kubernetes.io/instance=external-secrets",
			ComponentController},
		{"part of the project",
			"app.kubernetes.io/part-of=external-secrets",
			ComponentController},
		{"sibling of the release",
			"app.kubernetes.io/name=cert-helper," +
				"app.kubernetes.io/instance=external-secrets",
			ReleaseController},
		{"another project", "app.kubernetes.io/name=ingress",
			NoController},
		{"unparsable labels", "=,=", NoController},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ControllerMatch(names, tt.labels); got != tt.want {
				t.Fatalf("ControllerMatch(%q) = %d, want %d",
					tt.labels, got, tt.want)
			}
		})
	}
}

// A project that labels all of its parts alike names, per kind, the part
// that reconciles it: Flux's notification controller and cert-manager's
// cainjector are of the project but reconcile none of these kinds.
func TestControllerOfNamesThePartThatReconciles(t *testing.T) {
	tests := []struct {
		name, group, kind, labels, owner string
		want                             bool
	}{
		{"flux helm controller", "helm.toolkit.fluxcd.io", "helmrelease",
			"app.kubernetes.io/part-of=flux,app=helm-controller",
			"helm-controller", true},
		{"flux notification controller", "helm.toolkit.fluxcd.io",
			"helmrelease",
			"app.kubernetes.io/part-of=flux,app=notification-controller",
			"notification-controller", false},
		{"flux source controller by owner name",
			"source.toolkit.fluxcd.io", "helmchart",
			"app.kubernetes.io/part-of=flux", "source-controller", true},
		{"cert-manager controller", "cert-manager.io", "certificate",
			"app.kubernetes.io/name=cert-manager", "cert-manager", true},
		{"cert-manager cainjector", "cert-manager.io", "certificate",
			"app.kubernetes.io/name=cainjector," +
				"app.kubernetes.io/instance=cert-manager",
			"cert-manager-cainjector", false},
		{"kyverno admission controller", "kyverno.io", "clusterpolicy",
			"app.kubernetes.io/part-of=kyverno," +
				"app.kubernetes.io/component=admission-controller",
			"kyverno-admission-controller", true},
		{"kyverno background controller", "kyverno.io", "clusterpolicy",
			"app.kubernetes.io/part-of=kyverno," +
				"app.kubernetes.io/component=background-controller",
			"kyverno-background-controller", false},
		// An older install runs every controller in one Deployment,
		// named and labelled for the project alone.
		{"kyverno single deployment", "kyverno.io", "clusterpolicy",
			"app.kubernetes.io/part-of=kyverno," +
				"app.kubernetes.io/name=kyverno," +
				"app.kubernetes.io/component=kyverno,app=kyverno",
			"kyverno", true},
		{"kyverno single deployment, part-of only", "kyverno.io",
			"policy", "app.kubernetes.io/part-of=kyverno", "kyverno", true},
		{"kyverno cleanup controller beside it", "kyverno.io",
			"clusterpolicy", "app.kubernetes.io/part-of=kyverno," +
				"app.kubernetes.io/component=cleanup-controller",
			"kyverno-cleanup-controller", false},
		{"flux notification controller alone", "helm.toolkit.fluxcd.io",
			"helmrelease", "app.kubernetes.io/part-of=flux," +
				"app=notification-controller",
			"notification-controller", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := ControllerOf(tt.group, inventory.Kind(tt.kind))
			got := ControllerMatch(c.Names, tt.labels) != NoController &&
				c.IsPart(tt.labels, tt.owner)
			if got != tt.want {
				t.Fatalf("runs the controller = %v, want %v", got, tt.want)
			}
		})
	}
}
