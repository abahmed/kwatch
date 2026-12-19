package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

const (
	traefikGroup = "traefik.io"
	legacyGroup  = "traefik.containo.us"
)

func routeObject(
	apiVersion, kind string, spec map[string]any,
) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"metadata": map[string]any{"name": "web", "namespace": "shop"},
		"spec":     spec,
	}}
}

func ref(fields ...string) map[string]any {
	m := map[string]any{}
	for i := 0; i+1 < len(fields); i += 2 {
		m[fields[i]] = fields[i+1]
	}
	return m
}

func route(key string, refs ...any) map[string]any {
	return map[string]any{"match": "Host(`example.com`)", key: refs}
}

func describeRoute(
	t *testing.T, obj *unstructured.Unstructured,
) Description {
	t.Helper()
	gvk := obj.GroupVersionKind()
	d, ok := NewUnstructuredSchema(gvk.Group, gvk.Kind).Describe(obj)
	require.True(t, ok)
	return d
}

func TestToolRoutesLinkTheirBackendsAndMiddlewares(t *testing.T) {
	svc := func(ns, name string) inventory.EntityID {
		return inventory.CoreID(KindService, ns, name)
	}
	tests := []struct {
		name         string
		apiVersion   string
		kind         string
		routes       []any
		wantBackends []inventory.EntityID
		wantRefs     []inventory.EntityID
	}{
		{"service in the route's namespace", "traefik.io/v1alpha1",
			"IngressRoute",
			[]any{route("services", ref("name", "api"))},
			[]inventory.EntityID{svc("shop", "api")}, nil},
		{"service in another namespace", "traefik.io/v1alpha1",
			"IngressRoute",
			[]any{route("services",
				ref("name", "api", "namespace", "backend"))},
			[]inventory.EntityID{svc("backend", "api")}, nil},
		{"explicit Service kind", "traefik.io/v1alpha1", "IngressRoute",
			[]any{route("services", ref("name", "api", "kind", "Service"))},
			[]inventory.EntityID{svc("shop", "api")}, nil},
		{"TraefikService is of the tool's group", "traefik.io/v1alpha1",
			"IngressRoute",
			[]any{route("services",
				ref("name", "split", "kind", "TraefikService"))},
			[]inventory.EntityID{inventory.NewEntityID(
				traefikGroup, "traefikservice", "shop", "split")}, nil},
		{"two routes, two backends", "traefik.io/v1alpha1",
			"IngressRoute",
			[]any{route("services", ref("name", "api")),
				route("services", ref("name", "web"))},
			[]inventory.EntityID{svc("shop", "api"), svc("shop", "web")},
			nil},
		{"middleware", "traefik.io/v1alpha1", "IngressRoute",
			[]any{route("middlewares", ref("name", "auth"))}, nil,
			[]inventory.EntityID{inventory.NewEntityID(
				traefikGroup, "middleware", "shop", "auth")}},
		{"legacy group", "traefik.containo.us/v1alpha1", "IngressRoute",
			[]any{map[string]any{
				"services":    []any{ref("name", "api")},
				"middlewares": []any{ref("name", "auth")}}},
			[]inventory.EntityID{svc("shop", "api")},
			[]inventory.EntityID{inventory.NewEntityID(
				legacyGroup, "middleware", "shop", "auth")}},
		{"TCP", "traefik.io/v1alpha1", "IngressRouteTCP",
			[]any{map[string]any{
				"services":    []any{ref("name", "db")},
				"middlewares": []any{ref("name", "allow")}}},
			[]inventory.EntityID{svc("shop", "db")},
			[]inventory.EntityID{inventory.NewEntityID(
				traefikGroup, "middlewaretcp", "shop", "allow")}},
		{"UDP", "traefik.io/v1alpha1", "IngressRouteUDP",
			[]any{route("services", ref("name", "dns"))},
			[]inventory.EntityID{svc("shop", "dns")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := describeRoute(t, routeObject(tt.apiVersion, tt.kind,
				map[string]any{"routes": tt.routes}))
			assert.Equal(t, tt.wantBackends, d.Relations[inventory.RoutesTo])
			assert.Equal(t, tt.wantRefs, d.Relations[inventory.References])
		})
	}
}

func TestToolRoutesIgnoreWhatIsNoClusterObject(t *testing.T) {
	tests := []struct {
		name string
		obj  *unstructured.Unstructured
	}{
		{"another provider's service", routeObject("traefik.io/v1alpha1",
			"IngressRoute", map[string]any{"routes": []any{route(
				"services", ref("name", "api@file"))}})},
		{"nameless reference", routeObject("traefik.io/v1alpha1",
			"IngressRoute", map[string]any{"routes": []any{route(
				"services", ref("namespace", "backend"))}})},
		{"no routes", routeObject("traefik.io/v1alpha1",
			"IngressRoute", map[string]any{})},
		{"malformed entries", routeObject("traefik.io/v1alpha1",
			"IngressRoute", map[string]any{"routes": []any{"x", int64(3),
				map[string]any{"services": []any{"api", nil}}}})},
		{"UDP lists no middlewares", routeObject("traefik.io/v1alpha1",
			"IngressRouteUDP", map[string]any{"routes": []any{route(
				"middlewares", ref("name", "auth"))}})},
		{"a kind of the group that routes nothing",
			routeObject("traefik.io/v1alpha1", "TLSOption",
				map[string]any{"routes": []any{route(
					"services", ref("name", "api"))}})},
		{"the same kind of another group", routeObject(
			"example.com/v1", "IngressRoute", map[string]any{
				"routes": []any{route("services", ref("name", "api"))}})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := describeRoute(t, tt.obj)
			assert.Empty(t, d.Relations[inventory.RoutesTo])
			for _, id := range d.Relations[inventory.References] {
				assert.NotEqual(t, inventory.Kind("middleware"), id.Kind)
			}
		})
	}
}

func TestToolRoutesAreBounded(t *testing.T) {
	var routes []any
	for i := 0; i < 2*maxRouteTargets; i++ {
		routes = append(routes, route("services",
			ref("name", "api-"+string(rune('a'+i%26))+string(rune('a'+i/26)))))
	}
	d := describeRoute(t, routeObject("traefik.io/v1alpha1",
		"IngressRoute", map[string]any{"routes": routes}))
	assert.Len(t, d.Relations[inventory.RoutesTo], maxRouteTargets)
}

func TestIsToolRoute(t *testing.T) {
	assert.True(t, IsToolRoute(traefikGroup, "ingressroute"))
	assert.True(t, IsToolRoute(legacyGroup, "ingressroutetcp"))
	assert.False(t, IsToolRoute(traefikGroup, "middleware"))
	assert.False(t, IsToolRoute("", "ingressroute"))
	assert.False(t, IsToolRoute("example.com", "ingressroute"))
}

// The watch drops spec lists; the references of a route and the match
// rule that names its host and path survive it, and what neither reads
// does not.
func TestStatusTransformKeepsTheReferencesOfARoute(t *testing.T) {
	obj := routeObject("traefik.io/v1alpha1", "IngressRoute",
		map[string]any{
			"entryPoints": []any{"web"},
			"routes": []any{map[string]any{
				"match":    "Host(`example.com`)",
				"priority": int64(10),
				"services": []any{map[string]any{
					"name": "api", "namespace": "backend",
					"kind": "Service", "port": int64(80),
					"sticky": map[string]any{"cookie": map[string]any{}}}},
				"middlewares": []any{ref("name", "auth")},
			}},
			"tls": map[string]any{"secretName": "web-tls",
				"options": map[string]any{"name": "strict"}},
		})
	out, err := statusTransform(obj)
	require.NoError(t, err)
	kept := out.(*unstructured.Unstructured)

	routes, _, _ := unstructured.NestedSlice(kept.Object, "spec", "routes")
	require.Len(t, routes, 1)
	assert.Equal(t, map[string]any{
		"match": "Host(`example.com`)",
		"services": []any{ref("name", "api", "namespace", "backend",
			"kind", "Service")},
		"middlewares": []any{ref("name", "auth")},
	}, routes[0])
	secret, _, _ := unstructured.NestedString(
		kept.Object, "spec", "tls", "secretName")
	assert.Equal(t, "web-tls", secret)
	_, found, _ := unstructured.NestedFieldNoCopy(
		kept.Object, "spec", "tls", "options")
	assert.False(t, found)
}

func TestStatusTransformDropsRoutesOfOtherKinds(t *testing.T) {
	for _, obj := range []*unstructured.Unstructured{
		routeObject("example.com/v1", "IngressRoute", map[string]any{
			"routes": []any{route("services", ref("name", "api"))}}),
		routeObject("traefik.io/v1alpha1", "TLSOption", map[string]any{
			"routes": []any{route("services", ref("name", "api"))}}),
	} {
		out, err := statusTransform(obj)
		require.NoError(t, err)
		_, found, _ := unstructured.NestedFieldNoCopy(
			out.(*unstructured.Unstructured).Object, "spec", "routes")
		assert.False(t, found, obj.GetAPIVersion()+" "+obj.GetKind())
	}
}

// What the watch keeps is enough for every relation: the cached copy
// describes like the full object, TLS Secret included.
func TestRouteRelationsSurviveTheWatchTransform(t *testing.T) {
	obj := routeObject("traefik.io/v1alpha1", "IngressRoute",
		map[string]any{
			"routes": []any{route("services", ref("name", "api"))},
			"tls": map[string]any{"secretName": "web-tls",
				"options": map[string]any{"name": "strict"}},
		})
	out, err := statusTransform(obj.DeepCopy())
	require.NoError(t, err)

	full := describeRoute(t, obj)
	cached := describeRoute(t, out.(*unstructured.Unstructured))
	assert.Equal(t, full.Relations, cached.Relations)
	assert.Contains(t, cached.Relations[inventory.References],
		inventory.CoreID(KindSecret, "shop", "web-tls"))
	assert.Equal(t, []inventory.EntityID{
		inventory.CoreID(KindService, "shop", "api")},
		cached.Relations[inventory.RoutesTo])
}
