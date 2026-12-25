package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestClaimQuotaIsReadOnlyForAMissingClaim(t *testing.T) {
	at := time.Date(2026, 1, 1, 7, 2, 0, 0, time.UTC)
	m := inventory.NewModel(inventory.Options{})
	put := func(id inventory.EntityID, attrs map[string]inventory.Value) {
		_, err := m.Apply(inventory.Observation{Kind: inventory.Observed,
			Source: "test", At: at, Entity: id, Attributes: attrs})
		require.NoError(t, err)
	}
	claim := inventory.CoreID(kube.KindPVC, "shop", "data")
	p := Incident{Cause: &rootcause.CauseRecord{Root: claim}}
	assert.Nil(t, ClaimQuotaOf(m, p), "no quota")
	put(inventory.CoreID(kube.KindQuota, "shop", "cpu"), nil)
	assert.Nil(t, ClaimQuotaOf(m, p), "a quota on something else")

	put(inventory.CoreID(kube.KindQuota, "shop", "storage"),
		map[string]inventory.Value{
			kube.AttrQuotaStorageHard: inventory.Number(4 << 30),
			kube.AttrQuotaStorageUsed: inventory.Number(3 << 30)})
	put(kube.APIServer, map[string]inventory.Value{
		kube.AttrClaimRefusedAt: inventory.Time(at)})
	got := ClaimQuotaOf(m, p)
	require.NotNil(t, got)
	assert.True(t, got.RefusedAt.Equal(at))
	got.RefusedAt = at
	assert.Equal(t, &ClaimQuota{Claim: "data", Quota: "storage",
		Hard: 4 << 30, Used: 3 << 30, RefusedAt: at}, got)

	put(claim, nil)
	assert.Nil(t, ClaimQuotaOf(m, p), "the claim exists")
}
