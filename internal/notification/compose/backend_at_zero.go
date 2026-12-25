package compose

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// atZero reports a workload with zero replicas that others still call.
func atZero(cause *rootcause.CauseRecord, root inventory.EntityID) bool {
	if cause == nil || cause.Root != root {
		return false
	}
	switch cause.Rule {
	case explain.RuleCalledServiceBackendAtZero:
		return true
	case explain.RuleCalledServiceBackendChanged:
		return cause.Change != nil && cause.Change.Entity == root &&
			cause.Change.ToZero()
	}
	return false
}

// atZeroLead says so: "orders in shop is scaled to 0 replicas, so calls
// to it fail", with the time when kwatch saw it happen.
func atZeroLead(f caseFacts) (string, bool) {
	if !atZero(f.p.Cause, f.p.Root) {
		return "", false
	}
	scaled := " is scaled to 0 replicas"
	if change := f.p.Cause.Change; change != nil && change.ToZero() {
		scaled = " was scaled to 0 replicas at " + clock(change.At)
	}
	return f.leadName(f.p.Root) + scaled + ", so calls to it fail", true
}

// atZeroSteps look at the workload: it has no pod to read a log of.
func atZeroSteps(root inventory.EntityID) []notification.Step {
	return []notification.Step{{
		Text: "See the workload's replicas and events",
		Command: "kubectl describe " + string(root.Kind) + " " +
			quote(root.Name) + namespaceFlag(root.Namespace),
	}}
}
