package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// controllerHops lead from an object of a tool to the workloads that
// run the tool's controller (kube.Tool.Controllers): a failing
// Certificate is reconciled by the cert-manager Deployment.
func (v *view) controllerHops(id inventory.EntityID) []hop {
	names := kube.ControllerNames(id.Group, id.Kind)
	if len(names) == 0 {
		return nil
	}
	return hopsTo(LinkManages, v.controllersOf(names)...)
}

// controllersOf are the top owners of the pods labelled as the
// controller of a tool, sorted and sampled; they are found once per solve.
func (v *view) controllersOf(names []string) []inventory.EntityID {
	key := strings.Join(names, ",")
	if cached, ok := v.controllers[key]; ok {
		return cached
	}
	found := map[inventory.EntityID]bool{}
	for _, pod := range v.s.Model.Entities(kube.KindPod) {
		labels, ok := v.s.Model.Attribute(pod, kube.AttrLabels)
		if ok && kube.IsControllerPod(names, labels.Value.AsText()) {
			found[rootcause.TopOwner(v.s.Model, pod)] = true
		}
	}
	var ids []inventory.EntityID
	for id := range found {
		ids = append(ids, id)
	}
	ids = sampleIDs(ids)
	if v.controllers == nil {
		v.controllers = map[string][]inventory.EntityID{}
	}
	v.controllers[key] = ids
	return ids
}
