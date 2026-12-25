package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// numbers are attributes that hold a measure.
type numbers map[string]float64

// measuredCase is an object whose only sign of trouble is a measure that
// stays high.
type measuredCase struct {
	name, description, root, tier string
	entity                        inventory.EntityID
	numbers                       numbers
	texts                         map[string]string
	quiet                         bool
}

const digestTier, notifyTier = "digest", "notify"

// A measured case with no tier is a risk: it is listed for whoever looks
// and may not send a message by itself.

func apiServerCase(
	name, description, tier string, n numbers, texts map[string]string,
) measuredCase {
	return measuredCase{name: name, description: description, tier: tier,
		root: kube.APIServer.String(), entity: kube.APIServer,
		numbers: n, texts: texts}
}

func nodeCase(name, description, tier string, n numbers) measuredCase {
	return measuredCase{name: name, description: description, tier: tier,
		root: "node//n1", entity: inventory.CoreID(kube.KindNode, "", "n1"),
		numbers: n}
}

func measuredCases() []measuredCase {
	return []measuredCase{
		apiServerCase("apiserver-answers-slowly", "The Kubernetes API "+
			"answers health checks after three seconds.", notifyTier,
			numbers{kube.AttrLatencyMS: 3000}, nil),
		apiServerCase("apiserver-reads-slow", "Reads of the Kubernetes "+
			"API take eight seconds.", digestTier,
			numbers{kube.AttrReadsP99: 8000, kube.AttrReadsCalls: 900},
			map[string]string{kube.AttrReadsSlowest: "LIST pods"}),
		apiServerCase("apiserver-answers-errors", "A fifth of the "+
			"requests to the Kubernetes API end in a server error.",
			notifyTier, numbers{kube.AttrAPIErrorRate: 10,
				kube.AttrAPIRequestRate: 50}, nil),
		apiServerCase("etcd-database-near-its-quota", "The etcd database "+
			"has used nine tenths of its default quota.", "",
			numbers{kube.AttrEtcdDBBytes: 1.9 * gib}, nil),
		apiServerCase("too-many-stored-objects", "A controller has left "+
			"300 thousand events in etcd.", "",
			numbers{kube.AttrObjectsCount: 300_000},
			map[string]string{kube.AttrObjectsResource: "events"}),
		{name: "cluster-dns-answers-servfail", tier: notifyTier,
			description: "A third of the lookups end in SERVFAIL.",
			root:        kube.ClusterDNS.String(), entity: kube.ClusterDNS,
			numbers: numbers{kube.AttrDNSServfailRate: 30,
				kube.AttrDNSRequestRate: 100}},
		{name: "cluster-dns-upstream-does-not-answer", tier: notifyTier,
			description: "The resolver the cluster DNS forwards to is " +
				"down, and lookups of outside names fail.",
			root: kube.ClusterDNS.String(), entity: kube.ClusterDNS,
			numbers: numbers{kube.AttrDNSServfailRate: 30,
				kube.AttrDNSRequestRate: 100},
			texts: map[string]string{
				kube.AttrDNSUpstreamDown: "10.0.0.2:53"}},
		{name: "cluster-dns-answers-slowly", tier: digestTier,
			description: "The cluster DNS waits two seconds for the " +
				"resolver it forwards to.",
			root: kube.ClusterDNS.String(), entity: kube.ClusterDNS,
			numbers: numbers{kube.AttrDNSRequestRate: 100,
				kube.AttrDNSAnswerMillis:   1400,
				kube.AttrDNSUpstreamMillis: 2100},
			texts: map[string]string{
				kube.AttrDNSUpstreamSlow: "10.0.0.2:53"}},
		nodeCase("node-disk-nearly-full", "A node's disk is 96% full.",
			"", numbers{kube.AttrFSUsedPct: 96}),
		nodeCase("node-inodes-nearly-used", "A node has used 96% of its "+
			"inodes.", "", numbers{kube.AttrInodesUsedPct: 96}),
		nodeCase("node-network-errors", "A node's network card drops 40 "+
			"packets a second.", digestTier,
			numbers{kube.AttrNetErrorRate: 40}),
		nodeCase("node-runtime-errors", "The container runtime of a node "+
			"fails 20 operations a second.", digestTier,
			numbers{kube.AttrRuntimeErrRate: 20}),
		nodeCase("node-pleg-slow", "The kubelet of a node needs four "+
			"seconds to list its containers.", digestTier,
			numbers{kube.AttrPLEGRelistMS: 4000}),
		nodeCase("node-evicts-pods", "The kubelet of a node evicts pods.",
			digestTier, numbers{kube.AttrEvictionRate: 0.2}),
		{name: "node-measures-normal", quiet: true, description: "Every " +
			"measure of a node is high, as on a busy day, and none is " +
			"over its limit.",
			entity: inventory.CoreID(kube.KindNode, "", "n1"),
			numbers: numbers{kube.AttrFSUsedPct: 70,
				kube.AttrInodesUsedPct: 60, kube.AttrNetErrorRate: 0.2,
				kube.AttrRuntimeErrRate: 0.3, kube.AttrPLEGRelistMS: 400}},
		{name: "apiserver-measures-normal", quiet: true,
			description: "The Kubernetes API is busy and answers in time.",
			entity:      kube.APIServer,
			numbers: numbers{kube.AttrLatencyMS: 700,
				kube.AttrReadsP99: 1500, kube.AttrReadsCalls: 900,
				kube.AttrAPIErrorRate: 1, kube.AttrAPIRequestRate: 200,
				kube.AttrEtcdDBBytes: gib, kube.AttrObjectsCount: 20_000},
			texts: map[string]string{kube.AttrReadsSlowest: "LIST pods",
				kube.AttrObjectsResource: "events"}},
	}
}

func measuredScenarios() []scenario {
	var out []scenario
	for _, m := range measuredCases() {
		out = append(out, m.scenario())
	}
	return out
}

func (m measuredCase) scenario() scenario {
	expect := expectation{Name: m.name, Description: m.description,
		Root: m.root, Tier: m.tier, MaxMessages: 2}
	if m.quiet || m.tier == "" {
		expect.Quiet, expect.MaxMessages, expect.Root = true, 0, ""
		expect.MustNotBlame = []string{"node//n1", "deployment/shop/web"}
	} else {
		expect.MustNotBlame = []string{"deployment/shop/web"}
	}
	return scenario{expect: expect, build: func(c *cluster) {
		c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
		web := c.deployment("shop", "web", "registry.example.com/web:3", 1)
		c.list(web.objects())
		c.list(web.pod(0, "n2"))
		c.after(time.Hour)
		id := m.entity
		if id.Kind == kube.KindNode {
			id.Name = c.n(id.Name)
		}
		attrs := map[string]inventory.Value{}
		source := "kubelet"
		if id.Kind != kube.KindNode {
			// The probe measures these, so its next reading replaces
			// this one.
			source = kube.ProbeSource
			c.probed = append(c.probed, id)
			attrs[kube.AttrHealthy] = inventory.Bool(true)
		}
		for name, v := range m.numbers {
			attrs[name] = inventory.Number(v)
		}
		for name, v := range m.texts {
			attrs[name] = inventory.Text(v)
		}
		for range 15 {
			c.emit(inventory.Observation{Kind: inventory.Observed,
				Source: source, At: c.now, Entity: id,
				Attributes: attrs})
			c.after(time.Minute)
		}
	}}
}
