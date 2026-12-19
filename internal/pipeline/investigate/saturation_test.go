package investigate

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

var (
	ordersPod  = inventory.CoreID(kube.KindPod, "shop", "orders-1")
	ledgerSvc  = inventory.CoreID(kube.KindService, "shop", "ledger")
	ledgerDep  = inventory.CoreID(kube.KindDeployment, "shop", "ledger")
	ledgerPods = []inventory.EntityID{
		inventory.CoreID(kube.KindPod, "shop", "ledger-a"),
		inventory.CoreID(kube.KindPod, "shop", "ledger.b")}
)

// callerModel is the orders pod that calls Service ledger, whose two
// pods belong to Deployment ledger.
func callerModel(t *testing.T) *inventory.Model {
	t.Helper()
	obs := []inventory.Observation{
		observed(ordersPod, map[string]inventory.Value{
			kube.AttrServiceCalls: text("shop/ledger:9000")}),
		observed(ledgerSvc, map[string]inventory.Value{
			kube.AttrSelector: text("app=ledger")}),
		observed(ledgerDep, nil),
	}
	for _, pod := range ledgerPods {
		obs = append(obs, observed(pod, map[string]inventory.Value{
			kube.AttrLabels: text("app=ledger")}),
			related(pod, inventory.OwnedBy, ledgerDep))
	}
	return testModel(t, obs...)
}

// ordersIncident is the incident of the caller, opened at investigatedAt.
func ordersIncident() incident.Incident {
	return incidentOf(ordersPod, finding(ordersPod, "CrashLoopBackOff"))
}

// reading builds the series a probe sees: a quiet baseline of two hours
// and a window that reaches peak.
func reading(peak float64) observe.Series {
	split := investigatedAt.Add(-saturationLead)
	var base []float64
	for range 100 {
		base = append(base, 0.01)
	}
	return observe.Series{Points: run(split, base, []float64{peak})}
}

// backend answers a probe by what its query names, and records them.
type backend struct {
	mu     sync.Mutex
	asked  []string
	answer func(query string) ([]observe.Series, error)
}

func (b *backend) run(
	_ context.Context, q string, _, _ time.Time, _ time.Duration,
) ([]observe.Series, error) {
	b.mu.Lock()
	b.asked = append(b.asked, q)
	b.mu.Unlock()
	return b.answer(q)
}

// onlyThrottle answers the throttling probe with peak and nothing else.
func onlyThrottle(peak float64) func(string) ([]observe.Series, error) {
	return func(q string) ([]observe.Series, error) {
		if strings.Contains(q, "cfs_throttled") {
			return []observe.Series{reading(peak)}, nil
		}
		return nil, nil
	}
}

// evidenceSink collects what the check submits.
type evidenceSink struct {
	mu  sync.Mutex
	got []inventory.Observation
}

func (e *evidenceSink) submit(_ context.Context, o ...inventory.Observation) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.got = append(e.got, o...)
}

func saturationSources(
	t *testing.T, b *backend, sink *evidenceSink,
) Sources {
	t.Helper()
	s := Sources{Model: callerModel(t), Now: func() time.Time {
		return investigatedAt
	}}
	if b != nil {
		s.Metrics = b.run
	}
	if sink != nil {
		s.Evidence = sink.submit
	}
	return s
}

func TestSaturationRecordsEvidenceAboutTheCalledWorkload(t *testing.T) {
	b := &backend{answer: onlyThrottle(0.8)}
	sink := &evidenceSink{}
	_, r := planAndRun(t, saturationSources(t, b, sink), ordersIncident())

	require.Len(t, sink.got, 1)
	note := sink.got[0]
	assert.Equal(t, inventory.Noted, note.Kind)
	assert.Equal(t, ledgerDep, note.Entity)
	got := kube.MetricEvidenceOf([]inventory.Note{note.Note})
	require.Len(t, got, 1)
	assert.Equal(t, kube.SignalThrottle, got[0].Signal)
	assert.Equal(t, kube.MetricSaturated, got[0].State)

	secs := sectionsOf(r, checkMetricsSaturation)
	require.Len(t, secs, 1)
	assert.Equal(t, "ledger", secs[0].Subject)
	assert.Contains(t, secs[0].Facts[0].Value, "saturated: peak 80%")
}

func TestSaturationQueriesNameThePodsExactly(t *testing.T) {
	b := &backend{answer: onlyThrottle(0.8)}
	planAndRun(t, saturationSources(t, b, &evidenceSink{}),
		ordersIncident())
	require.NotEmpty(t, b.asked)
	for _, q := range b.asked {
		assert.Contains(t, q, `namespace="shop"`)
		assert.Contains(t, q, `pod=~"ledger-a|ledger\\.b"`)
	}
}

func TestSaturationAddsNothingWithoutABackendOrData(t *testing.T) {
	tests := []struct {
		name string
		b    *backend
	}{
		{"no backend", nil},
		{"no series", &backend{answer: func(string) (
			[]observe.Series, error) {
			return nil, nil
		}}},
		{"query fails", &backend{answer: func(string) (
			[]observe.Series, error) {
			return nil, errors.New("boom")
		}}},
		{"several series", &backend{answer: func(string) (
			[]observe.Series, error) {
			return []observe.Series{reading(0.9), reading(0.9)}, nil
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sink := &evidenceSink{}
			_, r := planAndRun(t, saturationSources(t, tt.b, sink),
				ordersIncident())
			assert.Empty(t, sink.got)
			assert.Empty(t, sectionsOf(r, checkMetricsSaturation))
		})
	}
}

func TestSaturationSkipsAnIncidentThatCallsNothing(t *testing.T) {
	m := testModel(t, observed(ordersPod, nil))
	s := Sources{Model: m, Now: func() time.Time { return investigatedAt },
		Metrics: (&backend{answer: onlyThrottle(0.9)}).run}
	assert.Empty(t, saturationChecks(s, ordersIncident()))
}

func TestSaturationNeedsABackendToPlanACheck(t *testing.T) {
	s := saturationSources(t, nil, nil)
	assert.Empty(t, saturationChecks(s, ordersIncident()))
	s.Metrics = (&backend{answer: onlyThrottle(0.9)}).run
	assert.NotEmpty(t, saturationChecks(s, ordersIncident()))
}

// twoCalledBackends adds Deployment audit behind Service audit, which
// the orders pod calls too.
func twoCalledBackends(t *testing.T) *inventory.Model {
	t.Helper()
	audit := inventory.CoreID(kube.KindDeployment, "shop", "audit")
	pod := inventory.CoreID(kube.KindPod, "shop", "audit-a")
	obs := []inventory.Observation{
		observed(ordersPod, map[string]inventory.Value{
			kube.AttrServiceCalls: text("shop/ledger:9000,shop/audit:9001")}),
		observed(ledgerSvc, map[string]inventory.Value{
			kube.AttrSelector: text("app=ledger")}),
		observed(inventory.CoreID(kube.KindService, "shop", "audit"),
			map[string]inventory.Value{kube.AttrSelector: text("app=audit")}),
		observed(ledgerDep, nil), observed(audit, nil),
		observed(ledgerPods[0], map[string]inventory.Value{
			kube.AttrLabels: text("app=ledger")}),
		related(ledgerPods[0], inventory.OwnedBy, ledgerDep),
		observed(pod, map[string]inventory.Value{
			kube.AttrLabels: text("app=audit")}),
		related(pod, inventory.OwnedBy, audit),
	}
	return testModel(t, obs...)
}

func TestSaturationGivesEachTargetItsOwnQueryBudget(t *testing.T) {
	b := &backend{answer: func(string) ([]observe.Series, error) {
		return nil, nil
	}}
	s := saturationSources(t, b, nil)
	s.Model = twoCalledBackends(t)
	planAndRun(t, s, ordersIncident())
	assert.Len(t, b.asked, 2*len(probeSet()),
		"each workload is measured within its own budget")
}
