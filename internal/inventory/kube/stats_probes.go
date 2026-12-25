package kube

import (
	"context"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// maxProbeBytes bounds the kubelet's probe metrics.
const maxProbeBytes = 8 << 20

// probeTimes reads how long the containers of node took to answer their
// probes since the previous poll: the only response time every cluster
// measures.
func (p *StatsPoller) probeTimes(
	ctx context.Context, node inventory.EntityID, now time.Time,
) []measure {
	body, err := p.read(ctx, node, "metrics/probes", maxProbeBytes)
	if err != nil {
		return nil
	}
	sums := probeTotals(body, "prober_probe_duration_seconds_sum")
	counts := probeTotals(body, "prober_probe_duration_seconds_count")
	var out []measure
	for key, sum := range sums {
		mean, ok := p.counters.meanRate("probe/"+key, now, sum, counts[key])
		parts := strings.SplitN(key, "/", 3)
		if ok && len(parts) == 3 {
			out = append(out, measure{part: parts[2], value: mean,
				pod:    inventory.CoreID(KindPod, parts[0], parts[1]),
				signal: SignalLatency})
		}
	}
	return out
}

// probeTotals sums the series called name per namespace/pod/container.
func probeTotals(body []byte, name string) map[string]float64 {
	out := map[string]float64{}
	forEachMetric(body, name, func(
		labels map[string]string, value float64,
	) {
		out[labels["namespace"]+"/"+labels["pod"]+"/"+
			labels["container"]] += value
	})
	return out
}

// podMeasures are the pressure of every container and the network errors
// of every pod in one kubelet summary. A kubelet that does not measure
// pressure gives none.
func (p *StatsPoller) podMeasures(
	s statsSummary, now time.Time,
) []measure {
	var out []measure
	for _, pod := range s.Pods {
		id := inventory.CoreID(KindPod, pod.PodRef.Namespace,
			pod.PodRef.Name)
		if id.Name == "" {
			continue
		}
		for _, c := range pod.Containers {
			out = appendWait(out, id, c.Name, SignalCPUWait, c.CPU.PSI)
			out = appendWait(out, id, c.Name, SignalMemoryWait,
				c.Memory.PSI)
			out = appendWait(out, id, c.Name, SignalDiskWait, c.IO.PSI)
		}
		errors, ok := pod.Network.errors()
		if !ok {
			continue
		}
		if rate, ok := p.counters.rate("net/"+id.String(), now,
			float64(errors)); ok {
			out = append(out, measure{pod: id, value: rate,
				signal: SignalNetworkErrors})
		}
	}
	return out
}

// appendWait adds the share of the last minute a container waited for one
// resource, when the kubelet measures it.
func appendWait(
	out []measure, pod inventory.EntityID, container, signal string,
	psi *psiStats,
) []measure {
	if psi == nil {
		return out
	}
	return append(out, measure{pod: pod, part: container, signal: signal,
		value: psi.Some.Avg60 / 100})
}
