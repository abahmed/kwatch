package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// silentCallScenarios are failing requests behind pods that all stay
// Running and Ready: only a caller's log tells.
func silentCallScenarios() []scenario {
	return []scenario{proxyRefusedByTargetPort(), cacheTimesOutByPolicy(),
		strayBackendErrors(), canaryBackendHealthy(),
		oneProxyReadsNewConfig(), writesOfAReadyPodStall()}
}

// writesOfAReadyPodStall: the disk under an archiver becomes slow. Its
// pod stays Ready and its log says that each write timed out.
func writesOfAReadyPodStall() scenario {
	return scenario{
		expect: expectation{
			Name: "ready-pod-disk-writes-time-out",
			Description: "The writes of a Ready pod to its volume begin " +
				"to time out; nothing changed and only its log tells.",
			Root: "unknown", Tier: "notify", MaxMessages: 1,
			MustNotBlame: []string{"node//n1"},
			Tail:         duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			app := c.deployment("shop", "archiver",
				"registry.example.com/archiver:2", 1)
			c.list(app.objects())
			c.list(app.pod(0, "n1"))
			id := inventory.CoreID(kube.KindDeployment, "shop",
				app.deployment.Name)
			var sampled [][]string
			for range 4 {
				sampled = cleanWindow(c, id, sampled)
			}
			failingWindows(c, id, sampled, 6,
				"error: write to /data/segment timed out after 75s")
		},
	}
}

// proxyRefusedByTargetPort: the Service api starts sending its traffic
// to a port its pods do not listen on. The proxy in front logs the
// refusals, with the Service's address and no name.
func proxyRefusedByTargetPort() scenario {
	return scenario{
		expect: expectation{
			Name: "service-target-port-edit-proxy-refused",
			Description: "A Service's targetPort is changed to a port " +
				"nothing listens on; every pod stays Ready and only the " +
				"proxy's log shows refused connections.",
			Root: "service/shop/api", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/frontend",
				"deployment/shop/api", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			api := c.deployment("shop", "api",
				"registry.example.com/api:2", 2)
			configTemplate(api, func(spec *corev1.PodSpec) {
				spec.Containers[0].Ports = []corev1.ContainerPort{
					{ContainerPort: 8080}}
			})
			c.list(api.objects())
			pods := []*corev1.Pod{api.pod(0, "n1"), api.pod(1, "n1")}
			svc := clusterService(c, "shop", "api", 8080)
			svc.Spec.ClusterIP = "10.96.29.89"
			c.list(pods[0], pods[1], svc, trafficSlice(c, "api", pods...))
			front := c.deployment("shop", "frontend",
				"registry.example.com/nginx:1.27", 2)
			c.list(front.objects())
			c.list(front.pod(0, "n1"), front.pod(1, "n1"))
			id := inventory.CoreID(kube.KindDeployment, "shop",
				front.deployment.Name)
			var sampled [][]string
			for range 4 {
				sampled = cleanWindow(c, id, sampled)
			}
			svc.Spec.Ports[0].TargetPort = intstr.FromInt32(9090)
			c.update(svc)
			c.after(20 * time.Second)
			failingWindows(c, id, sampled, 8, "2026/12/22 22:45:48 "+
				"[error] 30#30: *1136 connect() failed (111: Connection "+
				"refused) while connecting to upstream, client: "+
				"10.244.1.6, server: , request: \"GET /api/items "+
				"HTTP/1.1\", upstream: \"http://10.96.29.89:8080/items\", "+
				"host: \"frontend\"")
		},
	}
}

// cacheTimesOutByPolicy: a new policy admits only the worker to the
// cache. The api answers its own health check and logs each timeout in
// its own words, without an address.
func cacheTimesOutByPolicy() scenario {
	return scenario{
		expect: expectation{
			Name: "netpol-blocks-cache-plain-timeout-line",
			Description: "A NetworkPolicy leaves the api out of the cache; " +
				"its log says only \"redis error: timed out\" while every " +
				"pod stays Ready.",
			Root: "networkpolicy/shop/redis", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/redis",
				"deployment/shop/api", "service/shop/redis", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			redis := c.deployment("shop", "redis",
				"registry.example.com/redis:7", 1)
			c.list(redis.objects())
			pod := redis.pod(0, "n1")
			c.list(pod, clusterService(c, "shop", "redis", 6379),
				trafficSlice(c, "redis", pod))
			api := c.deployment("shop", "api",
				"registry.example.com/api:2", 2)
			configTemplate(api, func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{
					{Name: "REDIS_HOST", Value: c.n("redis")}}
			})
			c.list(api.objects())
			c.list(api.pod(0, "n1"), api.pod(1, "n1"))
			id := inventory.CoreID(kube.KindDeployment, "shop",
				api.deployment.Name)
			var sampled [][]string
			for range 4 {
				sampled = cleanWindow(c, id, sampled)
			}
			c.create(workerOnlyIngress(c, redis))
			c.after(20 * time.Second)
			failingWindows(c, id, sampled, 8,
				"request failed: redis error: timed out")
		},
	}
}

func workerOnlyIngress(c *cluster, w *workload) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: clusterMeta(c, "shop", "redis", "netpol"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: w.deployment.Spec.Template.Labels},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{{
				From: []networkingv1.NetworkPolicyPeer{{
					PodSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"app": "worker"}},
				}},
			}},
		},
	}
}

// failingWindows samples n windows that each hold line five times.
func failingWindows(
	c *cluster, id inventory.EntityID, sampled [][]string, n int,
	line string,
) {
	for range n {
		sampled = append(sampled, []string{"info: request received", line,
			line, line, line, line})
		c.emit(kube.LogSampleObservation(id, c.now, sampled))
		c.after(2 * time.Minute)
	}
}

// strayBackendErrors: a second Deployment is applied with the label the
// Service api selects. Its pod passes the readiness check and fails every
// request it is sent.
func strayBackendErrors() scenario {
	return scenario{
		expect: expectation{
			Name: "stray-deployment-behind-shared-service",
			Description: "An old build is deployed with the app label of " +
				"another workload's Service: it is Ready, gets a share of " +
				"the requests and fails them on a missing variable.",
			Root: "deployment/shop/shop-api", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/api",
				"service/shop/api", "node//n1"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			buildSharedService(c, "KeyError: 'DATABASE_URL'")
		},
	}
}

// canaryBackendHealthy is the same picture with a second Deployment that
// logs nothing wrong: a canary.
func canaryBackendHealthy() scenario {
	return scenario{
		expect: expectation{
			Name: "canary-behind-shared-service",
			Description: "A canary Deployment shares the Service of the " +
				"stable one and logs no errors.",
			Quiet: true, Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) { buildSharedService(c, "") },
	}
}

func buildSharedService(c *cluster, line string) {
	c.list(c.node("n1", "zone-a"))
	api := c.deployment("shop", "api", "registry.example.com/api:2", 2)
	c.list(api.objects())
	pods := []*corev1.Pod{api.pod(0, "n1"), api.pod(1, "n1")}
	c.list(pods[0], pods[1], clusterService(c, "shop", "api", 8080),
		trafficSlice(c, "api", pods...))
	stable := inventory.CoreID(kube.KindDeployment, "shop",
		api.deployment.Name)
	var clean, sampled [][]string
	for range 4 {
		clean = cleanWindow(c, stable, clean)
	}
	stray := c.deployment("shop", "shop-api",
		"registry.example.com/api:0.9", 1)
	c.create(stray.objects())
	pod := stray.pod(0, "n1")
	pod.CreationTimestamp = metav1.NewTime(c.now)
	for k, v := range pods[0].Labels {
		pod.Labels[k] = v
	}
	c.create(pod)
	c.update(trafficSlice(c, "api", append(pods, pod)...))
	id := inventory.CoreID(kube.KindDeployment, "shop",
		stray.deployment.Name)
	for range 6 {
		c.after(time.Minute)
		window := []string{"info: GET /healthz 200"}
		if line != "" {
			window = append(window, "Traceback (most recent call last):",
				line, "Traceback (most recent call last):", line)
		}
		sampled = append(sampled, window)
		c.emit(kube.LogSampleObservation(id, c.now, sampled))
		clean = append(clean, []string{"info: request received"})
		c.emit(kube.LogSampleObservation(stable, c.now, clean))
		c.after(time.Minute)
	}
}

// oneProxyReadsNewConfig: the proxy's ConfigMap points at a port the api
// does not serve, and one of its two pods was replaced since: half of
// the requests time out while every pod is Ready.
func oneProxyReadsNewConfig() scenario {
	const refused = "2026/12/22 23:23:11 [error] 31#31: *635 upstream " +
		"timed out (110: Operation timed out) while connecting to " +
		"upstream, client: 10.244.1.6, server: , request: \"GET " +
		"/api/items HTTP/1.1\", upstream: \"http://10.96.139.136:8000" +
		"/items\", host: \"frontend\""
	return scenario{
		expect: expectation{
			Name: "one-pod-reads-edited-config",
			Description: "A proxy's ConfigMap is edited to a wrong " +
				"upstream port and one of its two pods is replaced: only " +
				"that pod fails, and it stays Ready.",
			Root: "configmap/shop/web-nginx", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/web",
				"deployment/shop/api", "node//n1"},
			Tail: duration(8 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			web := c.deployment("shop", "web", "registry.example.com/web:1", 2)
			configTemplate(web, func(spec *corev1.PodSpec) {
				mountConfig("web-nginx")(c, spec)
			})
			c.list(web.objects())
			api := c.deployment("shop", "api", "registry.example.com/api:1", 1)
			backend := api.pod(0, "n1")
			service := clusterService(c, "shop", "api", 8080)
			service.Spec.ClusterIP = "10.96.139.136"
			c.list(api.objects())
			c.list(backend, service, trafficSlice(c, "api", backend))
			old := web.pod(0, "n1")
			c.list(old, web.pod(1, "n1"))
			id := inventory.CoreID(kube.KindDeployment, "shop",
				web.deployment.Name)
			var windows [][]string
			for range 5 {
				windows = cleanWindow(c, id, windows)
			}
			c.update(configMap(c, "shop", "web-nginx",
				map[string]string{"main": "edited"}))
			c.after(5 * time.Second)
			c.remove(old)
			replaced := web.pod(2, "n1")
			replaced.CreationTimestamp = metav1.NewTime(c.now)
			c.create(replaced)
			for range 5 {
				c.after(2 * time.Minute)
				windows = append(windows, []string{refused, refused, refused})
				c.emit(kube.LogSampleObservation(id, c.now, windows))
			}
		},
	}
}
