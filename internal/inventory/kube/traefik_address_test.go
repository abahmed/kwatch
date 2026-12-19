package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func ingressRoute(group string, tls bool, routes ...any) map[string]any {
	spec := map[string]any{"routes": routes}
	if tls {
		spec["tls"] = map[string]any{"secretName": "shop-tls"}
	}
	return map[string]any{
		"apiVersion": group + "/v1alpha1", "kind": "IngressRoute",
		"metadata": map[string]any{"name": "shop", "namespace": "shop"},
		"spec":     spec,
	}
}

func traefikRoute(match string, services ...any) map[string]any {
	return map[string]any{"match": match, "kind": "Rule",
		"services":    services,
		"middlewares": []any{map[string]any{"name": "auth"}}}
}

func backend(name string, extra ...string) map[string]any {
	m := map[string]any{"name": name, "port": int64(80)}
	if len(extra) > 0 {
		m["kind"] = extra[0]
	}
	return m
}

func TestIngressRouteAddresses(t *testing.T) {
	tests := []struct {
		name   string
		group  string
		tls    bool
		routes []any
		want   string
	}{
		{"host and path prefix", "traefik.io", false, []any{
			traefikRoute("Host(`api.example.com`) && "+
				"PathPrefix(`/checkout`)", backend("api"))},
			"\tapi.example.com\t/checkout\tapi\t"},
		{"tls secret means https", "traefik.io", true, []any{
			traefikRoute("Host(`api.example.com`)", backend("api"))},
			"https\tapi.example.com\t/\tapi\t"},
		{"legacy group", "traefik.containo.us", false, []any{
			traefikRoute("Host(`api.example.com`)", backend("api"))},
			"\tapi.example.com\t/\tapi\t"},
		{"several hosts", "traefik.io", false, []any{
			traefikRoute("Host(`a.example.com`, `b.example.com`)",
				backend("api"))},
			"\ta.example.com\t/\tapi\t\n\tb.example.com\t/\tapi\t"},
		{"alternatives", "traefik.io", false, []any{
			traefikRoute("Host(`a.example.com`) || "+
				"Host(`b.example.com`) && PathPrefix(`/v2`)",
				backend("api"))},
			"\ta.example.com\t/\tapi\t\n\tb.example.com\t/v2\tapi\t"},
		{"exact path is no prefix", "traefik.io", false, []any{
			traefikRoute("Host(`a.example.com`) && Path(`/x`)",
				backend("api"))},
			"\ta.example.com\t/\tapi\t"},
		{"regexp host is not a host", "traefik.io", false, []any{
			traefikRoute("HostRegexp(`^.+\\.example\\.com$`)",
				backend("api"))}, ""},
		{"negated host is not a host", "traefik.io", false, []any{
			traefikRoute("!Host(`a.example.com`)", backend("api"))}, ""},
		{"no host", "traefik.io", false, []any{
			traefikRoute("PathPrefix(`/x`)", backend("api"))}, ""},
		{"other provider service", "traefik.io", false, []any{
			traefikRoute("Host(`a.example.com`)", backend("api@file"))},
			""},
		{"traefik service is not a Service", "traefik.io", false, []any{
			traefikRoute("Host(`a.example.com`)",
				backend("canary", "TraefikService"))}, ""},
		{"first plain service", "traefik.io", false, []any{
			traefikRoute("Host(`a.example.com`)",
				backend("canary", "TraefikService"), backend("api"))},
			"\ta.example.com\t/\tapi\t"},
		{"no routes", "traefik.io", false, nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			object := ingressRoute(tc.group, tc.tls, tc.routes...)
			out, err := statusTransform(
				&unstructured.Unstructured{Object: object})
			require.NoError(t, err)
			u := out.(*unstructured.Unstructured)

			desc, ok := NewUnstructuredSchema(tc.group,
				"IngressRoute").Describe(u)

			require.True(t, ok)
			assert.Equal(t, tc.want,
				desc.Attributes[AttrPublicAddresses].AsText())
		})
	}
}
