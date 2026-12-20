package explain

import (
	"fmt"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	probedDB     = "db.example.com:5432"
	timeoutToDB  = "dial tcp db.example.com:5432: i/o timeout"
	untrustedTLS = `Get "https://api.example.com:8443/v1": tls: failed to ` +
		"verify certificate: x509: certificate signed by unknown authority"
)

// probedStorm makes three workloads of two pods call endpoint and fail
// with text, while kwatch's probe of the endpoint recorded attrs. It
// returns the first container.
func probedStorm(
	f *fixture, endpoint, text string, a map[string]inventory.Value,
) inventory.EntityID {
	ep := inventory.CoreID(kube.KindExternalEndpoint, "", endpoint)
	f.add(ep)
	f.attrs(ep, a)
	var first inventory.EntityID
	for i := 0; i < 3; i++ {
		for _, pod := range f.workload("shop", fmt.Sprintf("app%d", i), 2) {
			f.relate(pod, inventory.Calls, ep)
			f.failError(containerOf(pod), "CrashLoop", text)
			if first.IsZero() {
				first = containerOf(pod)
			}
		}
	}
	return first
}

// slowAttrs is a probe that connected in 2.4 s against a 1 s limit.
func slowAttrs(latency float64) map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrHealthy:       inventory.Bool(true),
		kube.AttrLatencyMS:     inventory.Number(latency),
		kube.AttrLatencySlowMS: inventory.Number(1000),
	}
}

// tlsAttrs is a probe that connected and whose handshake ended in state.
func tlsAttrs(state string) map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrHealthy:   inventory.Bool(true),
		kube.AttrLatencyMS: inventory.Number(30),
		kube.AttrTLSState:  inventory.Text(state),
	}
}

var probeDegradedRowCases = []rowCase{
	{row: RuleExternalEndpointSlow,
		want: "external-endpoint//" + probedDB,
		build: func(f *fixture) inventory.EntityID {
			return probedStorm(f, probedDB, timeoutToDB, slowAttrs(2400))
		}},
	{row: RuleExternalEndpointTLS,
		want: "external-endpoint//api.example.com:8443",
		build: func(f *fixture) inventory.EntityID {
			return probedStorm(f, "api.example.com:8443", untrustedTLS,
				tlsAttrs(kube.TLSUntrusted))
		}},
}

// blamesEndpoint reports whether the explanation blames the endpoint
// for the effect.
func blamesEndpoint(e Explanation, effect inventory.EntityID) bool {
	c, ok := e.CauseOf(effect)
	return ok && c.Root.Kind == KindExternalEndpoint
}

func TestProbeDegradedNeedsWhatTheProbeAndTheCallersSay(t *testing.T) {
	cases := map[string]struct {
		endpoint, text string
		attrs          map[string]inventory.Value
	}{
		"connects within the limit": {probedDB, timeoutToDB,
			slowAttrs(300)},
		"slow but callers are refused": {probedDB, refusedDB,
			slowAttrs(2400)},
		"slow with no limit recorded": {probedDB, timeoutToDB,
			map[string]inventory.Value{
				kube.AttrHealthy:   inventory.Bool(true),
				kube.AttrLatencyMS: inventory.Number(2400)}},
		"verified certificate": {"api.example.com:8443", untrustedTLS,
			tlsAttrs(kube.TLSOK)},
		"untrusted but callers time out": {probedDB, timeoutToDB,
			tlsAttrs(kube.TLSUntrusted)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			effect := probedStorm(f, c.endpoint, c.text, c.attrs)

			if blamesEndpoint(f.explain(), effect) {
				t.Fatalf("the endpoint was blamed: %v", causes(f.explain()))
			}
		})
	}
}

func TestProbeDegradedLeavesOneWorkloadToItself(t *testing.T) {
	f := newFixture(t)
	ep := inventory.CoreID(kube.KindExternalEndpoint, "", probedDB)
	f.add(ep)
	f.attrs(ep, slowAttrs(2400))
	pods := f.workload("shop", "api", 2)
	for _, pod := range pods {
		f.relate(pod, inventory.Calls, ep)
		f.failError(containerOf(pod), "CrashLoop", timeoutToDB)
	}

	if blamesEndpoint(f.explain(), containerOf(pods[0])) {
		t.Fatalf("one workload blamed a dependency that only looks " +
			"slow from kwatch")
	}
}

func TestProbeDegradedStaysOffWhenTheProbeFailed(t *testing.T) {
	f := newFixture(t)
	attrs := slowAttrs(2400)
	attrs[kube.AttrHealthy] = inventory.Bool(false)
	effect := probedStorm(f, probedDB, timeoutToDB, attrs)

	e := f.explain()

	c, ok := e.CauseOf(effect)
	if ok && (c.Row == RuleExternalEndpointSlow ||
		c.Row == RuleExternalEndpointTLS) {
		t.Fatalf("a failed probe is the unreachable row's, got %s", c.Row)
	}
}

func TestProbeDegradedLeavesAOneNodeFailureToTheNode(t *testing.T) {
	f := newFixture(t)
	nodes := f.nodes("zone-a", "n1", "n2")
	ep := inventory.CoreID(kube.KindExternalEndpoint, "", probedDB)
	f.add(ep)
	f.attrs(ep, slowAttrs(2400))
	var effect inventory.EntityID
	for i := 0; i < 3; i++ {
		pods := f.workload("shop", fmt.Sprintf("app%d", i), 2, nodes...)
		f.relate(pods[0], inventory.Calls, ep)
		f.attrs(pods[1], map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(true)})
		f.failError(containerOf(pods[0]), "CrashLoop", timeoutToDB)
		effect = containerOf(pods[0])
	}

	if blamesEndpoint(f.explain(), effect) {
		t.Fatalf("replicas on other nodes work, the endpoint is not it")
	}
}
