package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A Deployment whose creates fail because the API server could not
// call a webhook is refused whatever its template: neither its own
// change nor its failure explains anything. The twin refused for its
// own sake (a quota) is its own change.
func TestWebhookCallRefusalIsNotTheObjectsOwnFault(t *testing.T) {
	for message, own := range map[string]bool{
		`Internal error occurred: failed calling webhook "guard": ` +
			`no endpoints available for service "guard"`: false,
		`pods "api-1" is forbidden: exceeded quota: compute`: true,
	} {
		f := newFixture(t)
		pod := f.workload("shop", "api", 1)[0]
		dep := inventory.CoreID(kube.KindDeployment, "shop", "api")
		f.change(dep, 1, "containers[app].env.REV")
		f.fail(dep, detection.ModeReplicaFailure, failingH, 2, message)
		f.fail(containerOf(pod), detection.ModeError, failingH, 2, "")
		v := newView(f.snapshot())

		match, _ := v.selfMatch(dep, dep)
		owned := v.causeState(dep, containerOf(pod), LinkOwns)

		if got := match.row.Name == RuleOwnChange; got != own {
			t.Errorf("%q: own-change %v, want %v", message, got, own)
		}
		if got := len(withoutPseudo(owned.modes)) > 0; got != own {
			t.Errorf("%q: failure explains what it owns %v, want %v",
				message, got, own)
		}
	}
}
