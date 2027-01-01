package kube_test

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A round that read a Service before it was deleted may submit after the
// delete. Like the traffic round, the latency round only adds to a
// Service the informers observe: it must not bring a deleted one back.
func TestLateRequestDurationsDoNotBringBackADeletedService(t *testing.T) {
	m := inventory.NewModel(inventory.Options{
		EnrichmentSources: kube.EnrichmentSources()})
	t0 := fixedTime()
	for _, source := range []string{"request-durations", "gateway-metrics"} {
		svc := inventory.CoreID(kube.KindService, "shop", "api-"+source)
		applyAll(t, m, []inventory.Observation{{
			Kind: inventory.Observed, Source: kube.ObservationSource,
			At: t0, Entity: svc, UID: "uid-" + source,
			Attributes: map[string]inventory.Value{
				"type": inventory.Text("ClusterIP")},
		}, {
			Kind: inventory.Gone, Source: kube.ObservationSource,
			At: t0.Add(time.Minute), Entity: svc,
		}, {
			Kind: inventory.Observed, Source: source,
			At: t0.Add(61 * time.Second), Entity: svc,
			Attributes: map[string]inventory.Value{
				kube.AttrLatencySlowSince: inventory.Time(t0),
				kube.AttrLatencySource:    inventory.Text("gateway")},
		}})
		if m.Exists(svc) {
			t.Errorf("%s brought the deleted Service back", source)
		}
	}
}
