package detectors

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// DefaultProvisioningGrace is how long an operator that manages cloud
// resources may report that it is at work before that counts as a
// failure: a database or a cluster takes many minutes to provision,
// and the operator says Ready=False all that time.
const DefaultProvisioningGrace = 30 * time.Minute

// operatorWorkReasons are the reasons of a Ready=False that mean work in
// progress, not trouble: Azure Service Operator reports Reconciling and
// Deleting (with severity Info), Config Connector Updating and
// Deleting. The failed forms (UpdateFailed, DeleteFailed, ...) are not
// listed.
var operatorWorkReasons = map[string]bool{
	"Reconciling": true, "Updating": true, "Deleting": true,
}

// workInProgress reports a Ready=False row whose reason says the
// operator is at work.
func workInProgress(rule kube.ConditionRule, reason string) bool {
	return rule.Type == "Ready" && rule.Bad == "False" &&
		operatorWorkReasons[reason]
}

// inProgress reports failing conditions that are all work in progress.
func inProgress(failing []failingCondition) bool {
	for _, c := range failing {
		if !c.progress {
			return false
		}
	}
	return len(failing) > 0
}

// managerDown reports an object whose controller workload, as its field
// manager names it (ManagedBy), has no available replica. Its Ready=False
// "Reconciling" is then not work in progress but a controller that is
// not running, so the provisioning window does not apply.
func managerDown(ctx detection.Context, e inventory.Entity) bool {
	if ctx.Model == nil {
		return false
	}
	for _, id := range ctx.Model.Related(e.ID, inventory.ManagedBy,
		inventory.Outgoing) {
		w, ok := ctx.Model.Entity(id)
		if !ok {
			continue
		}
		if n, ok := number(w, kube.AttrAvailable); ok && n == 0 {
			return true
		}
	}
	return false
}

// workOf is workInProgress for one object: false while its controller
// is down.
func workOf(
	ctx detection.Context, e inventory.Entity, rule kube.ConditionRule,
	reason string,
) bool {
	return workInProgress(rule, reason) && !managerDown(ctx, e)
}
