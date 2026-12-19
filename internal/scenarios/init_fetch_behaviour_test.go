package scenarios

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// The builder's pull alternates ErrImagePull and ImagePullBackOff with
// gaps in which no pull failure shows, so the failing finding the
// caller's wait hangs on lapses again and again. The cause told stays
// the builder Deployment: it is noted once, when the backend's failure
// is first seen behind the caller's, and each lapse after it changes
// nothing.
func TestBackendPullLapsesDoNotSwingTheCause(t *testing.T) {
	result := replayNamed(t, "init-fetch-backend-pull-flaps")

	changes := 0
	for _, p := range result.Incidents {
		for _, e := range p.Timeline {
			if strings.HasPrefix(e.Text, "cause changed") {
				changes++
				assert.Contains(t, e.Text, "new evidence")
			}
		}
		if p.Root.String() == "deployment/shop/builder" {
			require.NotNil(t, p.Cause)
			assert.Equal(t, "called-service-backends-failing", p.Cause.Rule)
		}
	}
	assert.LessOrEqual(t, changes, 1)
}
