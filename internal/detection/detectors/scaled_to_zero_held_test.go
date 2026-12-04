package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// parkedAt puts shop/api at zero with the given latest spec write.
func parkedAt(
	m *inventory.Model, api inventory.EntityID, at, written time.Time,
) {
	put(m, api, at, map[string]inventory.Value{
		kube.AttrReplicas:       inventory.Number(0),
		kube.AttrTemplateLabels: inventory.Text("app=api"),
		kube.AttrSpecWritten:    inventory.Time(written),
	})
}

// A GitOps sync or an operator writing to a workload parked at zero
// moves its latest spec write, but not its scale-down: the finding
// stays, informational and dated as before, instead of vanishing for
// the wait and coming back as news.
func TestWorkloadScaledToZeroKeepsItsDateWhenSomethingElseWrites(
	t *testing.T,
) {
	m, api := zeroShop()
	parked := t0.Add(-48 * time.Hour)
	parkedAt(m, api, t0.Add(-10*time.Minute), parked)
	registry := detection.NewRegistry(nil, Workload{})
	first := registry.Evaluate(m, t0, api)
	require.Len(t, first.Findings, 1)

	written := t0.Add(time.Minute)
	parkedAt(m, api, written, written)
	later := registry.Evaluate(m, written.Add(time.Minute), api)

	require.Len(t, later.Findings, 1, "the finding must not flicker")
	assert.Equal(t, detection.Info, later.Findings[0].Severity)
	assert.True(t, parked.Equal(later.Findings[0].Since),
		later.Findings[0].Since.String())
}

// A new Ingress sending traffic to a workload parked long ago is news:
// it warns, though the scale-down itself is old.
func TestWorkloadScaledToZeroLongAgoWithANewIngressWarns(t *testing.T) {
	m, api := zeroShop()
	parkedAt(m, api, t0.Add(-10*time.Minute), t0.Add(-48*time.Hour))
	created(m, newID(kube.KindIngress, "shop", "service-a"),
		t0.Add(-10*time.Minute))

	got := evaluate(Workload{}, m, t0, api, nil)

	require.Len(t, got.Findings, 1)
	assert.Equal(t, detection.Warning, got.Findings[0].Severity)
	assert.True(t, t0.Add(-10*time.Minute).Equal(got.Findings[0].Since),
		"traffic fails since the Ingress exists")
	assert.Equal(t, scaledToZeroParked-10*time.Minute, got.RecheckAfter)
}

// An Ingress created before the history began changes nothing: the
// workload is still left over.
func TestWorkloadScaledToZeroLongAgoWithAnOldIngressIsInformational(
	t *testing.T,
) {
	m, api := zeroShop()
	parkedAt(m, api, t0.Add(-10*time.Minute), t0.Add(-48*time.Hour))
	created(m, newID(kube.KindIngress, "shop", "service-a"),
		t0.Add(-25*time.Hour))

	got := detectZero(m, api)

	require.Len(t, got, 1)
	assert.Equal(t, detection.Info, got[0].Severity)
}

// created records that the history saw id created at at.
func created(m *inventory.Model, id inventory.EntityID, at time.Time) {
	m.Apply(inventory.Observation{
		Kind: inventory.Changed, Source: "test", At: at, Entity: id,
		Change: inventory.Change{Entity: id, At: at, Created: true},
	})
}
