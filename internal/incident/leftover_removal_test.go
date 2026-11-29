package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// failClosedHook is a validating webhook of the mesh that fails closed
// and calls service, which has no ready pods: a warning of its own.
func failClosedHook(
	r *rig, name string, service inventory.EntityID,
) detection.Finding {
	id := inventory.CoreID(kube.KindValidatingHook, "", name)
	r.observeAttrs(id, map[string]string{
		kube.AttrWebhookNames: "validation.mesh.example.com"})
	r.relate(id, inventory.Serves, service)
	return sig(id, reasons.WebhookNoEndpoints, detection.Warning)
}

// The mesh Deployment was removed: its Service stays without pods, and
// two validators that fail closed still call it. They are the removed
// mesh's leftovers too: one incident, rooted at the gone Deployment,
// at the validators' tier, worded as removed.
func TestFailClosedWebhooksJoinTheirRemovedController(t *testing.T) {
	r := newRig(t, Config{})
	service := meshID(kube.KindService, "mesh-control")
	r.observeAttrs(service, map[string]string{
		kube.AttrSelector: "app=mesh-control"})
	findings := append(meshLeftovers(r),
		failClosedHook(r, "mesh-validator", service),
		failClosedHook(r, "mesh-default-validator", service))

	r.raise(at(0), findings...)

	p := r.only()
	assert.Equal(t, meshID(kube.KindDeployment, "mesh-control"), p.Root)
	assert.Equal(t, 5, p.LeftoverObjects())
	assert.Equal(t, Notify, p.Tier, "the loudest member's tier")
	assert.True(t, p.RootMissing)
}

// While the controller is only stopped (its Deployment is there, at
// zero replicas) a webhook that fails closed keeps its own incident:
// the controller may come back, and what the webhook blocks is news.
func TestFailClosedWebhookOfAStoppedControllerStaysApart(t *testing.T) {
	r := newRig(t, Config{})
	service := meshID(kube.KindService, "mesh-control")
	r.observeAttrs(service, map[string]string{
		kube.AttrSelector: "app=mesh-control"})
	r.observeAttrs(meshID(kube.KindDeployment, "mesh-control"),
		map[string]string{kube.AttrTemplateLabels: "app=mesh-control"})
	injector := inventory.CoreID(kube.KindMutatingWebhook, "", "injector")
	r.observeAttrs(injector, map[string]string{
		kube.AttrWebhookNames: "sidecar.mesh.example.com"})
	low := sig(injector, reasons.WebhookNoEndpoints, detection.Info)
	low.Leftover = meshID(kube.KindDeployment, "mesh-control")
	cert := sig(meshID(kube.KindSecret, "mesh-control-tls"),
		reasons.TLSCertExpired, detection.Warning)
	closed := failClosedHook(r, "mesh-validator", service)

	r.raise(at(0), low, cert, closed)

	p := r.of(closed.Entity)
	assert.Contains(t, p.Members, closed.Key())
	assert.True(t, p.Members[closed.Key()].Leftover.IsZero())
	assert.Equal(t, 2, r.of(low.Leftover).LeftoverObjects())
}

// engineHook is a webhook configuration of a removed policy engine that
// calls service, carrying the engine's installation name.
func engineHook(
	r *rig, name string, service inventory.EntityID,
) detection.Finding {
	id := inventory.CoreID(kube.KindValidatingHook, "", name)
	r.observeAttrs(id, map[string]string{
		kube.AttrWebhookNames: name + ".engine.example.com",
		kube.AttrRelease:      "engine"})
	r.relate(id, inventory.Serves, service)
	f := sig(id, reasons.WebhookBackendNotFound, detection.Info)
	f.Leftover = service
	return f
}

// An engine removed with its namespace left webhooks calling its two
// Services, its release stuck uninstalling in another namespace and
// certificates named after it there: one incident, rooted at the
// release that installed both Services, and the grouping says so.
func TestTwoServicesOfOneReleaseAreOneIncident(t *testing.T) {
	r := newRig(t, Config{})
	cleanup := inventory.CoreID(kube.KindService, "engine-system",
		"engine-cleanup")
	main := inventory.CoreID(kube.KindService, "engine-system",
		"engine-svc")
	release := kube.HelmReleaseID("apps", "engine")
	findings := []detection.Finding{
		engineHook(r, "engine-cleanup-validating", cleanup),
		engineHook(r, "engine-ttl-validating", cleanup),
		engineHook(r, "engine-resource-validating", main),
		engineHook(r, "engine-exception-validating", main),
		sig(release, reasons.HelmReleaseStuck, detection.Info),
		sig(inventory.CoreID(kube.KindSecret, "apps",
			"engine-svc.apps.svc.engine-tls-pair"),
			reasons.TLSCertExpired, detection.Warning),
	}

	r.raise(at(0), findings...)

	p := r.only()
	assert.Equal(t, release, p.Root)
	assert.Equal(t, 6, p.LeftoverObjects())
	g := GroupingOf(r.model, p)
	require.NotNil(t, g)
	assert.Equal(t, "Grouped because all 5 objects were left behind "+
		"by release engine.", g.Text)
}

func TestRootRemovedReadsTheModel(t *testing.T) {
	r := newRig(t, Config{})
	service := meshID(kube.KindService, "svc")
	r.observeAttrs(service, map[string]string{kube.AttrSelector: "app=x"})
	assert.True(t, rootRemoved(r.model, kube.HelmReleaseID("a", "b")))
	assert.True(t, rootRemoved(r.model, meshID(kube.KindDeployment, "x")))
	assert.True(t, rootRemoved(r.model, service), "no workload selects it")
	r.observeAttrs(meshID(kube.KindDeployment, "x"),
		map[string]string{kube.AttrTemplateLabels: "app=x"})
	assert.False(t, rootRemoved(r.model, service))
	assert.False(t, rootRemoved(r.model, meshID(kube.KindDeployment, "x")))
	assert.False(t, rootRemoved(r.model,
		inventory.CoreID(kube.KindNamespace, "", "demo")))
}
