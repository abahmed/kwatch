package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A node blamed only for the pods it cannot set up is Ready: neither it
// nor a workload it holds "is down", and the node's own state is said
// in the rule's words. A node that is NotReady is still down.
func TestNodeThatOnlyFailsPodSetupIsNotDown(t *testing.T) {
	node := inventory.CoreID(kube.KindNode, "", "n3")
	app := inventory.CoreID(kube.KindDeployment, "shop", "app-a")
	p := incident.Incident{Root: node, Tier: incident.Page,
		Cause: &rootcause.CauseRecord{Root: node,
			Rule: explain.RuleNodeCannotStartPods}}

	assert.Equal(t, "is failing", stateWords(p))
	assert.Equal(t, "cannot set up the pods it is given",
		subjectState(p, node))
	assert.Equal(t, "is failing", subjectState(p, app))

	p.Cause.Rule = "node-not-ready"
	assert.Equal(t, "is down", subjectState(p, node))
}
