package scenarios

import (
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// gitOpsAppScenarios are failures of Argo CD's and Flux's own objects:
// heard on their own, and folded into the workload they only restate.
func gitOpsAppScenarios() []scenario {
	return []scenario{
		argoSyncFails(), argoDegradedFollowsWorkload(), argoAppAtWork(),
		fluxReleaseSourceFails(), fluxReleaseFollowsWorkload(),
		fluxReleaseReconciling(),
	}
}

// argoApp is Application argocd/shop with the given status, which
// manages Deployment shop/app.
func argoApp(
	c *cluster, app string, status map[string]any,
) *unstructured.Unstructured {
	status["resources"] = []any{map[string]any{"group": "apps",
		"kind": "Deployment", "namespace": c.n("shop"),
		"name": c.n(app)}}
	return g17Obj(c, "argoproj.io/v1alpha1", "Application", "argocd",
		"shop", map[string]any{"status": status})
}

func argoStatus(sync, health, phase, message string) map[string]any {
	return map[string]any{
		"sync":   map[string]any{"status": sync},
		"health": map[string]any{"status": health},
		"operationState": map[string]any{
			"phase": phase, "message": message},
	}
}

const argoSyncError = "one or more objects failed to apply, reason: " +
	"Deployment.apps \"orders\" is invalid: spec.selector: field is " +
	"immutable"

func argoSyncFails() scenario {
	return scenario{
		expect: expectation{
			Name: "argo-cd-sync-fails",
			Description: "An Argo CD sync fails to apply; the workload " +
				"still serves. The Application is reported.",
			Root: "application.argoproj.io/argocd/shop", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"deployment/shop/orders"},
			Tail:         duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			helmWorkload(c, "orders")
			c.list(argoApp(c, "orders", argoStatus(
				"Synced", "Healthy", "Succeeded", "")))
			c.after(2 * time.Minute)
			status := argoStatus("OutOfSync", "Healthy", "Failed",
				argoSyncError)
			status["conditions"] = []any{map[string]any{
				"type":               "SyncError",
				"message":            "Failed sync attempt: " + argoSyncError,
				"lastTransitionTime": c.now.UTC().Format(time.RFC3339),
			}}
			c.update(argoApp(c, "orders", status))
		},
	}
}

func argoDegradedFollowsWorkload() scenario {
	return scenario{
		expect: expectation{
			Name: "argo-cd-degraded-app-follows-workload",
			Description: "A synced rollout crash-loops and its Argo CD " +
				"Application turns Degraded: one incident, at the " +
				"workload.",
			Root: "deployment/shop/orders", Tier: "notify",
			MaxMessages: 3, MustNotBlame: []string{"node//n1",
				"application.argoproj.io/argocd/shop"},
			Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			w := helmWorkload(c, "orders")
			c.list(argoApp(c, "orders", argoStatus(
				"Synced", "Healthy", "Succeeded", "")))
			c.after(2 * time.Minute)
			rolloutCrash(c, w, "orders")
			c.update(argoApp(c, "orders", argoStatus(
				"Synced", "Degraded", "Succeeded", "")))
		},
	}
}

// argoAppAtWork: drift, a rollout in progress, a retried operation, a
// suspended and a missing resource are all normal.
func argoAppAtWork() scenario {
	return scenario{
		expect: expectation{
			Name: "argo-cd-app-at-work-quiet",
			Description: "An Argo CD Application is OutOfSync, " +
				"Progressing with a retrying operation, then " +
				"Suspended and Missing: nothing fails.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			helmWorkload(c, "orders")
			c.list(argoApp(c, "orders", argoStatus("OutOfSync",
				"Progressing", "Running",
				"one or more objects failed to apply. Retrying #2")))
			c.after(10 * time.Minute)
			c.update(argoApp(c, "orders", argoStatus(
				"OutOfSync", "Suspended", "Succeeded", "")))
			c.after(10 * time.Minute)
			c.update(argoApp(c, "orders", argoStatus(
				"OutOfSync", "Missing", "Succeeded", "")))
		},
	}
}

// fluxRelease is HelmRelease shop/<name>, which installs a chart of
// HelmRepository flux-system/charts, with a Ready condition.
func fluxRelease(
	c *cluster, name, status, reason, message string,
) *unstructured.Unstructured {
	u := g17Obj(c, "helm.toolkit.fluxcd.io/v2", "HelmRelease", "shop",
		name, map[string]any{"spec": map[string]any{
			"releaseName": c.n(name),
			"chart": map[string]any{"spec": map[string]any{
				"sourceRef": map[string]any{"kind": "HelmRepository",
					"name":      c.n("charts"),
					"namespace": c.n("flux-system")}}}}})
	clusterCondition(u, "Ready", status, reason, message, c.now)
	return u
}

func fluxRepository(
	c *cluster, status, reason, message string,
) *unstructured.Unstructured {
	u := g17Obj(c, "source.toolkit.fluxcd.io/v1", "HelmRepository",
		"flux-system", "charts", map[string]any{})
	clusterCondition(u, "Ready", status, reason, message, c.now)
	return u
}

func fluxReleaseSourceFails() scenario {
	return scenario{
		expect: expectation{
			Name: "flux-helmrelease-source-fails",
			Description: "A HelmRepository cannot be fetched and the " +
				"HelmRelease that needs its chart fails: one incident, " +
				"at the source.",
			Root: "helmrepository.source.toolkit.fluxcd.io/" +
				"flux-system/charts",
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{
				"helmrelease.helm.toolkit.fluxcd.io/shop/orders"},
			Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			helmWorkload(c, "orders")
			c.list(fluxRepository(c, "True", "Succeeded", "stored"),
				fluxRelease(c, "orders", "True", "UpgradeSucceeded", "ok"))
			c.after(2 * time.Minute)
			c.update(fluxRepository(c, "False", "IndexationFailed",
				"failed to fetch index: 401 Unauthorized"))
			c.update(fluxRelease(c, "orders", "False", "ArtifactFailed",
				"HelmChart is not ready: failed to fetch index"))
		},
	}
}

// fluxReleaseFollowsWorkload: the upgrade's wait runs out because the
// new pods crash; Helm and Flux both say failed.
func fluxReleaseFollowsWorkload() scenario {
	return scenario{
		expect: expectation{
			Name: "flux-helmrelease-follows-workload",
			Description: "A Flux upgrade times out on crash-looping " +
				"pods: the HelmRelease, its release and the workload " +
				"are one incident.",
			Root: "helmrelease/shop/orders", Tier: "notify",
			MaxMessages: 3, MustNotBlame: []string{"node//n1",
				"helmrelease.helm.toolkit.fluxcd.io/shop/orders"},
			Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			w := helmWorkload(c, "orders")
			c.list(fluxRepository(c, "True", "Succeeded", "stored"),
				fluxRelease(c, "orders", "True", "UpgradeSucceeded", "ok"))
			c.after(2 * time.Minute)
			began := c.now
			rolloutStart(c, w, "orders")
			c.after(20 * time.Second)
			helmRevisionsAt(c, "shop", "orders", began, c.now,
				upgradeTo("failed")...)
			c.update(fluxRelease(c, "orders", "False", "UpgradeFailed",
				"Helm upgrade failed: context deadline exceeded"))
			crashOn(c, w)
		},
	}
}

func fluxReleaseReconciling() scenario {
	return scenario{
		expect: expectation{
			Name: "flux-helmrelease-reconciling-quiet",
			Description: "A HelmRelease is Ready=Unknown while Helm " +
				"upgrades, then succeeds.",
			Quiet: true, Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			helmWorkload(c, "orders")
			c.list(fluxRepository(c, "True", "Succeeded", "stored"),
				fluxRelease(c, "orders", "Unknown", "Progressing",
					"Running 'upgrade' action with timeout of 5m0s"))
			c.after(4 * time.Minute)
			c.update(fluxRelease(c, "orders", "True", "UpgradeSucceeded",
				"Helm upgrade succeeded"))
		},
	}
}
