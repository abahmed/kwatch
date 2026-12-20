package scenarios

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// The generator builds a large cluster's observation log without any
// randomness the seed does not fix, so every run of a profile replays the
// same log. The initial list is delivered over simulated seconds, as an
// informer relist is; after the sync the cluster churns: Warning events,
// pods replaced by new ones, kubelet usage samples, and custom resources
// that are created, approved and deleted. A few failures are planted,
// some from the start and some while the cluster is busy.
const (
	scaleSeed       = 20261215
	scaleNamespaces = 50
	// scaleListChunk is how many objects the initial list delivers per
	// simulated second.
	scaleListChunk = 2000
	// scalePlantNS is the namespace of the planted failures.
	scalePlantNS = "plants"
	// scaleCertLife and scaleClaimLife are how many looks a custom
	// resource lives before it is deleted.
	scaleCertLife  = 12
	scaleClaimLife = 360
)

// scaleReasons are the Warning event reasons of the background noise:
// the transient ones a healthy pod gets, which are no evidence of failure
// while the pod is ready. (A reason such as FailedMount opens an incident
// on its own; the planted failures are the only ones the run expects.)
var scaleReasons = []string{
	"Unhealthy", "BackOff", "FailedScheduling", "Evicted", "Failed",
	"ImagePullBackOff",
}

// scaleLog is a generated cluster: the log, when the sources sync, and
// the roots the planted failures must be found at.
type scaleLog struct {
	log    replay.Log
	syncAt time.Time
	// churn is the number of observations after the sync.
	churn  int
	plants []inventory.EntityID
}

type scaleGen struct {
	p   scaleProfile
	c   *cluster
	rng *rand.Rand
	ws  []*workload
	// gen counts how often each replica slot was replaced.
	gen    []int
	later  map[int][]func()
	look   int
	seq    int
	stats  int
	listed int
	acc    map[string]float64
	plants []inventory.EntityID
	// nodeApp runs on the node that fails.
	nodeApp *workload
}

// generateScale builds the log of profile p, starting at start.
func generateScale(p scaleProfile, start time.Time) scaleLog {
	g := &scaleGen{
		p: p, c: newCluster(start, ""),
		rng:   rand.New(rand.NewPCG(scaleSeed, uint64(p.pods()))),
		later: map[int][]func(){}, acc: map[string]float64{},
	}
	g.listCluster()
	g.c.after(time.Second)
	syncAt := g.c.now
	listed := len(g.c.entries)
	g.churn(syncAt)
	log := g.c.log()
	return scaleLog{log: log, syncAt: syncAt,
		churn: len(log.Entries) - listed, plants: g.plants}
}

func (g *scaleGen) nodeName(i int) string { return fmt.Sprintf("n%d", i) }

func (g *scaleGen) namespace(i int) string {
	return fmt.Sprintf("ns-%d", i%scaleNamespaces)
}

// list delivers objects as part of the initial list, moving simulated
// time on after every scaleListChunk objects.
func (g *scaleGen) list(objects ...runtime.Object) {
	g.c.list(objects...)
	g.listed += len(objects)
	if g.listed >= scaleListChunk {
		g.listed = 0
		g.c.after(time.Second)
	}
}

func (g *scaleGen) listCluster() {
	for i := range g.p.nodes {
		g.list(g.c.node(g.nodeName(i), fmt.Sprintf("zone-%d", i%3)))
	}
	g.list(g.c.node("n-plant", "zone-0"))
	for i := range g.p.deployments {
		w := g.c.deployment(g.namespace(i), fmt.Sprintf("app-%d", i),
			fmt.Sprintf("registry.example.com/app-%d:1", i),
			int32(g.p.replicas))
		g.ws = append(g.ws, w)
		g.gen = append(g.gen, make([]int, g.p.replicas)...)
		d, rs := w.objects()
		g.list(d, rs)
		for r := range g.p.replicas {
			g.list(g.pod(i, r))
		}
	}
	g.plantFromStart()
}

// nodeFor places replica r of workload w in generation gen on a node.
func (g *scaleGen) nodeFor(w, r, gen int) string {
	return g.nodeName((w*g.p.replicas + r + gen*7) % g.p.nodes)
}

// pod is the current pod of replica r of workload w.
func (g *scaleGen) pod(w, r int, states ...podState) *corev1.Pod {
	gen := g.gen[w*g.p.replicas+r]
	return g.ws[w].pod(r+g.p.replicas*gen, g.nodeFor(w, r, gen), states...)
}

// take returns how many events of a per-hour rate fall in one look; the
// fractions carry over, so the totals are exact.
func (g *scaleGen) take(name string, perHour int) int {
	g.acc[name] += float64(perHour) * g.p.look.Hours()
	n := int(g.acc[name])
	g.acc[name] -= float64(n)
	return n
}

// at schedules f for a later look.
func (g *scaleGen) at(look int, f func()) {
	g.later[look] = append(g.later[look], f)
}

// churn runs the busy period after the sync.
func (g *scaleGen) churn(syncAt time.Time) {
	looks := int(g.p.churn / g.p.look)
	g.planLate(looks)
	for g.look = 1; g.look <= looks; g.look++ {
		g.c.now = syncAt.Add(time.Duration(g.look) * g.p.look)
		for _, f := range g.later[g.look] {
			f()
		}
		g.warnings()
		g.replacements()
		g.certRequests()
		g.nodeClaims()
		g.usage()
	}
	g.finishLate(looks)
}

// finishLate runs, at the end of the churn, what was scheduled for after
// it: a resource that was created is also approved, so no custom
// resource is left waiting for a look that never comes.
func (g *scaleGen) finishLate(looks int) {
	var rest []int
	for at := range g.later {
		if at > looks {
			rest = append(rest, at)
		}
	}
	slices.Sort(rest)
	for _, at := range rest {
		for _, f := range g.later[at] {
			f()
		}
	}
}

func (g *scaleGen) warnings() {
	for range g.take("warnings", g.p.warningsPerHour) {
		w, r := g.rng.IntN(len(g.ws)), g.rng.IntN(g.p.replicas)
		reason := scaleReasons[g.rng.IntN(len(scaleReasons))]
		g.c.warn(g.c.warningEvent(g.pod(w, r), "Pod", reason,
			fmt.Sprintf("%s attempt %d", reason, g.rng.IntN(97)),
			"kubelet", int32(g.rng.IntN(50)+1)))
	}
}

// replacements deletes pods and creates their successors, as rollouts,
// evictions and autoscaling do.
func (g *scaleGen) replacements() {
	for range g.take("replace", g.p.replacementsPerHour) {
		w, r := g.rng.IntN(len(g.ws)), g.rng.IntN(g.p.replicas)
		old := g.pod(w, r)
		g.gen[w*g.p.replicas+r]++
		g.c.remove(old)
		g.c.create(g.pod(w, r, startedNow))
	}
}

// usage is the kubelet's memory samples, every pod once per statsEvery.
func (g *scaleGen) usage() {
	perHour := int(float64(g.p.pods()) * float64(time.Hour) /
		float64(g.p.statsEvery))
	for range g.take("usage", perHour) {
		i := g.stats
		g.stats++
		w, r := i/g.p.replicas%len(g.ws), i%g.p.replicas
		g.c.emit(inventory.Observation{
			Kind: inventory.Observed, Source: kube.StatsSource,
			At: g.c.now, Entity: podID(g.pod(w, r)),
			Attributes: map[string]inventory.Value{
				kube.AttrMemoryWorking: inventory.Number(
					float64(100<<20 + (i*7919+g.look)%(50<<20))),
			},
		})
	}
}

func (g *scaleGen) certRequests() {
	for range g.take("certs", g.p.certRequestsPerHour) {
		g.seq++
		cr := scaleCustom(g.c, "cert-manager.io/v1", "CertificateRequest",
			g.namespace(g.seq), fmt.Sprintf("cr-%d", g.seq),
			"Ready", "False", "Pending")
		g.c.create(cr)
		g.at(g.look+1, func() {
			g.c.update(scaleCondition(g.c, cr, "Ready", "True", "Issued"))
		})
		g.at(g.look+scaleCertLife, func() { g.c.remove(cr) })
	}
}

func (g *scaleGen) nodeClaims() {
	for range g.take("claims", g.p.nodeClaimsPerHour) {
		g.seq++
		nc := scaleCustom(g.c, "karpenter.sh/v1", "NodeClaim", "",
			fmt.Sprintf("claim-%d", g.seq), "Launched", "False", "Launching")
		g.c.create(nc)
		g.at(g.look+6, func() {
			g.c.update(scaleCondition(g.c, nc, "Initialized", "True",
				"Initialized"))
		})
		g.at(g.look+scaleClaimLife, func() { g.c.remove(nc) })
	}
}

// scaleCustom is a custom resource whose controller reports one
// condition.
func scaleCustom(
	c *cluster, apiVersion, kind, namespace, name, condition, status,
	reason string,
) *unstructured.Unstructured {
	meta := clusterMeta(c, namespace, name, strings.ToLower(kind))
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"spec":   map[string]any{},
		"status": map[string]any{"observedGeneration": int64(1)},
	}}
	u.SetName(meta.Name)
	u.SetNamespace(meta.Namespace)
	u.SetUID(meta.UID)
	u.SetGeneration(1)
	clusterCondition(u, condition, status, reason, "", c.now)
	return u
}

// scaleCondition is the next version of a custom resource with one
// condition changed.
func scaleCondition(
	c *cluster, u *unstructured.Unstructured, condition, status, reason string,
) *unstructured.Unstructured {
	next := last(c, u)
	clusterCondition(next, condition, status, reason, "", c.now)
	return next
}
