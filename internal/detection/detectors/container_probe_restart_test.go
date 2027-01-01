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

// probeRestartID is the container of probeRestartModel.
var probeRestartID = kube.ContainerID("default", "app", "main")

// probeRestartModel is a running pod whose container is not ready and
// has failed its readiness probe count times, the last time at last.
// The pod and its container are listed at listed; clocks, when set, are
// the saved clocks of an earlier run.
func probeRestartModel(
	listed, last time.Time, count int, clocks []inventory.EntityClock,
) *inventory.Model {
	model := newTestModel()
	if clocks != nil {
		model.RestoreClocks(clocks, listed.Add(time.Minute))
	}
	pod := inventory.EntityID{Kind: kube.KindPod, Namespace: "default",
		Name: "app"}
	model.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: listed, Entity: pod, UID: "pod-uid",
		Attributes: map[string]inventory.Value{
			kube.AttrPhase: inventory.Text("Running")}})
	observeEntity(model, probeRestartID, listed,
		map[string]inventory.Value{
			kube.AttrState: inventory.Text("running"),
			kube.AttrReady: inventory.Bool(false),
			kube.AttrStartedAt: inventory.Time(
				podNodeNow.Add(-24 * time.Hour)),
		})
	relateEntity(model, probeRestartID, inventory.PartOf, pod)
	noteEntity(model, probeRestartID, "Unhealthy", "Readiness probe "+
		"failed: HTTP probe failed with statuscode: 503", count, last)
	return model
}

// A container that fails its readiness probe for hours keeps the start
// of its failure across a restart. The restart lists the kubelet's event
// again, and its note begins at the event's last sighting: read from the
// newest event, a failure of hours would begin at the restart, and the
// workloads that began failing with it, with the same error, would no
// longer count as one outage (a failure signature needs failures that
// began together).
func TestProbeFailureKeepsItsStartAcrossARestart(t *testing.T) {
	began := podNodeNow.Add(-3 * time.Hour)
	before := probeRestartModel(began.Add(-time.Hour), began, 3, nil)
	r := detection.NewRegistry(nil, Container{})
	found := r.Evaluate(before, began, probeRestartID).Findings
	require.Len(t, found, 1)
	assert.Equal(t, reasons.ReadinessProbeFailed, found[0].Reason)
	assert.Equal(t, began, found[0].Since)

	onsets := r.ExportOnsets()
	clocks := before.ExportClocks(
		[]inventory.EntityID{probeRestartID}, time.Time{})
	last := podNodeNow.Add(-4 * time.Minute)
	after := probeRestartModel(podNodeNow, last, 1233, clocks)
	restarted := detection.NewRegistry(nil, Container{})
	restarted.RestoreOnsets(onsets)
	found = restarted.Evaluate(after, podNodeNow, probeRestartID).Findings
	require.Len(t, found, 1)
	assert.Equal(t, began, found[0].Since,
		"the failure begins when it began, not at the restart")
}

// Without a saved start, as on a first run, the failure begins at the
// newest event that shows it.
func TestProbeFailureWithoutSavedStartBeginsAtItsEvent(t *testing.T) {
	last := podNodeNow.Add(-4 * time.Minute)
	model := probeRestartModel(podNodeNow, last, 1233, nil)
	r := detection.NewRegistry(nil, Container{})
	found := r.Evaluate(model, podNodeNow, probeRestartID).Findings
	require.Len(t, found, 1)
	assert.Equal(t, last, found[0].Since)
}

// A raised probe failure is no wait: the registry does not report the
// container as watched (detection.Registry.Watching), so a restored
// incident whose former member it is leaves the restore grace once
// its model is rebuilt, instead of waiting for a finding that is
// already raised.
func TestRaisedProbeFailureIsNoWait(t *testing.T) {
	last := podNodeNow.Add(-4 * time.Minute)
	model := probeRestartModel(podNodeNow, last, 1233, nil)
	r := detection.NewRegistry(nil, Container{})
	found := r.Evaluate(model, podNodeNow, probeRestartID).Findings
	require.Len(t, found, 1)
	assert.False(t, r.Watching(probeRestartID))
}
