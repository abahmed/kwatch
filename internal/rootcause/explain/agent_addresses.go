package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func init() {
	scorers = append(scorers,
		scorer{"agent-out-of-addresses", scoreAgentOutOfAddresses})
}

// scoreAgentOutOfAddresses vetoes a node agent whose own error says its
// node has no pod address left: it fails because of its node, so it is
// not what keeps the pods beside it from starting.
func scoreAgentOutOfAddresses(v *view, c *candidate) outcome {
	if c.id.Kind != kube.KindPod || !v.agentOutOfAddresses(c.id) {
		return outcome{}
	}
	return outcome{veto: "its own error says its node has no pod " +
		"address left"}
}

// agentOutOfAddresses reports a node's own agent (a DaemonSet pod that
// serves its node) whose error says the node has no pod address left:
// "failed to initialize ipamd: no IP addresses available". Its words
// name the node as the cause of its crash (RuleNodeNoPodAddress), and
// the agent is no cause of the pods beside it
// (scoreAgentOutOfAddresses). They are what is left to read once the
// pods' own sandbox events have expired.
func (v *view) agentOutOfAddresses(pod inventory.EntityID) bool {
	if !v.daemonPod(pod) {
		return false
	}
	text := v.failureText(pod)
	for _, words := range failtext.AddressesUsedUp {
		if strings.Contains(text, words) {
			return true
		}
	}
	return false
}
