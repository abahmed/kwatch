package app

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/metrics"
	"github.com/abahmed/kwatch/internal/pipeline/investigate"
)

// newInvestigator reads logs and endpoints for the incidents it
// investigates. Without investigation nothing is read and no excerpt is
// collected.
func (p *pipelineBuild) newInvestigator() investigate.Investigator {
	client := p.deps.clients.Kubernetes
	logs := kube.LogReader{Client: client}
	sources := investigate.Sources{
		Model:       p.model,
		Logs:        logs.Lines,
		CurrentLogs: logs.CurrentLines,
		Tail:        logs.Tail,
		Kept:        p.keptLogs().OfPod,
		Usual:       p.usualLines(),
		Endpoints:   kube.EndpointReader{Client: client}.ReadyEndpoints,
		Readyz:      kube.ReadyzReader{Client: client}.Checks,
		CloseCall: kube.NewCloseCall(p.deps.clients.Resolver, nil,
			p.clock.Now).Check,
		ServicePath: kube.ServicePath{Model: p.model,
			Resolver: p.deps.clients.Resolver}.Check,
		LogsOff: !p.deps.runtime.Application().InvestigationLogs,
		Now:     p.clock.Now,
		Pages:   kube.NewPageReader(p.deps.clients.ProbeHTTP).Read,
		Wait:    waitFor,
		// The engine is built after the investigator; see evidence.
		Evidence: p.submitEvidence,
	}
	if d := p.observer(); d != nil {
		sources.Metrics, sources.BackendLogs = d.QueryRange, d.ReadLogs
	}
	return investigate.NewInvestigator(sources)
}

// newStatsPoller builds the kubelet stats poller of the nodes the model
// holds. A node that is booting or cordoned does not degrade its health.
func (p *pipelineBuild) newStatsPoller(submit kube.Submit) *kube.StatsPoller {
	deps := p.deps
	return kube.NewStatsPoller(kube.StatsConfig{
		Kubelet: kubeletReader(deps),
		Now:     p.clock.Now,
		Submit:  submit,
		Nodes:   entitiesOf(p.model, kube.KindNode),
		Owner: func(pod inventory.EntityID) inventory.EntityID {
			return kube.TopOwner(p.model, pod)
		},
		PodUsage: kube.MetricsAPIReader{
			Client: deps.clients.Kubernetes}.Pods,
		PodNode: func(pod inventory.EntityID) string {
			return kube.NodeOfPod(p.model, pod)
		},
		Measures:   p.model.Baselines(),
		Containers: entitiesOf(p.model, kube.KindContainer),
		// The source exists before the poller (see newRunners).
		Synced:  func() bool { return p.source.Synced(kube.KindContainer) },
		History: reportUsage(newUsageStore(p.state), healthSink(deps)),
		Open:    p.incidents.OpenEntities,
		Settling: func(node inventory.EntityID, now time.Time) bool {
			return kube.NodeSettling(p.model, node, now)
		},
		ProxyHTTP: deps.clients.ProbeHTTP,
		NodeIP: func(node inventory.EntityID) string {
			ip, _ := p.model.Attribute(node, kube.AttrNodeIP)
			return ip.Value.AsText()
		},
		NodeUID: func(node inventory.EntityID) string {
			e, _ := p.model.Entity(node)
			return e.UID
		},
		Report: newKubeletStatsHealth(
			healthSink(deps), metrics.DefaultRegistry()).report,
	})
}

// digestKey loads the key for the Secret and ConfigMap digests.
func (p *pipelineBuild) digestKey() []byte {
	ctx, cancel := context.WithTimeout(
		context.Background(), digestKeyTimeout)
	defer cancel()
	return sourceDigestKey(ctx, p.state, p.deps.clients.Kubernetes,
		kubeclient.GetNamespace())
}

// digestKeyTimeout bounds the Secret reads and writes of the digest key.
const digestKeyTimeout = 15 * time.Second
