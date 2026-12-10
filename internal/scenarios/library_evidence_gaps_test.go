package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// evidenceGapScenarios are stories whose cause kwatch reads from the
// objects the failing pods name: a policy that leaves the caller out, a
// missing variable, a registry host and a port nobody listens on.
func evidenceGapScenarios() []scenario {
	return []scenario{policyIngressExcludesCaller(),
		missingEnvAfterRelease(), missingEnvNeverSet(),
		imageNotFoundNamesRegistry(), serviceTargetsOtherPort(),
		serviceTargetsOtherPortFromStart()}
}

// policyIngressExcludesCaller: a policy on the database pods admits
// ingress only from the admin tool. The orders pods call the database
// Service, are not among the allowed peers and time out. The policy is
// the root, and the message names the caller it leaves out.
func policyIngressExcludesCaller() scenario {
	return scenario{
		expect: expectation{
			Name: "networkpolicy-ingress-excludes-caller",
			Description: "A NetworkPolicy created on the database pods " +
				"admits ingress only from the admin pods; the orders " +
				"pods that call the database Service are not among the " +
				"peers and their connections time out.",
			Root: "networkpolicy/shop/db-ingress", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"deployment/shop/postgres", "node//n1"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db := c.deployment("shop", "postgres",
				"registry.example.com/postgres:16", 1)
			c.list(db.objects())
			dbPod := db.pod(0, "n1")
			c.list(dbPod, clusterService(c, "shop", "postgres", 5432),
				trafficSlice(c, "postgres", dbPod))
			api := c.deployment("shop", "orders",
				"registry.example.com/orders:4", 2)
			configTemplate(api, func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{{
					Name: "DATABASE_URL", Value: "postgres://orders@" +
						c.n("postgres") + ":5432/orders",
				}}
			})
			c.list(api.objects())
			c.list(api.pod(0, "n1"), api.pod(1, "n1"))
			c.after(5 * time.Minute)
			c.create(dbIngressPolicy(c, db))
			c.after(20 * time.Second)
			message := "FATAL: could not connect to server: Connection " +
				"timed out; dial tcp 10.96.14.3:5432: i/o timeout"
			for restarts := int32(1); restarts <= 5; restarts++ {
				for replica := range 2 {
					c.update(api.pod(replica, "n1", crashLoop(1, "Error",
						message, restarts)))
				}
				api.setReady(0)
				c.update(api.objects())
				c.after(45 * time.Second)
			}
		},
	}
}

// dbIngressPolicy admits the database pods' ingress from the admin pods
// only.
func dbIngressPolicy(c *cluster, db *workload) *networkingv1.NetworkPolicy {
	meta := clusterMeta(c, "shop", "db-ingress", "netpol")
	meta.ManagedFields = []metav1.ManagedFieldsEntry{{
		Manager: "bob", Operation: metav1.ManagedFieldsOperationUpdate,
		Time: &metav1.Time{Time: c.now},
	}}
	return &networkingv1.NetworkPolicy{
		ObjectMeta: meta,
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: db.deployment.Spec.Template.Labels},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{{
				From: []networkingv1.NetworkPolicyPeer{{
					PodSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
						"app": "admin"}}}}}},
		},
	}
}

// missingEnvAfterRelease: revision 14 of checkout drops the STRIPE_KEY
// env var from its pod template and the new pods exit at start saying
// the variable is not set. The rollout is the root, and the message
// names the variable, the Deployment and the edit that removed it.
func missingEnvAfterRelease() scenario {
	return scenario{
		expect: expectation{
			Name: "missing-env-var-removed-by-release",
			Description: "A release removes the STRIPE_KEY env var from " +
				"the Deployment's pod template; the new pods exit at " +
				"start because the variable is not set.",
			Root: "deployment/shop/checkout", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: func(c *cluster) {
			w := revisionBase(c, "", func(container *corev1.Container) {
				container.Env = []corev1.EnvVar{
					{Name: "STRIPE_KEY", Value: "from-secret"},
					{Name: "LOG_LEVEL", Value: "info"}}
			})
			c.after(2 * time.Minute)
			numberedRollout(c, w, "alice", "14", func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{
					{Name: "LOG_LEVEL", Value: "info"}}
			})
			c.create(w.pod(0, "n1", startedNow, notReady))
			c.after(40 * time.Second)
			for restarts := int32(2); restarts <= 5; restarts += 3 {
				c.update(w.pod(0, "n1", startedNow, crashLoop(1, "Error",
					"Error: required environment variable STRIPE_KEY is "+
						"not set", restarts)))
				c.after(2 * time.Minute)
			}
		},
	}
}

// missingEnvNeverSet: a Deployment whose template never declared
// STRIPE_KEY crash-loops saying the variable is not set. No release
// changed it, so the Deployment's own env spec is the cause.
func missingEnvNeverSet() scenario {
	return scenario{
		expect: expectation{
			Name: "missing-env-var-never-declared",
			Description: "A Deployment's pods exit at start because " +
				"STRIPE_KEY is not set and its pod template does not " +
				"declare the variable.",
			Root: "deployment/shop/checkout", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"node//n1", "node//n2"},
		},
		build: func(c *cluster) {
			w := revisionBase(c, "", func(container *corev1.Container) {
				container.Env = []corev1.EnvVar{
					{Name: "LOG_LEVEL", Value: "info"}}
			})
			c.after(2 * time.Minute)
			for restarts := int32(1); restarts <= 4; restarts++ {
				c.update(w.pod(0, "n1", startedNow, crashLoop(1, "Error",
					"Error: required environment variable STRIPE_KEY is "+
						"not set", restarts)))
				c.after(2 * time.Minute)
			}
		},
	}
}

// ociNotFound is the long answer containerd prints when an OCI registry
// has no such tag; its key part is the end.
const ociNotFound = "failed to authorize: failed to fetch anonymous " +
	"token: unexpected status from GET request to https://ghcr.io/" +
	"token?scope=repository%3Aacme%2Fcheckout%3Apull&service=ghcr.io: " +
	"403 Forbidden"

// imageNotFoundNamesRegistry: a release points checkout at an image
// that ghcr.io refuses with a long OCI error. The message names the
// registry host and keeps the end of the error, where the answer is.
func imageNotFoundNamesRegistry() scenario {
	return scenario{
		expect: expectation{
			Name: "image-pull-names-registry-host",
			Description: "A release rolls out an image on ghcr.io that " +
				"the registry refuses with a long OCI error; the " +
				"message names the registry host and the end of the " +
				"error.",
			Root: "deployment/shop/checkout", Tier: "notify",
			MaxMessages:  2,
			MustNotBlame: []string{"registry//ghcr.io"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			checkout := c.deployment("shop", "checkout",
				"ghcr.io/acme/checkout:1.9.0", 2)
			c.list(checkout.objects())
			c.list(checkout.pod(0, "n1"), checkout.pod(1, "n2"))
			c.after(time.Minute)
			image := "ghcr.io/acme/checkout:1.9.O"
			rs := checkout.rollout(func(spec *corev1.PodSpec) {
				spec.Containers[0].Image = image
			})
			checkout.setReady(2)
			c.update(checkout.deployment)
			c.create(rs)
			for n := range 6 {
				clusterPullFailure(c, checkout, 0, "n1", n, ociNotFound)
				c.after(40 * time.Second)
			}
		},
	}
}

// serviceTargetsOtherPort: the web Service is edited to target 8080
// while its nginx pods declare and listen on 80. The pods stay Ready,
// and the orders pods calling the Service are refused. The Service edit
// is the root, and the message names both ports.
func serviceTargetsOtherPort() scenario {
	return servicePortScenario(true)
}

// serviceTargetsOtherPortFromStart: the same, with no edit to blame: the
// Service always targeted 8080.
func serviceTargetsOtherPortFromStart() scenario {
	return servicePortScenario(false)
}

func servicePortScenario(edit bool) scenario {
	name := "service-target-port-not-listened-on"
	if !edit {
		name = "service-target-port-never-listened-on"
	}
	return scenario{
		expect: expectation{
			Name: name,
			Description: "A Service is edited to target port 8080 while " +
				"the nginx pods behind it declare only port 80; the " +
				"orders pods calling it are refused.",
			Root: "service/shop/web", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/web", "node//n1"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			web := c.deployment("shop", "web", "registry.example.com/nginx:1", 2)
			ports := []corev1.ContainerPort{{ContainerPort: 80}}
			web.deployment.Spec.Template.Spec.Containers[0].Ports = ports
			web.replicaSet.Spec.Template.Spec.Containers[0].Ports = ports
			c.list(web.objects())
			pods := []*corev1.Pod{web.pod(0, "n1"), web.pod(1, "n1")}
			c.list(pods[0], pods[1])
			svc := clusterService(c, "shop", "web", 80)
			svc.Spec.Ports[0].TargetPort = intstr.FromInt32(80)
			if !edit {
				svc.Spec.Ports[0].TargetPort = intstr.FromInt32(8080)
			}
			c.list(svc, trafficSlice(c, "web", pods...))
			api := c.deployment("shop", "orders",
				"registry.example.com/orders:4", 2)
			configTemplate(api, func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{{
					Name: "WEB_URL", Value: "http://" + c.n("web") + ":80",
				}}
			})
			c.list(api.objects())
			c.list(api.pod(0, "n1"), api.pod(1, "n1"))
			c.after(5 * time.Minute)
			if edit {
				edited := last(c, svc)
				edited.Spec.Ports[0].TargetPort = intstr.FromInt32(8080)
				editedBy(c, edited, "bob")
				c.update(edited)
			}
			c.after(20 * time.Second)
			message := "Error: Get \"http://web:80/\": dial tcp " +
				"10.96.14.3:80: connect: connection refused"
			for restarts := int32(1); restarts <= 5; restarts++ {
				for replica := range 2 {
					c.update(api.pod(replica, "n1", crashLoop(1, "Error",
						message, restarts)))
				}
				api.setReady(0)
				c.update(api.objects())
				c.after(45 * time.Second)
			}
		},
	}
}
