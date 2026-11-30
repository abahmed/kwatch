package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A restored incident whose failure came back to it after the restart
// is live again: when that failure later leaves and returns under
// another root, it recovers as it would have without the restart. The
// handover is only for an incident nothing joined again.
func TestRestoredIncidentAFailureRejoinedIsNotHandedOver(t *testing.T) {
	grace := 2 * time.Minute
	r, svc, noEndpoints := restoredServiceRig(t, grace)
	oldID := r.only().ID
	r.raise(at(10*time.Second), noEndpoints)
	r.tick(at(10 * time.Second))
	r.clear(at(20*time.Second), noEndpoints)
	r.tick(at(20 * time.Second))
	deploy := entity(kube.KindDeployment, "service-a")
	r.cause(svc, deploy, "service-a crash loops")
	r.raise(at(30*time.Second), noEndpoints)

	var resolve *Decision
	for now := 30 * time.Second; now <= time.Hour; now += 10 * time.Second {
		for _, d := range r.tick(at(now)) {
			if d.Action == Resolve && d.Incident.ID == oldID {
				resolve = &d
			}
		}
	}
	require.NotNil(t, resolve, "it recovers and resolves")
	assert.NotEqual(t, ReasonSuperseded, resolve.Reason)
	assert.False(t, resolve.Handover)
}
