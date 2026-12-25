package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// configRoutedScenarios are workloads at zero behind a gateway that keeps
// its routes in a ConfigMap, not in an Ingress.
func configRoutedScenarios() []scenario {
	return []scenario{
		{
			expect: expectation{
				Name: "scaled-to-zero-routed-by-nginx-file",
				Description: "A Deployment is scaled to zero while an " +
					"nginx gateway still sends requests to its Service " +
					"by the file it reads from a ConfigMap.",
				Root: "deployment/shop/api", Tier: "notify",
				MaxMessages: 2, Tail: duration(15 * time.Minute),
			},
			build: func(c *cluster) { nginxShop(c, "api") },
		},
		{
			expect: expectation{
				Name: "scaled-to-zero-nginx-file-routes-elsewhere",
				Description: "A Deployment is scaled to zero while the " +
					"nginx gateway beside it routes to another Service.",
				Quiet: true, Tail: duration(15 * time.Minute),
			},
			build: func(c *cluster) { nginxShop(c, "cart") },
		},
	}
}

// nginxShop scales shop/api to zero beside a gateway whose file routes to
// target.
func nginxShop(c *cluster, target string) {
	routes := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: c.n("routes"), Namespace: c.n("shop"), UID: "uid-routes"},
		Data: map[string]string{"nginx.conf": "location / {\n  " +
			"proxy_pass http://" + c.n(target) + ":8080;\n}\n"}}
	// The informer keeps only the Service the file routes to.
	kept, _ := kube.NewDigester([]byte("scenario")).HashConfigMapData(routes)
	c.list(kept.(*corev1.ConfigMap))
	gateway := c.deployment("shop", "gateway", "nginx:1.29", 1)
	volumes := []corev1.Volume{configVolume("routes", c.n("routes"))}
	gateway.deployment.Spec.Template.Spec.Volumes = volumes
	c.list(gateway.objects())
	pod := gateway.pod(0, "n1")
	pod.Spec.Volumes = volumes
	c.list(pod)
	buildScaledToZero(c, false, false)
}
