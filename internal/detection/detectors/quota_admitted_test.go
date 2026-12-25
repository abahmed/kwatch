package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// refusedQuota is the quota "compute" and a ReplicaSet refused by it at
// t0, with no pod yet.
func refusedQuota(m *inventory.Model) (quota, rs inventory.EntityID) {
	quota = newID(kube.KindQuota, "shop", "compute")
	rs = newID(kube.KindReplicaSet, "shop", "api-1")
	put(m, quota, t0, nil)
	put(m, rs, t0, nil)
	noteEntity(m, rs, "FailedCreate", quotaFailedCreate, 1, t0)
	return quota, rs
}

// A quota that refused a create is why pods are missing only until the
// controller's retry is admitted.
func TestQuotaRefusalEndsWhenTheRetryIsAdmitted(t *testing.T) {
	m := newTestModel()
	quota, rs := refusedQuota(m)
	now := t0.Add(2 * time.Minute)

	got := evaluate(Quota{}, m, now, quota, nil)
	require.Len(t, got.Findings, 1)
	assert.Equal(t, reasons.ResourceQuotaExhausted, got.Findings[0].Reason)

	pod := newID(kube.KindPod, "shop", "api-1-b")
	put(m, pod, t0.Add(30*time.Second), map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(t0.Add(30 * time.Second))})
	link(m, pod, inventory.OwnedBy, rs)

	assert.Empty(t, evaluate(Quota{}, m, now, quota, nil).Findings)
}

// A pod created before the refusal was not admitted by the retry.
func TestQuotaRefusalStaysAfterAnOlderPod(t *testing.T) {
	m := newTestModel()
	quota, rs := refusedQuota(m)
	pod := newID(kube.KindPod, "shop", "api-1-a")
	put(m, pod, t0, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(t0.Add(-time.Minute))})
	link(m, pod, inventory.OwnedBy, rs)

	got := evaluate(Quota{}, m, t0.Add(2*time.Minute), quota, nil)

	assert.Len(t, got.Findings, 1)
}

// The events of a refusal expire; the workload's own condition says it for
// as long as it lasts.
func TestQuotaRefusalOutlivesItsEvents(t *testing.T) {
	m := newTestModel()
	quota := newID(kube.KindQuota, "shop", "compute")
	put(m, quota, t0, nil)
	key := kube.ConditionKey("ReplicaFailure")
	for message, want := range map[string]int{quotaFailedCreate: 1,
		"pods is forbidden: no service account": 0} {
		rs := newID(kube.KindReplicaSet, "shop", "api-1")
		put(m, rs, t0, map[string]inventory.Value{
			key:              inventory.Text("True"),
			key + ".reason":  inventory.Text("FailedCreate"),
			key + ".message": inventory.Text(message)})

		got := evaluate(Quota{}, m, t0.Add(3*time.Hour), quota, nil)
		assert.Len(t, got.Findings, want, message)
	}
}
