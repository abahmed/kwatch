package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A claim that still waits is news only while nobody was told that its
// volume cannot be made.
func TestClaimStillWaitingRepeatsAFailedProvisioning(t *testing.T) {
	claim := inventory.CoreID(kube.KindPVC, "shop", "shared")
	p := &Incident{Root: claim,
		Members: map[detection.Key]detection.Finding{}}
	assert.False(t, restated(p, reasons.PersistentVolumeClaim))

	f := detection.Finding{Entity: claim,
		Reason: reasons.ProvisioningFailed}
	p.Members[f.Key()] = f
	assert.True(t, restated(p, reasons.PersistentVolumeClaim))
}
