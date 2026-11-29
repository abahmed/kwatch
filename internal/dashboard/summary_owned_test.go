package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A same-named object of another kind is not the workload's own
// without a relation; with one, its own autoscaler is.
func TestOwnedNameFollowsRelations(t *testing.T) {
	serviceA := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	hpa := inventory.CoreID(kube.KindHPA, "shop", "service-a")
	cm := inventory.CoreID(kube.KindConfigMap, "shop", "service-a-settings")
	pod := inventory.CoreID(kube.KindPod, "shop", "service-a-7d-a")
	p := incident.Incident{Root: serviceA}
	assert.False(t, ownedName(p, serviceA, hpa))
	assert.False(t, ownedName(p, serviceA, cm))
	assert.True(t, ownedName(p, serviceA, pod))
	p.Belongs = incident.Belongs{hpa: serviceA}
	assert.True(t, ownedName(p, serviceA, hpa))
	p.Members = map[detection.Key]detection.Finding{
		{Entity: cm}: {Entity: cm}}
	assert.False(t, failsOnItsOwn(p, serviceA),
		"a ConfigMap named after service-a is not service-a failing on its own")
}
