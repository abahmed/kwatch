package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAWorkloadWaitingForAClaimIsNoWiderOutage(t *testing.T) {
	claim := inventory.CoreID(kube.KindPVC, "shop", "data")
	db := inventory.CoreID(kube.KindDeployment, "shop", "db")
	service := inventory.CoreID(kube.KindService, "shop", "db")
	p := &Incident{Root: inventory.CoreID(kube.KindStorageClass, "", "fast"),
		Impact: []inventory.EntityID{claim, db, service}}
	assert.Equal(t, 1, impactSize(p))

	p.Impact = append(p.Impact,
		inventory.CoreID(kube.KindPVC, "shop", "logs"))
	assert.Equal(t, 2, impactSize(p), "a second claim is news")
}
