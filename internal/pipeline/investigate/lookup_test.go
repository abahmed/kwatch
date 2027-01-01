package investigate

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// builderIncident is a builder Deployment whose one pod cannot pull
// its image, blamed for three caller pods of api that sort before it.
func builderIncident(t *testing.T) (inventory.Reader, incident.Incident) {
	t.Helper()
	builder := inventory.CoreID(kube.KindDeployment, "shop", "web-builder")
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "web-builder-7f")
	pod := inventory.CoreID(kube.KindPod, "shop", "web-builder-7f-a")
	container := kube.ContainerID("shop", pod.Name, "app")
	obs := []inventory.Observation{
		observed(pod, map[string]inventory.Value{
			kube.AttrPhase: text("Pending")}),
		related(rs, inventory.OwnedBy, builder),
		related(pod, inventory.OwnedBy, rs),
		related(container, inventory.PartOf, pod),
	}
	p := incidentOf(builder, finding(container, "ImagePull"))
	for _, name := range []string{"api-1", "api-2", "api-3"} {
		caller := inventory.CoreID(kube.KindPod, "shop", name)
		fetch := kube.ContainerID("shop", name, "fetch")
		obs = append(obs, observed(caller, map[string]inventory.Value{
			kube.AttrPhase: text("Pending")}),
			related(fetch, inventory.PartOf, caller))
		f := finding(fetch, "CrashLoop")
		p.Members[f.Key()] = f
	}
	return testModel(t, obs...), p
}

// The root's own pod is read before the callers it fails, with room
// left for them: its state is the cause's.
func TestIncidentPodsReadTheRootsOwnPodFirst(t *testing.T) {
	model, p := builderIncident(t)

	assert.Equal(t, []inventory.EntityID{
		inventory.CoreID(kube.KindPod, "shop", "web-builder-7f-a"),
		inventory.CoreID(kube.KindPod, "shop", "api-1"),
		inventory.CoreID(kube.KindPod, "shop", "api-2"),
	}, incidentPods(model, p))
}

// The pod state the report shows includes the root's own pod.
func TestPodStateShowsTheRootsOwnPod(t *testing.T) {
	model, p := builderIncident(t)

	var subjects []string
	for _, s := range readPodState(t.Context(), Sources{Model: model}, p) {
		subjects = append(subjects, s.Subject)
	}

	assert.Equal(t, []string{"web-builder-7f-a", "api-1", "api-2"},
		subjects)
}

// A root whose pods are not members still has them read.
func TestIncidentPodsReadTheRootsPodsWhenNoneIsAMember(t *testing.T) {
	model, p := builderIncident(t)
	for k, m := range p.Members {
		if m.Mode == "ImagePull" {
			delete(p.Members, k)
		}
	}

	pods := incidentPods(model, p)

	assert.Equal(t, inventory.CoreID(kube.KindPod, "shop",
		"web-builder-7f-a"), pods[0])
	assert.Len(t, pods, 3)
}
