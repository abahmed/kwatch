package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// liveOtherSideScenarios are faults of a real cluster in which the other
// side of a call was changed and stays healthy itself. The answers were
// written before the faults were run.
func liveOtherSideScenarios() []scenario {
	return []scenario{
		livePortRenamedByRelease(), liveExternalNameEdited(),
		liveServerPasswordChanged(), liveServerHangsAfterRelease(),
		liveReleaseDropsAllowedLabel(), liveCheckCallsCrashed(),
		liveClaimMadeThenDeleted(),
	}
}

// livePortRenamedByRelease: a release of db renames its port from http
// to web. Service db still targets http: its endpoints stay listed and
// ready, with no port.
func livePortRenamedByRelease() scenario {
	return scenario{
		expect: g2Exp("live-port-renamed-by-release",
			"A release of db renames the port its Service targets; the "+
				"endpoints stay ready with no port and callers time out.",
			"service/shop/db", "notify", "deployment/shop/api",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db := c.deployment("shop", "db", "registry.example.com/db:1", 1)
			named := func(name string) func(*corev1.PodSpec) {
				return func(spec *corev1.PodSpec) {
					spec.Containers[0].Ports = []corev1.ContainerPort{{
						Name: name, ContainerPort: 8080}}
				}
			}
			configTemplate(db, named("http"))
			service := clusterService(c, "shop", "db", 8080)
			service.Spec.Ports[0].TargetPort = intstr.FromString("http")
			slice := clusterSlice(c, "shop", "db", db.pod(0, "n1"))
			port, name := int32(8080), ""
			slice.Ports = []discoveryv1.EndpointPort{{
				Name: &name, Port: &port}}
			c.list(db.objects())
			c.list(db.pod(0, "n1"), service, slice)
			api := liveApp(c, "shop", "api")
			c.after(5 * time.Minute)
			old := db.pod(0, "n1")
			numberedRollout(c, db, "kubectl", "2", named("web"))
			fresh := db.pod(0, "n1", createdAt(c.now))
			c.create(fresh)
			c.after(time.Second)
			c.update(clusterSlice(c, "shop", "db", fresh))
			c.after(time.Second)
			c.remove(old)
			db.setReady(1)
			c.update(db.objects())
			liveCallFails(c, "GET http://"+c.n("db")+
				":8080/ failed: wget: download timed out", api)
		},
	}
}

// liveExternalNameEdited: Service db is an alias. It is edited to a
// host that does not exist, and api no longer resolves db.
func liveExternalNameEdited() scenario {
	return scenario{
		expect: g2Exp("live-external-name-edited",
			"An ExternalName Service is edited to a host that does not "+
				"exist; its caller cannot resolve it.",
			"service/shop/db", "notify", "deployment/shop/api",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			service := clusterService(c, "shop", "db", 8080)
			service.Spec = corev1.ServiceSpec{
				Type:         corev1.ServiceTypeExternalName,
				ExternalName: "db.example.com"}
			c.list(service)
			api := liveApp(c, "shop", "api")
			c.after(5 * time.Minute)
			service = service.DeepCopy()
			service.Spec.ExternalName = "db-old.example.com"
			c.update(service)
			c.after(5 * time.Second)
			liveCallFails(c, "GET http://"+c.n("db")+":8080/ failed: "+
				"wget: bad address '"+c.n("db")+":8080'", api)
		},
	}
}

// liveServerPasswordChanged: Secret db-auth, which only db reads, gets a
// new password and db restarts with it. api still sends the old one.
func liveServerPasswordChanged() scenario {
	return scenario{
		expect: g2Exp("live-server-password-changed",
			"The Secret db reads its password from is edited and db "+
				"restarts; api keeps the old password and gets HTTP 401.",
			"secret/shop/db-auth", "notify", "deployment/shop/api",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			secret := configSecret(c, "shop", "db-auth", "password")
			db := c.deployment("shop", "db", "registry.example.com/db:1", 1)
			configTemplate(db, func(spec *corev1.PodSpec) {
				spec.Containers[0].Env = []corev1.EnvVar{configSecretEnv(
					"PASSWORD", secret.Name, "password")}
			})
			c.list(secret)
			c.list(db.objects())
			old := db.pod(0, "n1")
			c.list(old, clusterService(c, "shop", "db", 8080),
				clusterSlice(c, "shop", "db", old))
			api := liveApp(c, "shop", "api")
			c.after(5 * time.Minute)
			edited := secret.DeepCopy()
			edited.Data["password"] = []byte("two")
			c.update(edited)
			c.after(4 * time.Second)
			c.remove(old)
			fresh := db.pod(1, "n1", createdAt(c.now))
			c.create(fresh)
			c.after(time.Second)
			c.update(clusterSlice(c, "shop", "db", fresh))
			liveCallFails(c, "GET http://"+c.n("db")+":8080/ failed: "+
				"wget: server returned error: HTTP/1.1 401 Unauthorized",
				api)
		},
	}
}

// liveServerHangsAfterRelease: a release makes db accept connections
// and never answer. Its pod stays Ready; api times out from then on.
func liveServerHangsAfterRelease() scenario {
	return scenario{
		expect: g2Exp("live-server-hangs-after-release",
			"A release of db accepts connections and never answers; db "+
				"stays Ready and its caller times out from then on.",
			"deployment/shop/db", "notify", "deployment/shop/api",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			db, api := liveApp(c, "shop", "db"), liveApp(c, "shop", "api")
			c.after(5 * time.Minute)
			old := db.pod(0, "n1")
			numberedRollout(c, db, "kubectl", "2",
				func(spec *corev1.PodSpec) {
					spec.Containers[0].Command = []string{"serve", "--sync"}
				})
			fresh := db.pod(0, "n1", createdAt(c.now))
			c.create(fresh)
			c.after(time.Second)
			c.update(clusterSlice(c, "shop", "db", fresh))
			c.remove(old)
			db.setReady(1)
			c.update(db.objects())
			liveCallFails(c, "GET http://"+c.n("db")+
				":8080/ failed: wget: download timed out", api)
		},
	}
}

// liveReleaseDropsAllowedLabel: NetworkPolicy db-in lets in pods with
// role=api. It is old; a release of api drops that label.
func liveReleaseDropsAllowedLabel() scenario {
	return scenario{
		expect: g2Exp("live-release-drops-allowed-label",
			"A release of api drops the pod label an old NetworkPolicy "+
				"of db lets in; its calls to db time out.",
			"deployment/shop/api", "notify", "networkpolicy/shop/db-in",
			"deployment/shop/db", "node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			liveApp(c, "shop", "db")
			c.list(liveIngressFromRole(c))
			api := c.deployment("shop", "api",
				"registry.example.com/api:1", 1)
			api.deployment.Spec.Template.Labels["role"] = "api"
			api.replicaSet = api.newReplicaSet()
			api.setReady(1)
			c.list(api.objects())
			old := api.pod(0, "n1")
			c.list(old)
			c.after(3 * time.Hour)
			api.deployment = api.deployment.DeepCopy()
			delete(api.deployment.Spec.Template.Labels, "role")
			numberedRollout(c, api, "kubectl", "2",
				func(*corev1.PodSpec) {})
			c.after(time.Second)
			c.remove(old)
			liveCallFails(c, "GET http://"+c.n("db")+
				":8080/ failed: wget: download timed out", api)
		},
	}
}

// liveIngressFromRole is NetworkPolicy db-in: only pods with role=api
// reach db.
func liveIngressFromRole(c *cluster) *networkingv1.NetworkPolicy {
	return &networkingv1.NetworkPolicy{
		ObjectMeta: c.meta("shop", "db-in"),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: map[string]string{"app": c.n("db")}},
			PolicyTypes: []networkingv1.PolicyType{
				networkingv1.PolicyTypeIngress},
			Ingress: []networkingv1.NetworkPolicyIngressRule{{
				From: []networkingv1.NetworkPolicyPeer{{
					PodSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{"role": "api"}},
				}},
			}},
		},
	}
}
