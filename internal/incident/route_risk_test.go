package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The route an incident is announced with names its failures, never a
// configuration risk: providers show and route by those reasons.
func TestAnnouncedRouteNamesNoRisk(t *testing.T) {
	serviceA := entity(kube.KindDeployment, "service-a")
	risk := sig(serviceA, reasons.RiskSingleReplica, detection.Info)
	risk.Advisory = true
	crash := crashSig(entity(kube.KindPod, "service-a-1"))
	p := &Incident{Root: serviceA, Members: map[detection.Key]detection.Finding{
		risk.Key(): risk, crash.Key(): crash}}

	assert.Equal(t, []string{reasons.CrashLoopBackOff},
		routeOf(p).Reasons)
}
