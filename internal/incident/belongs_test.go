package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Ownership follows relations, never names: the autoscaler that
// scales service-a is service-a's whatever it is called, and a pod named like
// service-a
// but owned by service-a-admin is service-a-admin's.
func TestBelongsFollowsRelations(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := entity(kube.KindDeployment, "service-a")
	admin := entity(kube.KindDeployment, "service-a-admin")
	hpa := entity(kube.KindHPA, "frontend")
	pod := entity(kube.KindPod, "service-a-admin-5c-x")
	box := entity(kube.KindContainer, "service-a-admin-5c-x/app")
	r.relate(hpa, inventory.Scales, serviceA)
	r.relate(pod, inventory.OwnedBy, admin)
	r.relate(box, inventory.PartOf, pod)
	p := &Incident{Root: serviceA, Members: map[detection.Key]detection.Finding{
		{Entity: hpa}: {Entity: hpa}, {Entity: box}: {Entity: box}}}

	b := belongsOf(r.model, p)

	owned, known := b.Of(serviceA, hpa)
	assert.True(t, owned && known, "its own autoscaler")
	owned, known = b.Of(serviceA, box)
	assert.True(t, known)
	assert.False(t, owned, "named like service-a, owned by service-a-admin")
	owned, _ = b.Of(admin, box)
	assert.True(t, owned)
	_, known = b.Of(serviceA, entity(kube.KindService, "service-a"))
	assert.False(t, known, "not an object of the incident")
}
