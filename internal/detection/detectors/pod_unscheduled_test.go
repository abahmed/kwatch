package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func entityWith(attrs map[string]string) inventory.Entity {
	e := inventory.Entity{ID: inventory.CoreID(kube.KindPod, "shop", "web"),
		Attributes: map[string]inventory.Attribute{}}
	for key, value := range attrs {
		e.Attributes[key] = inventory.Attribute{
			Value: inventory.Text(value)}
	}
	return e
}

// A pod is said to wait for the scheduler only when the scheduler chose
// no node for it.
func TestUnscheduledSummaryNamesWhatThePodWaitsFor(t *testing.T) {
	for name, tc := range map[string]struct {
		attrs map[string]string
		want  string
	}{
		"nobody looked": {want: "has not been looked at by the scheduler"},
		"node chosen": {attrs: map[string]string{
			kube.AttrNodeChosen: "n1"},
			want: "not been placed on the node the scheduler chose"},
	} {
		assert.Contains(t, unscheduledSummary(detection.Context{},
			entityWith(tc.attrs)), tc.want, name)
	}
}

// A refused pod may name the node being emptied for it: not a choice.
func TestNodeChosenIgnoresARefusedPod(t *testing.T) {
	assert.Empty(t, kube.NodeChosen(entityWith(map[string]string{
		kube.AttrNodeChosen:               "n1",
		kube.ConditionKey("PodScheduled"): "False"})))
}
