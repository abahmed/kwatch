package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func callsModel(ready float64, line string) (*inventory.Model,
	inventory.EntityID) {
	model := newTestModel()
	id := newID(kube.KindDeployment, "shop", "web")
	attrs := map[string]inventory.Value{
		kube.AttrReplicas:      inventory.Number(2),
		kube.AttrReadyReplicas: inventory.Number(ready),
	}
	if line != "" {
		attrs[kube.AttrLogCallLine] = inventory.Text(line)
		attrs[kube.AttrLogCallSamples] = inventory.Number(4)
		attrs[kube.AttrLogCallSince] = inventory.Time(t0)
	}
	put(model, id, t0, attrs)
	return model, id
}

func TestLogCallsFailingReportsTheLoggedFailure(t *testing.T) {
	model, id := callsModel(2, "error: dial tcp 10.0.0.1:8080: i/o timeout")
	got := evaluate(LogCallsFailing{}, model, t0.Add(time.Minute), id, nil)
	require.Len(t, got.Findings, 1)
	f := got.Findings[0]
	assert.Equal(t, reasons.LogCallsFailing, f.Reason)
	assert.Equal(t, detection.Warning, f.Severity)
	assert.Contains(t, f.Evidence, detection.Evidence{
		Label: detection.EvidenceLogLine,
		Value: "error: dial tcp 10.0.0.1:8080: i/o timeout"})
}

func TestLogCallsFailingStaysQuiet(t *testing.T) {
	cases := map[string]struct {
		ready float64
		line  string
	}{
		"no failing call": {2, ""},
		"not every replica ready": {1,
			"error: dial tcp 10.0.0.1:8080: i/o timeout"},
	}
	for name, c := range cases {
		model, id := callsModel(c.ready, c.line)
		got := evaluate(LogCallsFailing{}, model, t0.Add(time.Minute), id,
			nil)
		assert.Empty(t, got.Findings, name)
	}
}
