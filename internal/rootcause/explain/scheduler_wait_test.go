package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// One pod is enough only when no scheduler looked at it: a running
// scheduler leaves a condition or a node, and another scheduler's pod is
// not the stopped one's to place.
func TestOneWaitingPodNeedsNoTraceOfAScheduler(t *testing.T) {
	for name, tc := range map[string]struct {
		attrs map[string]inventory.Value
		want  bool
	}{
		"nobody looked": {want: true},
		"looked at": {attrs: map[string]inventory.Value{
			kube.ConditionKey("PodScheduled"): inventory.Text("False")}},
		"node chosen": {attrs: map[string]inventory.Value{
			kube.AttrNodeChosen: inventory.Text("n1")}},
		"another scheduler": {attrs: map[string]inventory.Value{
			kube.AttrOtherScheduler: inventory.Text("batch")}},
	} {
		f := newFixture(t)
		pod := inventory.CoreID(kube.KindPod, "shop", "cart-new")
		f.add(pod)
		f.observe(pod, tc.attrs)
		f.fail(kube.Scheduler, "Unavailable.Scheduler", failingH, 1, "")
		f.fail(pod, detection.ModePending, degradedH, 2, "")
		c, _ := f.explain().CauseOf(pod)
		assert.Equal(t, tc.want, c.Row == schedulerWaitRow.Name, name)
	}
}
