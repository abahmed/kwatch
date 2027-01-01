package kube

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Flux deploys from a repository through its kustomize controller. Its
// Kustomization keeps the last five reconciliations in status.history,
// newest first: a digest of what it built, when that was first
// reconciled and the revision ("main@sha1:<commit>") it came from. It
// records no start and no repository, so the start is taken as a short
// lead before the finish, and the repository is the url of the Git
// source the Kustomization names (spec.sourceRef). Only a Git source
// has a commit: the revision of an OCI or bucket source is an artifact
// digest and is skipped.

// fluxKustomize reads what a Kustomization applied.
var fluxKustomize = Tool{
	Name: "Flux (Kustomization)", Group: "kustomize.toolkit.fluxcd.io",
	// Flux's install manifests label every controller pod
	// app.kubernetes.io/part-of flux, and app with the controller's own
	// name: each kind has its own controller.
	Controllers: []string{"flux"},
	Components:  []string{"kustomize-controller"},
	Deploys: []DeployHistory{{
		Kind: "kustomization", App: "flux",
		List:        []string{"status", "history"},
		NewestFirst: true,
		Finished:    []string{"firstReconciled"},
		Lead:        fluxApplyLead,
		Revision:    []string{"metadata", "revision"},
		After:       "sha1:",
		SourceRef:   []string{"sourceRef"},
		// The kustomize controller applies as its own name.
		Managers: []string{"kustomize-controller"},
	}},
	// The source is spec.sourceRef: kind (required), name and, by
	// default the Kustomization's own, namespace.
	Uses: []Use{{Kind: "kustomization",
		Name:        []string{"sourceRef", "name"},
		KindAt:      []string{"sourceRef", "kind"},
		NamespaceAt: []string{"sourceRef", "namespace"},
		Group:       "source.toolkit.fluxcd.io",
		Targets: []inventory.Kind{
			"gitrepository", "ocirepository", "bucket"}}},
}

// fluxApplyLead is how long before a digest is first recorded Flux may
// have begun applying it: the record is written after the apply and
// the health checks.
const fluxApplyLead = 2 * time.Minute

// fluxHelm reads a HelmRelease (helm.toolkit.fluxcd.io/v2): its chart
// comes from spec.chart.spec.sourceRef or spec.chartRef, and
// status.history lists its releases newest first (Snapshot:
// chartVersion, lastDeployed).
var fluxHelm = Tool{
	Name: "Flux (HelmRelease)", Group: "helm.toolkit.fluxcd.io",
	Controllers: []string{"flux"},
	Components:  []string{"helm-controller"},
	Deploys: []DeployHistory{{
		Kind: "helmrelease", App: "flux",
		List:        []string{"status", "history"},
		NewestFirst: true,
		Finished:    []string{"lastDeployed"},
		Lead:        fluxApplyLead,
		Revision:    []string{"chartVersion"},
		Managers:    []string{"helm-controller"},
	}},
	Uses: []Use{{Kind: "helmrelease",
		Name:        []string{"chart", "spec", "sourceRef", "name"},
		KindAt:      []string{"chart", "spec", "sourceRef", "kind"},
		NamespaceAt: []string{"chart", "spec", "sourceRef", "namespace"},
		Group:       "source.toolkit.fluxcd.io",
		Targets: []inventory.Kind{
			"helmrepository", "gitrepository", "bucket"},
	}, {Kind: "helmrelease",
		Name:        []string{"chartRef", "name"},
		KindAt:      []string{"chartRef", "kind"},
		NamespaceAt: []string{"chartRef", "namespace"},
		Group:       "source.toolkit.fluxcd.io",
		Targets:     []inventory.Kind{"ocirepository", "helmchart"},
	}},
	Installs: []ReleaseSpec{{Kind: "helmrelease"}},
}

// fluxSources tells the repository of a Git source.
var fluxSources = Tool{
	Name: "Flux (sources)", Group: "source.toolkit.fluxcd.io",
	Controllers: []string{"flux"},
	Components:  []string{"source-controller"},
	Repos:       []Repo{{Kind: "gitrepository", URL: []string{"url"}}},
}
