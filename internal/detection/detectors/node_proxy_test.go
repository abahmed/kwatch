package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestNodeProxyReportsAStoppedOrStuckProxy(t *testing.T) {
	const stopped = "kube-proxy no longer answers on this node: Service " +
		"changes do not reach it"
	for name, tc := range map[string]struct {
		state, neighbour string
		since            time.Duration
		want             string
	}{
		"serves":   {kube.ProxyServes, kube.ProxyServes, time.Hour, ""},
		"stopped":  {kube.ProxyStopped, kube.ProxyServes, time.Hour, stopped},
		"restarts": {kube.ProxyStopped, kube.ProxyServes, time.Minute, ""},
		"stuck": {kube.ProxyStale, kube.ProxyServes, time.Hour,
			"kube-proxy cannot update the Service rules on this node"},
		"replaced on every node": {kube.ProxyStopped, kube.ProxyStopped,
			time.Hour, ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel()
			node := inventory.CoreID(kube.KindNode, "", "n1")
			put(m, node, t0.Add(-tc.since), map[string]inventory.Value{
				kube.AttrProxyState: inventory.Text(tc.state)})
			put(m, inventory.CoreID(kube.KindNode, "", "n2"), t0.Add(
				-time.Hour), map[string]inventory.Value{
				kube.AttrProxyState: inventory.Text(tc.neighbour)})
			got := ""
			for _, f := range (NodeProxy{}).Detect(
				testDetectorContext(m, t0), entityOf(m, node)) {
				got = f.Summary
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
