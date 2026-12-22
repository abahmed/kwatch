package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A Degraded Application restates its workload; one that also failed
// to sync is a fact of its own.
func TestOnlyADegradedApplicationFollowsItsWorkload(t *testing.T) {
	app := inventory.NewEntityID("argoproj.io", "application", "argocd",
		"shop")
	tests := []struct {
		name, reason, syncError string
		follows                 bool
	}{
		{"degraded", "Degraded", "", true},
		{"failed operation", "Failed", "", false},
		{"sync error", "Degraded", "True", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			pods := f.workload("shop", "api", 1)
			deploy := inventory.CoreID(kube.KindDeployment, "shop", "api")
			f.add(app)
			f.relate(app, inventory.Applies, deploy)
			ready := kube.ConditionKey("Ready")
			f.apply(inventory.Observation{Kind: inventory.Observed, Entity: app,
				Attributes: map[string]inventory.Value{
					ready + kube.AttrConditionReason: inventory.Text(tt.reason),
					kube.ConditionKey("SyncError"):   inventory.Text(tt.syncError),
				}})
			v := newView(f.snapshot())

			effect := containerOf(pods[0])
			assert.Contains(t, v.appliersOf(effect), app)
			assert.Equal(t, tt.follows, v.followsApplied(app, effect))
		})
	}
}
