package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// readyCache marks the cache pods running and ready: nothing fails there.
func readyCache(f *fixture, cache []inventory.EntityID) {
	for _, pod := range cache {
		f.apply(inventory.Observation{Kind: inventory.Observed,
			Entity: pod, Attributes: map[string]inventory.Value{
				kube.AttrPhase: inventory.Text("Running"),
				kube.AttrReady: inventory.Bool(true),
			}})
	}
}

// noteMetric records a metric evidence note about the cache workload.
func noteMetric(
	f *fixture, signal string, state kube.MetricState, peak, base float64,
) {
	id := inventory.CoreID(kube.KindDeployment, "shop", "redis")
	obs := kube.MetricEvidenceNote(id, kube.MetricEvidence{Signal: signal,
		State: state, Peak: peak, Base: base, At: t0})
	_, err := f.model.Apply(obs)
	require.NoError(f.t, err)
}

// timedOutCallers is a cache whose pods are ready and API pods that
// fail calling it: nothing in the cluster says the cache is the cause.
func timedOutCallers(f *fixture) []inventory.EntityID {
	_, api, cache := redisFixture(f, 2, 2)
	readyCache(f, cache)
	failAPI(f, api, "dial tcp redis:6379: i/o timeout")
	return api
}

var backendSaturatedRowCases = []rowCase{
	{row: RuleCalledServiceBackendsSaturated, want: "deployment/shop/redis",
		build: func(f *fixture) inventory.EntityID {
			api := timedOutCallers(f)
			noteMetric(f, kube.SignalMemory, kube.MetricSaturated, 0.95,
				0.4)
			return containerOf(api[0])
		}},
}

func TestSaturatedBackendIsBlamedOnlyWithMetricEvidence(t *testing.T) {
	cases := []struct {
		name  string
		note  func(*fixture)
		blame bool
	}{
		{"saturated", func(f *fixture) {
			noteMetric(f, kube.SignalThrottle, kube.MetricSaturated,
				0.7, 0.02)
		}, true},
		{"no metrics", func(*fixture) {}, false},
		{"noisy", func(f *fixture) {
			noteMetric(f, kube.SignalThrottle, kube.MetricNoisy, 0.7, 0.68)
		}, false},
		{"normal", func(f *fixture) {
			noteMetric(f, kube.SignalThrottle, kube.MetricNormal, 0.01,
				0.01)
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			api := timedOutCallers(f)
			tc.note(f)
			c, ok := f.explain().CauseOf(containerOf(api[0]))
			blamed := ok && c.Root.Name == "redis"
			assert.Equal(t, tc.blame, blamed, "cause: %+v", c)
			if tc.blame {
				assert.Equal(t, RuleCalledServiceBackendsSaturated, c.Row)
				for _, a := range f.explain().Areas {
					for _, alt := range append(a.Alternatives,
						a.Causes...) {
						assert.NotEqual(t, DependencyLogRow, alt.Row,
							"the log's words are left to the metric row")
					}
				}
			}
		})
	}
}

func failingCache(f *fixture) (api []inventory.EntityID) {
	svc, api, cache := redisFixture(f, 1, 0)
	f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
	f.fail(cache[0], detection.ModeNotReady, failingH, 1, "")
	failAPI(f, api, refusedRedis)
	return api
}

func backendConfidence(
	t *testing.T, f *fixture, api []inventory.EntityID,
) float64 {
	t.Helper()
	c := requireCause(t, f.explain(), containerOf(api[0]),
		"deployment/shop/redis")
	return c.Confidence
}

// notReadyBackends is a cache whose pods run but are not ready, with
// no finding of their own: the row that blames it starts below high.
func notReadyBackends(f *fixture) []inventory.EntityID {
	svc, api, cache := redisFixture(f, 1, 0)
	notReadyCache(f, cache)
	f.fail(svc, detection.ModeNoEndpoints, failingH, 2, "")
	failAPI(f, api, refusedRedis)
	return api
}

func TestMetricEvidenceRaisesACauseThatStartsLower(t *testing.T) {
	plain := newFixture(t)
	base := backendConfidence(t, plain, notReadyBackends(plain))

	raised := newFixture(t)
	api := notReadyBackends(raised)
	noteMetric(raised, kube.SignalMemory, kube.MetricSaturated, 0.97, 0.5)
	got := backendConfidence(t, raised, api)
	assert.Greater(t, got, base)
	assert.Less(t, got, 0.7, "metrics alone never state a cause as high")

	noisy := newFixture(t)
	api = notReadyBackends(noisy)
	noteMetric(noisy, kube.SignalMemory, kube.MetricNoisy, 0.97, 0.96)
	assert.InDelta(t, base, backendConfidence(t, noisy, api), 1e-9)
}

func TestMetricEvidenceLowersWhatTheDependencyServedNormally(t *testing.T) {
	plain := newFixture(t)
	base := backendConfidence(t, plain, failingCache(plain))

	lowered := newFixture(t)
	api := failingCache(lowered)
	noteMetric(lowered, kube.SignalErrors, kube.MetricNormal, 0.001, 0.001)
	assert.InDelta(t, base-MetricLowerWeight,
		backendConfidence(t, lowered, api), 1e-9)

	other := newFixture(t)
	api = failingCache(other)
	noteMetric(other, kube.SignalThrottle, kube.MetricNormal, 0.01, 0.01)
	assert.InDelta(t, base, backendConfidence(t, other, api), 1e-9,
		"only measured requests (errors, latency) speak for the "+
			"dependency's health")
}
