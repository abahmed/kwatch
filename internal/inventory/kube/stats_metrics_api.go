package kube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The metrics API (metrics-server) is the second source of container CPU
// and memory. It is read only in a round where a kubelet could not be,
// for example on a kubeadm or kind cluster whose kubelets sign their own
// certificates, and only for the pods of those nodes. It has no disk,
// volume or pressure readings.

const (
	metricsPodsPath = "/apis/metrics.k8s.io/v1beta1/pods"
	// maxMetricsAPIBytes bounds the answer, a few hundred bytes per
	// container.
	maxMetricsAPIBytes = 32 << 20
	// metricsAPIMaxAge is how old a reading may be and still be current.
	metricsAPIMaxAge = 5 * time.Minute
)

var errNoMetricsClient = errors.New("no metrics API client")

// PodUsage is one pod's usage from the metrics API.
type PodUsage struct {
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	Timestamp  time.Time `json:"timestamp"`
	Containers []struct {
		Name  string `json:"name"`
		Usage struct {
			CPU    resource.Quantity `json:"cpu"`
			Memory resource.Quantity `json:"memory"`
		} `json:"usage"`
	} `json:"containers"`
}

// MetricsAPIReader reads the usage of every pod from the metrics API.
type MetricsAPIReader struct {
	Client kubernetes.Interface
}

// Pods lists the usage of every pod.
func (r MetricsAPIReader) Pods(ctx context.Context) ([]PodUsage, error) {
	if r.Client == nil {
		return nil, errNoMetricsClient
	}
	stream, err := r.Client.Discovery().RESTClient().Get().
		AbsPath(metricsPodsPath).Stream(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = stream.Close() }()
	body, err := io.ReadAll(io.LimitReader(stream, maxMetricsAPIBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxMetricsAPIBytes {
		return nil, fmt.Errorf("%w: %s", errBodyTooLarge, metricsPodsPath)
	}
	var list struct {
		Items []PodUsage `json:"items"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("decode pod metrics: %w", err)
	}
	return list.Items, nil
}

// usageFromMetricsAPI records the usage of the pods on the nodes whose
// kubelet this round could not read, and reports whether it had any.
func (p *StatsPoller) usageFromMetricsAPI(
	ctx context.Context, unread map[string]bool, now time.Time,
) bool {
	if len(unread) == 0 || p.cfg.PodUsage == nil || p.cfg.PodNode == nil {
		return false
	}
	reqCtx, cancel := context.WithTimeout(ctx, statsRequestBudget)
	defer cancel()
	pods, err := p.cfg.PodUsage(reqCtx)
	if err != nil {
		klog.V(3).InfoS("metrics API unavailable",
			"component", "kubelet-stats", "error", err)
		return false
	}
	byNode := map[string][]inventory.Observation{}
	for _, pod := range pods {
		if now.Sub(pod.Timestamp) > metricsAPIMaxAge {
			continue
		}
		node := p.cfg.PodNode(inventory.CoreID(KindPod,
			pod.Metadata.Namespace, pod.Metadata.Name))
		if unread[node] {
			byNode[node] = append(byNode[node],
				p.metricsAPIUsage(node, pod, now)...)
		}
	}
	for node, observations := range byNode {
		observations = append(observations,
			p.published.answered(node, observations, now)...)
		observations = append(observations,
			p.memory.observations(node, now)...)
		p.cfg.Submit(ctx, observations...)
	}
	return len(byNode) > 0
}

// metricsAPIUsage is one pod's usage, written as a kubelet's would be.
func (p *StatsPoller) metricsAPIUsage(
	node string, pod PodUsage, now time.Time,
) []inventory.Observation {
	var out []inventory.Observation
	for _, c := range pod.Containers {
		read := statsContainer{Name: c.Name}
		if cpu := c.Usage.CPU.ScaledValue(resource.Nano); cpu >= 0 {
			value := uint64(cpu)
			read.CPU.UsageNanoCores = &value
		}
		if memory := c.Usage.Memory.Value(); memory > 0 {
			value := uint64(memory)
			read.Memory.WorkingSetBytes = &value
		}
		if o, ok := p.containerUsage(node, readOf{
			namespace: pod.Metadata.Namespace,
			name:      pod.Metadata.Name}, read, now); ok {
			out = append(out, o)
		}
	}
	return out
}
