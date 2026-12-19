package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestActiveProbeSaysWhatKwatchSawOfADependencyThatFailed(t *testing.T) {
	cases := map[string]struct {
		kind string
		want string
	}{
		"no route": {kube.FailureNoRoute,
			"Endpoint has no route from kwatch's pod"},
		"expired certificate": {kube.FailureTLSExpired,
			"Endpoint presents a certificate that is expired or not " +
				"yet valid (seen from kwatch)"},
		"wrong name": {kube.FailureTLSHostname,
			"Endpoint presents a certificate for another host name " +
				"(seen from kwatch)"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := newTestModel()
			api := newID(kube.KindExternalEndpoint, "", "api.example.com:443")
			put(m, api, t0.Add(-2*time.Minute), map[string]inventory.Value{
				kube.AttrHealthy:          inventory.Bool(false),
				kube.AttrProbeFailureKind: inventory.Text(c.kind),
				kube.AttrFailureDuration:  inventory.Number(60),
			})

			got := ActiveProbe{}.Detect(testDetectorContext(m, t0),
				entityOf(m, api))

			require.Len(t, got, 1)
			assert.Equal(t, c.want, got[0].Summary)
		})
	}
}

func TestActiveProbeDoesNotFailAnEndpointForWhatOnlyKwatchSaw(t *testing.T) {
	m := newTestModel()
	api := newID(kube.KindExternalEndpoint, "", "api.example.com:443")
	put(m, api, t0.Add(-2*time.Minute), map[string]inventory.Value{
		kube.AttrHealthy:       inventory.Bool(true),
		kube.AttrLatencyMS:     inventory.Number(2400),
		kube.AttrLatencySlowMS: inventory.Number(1000),
		kube.AttrTLSState:      inventory.Text(kube.TLSUntrusted),
	})

	got := ActiveProbe{}.Detect(testDetectorContext(m, t0), entityOf(m, api))

	assert.Empty(t, got,
		"a slow connect or an unknown authority is evidence, not an outage")
}
