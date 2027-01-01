package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// restartedAfterRun is a container of a 60-day-old pod with three
// restarts over its life that has just crashed after a run of run and
// was restarted at once.
func restartedAfterRun(
	run time.Duration,
) (*inventory.Model, inventory.EntityID) {
	m := newTestModel()
	pod := newID(kube.KindPod, "default", "api-1")
	put(m, pod, t0, map[string]inventory.Value{
		kube.AttrPhase:     inventory.Text("Running"),
		kube.AttrCreated:   inventory.Time(t0.Add(-60 * 24 * time.Hour)),
		kube.AttrStartTime: inventory.Time(t0.Add(-60 * 24 * time.Hour)),
	})
	c := newID(kube.KindContainer, "default", "api-1/app")
	crash := t0.Add(-5 * time.Second)
	put(m, c, t0, map[string]inventory.Value{
		kube.AttrState:        inventory.Text("running"),
		kube.AttrRestarts:     inventory.Number(3),
		kube.AttrLastReason:   inventory.Text("Error"),
		kube.AttrLastExitCode: inventory.Number(2),
		kube.AttrLastStarted:  inventory.Time(crash.Add(-run)),
		kube.AttrLastFinished: inventory.Time(crash),
		kube.AttrStartedAt:    inventory.Time(crash.Add(time.Second)),
	})
	link(m, c, inventory.PartOf, pod)
	return m, c
}

// One crash after a 20-day run is no crash loop: the kubelet reset the
// back-off long ago and restarted the container at once. The restart
// count is the pod's lifetime count.
func TestSingleCrashAfterLongRunIsNoCrashLoop(t *testing.T) {
	m, c := restartedAfterRun(20 * 24 * time.Hour)
	reg := detection.NewRegistry(nil, Container{})
	for _, after := range []time.Duration{0, time.Minute, 4 * time.Minute} {
		assert.Empty(t, reg.Evaluate(m, t0.Add(after), c).Findings,
			"+%v", after)
	}
}

// A crash after a short run is part of a loop and is still reported.
func TestCrashAfterShortRunIsACrashLoop(t *testing.T) {
	m, c := restartedAfterRun(20 * time.Second)
	reg := detection.NewRegistry(nil, Container{})
	assert.NotEmpty(t, reg.Evaluate(m, t0, c).Findings)
}
