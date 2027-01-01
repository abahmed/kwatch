package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A static pod on the node crash-loops for a reason of its own (a bad
// flag in its manifest) and has its own announced incident. The node
// was NotReady for a few minutes and is Ready again: its incident
// resolves after its hold, whether or not the crashing pod is a static
// pod the node owns. The crash loop is the pod's incident, not the
// node's.
func TestStaticPodCrashLoopDoesNotHoldTheNodeIncident(t *testing.T) {
	for _, static := range []bool{false, true} {
		r := newRig(t, Config{})
		node := nodeID()
		r.setAttrs(node, map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(false)})
		pod := inventory.CoreID(kube.KindPod, "kube-system", "proxy-n1")
		container := inventory.CoreID(kube.KindContainer, "kube-system",
			"proxy-n1/proxy")
		r.setAttrs(pod, map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(false)})
		r.setAttrs(container, map[string]inventory.Value{
			kube.AttrRestarts:    inventory.Number(40),
			kube.AttrStateReason: inventory.Text(reasons.CrashLoopBackOff)})
		r.relate(container, inventory.PartOf, pod)
		r.relate(pod, inventory.RunsOn, node)
		if static {
			r.relate(pod, inventory.OwnedBy, node)
		}
		r.raise(at(0), crashSig(container))
		tickEvery(r, 0, 2*time.Minute)
		r.raise(at(2*time.Minute), nodeDown())
		tickEvery(r, 2*time.Minute, 5*time.Minute)
		r.setAttrs(node, map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(true)})
		r.clear(at(6*time.Minute), nodeDown())
		resolvedAt, why := nodeResolve(r, node, 6*time.Minute, 3*time.Hour)
		if resolvedAt == 0 || resolvedAt > 15*time.Minute {
			t.Errorf("static=%v: node Ready at 6m, its incident resolved "+
				"at %v (%s)", static, resolvedAt, why)
		}
	}
}

// nodeResolve ticks r every 10 seconds from from to to and returns when
// the incident of node resolved, and why; zero when it did not.
func nodeResolve(
	r *rig, node inventory.EntityID, from, to time.Duration,
) (time.Duration, Reason) {
	for now := from; now < to; now += 10 * time.Second {
		for _, d := range r.tick(at(now)) {
			if d.Action == Resolve && d.Incident.Root == node {
				return now, d.Reason
			}
		}
	}
	return 0, ""
}
