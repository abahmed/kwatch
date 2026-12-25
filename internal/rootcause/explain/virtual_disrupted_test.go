package explain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var experimentID = inventory.NewEntityID(
	"chaos-mesh.org", "networkchaos", "shop", "delay")

// disrupted is a crashing pod an experiment created at minute 1 acts on;
// the pod fails since minute failsAt.
func disrupted(f *fixture, failsAt int) inventory.EntityID {
	pod := f.workload("shop", "api", 1)[0]
	f.add(experimentID)
	f.attrs(experimentID, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(t0.Add(30 * time.Minute))})
	f.relate(experimentID, inventory.Disrupts, pod)
	f.fail(containerOf(pod), "CrashLoop", failingH, failsAt, "")
	f.now = t0.Add(40 * time.Minute)
	return containerOf(pod)
}

var purposeRowCases = []rowCase{
	{row: RuleDisruptedOnPurpose, want: experimentID.String(),
		build: func(f *fixture) inventory.EntityID {
			return disrupted(f, 31)
		}},
}

func TestAnExperimentStartedAfterTheFailureIsNotItsCause(t *testing.T) {
	f := newFixture(t)
	id := disrupted(f, 5)

	c, ok := f.explain().CauseOf(id)

	assert.False(t, ok && c.Root == experimentID, c.Root)
}
