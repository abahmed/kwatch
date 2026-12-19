package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRemovalTaintNamesTheTool(t *testing.T) {
	tests := []struct {
		name   string
		taints string
		want   string
	}{
		{"cluster autoscaler", "ToBeDeletedByClusterAutoscaler=1700:" +
			"NoSchedule", "Cluster Autoscaler scale-down"},
		{"karpenter", "karpenter.sh/disrupted:NoSchedule",
			"Karpenter disruption"},
		{"karpenter reboot", "karpenter.sh/rebooting:NoSchedule",
			"Karpenter reboot"},
		{"spot notice with an event id", "aws-node-termination-handler/" +
			"spot-itn=abc123:NoSchedule", "spot interruption"},
		{"scheduled maintenance", "aws-node-termination-handler/" +
			"scheduled-maintenance=abc:NoSchedule",
			"AWS scheduled maintenance"},
		{"scale-in", "aws-node-termination-handler/" +
			"asg-lifecycle-termination=abc:NoSchedule",
			"Auto Scaling scale-in"},
		// Negative cases.
		{"permanent spot pool taint is not a removal",
			"kubernetes.azure.com/scalesetpriority=spot:NoSchedule", ""},
		{"rebalance recommendation is only a hint",
			"aws-node-termination-handler/rebalance-recommendation=a:" +
				"NoSchedule", ""},
		{"key that only starts like a removal taint",
			"karpenter.sh/disrupted-by-service-a:NoSchedule", ""},
		{"a cordon alone", "node.kubernetes.io/unschedulable:NoSchedule",
			""},
		{"no taints", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, removalTaint(tt.taints))
		})
	}
}
