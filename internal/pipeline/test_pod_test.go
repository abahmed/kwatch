package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAnnouncerMarksOnlyAPodLabelledAsATest(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	for name, labels := range map[string]string{
		"marked": "app=x," + kube.TestPodLabel + "=true",
		"off":    kube.TestPodLabel + "=false",
		"plain":  "app=x",
	} {
		_, err := model.Apply(inventory.Observation{
			Kind: inventory.Observed, Source: "test", At: reachAt,
			Entity: inventory.CoreID(kube.KindPod, "shop", name),
			Attributes: map[string]inventory.Value{
				kube.AttrLabels: inventory.Text(labels)}})
		require.NoError(t, err)
	}
	a := &announcer{history: model}
	for name, want := range map[string]bool{
		"marked": true, "off": false, "plain": false, "gone": false,
	} {
		d := a.withTestPod(incident.Decision{Incident: incident.Incident{
			Root: inventory.CoreID(kube.KindPod, "shop", name)}})
		assert.Equal(t, want, d.Facts.TestPod, name)
	}
}
