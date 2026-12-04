package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// An init container that waits for a Service waits for the pods behind
// it. When those pods fail (they cannot pull their image, they crash),
// the Service's empty endpoints only repeat their state: the workload
// that owns them is the cause of the wait, as it is of a caller whose
// error names the Service (called-service-backends-failing). Waiting is
// read from the init container's own finding (it has run far longer
// than usual) and the Service from its configuration, as the
// init-waits-on-service row reads them.

// initWaitBackendsRow says that the workload whose pods back the
// Service an init container waits for, and fail, explains the wait.
var initWaitBackendsRow = Row{
	Name: "init-waits-on-backends",
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeBackendsFailing}},
	Link: LinkBacks,
	Effect: Side{Kind: kube.KindContainer,
		Modes: []detection.Mode{detection.ModeInitWaiting}},
	Prior: 0.7,
}

// initWaitBackendHops lead from a waiting init container past the
// Services it names to the workloads behind them, other than its own.
func (v *view) initWaitBackendHops(
	container inventory.EntityID, services []inventory.EntityID,
) []hop {
	own := rootcause.TopOwner(v.s.Model, container)
	var out []hop
	for _, service := range services {
		for _, owner := range v.backendOwners(service) {
			if owner != own {
				out = append(out, hop{link: LinkBacks, to: owner})
			}
		}
	}
	return out
}

// callOrWait is the Service the failing pod of effect names in its
// errors or, for an init container that waits, the Service it names in
// its configuration that workload backs.
func (v *view) callOrWait(
	workload, effect inventory.EntityID,
) (clusterCall, bool) {
	if call, ok := v.clusterCallOf(effect); ok {
		return call, true
	}
	if !v.initContainer(effect) || !v.hasMode(effect,
		[]detection.Mode{detection.ModeInitWaiting}) {
		return clusterCall{}, false
	}
	e, _ := v.s.Model.Entity(effect)
	for _, ref := range kube.ServiceCalls(e) {
		if v.s.Model.Exists(ref.Service) &&
			containsID(v.backendOwners(ref.Service), workload) {
			return clusterCall{service: ref.Service}, true
		}
	}
	return clusterCall{}, false
}
