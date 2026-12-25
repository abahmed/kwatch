package kube

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// GatewayConfigs are the objects that configure how gateways reach
// service: the routes that send to it, and the ConfigMaps the gateway
// pods that counted its requests use.
func GatewayConfigs(
	model inventory.Reader, service inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, from := range model.Related(
		service, inventory.RoutesTo, inventory.Incoming) {
		if from.Kind != KindEndpointSlice {
			out = append(out, from)
		}
	}
	pods, _ := model.Attribute(service, AttrGatewayPods)
	for _, p := range strings.Split(pods.Value.AsText(), ",") {
		ns, name, ok := strings.Cut(p, "/")
		if !ok {
			continue
		}
		for _, ref := range model.Related(
			inventory.CoreID(KindPod, ns, name),
			inventory.References, inventory.Outgoing) {
			// The cluster CA bundle is in every pod.
			if ref.Kind == KindConfigMap &&
				ref.Name != "kube-root-ca.crt" {
				out = append(out, ref)
			}
		}
	}
	return out
}
