package incident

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

// backendRig is scaledRig with no ready replica and a builder
// Deployment that fails on its own, its incident announced first.
type backendRig struct {
	*rig
	pod, deploy, hpa, builder inventory.EntityID
	crash, builderDown        detection.Finding
}

func newBackendRig(t *testing.T) *backendRig {
	t.Helper()
	r, pod, deploy, hpa := scaledRig(t, 0)
	b := &backendRig{rig: r, pod: pod, deploy: deploy, hpa: hpa,
		builder: entity(kube.KindDeployment, "builder")}
	b.crash = sig(pod, reasons.CrashLoopBackOff, detection.Critical)
	b.builderDown = sig(b.builder, reasons.DeploymentUnavailable,
		detection.Critical)
	r.observe(b.builder)
	r.raise(at(0), b.builderDown)
	tickEvery(r, 0, 2*time.Minute)
	require.Equal(t, Open, r.of(b.builder).State)
	return b
}

// callerFails makes the workload's pod crash-loop on its own at at,
// its autoscaler unable to read metrics.
func (b *backendRig) callerFails(when time.Duration) {
	b.raise(at(when), b.crash)
	b.raise(at(when), noMetrics(b.hpa))
	require.Contains(b.t, b.of(b.deploy).Members, noMetrics(b.hpa).Key())
}

// backendFound blames the builder for the pod's crash at at.
func (b *backendRig) backendFound(when time.Duration) {
	b.cause(b.pod, b.builder, "builder has no ready pod")
	b.raise(at(when), b.crash)
}

// The caller was announced on its own before its backend was found.
// When its failure moves to the backend's incident, the autoscaler,
// which only fails because the caller has no ready pod, follows it: the
// caller's incident is left with nothing, closes as moved, and the
// metrics failure is not told as a second outage.
func TestScaledFailureFollowsItsWorkloadToTheRevisedRoot(t *testing.T) {
	b := newBackendRig(t)
	b.callerFails(3 * time.Minute)
	caller := b.idOf(b.deploy)
	tickEvery(b.rig, 3*time.Minute, 6*time.Minute)
	require.Equal(t, Open, b.of(b.deploy).State)

	b.backendFound(8 * time.Minute)
	got := tickEvery(b.rig, 8*time.Minute, 9*time.Minute)

	backend := b.of(b.builder)
	assert.Contains(t, backend.Members, noMetrics(b.hpa).Key())
	assert.Contains(t, backend.Members, b.crash.Key())
	b.m.mu.Lock()
	left := b.m.incidents[caller].Snapshot()
	b.m.mu.Unlock()
	assert.Equal(t, Resolved, left.State)
	assert.Equal(t, backend.ID, left.SupersededBy)
	resolved := false
	for _, d := range got {
		if d.Incident.ID == caller {
			assert.Equal(t, Resolve, d.Action)
			assert.Equal(t, ReasonSuperseded, d.Reason)
			resolved = true
		}
	}
	assert.True(t, resolved, "the caller's incident closed unheard")
}

// Found before the caller's incident was announced, the backend takes
// both failures and the caller's incident ends untold.
func TestScaledFailureLeavesASettlingIncidentWithItsWorkload(t *testing.T) {
	b := newBackendRig(t)
	b.callerFails(3 * time.Minute)
	caller := b.idOf(b.deploy)

	b.backendFound(3*time.Minute + 10*time.Second)
	got := tickEvery(b.rig, 3*time.Minute+10*time.Second, 10*time.Minute)

	assert.Contains(t, b.of(b.builder).Members, noMetrics(b.hpa).Key())
	for _, d := range got {
		assert.NotEqual(t, caller, d.Incident.ID, "%s %s", d.Action,
			d.Reason)
	}
}

// An autoscaler whose workload's failures are explained elsewhere joins
// the incident that holds them, not the incident rooted at the workload
// that holds only another autoscaler's failure.
func TestScaledFailureJoinsTheIncidentHoldingItsWorkload(t *testing.T) {
	b := newBackendRig(t)
	b.cause(b.pod, b.builder, "builder has no ready pod")
	b.raise(at(3*time.Minute), b.crash)
	other := entity(kube.KindHPA, "shop-memory")
	b.relate(other, inventory.Scales, b.deploy)
	b.m.mu.Lock()
	b.m.incident(at(3*time.Minute), b.deploy, noMetrics(other)).
		Members[noMetrics(other).Key()] = noMetrics(other)
	b.m.mu.Unlock()

	b.raise(at(3*time.Minute+time.Second), noMetrics(b.hpa))

	assert.Contains(t, b.of(b.builder).Members, noMetrics(b.hpa).Key())
}
