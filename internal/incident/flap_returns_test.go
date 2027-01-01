package incident

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A failure down for two minutes and healthy for three, every five
// minutes for two hours, flaps without a break. Each return counts, so
// it never reads as "steady: failing without a break", never turns open
// again, and says it is flapping once.
func TestFlapReturnsKeepItFlapping(t *testing.T) {
	r := newRig(t, Config{})
	_, pod := r.workloadRig(t, 2, 1, 1)
	down := notReadySig(pod)
	flapping := 0
	for now := time.Duration(0); now < 2*time.Hour; now += 15 * time.Second {
		switch now % (5 * time.Minute) {
		case 0:
			apiReady(r, false)
			r.raise(at(now), down)
		case 2 * time.Minute:
			apiReady(r, true)
			r.clear(at(now), down)
		}
		for _, d := range r.tick(at(now)) {
			if d.Reason == ReasonFlapping {
				flapping++
			}
		}
	}
	for _, e := range r.only().Timeline {
		assert.False(t, strings.HasPrefix(e.Text, "steady"),
			"%v: %s", e.At.Sub(t0), e.Text)
	}
	assert.LessOrEqual(t, flapping, 1, "flapping updates for one flap")
}

// apiReady sets the readiness of the api Deployment and its pod.
func apiReady(r *rig, ok bool) {
	ready := 1.0
	if ok {
		ready = 2
	}
	r.setAttrs(entity(kube.KindDeployment, "api"), map[string]inventory.Value{
		kube.AttrReplicas:      inventory.Number(2),
		kube.AttrReadyReplicas: inventory.Number(ready)})
	r.setAttrs(entity(kube.KindPod, "api-1"), map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(ok)})
}
