package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// That a release restarts more than the one before is news, except when
// a failing container of the incident already said so.
func TestReleaseRestartsAreNoNewsBesideAFailingContainer(t *testing.T) {
	workload := inventory.CoreID(kube.KindDeployment, "shop", "api")
	p := &Incident{Root: workload,
		Members: map[detection.Key]detection.Finding{}}
	assert.False(t, restated(p, reasons.ReleaseRegression))

	container := kube.ContainerID("shop", "api-1", "app")
	p.Members[detection.Key{Entity: container,
		Reason: reasons.CrashLoopBackOff}] = detection.Finding{
		Entity: container, Reason: reasons.CrashLoopBackOff}
	assert.True(t, restated(p, reasons.ReleaseRegression))
}
