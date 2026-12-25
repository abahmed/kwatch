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

func TestLogCallsFailingFromTheStart(t *testing.T) {
	for age, want := range map[time.Duration]int{
		5 * time.Minute: 1, 3 * time.Hour: 0, 0: 0,
	} {
		model, id := callsModel(2, "")
		attrs := map[string]inventory.Value{
			kube.AttrReplicas:      inventory.Number(2),
			kube.AttrReadyReplicas: inventory.Number(2),
			kube.AttrLogCallLine: inventory.Text("error: dial tcp " +
				"10.0.0.1:80: connect: connection refused"),
			kube.AttrLogCallSince:     inventory.Time(t0),
			kube.AttrLogCallFromStart: inventory.Bool(true)}
		if age > 0 {
			attrs[kube.AttrCreated] = inventory.Time(t0.Add(-age))
		}
		put(model, id, t0, attrs)
		got := evaluate(LogCallsFailing{}, model, t0.Add(time.Minute), id,
			nil)
		assert.Len(t, got.Findings, want, age.String())
	}
}

func TestFailingCallsSaysHowTheyFail(t *testing.T) {
	for line, want := range map[string]string{
		"The MySQL server is running with the --read-only option so it " +
			"cannot execute this statement": "that its database is read-only",
		"FATAL: sorry, too many clients already": "that its database " +
			"takes no more connections",
		"GET /cart: HTTP 503": "calls that are answered with errors",
		"dial tcp 10.0.0.1:80: connection refused": "calls that time out " +
			"or are refused",
		"error: write to /d/f timed out after 75s": "reads or writes of " +
			"files that fail or take too long",
	} {
		assert.Equal(t, want, failingCalls(line), line)
	}
}

func TestAWarningCountsOnlyForAServiceOfTheCluster(t *testing.T) {
	line := "warn: dial tcp 10.0.0.1:8080: connect: connection refused"
	for ip, want := range map[string]int{"10.0.0.1": 1, "10.0.0.2": 0} {
		model, id := callsModel(2, line)
		e, _ := model.Entity(id)
		attrs := map[string]inventory.Value{
			kube.AttrLogCallWarned: inventory.Bool(true)}
		for name, a := range e.Attributes {
			attrs[name] = a.Value
		}
		put(model, id, t0, attrs)
		put(model, newID(kube.KindService, "shop", "ads"), t0,
			map[string]inventory.Value{
				kube.AttrClusterIP: inventory.Text(ip)})
		got := evaluate(LogCallsFailing{}, model, t0.Add(time.Minute), id,
			nil)
		assert.Len(t, got.Findings, want, ip)
	}
}
