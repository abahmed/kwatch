package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// An init container that exits after minutes of retrying a Service
// whose only pod cannot pull its image is the backend's failure at every
// look, its exit too. For a few seconds the exit is its pod's only
// failure; when the backend's image pull is retried at that moment,
// nothing else holds the caller in the backend's incident, so the exit
// itself must be explained by the backend, or the caller is paged on
// its own with no cause found.
func TestInitExitStaysWithUnpullableBackend(t *testing.T) {
	result := replayNamed(t, "init-fetch-from-unpullable-backend")

	for i, d := range result.Decisions {
		assert.NotEqual(t, "deployment/shop/api", d.Incident.Root.String(),
			"decision %d at %s: %s", i, result.Times[i].Format("15:04"),
			d.Reason)
	}
	assert.LessOrEqual(t, len(result.Messages), 5)
}
