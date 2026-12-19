package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A node Karpenter nominated for the pod failed to launch: the pod is
// not waiting for a node any more, and the cloud's error is quoted.
func TestAutoscalerNominatedNodeFailedToLaunch(t *testing.T) {
	tests := []struct {
		name   string
		notes  [][2]string
		age    time.Duration
		want   string
		quoted string
	}{
		{"launch failure after a nomination", [][2]string{
			{kube.ReasonNominated, "Pod should schedule on: nodeclaim/a"},
			{"InsufficientCapacityError", "NodeClaim a nominated for " +
				"this pod failed to launch: no capacity"}},
			time.Minute, detection.AutoscalerBlocked,
			"NodeClaim a nominated for this pod failed to launch: " +
				"no capacity"},
		// Negative case: an old failure is not the latest word once a
		// fresh nomination follows it.
		{"nomination after the failure", [][2]string{
			{"InsufficientCapacityError", "failed to launch"},
			{kube.ReasonNominated, "Pod should schedule on: nodeclaim/b"}},
			time.Minute, detection.AutoscalerAdding,
			"Pod should schedule on: nodeclaim/b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel()
			pod := fitPending(m, "p", 1000, kube.SchedulingSpec{})
			at := podNodeNow.Add(-tt.age)
			for i, n := range tt.notes {
				scaleNote(m, pod, n[0], n[1],
					at.Add(time.Duration(i)*time.Second))
			}
			ev := fitOf(t, m, pod)
			assert.Equal(t, []string{tt.want},
				fitLines(ev, detection.EvidenceAutoscaler))
			assert.Equal(t, []string{tt.quoted},
				fitLines(ev, detection.EvidenceAutoscalerSays))
		})
	}
}
