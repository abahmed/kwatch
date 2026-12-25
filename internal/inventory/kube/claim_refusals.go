package kube

import (
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A volume claim a quota has no room for is refused when it is created
// and leaves no object and no event. Two facts remain: the quota's
// storage limit, and the API server's count of refused creates.
const (
	// AttrQuotaStorageHard and AttrQuotaStorageUsed are the bytes a
	// ResourceQuota lets the claims of its namespace request, and what
	// they request now.
	AttrQuotaStorageHard = "quota.storage.hard.bytes"
	AttrQuotaStorageUsed = "quota.storage.used.bytes"
	// AttrClaimRefusedAt is when the API server last counted a refused
	// create of a claim, in any namespace.
	AttrClaimRefusedAt = "api.claim.refused.at"
)

// addQuotaStorage records a quota's requests.storage.
func addQuotaStorage(
	attrs map[string]inventory.Value, quota *corev1.ResourceQuota,
) {
	hard, ok := quota.Status.Hard[corev1.ResourceRequestsStorage]
	if !ok {
		return
	}
	used := quota.Status.Used[corev1.ResourceRequestsStorage]
	attrs[AttrQuotaStorageHard] = inventory.Number(
		hard.AsApproximateFloat64())
	attrs[AttrQuotaStorageUsed] = inventory.Number(
		used.AsApproximateFloat64())
}

// claimRefusals records when the claim creates the API server process
// refused (403) last rose. The time is kept between rounds.
func (p *Prober) claimRefusals(
	body []byte, process string, attrs map[string]inventory.Value,
	now time.Time,
) {
	refused := 0.0
	forEachMetric(body, "apiserver_request_total", func(
		labels map[string]string, value float64,
	) {
		if labels["code"] == "403" && labels["verb"] == "POST" &&
			labels["resource"] == "persistentvolumeclaims" {
			refused += value
		}
	})
	rate, ok := p.rates.rate("api/claims-refused/"+process, now, refused)
	if ok && rate > 0 {
		p.claimRefusedAt = now
	}
	if !p.claimRefusedAt.IsZero() {
		attrs[AttrClaimRefusedAt] = inventory.Time(p.claimRefusedAt)
	}
}
