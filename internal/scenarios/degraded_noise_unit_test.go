package scenarios

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The noise families carry no edit of a workload's own labels or
// annotations because the product records none. Should it start to,
// this fails and the family needs that edit.
func TestWorkloadMetadataEditRecordsNoChange(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	c := newCluster(start, "")
	w := c.deployment("shop", "api", "registry.example.com/api:1", 1)
	c.list(w.deployment)
	listed := len(c.entries)
	c.after(time.Minute)
	next := w.deployment.DeepCopy()
	next.ResourceVersion = "2"
	next.Labels = map[string]string{"team": "payments"}
	next.Annotations = map[string]string{"note": "reviewed"}
	c.update(next)
	for _, en := range c.entries[listed:] {
		if en.Observation.Kind == inventory.Changed {
			t.Errorf("recorded a change: %+v", en.Observation.Change)
		}
	}
}
