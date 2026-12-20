package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// apiRefusal is the error a Kubernetes client prints when the API
// server refuses its call under priority and fairness.
const apiRefusal = "failed to list *v1.Pod: the server has received " +
	"too many requests and has asked us to try again later (get pods)"

// throttlingMode is the API server's finding while it throttles.
const throttlingMode = detection.ModeThrottlingAPIServer

// throttledClients crash-loops the containers of the named workloads in
// shop with text, and gives the API server a finding in mode. It
// returns the first container.
func throttledClients(
	f *fixture, mode detection.Mode, text string, names ...string,
) inventory.EntityID {
	f.fail(kube.APIServer, mode, degradedH, 1, "API server finding")
	var first inventory.EntityID
	for _, name := range names {
		for _, pod := range f.workload("shop", name, 2) {
			f.failError(containerOf(pod), detection.ModeCrashLoop, text)
			if first.IsZero() {
				first = containerOf(pod)
			}
		}
	}
	return first
}

var apiThrottleRowCases = []rowCase{
	{row: RuleAPIServerThrottles, want: "apiserver//kube-apiserver",
		build: func(f *fixture) inventory.EntityID {
			return throttledClients(f, throttlingMode, apiRefusal,
				"cart", "search")
		}},
}

// Every workload that quotes the API server's refusal while it throttles
// is explained by the API server, by the throttling row.
func TestAPIServerThrottlingExplainsEveryRefusedClient(t *testing.T) {
	f := newFixture(t)
	throttledClients(f, throttlingMode, apiRefusal, "cart", "search",
		"invoices")

	e := f.explain()

	for _, name := range []string{"cart", "search", "invoices"} {
		effect := containerOf(inventory.CoreID(kube.KindPod, "shop",
			name+"-1-0"))
		c := requireCause(t, e, effect, "apiserver//kube-apiserver")
		if c.Row != RuleAPIServerThrottles {
			t.Fatalf("row of %s = %s", name, c.Row)
		}
	}
}

// The API server is not blamed when one of the facts is missing: a
// finding other than throttling, a 429 from another server, or one
// workload alone, which may be the client that floods it.
func TestAPIServerThrottlingNeedsBothFactsAndSeveralWorkloads(t *testing.T) {
	cases := []struct {
		name      string
		mode      detection.Mode
		text      string
		workloads []string
	}{
		{"slow writes, no throttling", detection.ModeLatencyWrites,
			apiRefusal, []string{"cart", "search"}},
		{"another server's 429", throttlingMode, "POST https://api." +
			"partner.example/v2/orders: 429 Too Many Requests",
			[]string{"cart", "search"}},
		{"one workload", throttlingMode, apiRefusal, []string{"cart"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			effect := throttledClients(f, tc.mode, tc.text,
				tc.workloads...)

			c, ok := f.explain().CauseOf(effect)
			if ok && (c.Row == RuleAPIServerThrottles ||
				c.Root == kube.APIServer) {
				t.Fatalf("API server blamed: %s by %s", c.Root, c.Row)
			}
		})
	}
}

// The signal reads only the API server's own wording of a 429.
func TestAPIThrottledSignalReadsOnlyTheAPIServersWording(t *testing.T) {
	for text, want := range map[string]bool{
		apiRefusal: true,
		"Error from server (TooManyRequests): the server has received " +
			"too many requests and has asked us to try again later": true,
		"429 Too Many Requests":                                false,
		"rate limit exceeded, too many requests":               false,
		"the server is currently unable to handle the request": false,
	} {
		if got := hasSignal(SignalAPIThrottled, text); got != want {
			t.Errorf("hasSignal(%q) = %v, want %v", text, got, want)
		}
	}
}

// The row outranks the shared error signature: the words name who
// refused the call.
func TestAPIThrottleRowOutranksSharedSignature(t *testing.T) {
	priors := map[string]float64{}
	for _, row := range Table() {
		priors[row.Name] = row.Prior
	}
	if priors[RuleAPIServerThrottles] <=
		priors["shared-failure-signature"] {
		t.Fatalf("prior %v must exceed shared-failure-signature's %v",
			priors[RuleAPIServerThrottles],
			priors["shared-failure-signature"])
	}
}
