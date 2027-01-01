package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// throttledContainer is a container of pod api-1 on node n1, throttled
// 70% of the time for minutes 0 to 12.
func throttledContainer(
	r *detection.Registry,
) (*inventory.Model, inventory.EntityID, inventory.EntityID) {
	m := newTestModel()
	node := newID(kube.KindNode, "", "n1")
	pod := newID(kube.KindPod, "ns", "api-1")
	c := newID(kube.KindContainer, "ns", "api-1/app")
	put(m, node, t0, map[string]inventory.Value{
		kube.AttrKubeletFailures: inventory.Number(0)})
	put(m, pod, t0, map[string]inventory.Value{
		kube.AttrPhase: inventory.Text("Running")})
	link(m, pod, inventory.RunsOn, node)
	link(m, c, inventory.PartOf, pod)
	for minute := 0; minute <= 12; minute++ {
		at := t0.Add(time.Duration(minute) * time.Minute)
		m.Apply(inventory.Observation{Kind: inventory.Observed,
			Source: kube.StatsSource, At: at, Entity: c,
			Attributes: map[string]inventory.Value{
				kube.AttrThrottledPct: inventory.Number(70)}})
		r.Evaluate(m, at, c)
	}
	return m, node, c
}

// clearReadings is the poller clearing the container's readings at.
func clearReadings(m *inventory.Model, c inventory.EntityID, at time.Time) {
	m.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: kube.StatsSource, At: at, Entity: c})
}

// A container throttled for minutes stays reported when the poller
// clears its readings because its node's kubelet stopped answering, up
// to the hold's end.
func TestThrottleHeldWhileKubeletBlind(t *testing.T) {
	r := detection.NewRegistry(nil, ContainerResources{})
	m, node, c := throttledContainer(r)
	at := t0.Add(14 * time.Minute)
	put(m, node, at, map[string]inventory.Value{
		kube.AttrKubeletFailures: inventory.Number(3)})
	clearReadings(m, c, at)

	held := r.Evaluate(m, at, c)
	require.Len(t, held.Findings, 1)
	assert.Equal(t, reasons.ContainerCPUThrottled, held.Findings[0].Reason)
	assert.Equal(t, detection.Warning, held.Findings[0].Severity)
	assert.Equal(t, usageHoldMax+time.Nanosecond, held.RecheckAfter)

	assert.Len(t, r.Evaluate(m, at.Add(usageHoldMax), c).Findings, 1)
	assert.Empty(t, r.Evaluate(m,
		at.Add(usageHoldMax+time.Minute), c).Findings, "the hold ends")
}

// Readings that go while the kubelet answers end the finding at once:
// the container itself stopped reporting.
func TestThrottleEndsWhenKubeletAnswers(t *testing.T) {
	r := detection.NewRegistry(nil, ContainerResources{})
	m, _, c := throttledContainer(r)
	at := t0.Add(14 * time.Minute)
	clearReadings(m, c, at)

	assert.Empty(t, r.Evaluate(m, at, c).Findings)
}
