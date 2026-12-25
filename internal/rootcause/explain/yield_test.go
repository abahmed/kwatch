package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// candidateOf is a scored candidate that covers effects through row.
func candidateOf(
	id inventory.EntityID, row Row, code rootcause.ProofCode,
	effects ...inventory.EntityID,
) scored {
	c := &candidate{id: id, covers: map[inventory.EntityID]coverage{}}
	for _, effect := range effects {
		c.covers[effect] = coverage{match: rowMatch{row: row}}
	}
	return scored{c: c, raw: 0.8, confidence: 0.8,
		contributions: []Contribution{{Code: code}}}
}

// A release whose new revision alone fails takes its own pods from the
// node whose pressure is beside them; the node keeps what is not the
// release's.
func TestANodeUnderPressureYieldsToAFailingRelease(t *testing.T) {
	for _, shared := range []bool{false, true} {
		f := newFixture(t)
		node := f.nodes("zone-a", "n1")[0]
		pod := f.workload("shop", "api", 1, node)[0]
		other := f.workload("shop", "cart", 1, node)[0]
		effects := []inventory.EntityID{pod}
		if shared {
			effects = append(effects, other)
		}
		pressure := candidateOf(node, Row{Name: "node-pid-pressure"}, "",
			effects...)
		release := candidateOf(inventory.CoreID(kube.KindDeployment, "shop",
			"api"), Row{Name: "rollout"}, rootcause.ProofNewRevisionFails,
			pod)

		newView(f.snapshot()).yieldToRelease([]scored{pressure, release})
		if _, kept := pressure.c.covers[pod]; kept != shared {
			t.Fatalf("shared %v: node keeps the pod = %v", shared, kept)
		}
	}
}

// A pod behind a Service hands what it explains to its workload when
// every pod of the workload fails, not when one is still well.
func TestAFailingBackendPodYieldsToItsWorkload(t *testing.T) {
	for _, all := range []bool{true, false} {
		f := newFixture(t)
		pods := f.workload("shop", "builder", 2)
		f.fail(pods[0], detection.ModeNotReady, failingH, 1, "")
		if all {
			f.fail(pods[1], detection.ModeNotReady, failingH, 1, "")
		}
		service := inventory.CoreID(kube.KindService, "shop", "builder")
		owner := inventory.CoreID(kube.KindDeployment, "shop", "builder")
		viable := newView(f.snapshot()).yieldToWorkload([]scored{
			candidateOf(pods[0], Row{Name: "backends-failing",
				Link: LinkBacks}, "", service),
			candidateOf(owner, selfRow, "", pods[0])})

		if got := len(viable) == 1; got != all {
			t.Fatalf("all failing %v: pod yielded = %v", all, got)
		}
		if _, ok := viable[len(viable)-1].c.covers[service]; ok != all {
			t.Fatalf("all failing %v: workload covers the Service = %v",
				all, ok)
		}
	}
}

// A driver that answers the claim with its own refusal is up: its later
// crashes are not what the claim waits for. An answer that says nobody
// was there keeps it a suspect.
func TestADriverThatRefusesAClaimIsNotDown(t *testing.T) {
	for code, blamed := range map[string]bool{
		"ResourceExhausted": false, "Unavailable": true} {
		f := newFixture(t)
		claim := crashingProvisioner(f, 1)
		f.note(claim, "failed to provision volume with StorageClass "+
			"\"ebs\": rpc error: code = "+code+" desc = no")
		f.now = t0.Add(4 * time.Minute)

		c, ok := f.explain().CauseOf(claim)
		if got := ok && c.Row == "provisioner-down"; got != blamed {
			t.Errorf("%s: driver blamed = %v, want %v", code, got, blamed)
		}
	}
}

// A driver first seen crashing when kwatch started may have crashed
// before the claim.
func TestADriverSeenCrashingAtStartIsStillASuspect(t *testing.T) {
	f := newFixture(t)
	claim := crashingProvisioner(f, 8)
	s := f.snapshot()
	s.Started = t0.Add(8 * time.Minute)
	requireCause(t, Explain(s), claim,
		"deployment/kube-system/ebs-csi-controller")
}

// lookupOfDB is one app failing to look up the Service db, which has an
// address, while the DNS probe fails since minute probed.
func lookupOfDB(f *fixture, probed int) inventory.EntityID {
	effects := dnsVictims(f, "dial tcp: lookup db.shop.svc.cluster."+
		"local on 10.96.0.10:53: no such host", "a")
	f.observe(inventory.CoreID(kube.KindService, "shop", "db"),
		map[string]inventory.Value{
			kube.AttrClusterIP: inventory.Text("10.96.0.50")})
	f.fail(kube.ClusterDNS,
		detection.ModeProbe, failingH, probed, "i/o timeout")
	return effects[0]
}

// The name of a Service that exists did not resolve while the DNS fails
// its probe: the DNS is the cause for one app as for many, also when the
// probe noticed after the app did.
func TestAnExistingServiceThatDoesNotResolveBlamesTheDNS(t *testing.T) {
	for _, probed := range []int{1, 6} {
		f := newFixture(t)
		effect := lookupOfDB(f, probed)
		requireCause(t, f.explain(), effect, "cluster-dns//cluster-dns")
	}
}

// The kubelet's own words on an evicted pod say what it used when kwatch
// missed the readings.
func TestDiskHogIsReadFromTheEvictionMessage(t *testing.T) {
	f := newFixture(t)
	nodes, hog := hogCase(f)
	for _, name := range []string{"ingest-1-0", "ingest-1-1"} {
		f.observe(inventory.CoreID(kube.KindPod, "media", name),
			map[string]inventory.Value{
				kube.AttrReason: inventory.Text("Evicted"),
				kube.AttrPhase:  inventory.Text("Failed"),
				kube.AttrMessage: inventory.Text("The node was low on " +
					"resource: ephemeral-storage. Threshold quantity: " +
					"10%, available: 3%. Container app was using 41Gi, " +
					"request is 0, has larger consumption of " +
					"ephemeral-storage. ")})
	}
	requireCause(t, f.explain(), nodes[0], hog.String())
}

func TestEphemeralUsedReadsOnlyTheKubeletsEviction(t *testing.T) {
	for message, want := range map[string]float64{
		"Container app was using 2Gi, request is 0, has larger " +
			"consumption of ephemeral-storage. Container log was using " +
			"1Gi, request is 0, has larger consumption of " +
			"ephemeral-storage.": 3 * gibibyte,
		"Container app was using 2Gi, request is 0, has larger " +
			"consumption of memory.": 0,
		"": 0,
	} {
		f := newFixture(t)
		pod := f.workload("media", "ingest", 1)[0]
		f.observe(pod, map[string]inventory.Value{
			kube.AttrMessage: inventory.Text(message)})
		e, _ := f.model.Entity(pod)
		if got := ephemeralUsed(e); got != want {
			t.Errorf("%q = %v, want %v", message, got, want)
		}
	}
}
