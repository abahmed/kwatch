package explain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var slowRowCases = []rowCase{
	slowRowCase(kube.SlowCPU, "deployment/shop/api",
		func(f *fixture, pod inventory.EntityID) {
			f.measure(containerOf(pod), kube.AttrThrottledPct, 80)
		}),
	slowRowCase(kube.SlowNode, "node//n1",
		func(f *fixture, _ inventory.EntityID) {
			f.measure(slowNode, kube.AttrIOPSI, 40)
		}),
	slowRowCase(kube.SlowRelease, "deployment/shop/api",
		func(f *fixture, _ inventory.EntityID) {
			f.measure(slowNode, kube.AttrFSUsedPct, 40)
			slowReleased(f)
		}),
}

func slowReleased(f *fixture) {
	f.model.RestoreChanges([]inventory.Change{{
		Entity: inventory.CoreID(kube.KindDeployment, "shop", "api"),
		At:     t0, Fields: []inventory.FieldChange{{
			Path: "template.image", After: "api:2"}},
	}})
}

var slowNode = inventory.CoreID(kube.KindNode, "", "n1")

// measure observes one numeric reading of id.
func (f *fixture) measure(id inventory.EntityID, attr string, v float64) {
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: id,
		Attributes: map[string]inventory.Value{attr: inventory.Number(v)}})
}

// slowRowCase is a slow Service with two pods on n1 and one fact read
// beside them.
func slowRowCase(
	kind, want string, fact func(*fixture, inventory.EntityID),
) rowCase {
	return rowCase{row: "slow-" + kind, want: want,
		build: func(f *fixture) inventory.EntityID {
			f.nodes("a", "n1")
			service := inventory.CoreID(kube.KindService, "shop", "api")
			f.apply(inventory.Observation{Kind: inventory.Observed,
				Entity: service,
				Attributes: map[string]inventory.Value{
					kube.AttrSelector: inventory.Text("app=api"),
					kube.AttrLatencySlowSince: inventory.Time(
						t0.Add(2 * time.Minute)),
				}})
			for _, pod := range f.workload("shop", "api", 2, slowNode) {
				f.apply(inventory.Observation{Kind: inventory.Observed,
					Entity: pod,
					Attributes: map[string]inventory.Value{
						kube.AttrLabels: inventory.Text("app=api")}})
				fact(f, pod)
			}
			f.fail(service, detection.ModeRequestsSlow, failingH, 2, "")
			return service
		}}
}

func TestAReleaseIsNotBlamedWhileItsNodeIsUnread(t *testing.T) {
	f := newFixture(t)
	effect := slowRowCase(kube.SlowReleaseAlone, "",
		func(f *fixture, _ inventory.EntityID) {
			slowReleased(f)
		}).build(f)
	assert.NotContains(t, causes(f.explain()), "deployment/shop/api")
	assert.NotEmpty(t, effect.Name)
}
