package investigate

import (
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// signatureOf is the failure signature of one log line of the crashing
// container, with services in the model.
func signatureOf(
	t *testing.T, line string, services map[inventory.EntityID]string,
) signature {
	t.Helper()
	observations := []inventory.Observation{
		observed(crashPod, nil), observed(crashContainer, nil),
		related(crashContainer, inventory.PartOf, crashPod),
	}
	for id, ip := range services {
		observations = append(observations, observed(id,
			map[string]inventory.Value{kube.AttrClusterIP: text(ip)}))
	}
	p := incidentOf(crashContainer, finding(crashContainer, "CrashLoop"))
	report := []incident.Section{{Check: incident.CheckLogs,
		Lines: []string{line}}}
	return failureSignature(testModel(t, observations...), p, report)
}

// A host outside the cluster is no local Service, even when its first
// label is a Service's name (before: api.example.com:443 matched the
// Service shop/api).
func TestExternalHostMatchesNoLocalService(t *testing.T) {
	api := inventory.CoreID(kube.KindService, "shop", "api")
	sig := signatureOf(t, `Post "https://api.example.com:443/v1/charges":`+
		` dial tcp 54.187.174.169:443: i/o timeout`,
		map[inventory.EntityID]string{api: "10.96.0.42"})
	if sig.found {
		t.Fatalf("external host linked to %v", sig.target)
	}
}

// A host:port in a cluster form still names its Service.
func TestClusterHostPortMatchesItsService(t *testing.T) {
	db := inventory.CoreID(kube.KindService, "shop", "db")
	for _, line := range []string{
		"pool addr=db:5432: connect: connection refused",
		"pool addr=db.shop.svc.cluster.local:5432: connection refused",
	} {
		sig := signatureOf(t, line,
			map[inventory.EntityID]string{db: "10.96.14.7"})
		if !sig.found || sig.target != db {
			t.Errorf("%q: target %v found %v, want %v", line, sig.target,
				sig.found, db)
		}
	}
}

// The resolver answered "no such host": the name failed, not the
// resolver at the address after "on" (before: the line was linked to
// the DNS Service).
func TestNoSuchHostIsNotTheResolver(t *testing.T) {
	dns := inventory.CoreID(kube.KindService, "kube-system", "kube-dns")
	sig := signatureOf(t, "dial tcp: lookup payments.shop.svc.cluster."+
		"local on 10.96.0.10:53: no such host",
		map[inventory.EntityID]string{dns: "10.96.0.10"})
	if sig.found && sig.target == dns {
		t.Fatalf("the failed name is linked to the resolver %v", dns)
	}
}

// A resolver that does not answer is what failed.
func TestUnansweredLookupIsTheResolver(t *testing.T) {
	dns := inventory.CoreID(kube.KindService, "kube-system", "kube-dns")
	sig := signatureOf(t, "dial tcp: lookup payments.shop.svc.cluster."+
		"local on 10.96.0.10:53: read udp 10.244.0.5:40000->"+
		"10.96.0.10:53: i/o timeout",
		map[inventory.EntityID]string{dns: "10.96.0.10"})
	if !sig.found || sig.target != dns {
		t.Fatalf("target %v found %v, want the resolver", sig.target,
			sig.found)
	}
}
