package detectors

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// proxySustained is how long kube-proxy may be away: an upgrade restarts
// it on every node.
const proxySustained = 2 * time.Minute

// kubeProxySet is the DaemonSet kubeadm and most providers run it as.
var kubeProxySet = inventory.CoreID(
	kube.KindDaemonSet, "kube-system", "kube-proxy")

// NodeProxy detects a node whose kube-proxy stopped or can no longer
// write the Service rules (kube.AttrProxyState). One that stopped on
// every node, with no DaemonSet left that runs it, was replaced.
type NodeProxy struct{}

// Name implements detection.Detector.
func (NodeProxy) Name() string { return "node-proxy" }

// Kinds implements detection.Detector.
func (NodeProxy) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindNode}
}

// Detect implements detection.Detector.
func (NodeProxy) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	state := text(e, kube.AttrProxyState)
	since := valueSince(e, kube.AttrProxyState)
	if state != kube.ProxyStale && state != kube.ProxyStopped ||
		!sustained(ctx, "kube-proxy/"+state, since, proxySustained) {
		return nil
	}
	what := "kube-proxy no longer answers on this node: Service " +
		"changes do not reach it"
	if state == kube.ProxyStale {
		what = "kube-proxy cannot update the Service rules on this node"
		if at := timestamp(e, kube.AttrProxyUpdated); !at.IsZero() {
			since = at
		}
	} else if !stillUsesKubeProxy(ctx) {
		return nil
	}
	return []detection.Finding{{Reason: reasons.KubeProxyFailing,
		Severity: detection.Warning, Since: since, Summary: what}}
}

// stillUsesKubeProxy reports a cluster that runs kube-proxy: its
// DaemonSet exists, or it answers on another node.
func stillUsesKubeProxy(ctx detection.Context) bool {
	if ctx.Model.Exists(kubeProxySet) {
		return true
	}
	for _, node := range ctx.Model.Entities(kube.KindNode) {
		a, ok := ctx.Model.Attribute(node, kube.AttrProxyState)
		if ok && a.Value.AsText() == kube.ProxyServes {
			return true
		}
	}
	return false
}
