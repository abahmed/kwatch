package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestLacksOnlyTarget(t *testing.T) {
	hpa := inventory.EntityID{Group: "autoscaling",
		Kind: kube.KindHPA, Namespace: "shop", Name: "web"}
	with := func(modes ...detection.Mode) *view {
		v := &view{s: Snapshot{
			Findings: map[inventory.EntityID][]detection.Finding{}}}
		for _, mode := range modes {
			v.s.Findings[hpa] = append(v.s.Findings[hpa],
				detection.Finding{Entity: hpa, Mode: mode,
					Health: detection.Failing})
		}
		return v
	}
	target, metrics := detection.ModeScalingTargetMissing,
		detection.ModeScalingNoMetrics

	assert.True(t, with(target).lacksOnlyTarget(hpa))
	assert.False(t, with(metrics).lacksOnlyTarget(hpa))
	assert.False(t, with(target, metrics).lacksOnlyTarget(hpa))
	assert.False(t, with().lacksOnlyTarget(hpa), "nothing known")
}
