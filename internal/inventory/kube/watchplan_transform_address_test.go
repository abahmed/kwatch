package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// describeCached describes an object as the dynamic source does: from
// what the status cache keeps of it.
func describeCached(
	t *testing.T, object map[string]any,
) map[string]string {
	t.Helper()
	out, err := statusTransform(&unstructured.Unstructured{Object: object})
	require.NoError(t, err)
	u := out.(*unstructured.Unstructured)
	desc, ok := NewUnstructuredSchema(GatewayGroup, u.GetKind()).Describe(u)
	require.True(t, ok)
	texts := map[string]string{}
	for _, key := range []string{AttrPublicAddresses, AttrGatewayListeners} {
		if value, found := desc.Attributes[key]; found {
			texts[key] = value.AsText()
		}
	}
	return texts
}

// A route that attaches to a Gateway shared by many hosts names its own
// hostname and path: the status cache has to keep them, or the route
// publishes no address and messages carry no dashboard link.
func TestStatusCacheKeepsRouteAddress(t *testing.T) {
	route := map[string]any{
		"apiVersion": GatewayGroup + "/v1", "kind": "HTTPRoute",
		"metadata": map[string]any{"name": "dash", "namespace": "kwatch"},
		"spec": map[string]any{
			"hostnames": []any{"kwatch.example.com"},
			"parentRefs": []any{map[string]any{
				"name": "shared", "namespace": "gateways",
				"sectionName": "https"}},
			"rules": []any{map[string]any{
				"matches": []any{map[string]any{
					"path": map[string]any{
						"type": "PathPrefix", "value": "/kw"},
					"headers": []any{map[string]any{
						"name": "x-team", "value": "ops"}},
				}},
				"filters": []any{map[string]any{"type": "URLRewrite"}},
				"backendRefs": []any{map[string]any{
					"name": "kwatch-dashboard", "port": int64(8061)}},
			}},
		},
	}

	got := describeCached(t, route)

	assert.Equal(t, "\tkwatch.example.com\t/kw\tkwatch-dashboard\t8061",
		got[AttrPublicAddresses])
}

// The scheme of a route's address is its Gateway listener's protocol,
// so the status cache keeps the listeners' protocol and hostname.
func TestStatusCacheKeepsGatewayListeners(t *testing.T) {
	gateway := map[string]any{
		"apiVersion": GatewayGroup + "/v1", "kind": "Gateway",
		"metadata": map[string]any{
			"name": "shared", "namespace": "gateways"},
		"spec": map[string]any{
			"gatewayClassName": "edge",
			"listeners": []any{
				map[string]any{"name": "http", "protocol": "HTTP",
					"port": int64(80)},
				map[string]any{"name": "https", "protocol": "HTTPS",
					"port": int64(443), "hostname": "*.example.com",
					"tls": map[string]any{"certificateRefs": []any{
						map[string]any{"name": "wildcard"}}}},
			},
		},
	}

	got := describeCached(t, gateway)

	assert.Equal(t, "HTTP\t\nHTTPS\t*.example.com",
		got[AttrGatewayListeners])
}

// Only the address-bearing parts are kept: a route's header matches and
// filters and a listener's TLS settings stay out of the cache.
func TestStatusCacheKeepsOnlyAddressFields(t *testing.T) {
	spec := map[string]any{
		"hostnames": []any{"a.example.com", int64(7),
			map[string]any{"name": "b"}},
		"listeners": []any{
			map[string]any{"name": "https", "protocol": "HTTPS",
				"port": int64(443), "hostname": "a.example.com",
				"tls": map[string]any{"mode": "Terminate"}},
			"not a listener",
		},
		"rules": []any{map[string]any{
			"matches": []any{
				map[string]any{
					"path": map[string]any{
						"type": "Exact", "value": "/"},
					"method": "GET"},
				map[string]any{"method": "POST"},
			},
		}},
	}

	got := specSubset(spec)

	assert.Equal(t, map[string]any{
		"hostnames": []any{"a.example.com"},
		"listeners": []any{
			map[string]any{"protocol": "HTTPS",
				"hostname": "a.example.com"},
			map[string]any{},
		},
		"rules": []any{map[string]any{
			"matches": []any{
				map[string]any{"path": map[string]any{
					"type": "Exact", "value": "/"}},
				map[string]any{},
			},
		}},
	}, got)
	// Another kind's field of that name keeps the generic rule.
	other := map[string]any{"hostnames": "one",
		"listeners": map[string]any{"a": "b"},
		"rules":     []any{map[string]any{"matches": "all"}}}
	assert.Equal(t, map[string]any{"hostnames": "one",
		"listeners": map[string]any{"a": "b"},
		"rules":     []any{map[string]any{}}}, specSubset(other))
}
