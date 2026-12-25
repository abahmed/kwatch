package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// LinkRoutedBy means the cause configures how gateways reach the effect.
const LinkRoutedBy LinkType = "routed-by"

// A Service whose requests a gateway counted as failed is explained by
// an edit of the gateway's configuration, or by its workload held at
// zero replicas.

var gatewayRows = []Row{
	{
		Name: RuleGatewayConfigEdited,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeChanged, ModeSpecChanged}},
		Link: LinkRoutedBy,
		Effect: Side{Kind: kube.KindService,
			Modes: []detection.Mode{detection.ModeRequestsFailing}},
		Prior: 0.7,
	},
	{
		Name: RuleCalledServiceBackendAtZero,
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModeBackendAtZero}},
		Link: LinkBacks,
		Effect: Side{Kind: kube.KindService,
			Modes: []detection.Mode{detection.ModeRequestsFailing}},
		Prior: 0.75,
	},
}

// gatewayHops lead from a Service whose requests fail at a gateway to
// its gateway configuration and its workloads.
func (v *view) gatewayHops(id inventory.EntityID) []hop {
	if id.Kind != kube.KindService ||
		!v.hasMode(id, []detection.Mode{detection.ModeRequestsFailing}) {
		return nil
	}
	out := hopsTo(LinkRoutedBy, kube.GatewayConfigs(v.s.Model, id)...)
	return append(out, hopsTo(LinkBacks, v.backendOwners(id)...)...)
}

// gatewayBackendModes is the pseudo mode of a workload held at zero
// behind a Service whose requests fail at a gateway.
func (v *view) gatewayBackendModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkBacks || effect.Kind != kube.KindService ||
		!v.hasMode(effect, []detection.Mode{detection.ModeRequestsFailing}) ||
		!v.heldAtZero(id) || !v.backendAtZero(effect) {
		return nil
	}
	return pseudoFailing(ModeBackendAtZero + namedService(effect))
}
