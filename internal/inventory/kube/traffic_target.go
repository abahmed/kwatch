package kube

import (
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// backendNames resolves what gateways call a backend to the Service of
// the model. Names are built from the Services that exist and compared
// whole, never taken apart.
type backendNames struct {
	model inventory.Reader
	exact map[string]inventory.EntityID
	// traefik holds each Service's "namespace-name-" prefix.
	traefik map[string]inventory.EntityID
}

func newBackendNames(model inventory.Reader) backendNames {
	b := backendNames{model: model,
		exact:   map[string]inventory.EntityID{},
		traefik: map[string]inventory.EntityID{}}
	for _, id := range model.Entities(KindService) {
		b.exact[id.Namespace+"/"+id.Name] = id
		b.traefik[id.Namespace+"-"+id.Name+"-"] = id
		ports, _ := model.Attribute(id, AttrPorts)
		for _, p := range strings.Split(ports.Value.AsText(), ",") {
			number, _, _ := strings.Cut(p, "/")
			if _, err := strconv.Atoi(number); err != nil {
				continue
			}
			// Traefik's Ingress provider and Contour.
			b.exact[id.Namespace+"-"+id.Name+"-"+number+
				"@kubernetes"] = id
			b.exact[id.Namespace+"_"+id.Name+"_"+number] = id
		}
	}
	return b
}

// service is the Service of a backend key; false when it names none or
// could name several.
func (b backendNames) service(key string) (inventory.EntityID, bool) {
	if id, ok := b.exact[key]; ok {
		return id, true
	}
	if rest, ok := strings.CutPrefix(key, "httproute/"); ok {
		return b.routed(rest)
	}
	name, ok := strings.CutSuffix(key, "@kubernetes")
	if !ok {
		return inventory.EntityID{}, false
	}
	// An Ingress that names its port: one Service only may fit.
	var found []inventory.EntityID
	for prefix, id := range b.traefik {
		if strings.HasPrefix(name, prefix) {
			found = append(found, id)
		}
	}
	if len(found) != 1 {
		return inventory.EntityID{}, false
	}
	return found[0], true
}

// routed is the one backend of an Envoy Gateway cluster's HTTPRoute,
// "namespace/route/rule/0". A route with several backends is not
// attributed.
func (b backendNames) routed(rest string) (inventory.EntityID, bool) {
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		return inventory.EntityID{}, false
	}
	var found []inventory.EntityID
	for _, route := range b.model.EntitiesIn(KindHTTPRoute, parts[0]) {
		if route.Name != parts[1] {
			continue
		}
		for _, to := range b.model.Related(
			route, inventory.RoutesTo, inventory.Outgoing) {
			if to.Kind == KindService {
				found = append(found, to)
			}
		}
	}
	if len(found) != 1 {
		return inventory.EntityID{}, false
	}
	return found[0], true
}
