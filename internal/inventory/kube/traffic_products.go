package kube

// gatewayProduct says where one ingress or gateway product publishes
// what it counted, and under which names. The reader is generic: a new
// product is a new entry. Names are from the products' own docs.
type gatewayProduct struct {
	name string
	// images are substrings of the proxy container's image.
	images []string
	// alone requires the proxy to be the only container of its pod:
	// the same image runs as a sidecar beside applications.
	alone bool
	// with is the image of a second container the pod must have.
	with string
	// port and path are where the metrics page is; a prometheus.io
	// annotation on the pod wins over them.
	port, path string
	// requests are the request counters and durations the duration
	// histograms, whose _sum and _count are read.
	requests  []string
	durations []string
	// unit converts a duration sum into seconds.
	unit float64
	// code, namespace, service and target name the labels. class is
	// set when code holds a class ("5") instead of a status.
	code, namespace, service, target string
	class                            bool
	// status is a second counter with the exact status in statusLabel,
	// read only for 404 and 504.
	status, statusLabel string
}

// gatewayProducts are tried in order; the first whose image matches.
var gatewayProducts = []gatewayProduct{
	{name: "ingress-nginx",
		images: []string{"ingress-nginx/controller",
			"nginx-ingress-controller"},
		port: "10254", path: "/metrics",
		requests: []string{"nginx_ingress_controller_requests"},
		durations: []string{
			"nginx_ingress_controller_request_duration_seconds"},
		unit: 1, code: "status", namespace: "namespace",
		service: "service"},
	{name: "traefik", images: []string{"/traefik:", "traefik:v"},
		port: "9100", path: "/metrics",
		requests: []string{"traefik_service_requests_total"},
		durations: []string{
			"traefik_service_request_duration_seconds"},
		unit: 1, code: "code", target: "service"},
	{name: "istio", images: []string{"istio/proxyv2"}, alone: true,
		port: "15020", path: "/stats/prometheus",
		requests:  []string{"istio_requests_total"},
		durations: []string{"istio_request_duration_milliseconds"},
		unit:      0.001, code: "response_code",
		namespace: "destination_service_namespace",
		service:   "destination_service_name"},
	{name: "envoy-gateway", images: []string{"envoyproxy/envoy"},
		// Contour runs the same proxy image: the gateway's own
		// shutdown manager beside it tells them apart.
		with: "envoyproxy/gateway",
		port: "19001", path: "/stats/prometheus",
		requests:  []string{"envoy_cluster_upstream_rq_xx"},
		durations: []string{"envoy_cluster_upstream_rq_time"},
		unit:      0.001, code: "envoy_response_code_class", class: true,
		target: "envoy_cluster_name", status: "envoy_cluster_upstream_rq",
		statusLabel: "envoy_response_code"},
	{name: "envoy", images: []string{"envoyproxy/envoy", "/envoy:"},
		port: "8002", path: "/stats/prometheus",
		requests:  []string{"envoy_cluster_upstream_rq_xx"},
		durations: []string{"envoy_cluster_upstream_rq_time"},
		unit:      0.001, code: "envoy_response_code_class", class: true,
		target: "envoy_cluster_name", status: "envoy_cluster_upstream_rq",
		statusLabel: "envoy_response_code"},
}
