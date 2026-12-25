package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// The caller logs the failed calls: the workload with no pods does not.
func TestLoggedCallIsSaidOfWhoeverLoggedIt(t *testing.T) {
	orders := inventory.CoreID(kube.KindDeployment, "shop", "orders")
	front := inventory.CoreID(kube.KindDeployment, "shop", "front")
	f := caseFacts{p: incident.Incident{Root: orders,
		Cause: &rootcause.CauseRecord{Root: orders,
			Rule: explain.RuleCalledServiceBackendAtZero}},
		members: []detection.Finding{{Entity: front,
			Mode: detection.ModeLogCallFailing, Health: detection.Failing,
			Severity: detection.Warning,
			Evidence: []detection.Evidence{{
				Label: detection.EvidenceLogLine, Value: "refused"}}}}}

	said := loggedCallSentences(f)
	if assert.Len(t, said, 1) {
		assert.Equal(t, "front is Ready, but its log keeps reporting "+
			quoted("refused")+".",
			said[0].text)
	}
	lead, ok := atZeroLead(f)
	assert.True(t, ok)
	assert.Contains(t, lead, "scaled to 0 replicas, so calls to it fail")

	f.p.Root, f.p.Cause = front, nil
	said = loggedCallSentences(f)
	if assert.Len(t, said, 1) {
		assert.Contains(t, said[0].text, "Its pods are Ready")
	}
}

// A called workload that crashes quotes its own error, not its caller's.
func TestAFailingCalleeQuotesItsOwnError(t *testing.T) {
	orders := inventory.CoreID(kube.KindDeployment, "shop", "orders")
	down := detection.Finding{Entity: orders, Health: detection.Failing,
		Mode: detection.ModeNotReady, Severity: detection.Warning}
	f := caseFacts{ok: true, lead: down, p: incident.Incident{Root: orders,
		Cause: &rootcause.CauseRecord{Root: orders,
			Rule: explain.RuleCalledServiceBackendChanged}},
		members: []detection.Finding{down, {
			Entity: inventory.CoreID(kube.KindDeployment, "shop", "front"),
			Mode:   detection.ModeLogCallFailing, Health: detection.Failing,
			Evidence: []detection.Evidence{{
				Label: detection.EvidenceLogLine, Value: "no instance"}},
		}, {
			Entity: kube.ContainerID("shop", "orders-1", "app"),
			Health: detection.Failing,
			Evidence: []detection.Evidence{{Label: detection.EvidenceError,
				Value: "Access denied for user 'ts'"}},
		}}}
	assert.Empty(t, loggedCallSentences(f))
	assert.Equal(t, "Access denied for user 'ts'", errorSaid(f))
}

// A workload scaled to zero while others call it is worded the same as
// one that was at zero all along; any other edit is not.
func TestAtZeroAfterAScaleToZero(t *testing.T) {
	orders := inventory.CoreID(kube.KindDeployment, "shop", "orders")
	cause := &rootcause.CauseRecord{Root: orders,
		Rule: explain.RuleCalledServiceBackendChanged,
		Change: &inventory.Change{Entity: orders,
			Fields: []inventory.FieldChange{{Path: "spec.replicas",
				Before: "2", After: "0"}}}}
	assert.True(t, atZero(cause, orders))

	cause.Change.Fields[0].After = "1"
	assert.False(t, atZero(cause, orders))
	cause.Change = nil
	assert.False(t, atZero(cause, orders))
}
