package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// agentSays is agentCase with the agent's own error: the pods of two
// workloads fail on n1 beside a crashing network agent. It returns the
// agent pod and a failing pod.
func agentSays(f *fixture, text string) (agent, pod inventory.EntityID) {
	pod = agentCase(f)
	agent = inventory.CoreID(kube.KindPod, "kube-system", "cni-n1")
	f.findings[agent] = nil
	f.fail(agent, detection.ModeCrashLoop, failingH, 1, text)
	return agent, pod
}

// A network agent that says its node has no pod address left fails
// because of its node: the node is the cause of its crash, and the agent
// is not blamed for the pods beside it. Those are its words when the
// pods' own sandbox events have expired.
func TestAgentOutOfAddressesNamesItsNode(t *testing.T) {
	f := newFixture(t)
	agent, pod := agentSays(f, "failed to initialize ipamd: "+
		"no IP addresses available")

	e := f.explain()
	c := requireCause(t, e, agent, "node//n1")
	if c.Row != RuleNodeNoPodAddress {
		t.Fatalf("row = %s, want %s", c.Row, RuleNodeNoPodAddress)
	}
	if c, ok := e.CauseOf(pod); ok && c.Root == agent {
		t.Fatalf("cause of %s = the agent, whose own error names its "+
			"node", pod)
	}
}

// An agent that crashes for another reason is still blamed for the pods
// on its node.
func TestAgentCrashingForItsOwnReasonStaysTheCause(t *testing.T) {
	f := newFixture(t)
	agent, pod := agentSays(f, "panic: invalid configuration")

	requireCause(t, f.explain(), pod, agent.String())
}

// The agent is no candidate for the pods beside it once its own words
// say its node is out of addresses; an agent crashing for its own
// reason stays one.
func TestAgentOutOfAddressesIsVetoed(t *testing.T) {
	for _, tc := range []struct {
		text string
		veto bool
	}{
		{"failed to initialize ipamd: no IP addresses available", true},
		{"panic: invalid configuration", false},
	} {
		f := newFixture(t)
		agent, _ := agentSays(f, tc.text)
		o := scoreOf(t, f, agent, scoreAgentOutOfAddresses)
		if got := o.veto != ""; got != tc.veto {
			t.Fatalf("%q: veto = %q, want vetoed %v", tc.text, o.veto,
				tc.veto)
		}
	}
}
