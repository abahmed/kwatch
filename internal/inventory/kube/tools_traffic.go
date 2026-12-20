package kube

import "github.com/abahmed/kwatch/internal/inventory"

// Tools that route traffic to Services. A route whose backend does not
// exist or has no ready pod is explained by that backend, as for a
// Gateway API route.

// traefikRoutes are the Traefik CRD routes. Each route of an
// IngressRoute lists services (a Service, or a TraefikService) and
// middlewares; the TCP and UDP kinds list Services only, and the TCP
// one MiddlewareTCP objects. A name with "@" belongs to another
// provider ("api@file") and is no object of the cluster.
var traefikRoutes = []Route{
	{
		Kind: "ingressroute", List: []string{"routes"},
		Links: []RouteLink{
			{List: []string{"services"}, Relation: inventory.RoutesTo,
				Kind: KindService, KindField: "kind", Foreign: "@"},
			{List: []string{"middlewares"},
				Relation: inventory.References, Group: OwnGroup,
				Kind: "middleware", Foreign: "@"},
		},
		Keep: [][]string{{"tls", "secretName"}},
	},
	{
		Kind: "ingressroutetcp", List: []string{"routes"},
		Links: []RouteLink{
			{List: []string{"services"}, Relation: inventory.RoutesTo,
				Kind: KindService},
			{List: []string{"middlewares"},
				Relation: inventory.References, Group: OwnGroup,
				Kind: "middlewaretcp"},
		},
		Keep: [][]string{{"tls", "secretName"}},
	},
	{
		Kind: "ingressrouteudp", List: []string{"routes"},
		Links: []RouteLink{
			{List: []string{"services"}, Relation: inventory.RoutesTo,
				Kind: KindService},
		},
	},
}

// traefik is Traefik's current API group.
var traefik = Tool{
	Name: "Traefik", Group: "traefik.io", Routes: traefikRoutes,
}

// traefikLegacy is the API group Traefik v2 used and kept as an alias
// until v3 removed it.
var traefikLegacy = Tool{
	Name: "Traefik (legacy API)", Group: "traefik.containo.us",
	Routes: traefikRoutes,
}
