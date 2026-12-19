package kube

import (
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// OwnGroup is the group of a RouteLink that is the API group of the
// route object itself (a Traefik Middleware lives beside its IngressRoute).
const OwnGroup = "<own>"

// maxRouteTargets bounds the references one route object yields.
const maxRouteTargets = 64

// A Route is a kind of a tool that sends traffic to Services, as a
// Gateway API route does: its spec lists routes, and each route lists
// the Services it sends traffic to and the objects it applies. The
// links make the same relations as a Gateway API route, so a backend
// that does not exist or has no ready pod explains a route that loses
// traffic.
type Route struct {
	// Kind is the kind of the tool's object, lower-cased.
	Kind inventory.Kind
	// List is the spec path of the list of routes.
	List []string
	// Links are the references each route lists.
	Links []RouteLink
	// Keep are other spec paths of scalars the generic links read (the
	// TLS Secret's name), kept because the watch drops the map they are
	// in when it holds anything else.
	Keep [][]string
}

// A RouteLink is a list of references inside one route.
type RouteLink struct {
	// List is the path, inside a route, of the list of references.
	List []string
	// Relation is what the route has to the referenced object: RoutesTo
	// for a backend, References for an object it applies.
	Relation inventory.RelationType
	// Group and Kind are what an entry references unless it says
	// otherwise. Group "" is the core group.
	Group string
	Kind  inventory.Kind
	// KindField, when set, is the entry field that names the kind. The
	// default kind's own name keeps it; any other kind is one of the
	// tool's own group.
	KindField string
	// Foreign is text that marks a name of another provider, which is
	// no object of the cluster ("api@file"). Such an entry is skipped.
	Foreign string
}

// routeOf is the Route for a kind of an API group.
func routeOf(group string, kind inventory.Kind) (Route, bool) {
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		for _, r := range tool.Routes {
			if r.Kind == kind {
				return r, true
			}
		}
	}
	return Route{}, false
}

// IsToolRoute reports a kind of a tool whose objects route traffic to
// Services, for the entity group and kind of an object.
func IsToolRoute(group string, kind inventory.Kind) bool {
	_, ok := routeOf(group, kind)
	return ok
}

// toolRouteRelations adds the relations of a tool's route object.
func toolRouteRelations(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
	rel relations,
) {
	r, ok := routeOf(group, kind)
	if !ok {
		return
	}
	entries := nestedList(u.Object, append([]string{"spec"}, r.List...))
	count := 0
	for _, entry := range entries {
		m, _ := entry.(map[string]any)
		for _, link := range r.Links {
			for _, id := range link.targets(group, u.GetNamespace(), m) {
				if count++; count > maxRouteTargets {
					return
				}
				rel.add(link.Relation, id)
			}
		}
	}
}

// targets are the objects the references of one route name.
func (l RouteLink) targets(
	ownGroup, namespace string, route map[string]any,
) []inventory.EntityID {
	refs := nestedList(route, l.List)
	var out []inventory.EntityID
	for _, ref := range refs {
		m, _ := ref.(map[string]any)
		name, _ := m["name"].(string)
		if name == "" || (l.Foreign != "" &&
			strings.Contains(name, l.Foreign)) {
			continue
		}
		ns, _ := m["namespace"].(string)
		if ns == "" {
			ns = namespace
		}
		group, kind := l.target(ownGroup, m)
		out = append(out, inventory.NewEntityID(group, kind, ns, name))
	}
	return out
}

// target is the group and kind an entry references.
func (l RouteLink) target(
	ownGroup string, entry map[string]any,
) (string, inventory.Kind) {
	group, kind := l.Group, l.Kind
	if named, _ := entry[l.KindField].(string); l.KindField != "" &&
		named != "" && KindFor(named) != l.Kind {
		group, kind = OwnGroup, KindFor(named)
	}
	if group == OwnGroup {
		group = ownGroup
	}
	return group, kind
}

// nestedList is the list at path, read without a copy; anything else
// there is no list.
func nestedList(obj map[string]any, path []string) []any {
	value, _, _ := unstructured.NestedFieldNoCopy(obj, path...)
	list, _ := value.([]any)
	return list
}
