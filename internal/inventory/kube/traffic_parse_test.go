package kube

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func product(t *testing.T, name string) gatewayProduct {
	for _, p := range gatewayProducts {
		if p.name == name {
			return p
		}
	}
	require.FailNow(t, "no product "+name)
	return gatewayProduct{}
}

func TestTrafficParseEachProduct(t *testing.T) {
	const (
		nginx = `namespace="shop",service="a"`
		istio = `destination_service_namespace="shop",` +
			`destination_service_name="a"`
		from  = `reporter="source",` + istio
		envoy = `envoy_cluster_name="shop_a_80"`
		class = `envoy_response_code_class`
		code  = `envoy_response_code`
	)
	n := "nginx_ingress_controller_"
	i := "istio_request_duration_milliseconds"
	e := "envoy_cluster_upstream_rq"
	cases := []struct {
		product, key string
		page         []string
		want         trafficCounts
	}{
		{"ingress-nginx", "shop/a", []string{
			sample(n+"requests", nginx+`,status="200"`, 7),
			sample(n+"requests", nginx+`,status="504"`, 2),
			sample(n+"requests", nginx+`,status="404"`, 1),
			sample(n+"request_duration_seconds_sum", nginx, 5),
			sample(n+"request_duration_seconds_count", nginx, 10),
		}, trafficCounts{requests: 10, errors: 2, notFound: 1,
			timeouts: 2, seconds: 5, timed: 10}},
		{"traefik", "shop-a-80@kubernetes", []string{
			sample("traefik_service_requests_total",
				`code="503",service="shop-a-80@kubernetes"`, 3),
		}, trafficCounts{requests: 3, errors: 3}},
		{"istio", "shop/a", []string{
			sample("istio_requests_total", from+`,response_code="500"`, 4),
			sample("istio_requests_total",
				`reporter="destination",`+istio+`,response_code="500"`, 4),
			sample(i+"_sum", from, 2000),
			sample(i+"_count", from, 4),
		}, trafficCounts{requests: 4, errors: 4, seconds: 2, timed: 4}},
		{"envoy", "shop_a_80", []string{
			sample(e+"_xx", envoy+","+class+`="4"`, 6),
			sample(e+"_xx", envoy+","+class+`="5"`, 2),
			sample(e, envoy+","+code+`="404"`, 5),
			sample(e, envoy+","+code+`="504"`, 1),
		}, trafficCounts{requests: 8, errors: 2, notFound: 5,
			timeouts: 1}},
	}
	for _, c := range cases {
		page := []byte(strings.Join(c.page, "\n"))
		got := pageCounts(product(t, c.product), page)
		require.Contains(t, got, c.key, c.product)
		assert.Equal(t, c.want, *got[c.key], c.product)
	}
}

func sample(name, labels string, v int) string {
	return name + "{" + labels + "} " + strconv.Itoa(v)
}

func TestTrafficCountsSinceRestartTellsNothing(t *testing.T) {
	_, ok := trafficCounts{requests: 2}.since(trafficCounts{requests: 9})
	assert.False(t, ok)
}

func TestGatewayProductDetection(t *testing.T) {
	p, ok := gatewayProductOf([]string{"docker.io/library/traefik:v3.1"})
	require.True(t, ok)
	assert.Equal(t, "traefik", p.name)
	const proxy = "docker.io/envoyproxy/envoy:distroless-v1.31"
	p, _ = gatewayProductOf([]string{proxy})
	assert.Equal(t, "envoy", p.name, "Contour's proxy")
	p, _ = gatewayProductOf(
		[]string{proxy, "docker.io/envoyproxy/gateway:v1.2"})
	assert.Equal(t, "envoy-gateway", p.name)
	_, ok = gatewayProductOf(
		[]string{"shop/app:1", "docker.io/istio/proxyv2:1.24"})
	assert.False(t, ok, "a sidecar is no gateway")
	_, ok = gatewayProductOf([]string{"shop/app:1"})
	assert.False(t, ok)
}
