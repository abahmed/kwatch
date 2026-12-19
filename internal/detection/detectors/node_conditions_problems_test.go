package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
)

// A True node-problem-detector condition is a digest line of its own even
// with no message; a type nobody knows is only advisory, and a False one
// says nothing.
func TestNodeProblemDetectorConditionsAreReadable(t *testing.T) {
	tests := []struct {
		name         string
		conditionTyp string
		status       string
		reported     bool
		advisory     bool
	}{
		{"xfs shutdown", "XfsShutdown", "True", true, false},
		{"fatal hardware error", "CperHardwareErrorFatal", "True",
			true, false},
		{"net device unregister", "FrequentUnregisterNetDevice", "True",
			true, false},
		{"kubelet health check", "KubeletUnhealthy", "True", true, false},
		{"runtime health check", "ContainerRuntimeUnhealthy", "True",
			true, false},
		{"ntp", "NTPProblem", "True", true, false},
		{"kernel deadlock, already known", "KernelDeadlock", "True",
			true, false},
		// Negative cases.
		{"unknown type with no message", "SomethingOdd", "True",
			true, true},
		{"known type, healthy", "KubeletUnhealthy", "False", false, false},
		{"known type, unknown status", "XfsShutdown", "Unknown",
			false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, node := conditionedNode(map[string]string{
				"Ready": "True", tt.conditionTyp: tt.status})
			r := detection.NewRegistry(nil, NewNode(0))

			got := r.Evaluate(m, t0.Add(time.Hour), node)

			if !tt.reported {
				assert.Empty(t, got.Findings)
				return
			}
			require.Len(t, got.Findings, 1)
			assert.Equal(t, tt.advisory, got.Findings[0].Advisory)
		})
	}
}
