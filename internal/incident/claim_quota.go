package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ClaimQuota is the storage quota over a volume claim that does not
// exist. It is what the claim would have to fit in, not a proof that the
// quota refused it.
type ClaimQuota struct {
	Claim, Quota string
	// Hard and Used are bytes.
	Hard, Used float64
	// RefusedAt is when the API server last refused to create a claim,
	// zero when it was not seen.
	RefusedAt time.Time
}

// ClaimQuotaOf reads the quota when p is caused by a missing claim. nil
// when the claim exists or no quota limits storage in its namespace.
func ClaimQuotaOf(model inventory.Reader, p Incident) *ClaimQuota {
	if model == nil || p.Cause == nil ||
		p.Cause.Root.Kind != kube.KindPVC || model.Exists(p.Cause.Root) {
		return nil
	}
	claim := p.Cause.Root
	for _, id := range model.EntitiesIn(kube.KindQuota, claim.Namespace) {
		hard, ok := model.Attribute(id, kube.AttrQuotaStorageHard)
		if !ok {
			continue
		}
		out := &ClaimQuota{Claim: claim.Name, Quota: id.Name}
		out.Hard, _ = hard.Value.AsNumber()
		if used, ok := model.Attribute(id,
			kube.AttrQuotaStorageUsed); ok {
			out.Used, _ = used.Value.AsNumber()
		}
		if at, ok := model.Attribute(kube.APIServer,
			kube.AttrClaimRefusedAt); ok {
			out.RefusedAt = at.Value.AsTime()
		}
		return out
	}
	return nil
}
