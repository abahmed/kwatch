package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// controllerHops lead from an object of a tool to the workloads that
// run the tool's controller (kube.ControllerOf): a failing
// Certificate is reconciled by the cert-manager Deployment.
func (v *view) controllerHops(id inventory.EntityID) []hop {
	controller := kube.ControllerOf(id.Group, id.Kind)
	if len(controller.Names) == 0 {
		return nil
	}
	return hopsTo(LinkManages, v.controllersOf(controller)...)
}

// controllersOf are the top owners of the pods labelled as the
// controller of a tool, sorted and sampled; they are found once per solve.
// Only the best-named pods count: a release's webhook or certificate
// helper shares its release label with the controller but reconciles
// none of the tool's objects. Where the project labels all its parts
// alike, only the part that reconciles the kind counts (Components).
func (v *view) controllersOf(
	controller kube.Controller,
) []inventory.EntityID {
	key := strings.Join(controller.Names, ",") + "/" +
		strings.Join(controller.Components, ",")
	if cached, ok := v.controllers[key]; ok {
		return cached
	}
	found := map[inventory.EntityID]bool{}
	best := kube.NoController
	for _, pod := range v.s.Model.Entities(kube.KindPod) {
		labels, ok := v.s.Model.Attribute(pod, kube.AttrLabels)
		if !ok {
			continue
		}
		text := labels.Value.AsText()
		match := kube.ControllerMatch(controller.Names, text)
		if match == kube.NoController || match < best {
			continue
		}
		owner := rootcause.TopOwner(v.s.Model, pod)
		if !controller.IsPart(text, owner.Name) {
			continue
		}
		if match > best {
			best, found = match, map[inventory.EntityID]bool{}
		}
		found[owner] = true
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
