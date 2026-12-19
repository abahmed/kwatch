package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

const ceilingDB = "db.example.com:5432"

var unreadyCallerRowCases = []rowCase{
	{row: RuleExternalEndpointUnreadyCallers,
		want: "external-endpoint//" + ceilingDB,
		build: func(f *fixture) inventory.EntityID {
			pods := ceilingCallers(f, false)
			for _, pod := range pods {
				f.fail(pod, "NotReady", degradedH, 3, probeTimeout)
			}
			return pods[0]
		}},
	{row: RuleExternalEndpointUnavailableCallers,
		want: "external-endpoint//" + ceilingDB,
		build: func(f *fixture) inventory.EntityID {
			ceilingCallers(f, false)
			return unavailableService(f)
		}},
	{row: RuleClusterDNSFailsProbe, want: "cluster-dns//cluster-dns",
		build: func(f *fixture) inventory.EntityID {
			return lookupFails(f)
		}},
}

// lookupFails is cluster DNS failing while kwatch's probe of the
// database fails on its name lookup; it returns the database.
func lookupFails(f *fixture) inventory.EntityID {
	f.fail(kube.ClusterDNS, "Unavailable.CoreDNS", failingH, 1, "")
	db := inventory.CoreID(kube.KindExternalEndpoint, "", ceilingDB)
	f.add(db)
	f.attrs(db, map[string]inventory.Value{
		kube.AttrHealthy: inventory.Bool(false)})
	f.fail(db, "ActiveProbe", failingH, 1, "dial tcp: lookup "+
		"db.example.com on 10.96.0.10:53: read udp: i/o timeout")
	return db
}

// ceilingCallers is ceilingCase with its pods running and unready and
// configured to call the database, which kwatch's probe finds down, or,
// with answers, up.
func ceilingCallers(f *fixture, answers bool) []inventory.EntityID {
	pods := ceilingCase(f)
	db := inventory.CoreID(kube.KindExternalEndpoint, "", ceilingDB)
	f.add(db)
	f.attrs(db, map[string]inventory.Value{
		kube.AttrHealthy: inventory.Bool(answers)})
	if !answers {
		f.fail(db, "ActiveProbe", failingH, 1, "i/o timeout")
	}
	for _, pod := range pods {
		f.relate(pod, inventory.Calls, db)
		f.attrs(pod, map[string]inventory.Value{
			kube.AttrPhase: inventory.Text("Running"),
			kube.AttrReady: inventory.Bool(false)})
	}
	return pods
}

// unavailableService marks the service-a Deployment short of replicas
// and returns it.
func unavailableService(f *fixture) inventory.EntityID {
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	f.fail(deployment, "Unavailable", degradedH, 3, "")
	return deployment
}

// The same ceiling with the database answering kwatch's probe: the
// limit is what is too low, for the pods and for the Deployment.
func TestCeilingStaysWhenTheDependencyAnswers(t *testing.T) {
	f := newFixture(t)
	pods := ceilingCallers(f, true)
	for _, pod := range pods {
		f.fail(pod, "NotReady", degradedH, 3, probeTimeout)
	}
	deployment := unavailableService(f)
	e := f.explain()
	for _, effect := range []inventory.EntityID{pods[0], deployment} {
		c, ok := e.CauseOf(effect)
		if !ok || c.Root.Kind != kube.KindHPA {
			t.Fatalf("%s: cause = %+v, want the autoscaler", effect, c)
		}
	}
}

// Pods that are ready say nothing of the endpoint: a Deployment short of
// replicas for another reason is not blamed on what its pods call.
func TestReadyCallersLeadNowhere(t *testing.T) {
	f := newFixture(t)
	for _, pod := range ceilingCallers(f, false) {
		f.attrs(pod, map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(true)})
	}
	deployment := unavailableService(f)
	v := newView(f.snapshot())
	if hops := v.unreadyCallHops(deployment); len(hops) != 0 {
		t.Fatalf("hops = %+v, want none", hops)
	}
}

// While the database is down, the endpoint the unready pods wait on is
// the cause, not the ceiling.
func TestCeilingYieldsWhileItsPodsDependencyIsDown(t *testing.T) {
	f := newFixture(t)
	ceilingCallers(f, false)
	deployment := unavailableService(f)
	v := newView(f.snapshot())
	hpa := inventory.CoreID(kube.KindHPA, "shop", "service-a")
	if !v.scaledCallsFailing(hpa) {
		t.Fatal("the scaled pods' failing dependency was not found")
	}
	c, ok := f.explain().CauseOf(deployment)
	if !ok || c.Root.Kind != KindExternalEndpoint {
		t.Fatalf("cause = %+v, want the endpoint", c)
	}
}

// With no unready pod to tie the shortfall to the endpoint, as after a
// watch that dropped, the ceiling is still never blamed while a
// dependency the workload calls is down, and is likely once that
// dependency answers.
func TestCeilingFollowsTheDependency(t *testing.T) {
	for _, answers := range []bool{false, true} {
		f := newFixture(t)
		for _, pod := range ceilingCallers(f, answers) {
			f.attrs(pod, map[string]inventory.Value{
				kube.AttrReady: inventory.Bool(true)})
		}
		deployment := unavailableService(f)
		c, ok := f.explain().CauseOf(deployment)
		blamed := ok && c.Root.Kind == kube.KindHPA
		if blamed != answers {
			t.Fatalf("answers %v: cause = %+v", answers, c)
		}
		if answers && c.Confidence < rootcause.Likely {
			t.Fatalf("answers: confidence %.2f", c.Confidence)
		}
	}
}

// Unready pods whose readiness is refused, not timed out, are not
// waiting on the endpoint: the pod row needs the timeout.
func TestUnreadyCallersNeedTheirChecksToTimeOut(t *testing.T) {
	f := newFixture(t)
	pods := ceilingCallers(f, false)
	for _, pod := range pods {
		f.fail(pod, "NotReady", degradedH, 3, "Readiness probe failed: "+
			"dial tcp 10.0.0.7:8080: connect: connection refused")
	}
	c, ok := f.explain().CauseOf(pods[0])
	if ok && c.Row == RuleExternalEndpointUnreadyCallers {
		t.Fatalf("refused checks blamed on the endpoint: %+v", c)
	}
}

// While cluster DNS fails, unready pods that call an endpoint kwatch
// cannot even look up are not blamed on it, and the endpoint is turned
// down, so the reason is on record. An endpoint that was looked up and
// timed out is still the cause.
func TestUnreachedEndpointIsVetoed(t *testing.T) {
	for _, lookup := range []bool{true, false} {
		f := newFixture(t)
		pods := ceilingCallers(f, false)
		for _, pod := range pods {
			f.fail(pod, "NotReady", degradedH, 3, probeTimeout)
		}
		if lookup {
			lookupFails(f)
		} else {
			f.fail(kube.ClusterDNS, "Unavailable.CoreDNS", failingH, 1, "")
		}
		c, ok := f.explain().CauseOf(pods[0])
		blamed := ok && c.Root.Kind == KindExternalEndpoint
		if blamed == lookup {
			t.Fatalf("lookup fails %v: cause %+v", lookup, c)
		}
	}
}
