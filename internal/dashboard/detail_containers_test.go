package dashboard

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The root's own container is listed even when its callers have more
// containers than the list holds, all of them restarted more: a
// builder that cannot pull its image never restarted.
func TestContainersListTheRootsOwnFirst(t *testing.T) {
	m := inventory.NewModel(inventory.Options{})
	apply := func(o inventory.Observation) {
		o.Source, o.At = "test", roundAt
		_, err := m.Apply(o)
		require.NoError(t, err)
	}
	root := inventory.CoreID(kube.KindDeployment, "shop", "web-builder")
	p := summaryIncident()
	p.Root = root
	p.Members = map[detection.Key]detection.Finding{}
	addContainer := func(pod, name string, restarts float64,
		mode detection.Mode) {
		podID := inventory.CoreID(kube.KindPod, "shop", pod)
		id := kube.ContainerID("shop", pod, name)
		apply(inventory.Observation{Kind: inventory.Observed, Entity: id,
			Attributes: map[string]inventory.Value{
				kube.AttrRestarts: inventory.Number(restarts)}})
		apply(inventory.Observation{Kind: inventory.Related, Entity: id,
			Relation: inventory.PartOf,
			Targets:  []inventory.EntityID{podID}})
		f := detection.Finding{Entity: id, Mode: mode, Reason: string(mode)}
		p.Members[f.Key()] = f
	}
	for i := range maxContainers + 2 {
		addContainer(fmt.Sprintf("api-%d", i), "fetch", 50,
			detection.ModeCrashLoop)
	}
	addContainer("web-builder-7f-a", "app", 0, detection.ModeImagePull)

	rows, cut := containersOf(m, p)

	require.Len(t, rows, maxContainers)
	assert.Equal(t, "web-builder-7f-a", rows[0].Pod)
	assert.Equal(t, 3, cut)
}
