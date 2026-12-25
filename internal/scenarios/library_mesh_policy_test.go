package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// meshPolicyScenarios are calls a mesh or CNI policy's written rules
// deny.
func meshPolicyScenarios() []scenario {
	return []scenario{istioPolicyDenies(), linkerdPolicyDenies(),
		ciliumPolicyDrops()}
}

// negativeMeshPolicyScenarios hold look-alikes: the policies allow the
// call, so the failure is not theirs.
func negativeMeshPolicyScenarios() []scenario {
	return []scenario{negIstioAllows(), negLinkerdAllows(),
		negCiliumAllows()}
}

// meshPair is payments behind a Service and web calling it, both with the
// sidecar named (none when empty).
type meshPair struct{ payments, web *workload }

func newMeshPair(c *cluster, sidecar string) meshPair {
	c.list(c.node("n1", "zone-a"))
	inject := func(w *workload, account string, env ...corev1.EnvVar) {
		configTemplate(w, func(spec *corev1.PodSpec) {
			spec.ServiceAccountName = c.n(account)
			spec.Containers[0].Env = env
			if sidecar != "" {
				spec.Containers = append(spec.Containers, corev1.Container{
					Name: sidecar, Image: "registry.example.com/proxy:1"})
			}
		})
	}
	payments := c.deployment("shop", "payments",
		"registry.example.com/payments:6", 1)
	inject(payments, "payments")
	web := c.deployment("shop", "web", "registry.example.com/web:3", 1)
	inject(web, "web", corev1.EnvVar{Name: "PAYMENTS_URL",
		Value: "http://" + c.n("payments") + ":8080"})
	for _, account := range []string{"payments", "web"} {
		c.list(&corev1.ServiceAccount{
			ObjectMeta: clusterMeta(c, "shop", account, "sa")})
	}
	c.list(payments.objects())
	pod := payments.pod(0, "n1")
	// The API server always fills targetPort in.
	service := clusterService(c, "shop", "payments", 8080)
	service.Spec.Ports[0].TargetPort = intstr.FromInt32(8080)
	c.list(pod, service, trafficSlice(c, "payments", pod))
	c.list(web.objects())
	c.list(web.pod(0, "n1"))
	return meshPair{payments, web}
}

// webCrashes has web exit on every start with message.
func (m meshPair) webCrashes(c *cluster, message string) {
	for restarts := int32(1); restarts <= 6; restarts++ {
		c.update(m.web.pod(0, "n1",
			crashLoop(1, "Error", message, restarts)))
		m.web.setReady(0)
		c.update(m.web.objects())
		c.after(time.Minute)
	}
}

// policyObject is a mesh policy in shop with the spec.
func policyObject(
	c *cluster, apiVersion, kind, name string, spec map[string]any,
) *unstructured.Unstructured {
	meta := clusterMeta(c, "shop", name, "policy")
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind, "spec": spec}}
	u.SetNamespace(meta.Namespace)
	u.SetName(meta.Name)
	u.SetUID(meta.UID)
	u.SetGeneration(1)
	return u
}

func appSelector(c *cluster, app string) map[string]any {
	return map[string]any{
		"matchLabels": map[string]any{"app": c.n(app)}}
}

const rbacMessage = "error: GET http://payments:8080/charge: 403 " +
	"Forbidden: RBAC: access denied"

// istioAllowOnly admits the named service account to payments.
func istioAllowOnly(c *cluster, account string) *unstructured.Unstructured {
	return policyObject(c, "security.istio.io/v1", "AuthorizationPolicy",
		"payments-callers", map[string]any{
			"selector": appSelector(c, "payments"),
			"rules": []any{map[string]any{"from": []any{map[string]any{
				"source": map[string]any{"principals": []any{
					"cluster.local/ns/" + c.n("shop") + "/sa/" +
						c.n(account)}}}}}},
		})
}

func istioPolicyDenies() scenario {
	return scenario{
		expect: expectation{
			Name: "istio-authorization-policy-denies-caller",
			Description: "An Istio AuthorizationPolicy that admits only " +
				"the admin account is created; web crashes on 403 RBAC.",
			Root: "authorizationpolicy.security.istio.io/shop/" +
				"payments-callers",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/payments", "node//n1"},
		},
		build: func(c *cluster) {
			pair := newMeshPair(c, "istio-proxy")
			c.after(time.Minute)
			c.create(istioAllowOnly(c, "admin"))
			c.after(time.Minute)
			pair.webCrashes(c, rbacMessage)
		},
	}
}

func negIstioAllows() scenario {
	return scenario{
		expect: expectation{
			Name: "istio-authorization-policy-admits-caller",
			Description: "The new AuthorizationPolicy admits web; its " +
				"403 RBAC crash is not the policy's.",
			Root: "deployment/shop/web", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"authorizationpolicy.security.istio.io/" +
				"shop/payments-callers"},
		},
		build: func(c *cluster) {
			pair := newMeshPair(c, "istio-proxy")
			c.after(time.Minute)
			c.create(istioAllowOnly(c, "web"))
			c.after(time.Minute)
			pair.webCrashes(c, rbacMessage)
		},
	}
}

// linkerdObjects are a Server on payments' port and an authorization of
// one identity.
func linkerdObjects(c *cluster, account string) []*unstructured.Unstructured {
	api := "policy.linkerd.io/v1beta3"
	return []*unstructured.Unstructured{
		policyObject(c, api, "Server", "payments", map[string]any{
			"podSelector": appSelector(c, "payments"), "port": int64(8080),
			"proxyProtocol": "HTTP/1"}),
		policyObject(c, api, "MeshTLSAuthentication", "callers",
			map[string]any{"identities": []any{c.n(account) + "." +
				c.n("shop") +
				".serviceaccount.identity.linkerd.cluster.local"}}),
		policyObject(c, api, "AuthorizationPolicy", "payments-callers",
			map[string]any{
				"targetRef": map[string]any{"group": "policy.linkerd.io",
					"kind": "Server", "name": c.n("payments")},
				"requiredAuthenticationRefs": []any{map[string]any{
					"kind": "MeshTLSAuthentication",
					"name": c.n("callers")}},
			}),
	}
}

const forbiddenMessage = "error: GET http://payments:8080/charge: " +
	"status 403"

func linkerdPolicyDenies() scenario {
	return scenario{
		expect: expectation{
			Name: "linkerd-server-denies-caller",
			Description: "A Linkerd Server is created on payments with an " +
				"authorization for another identity; web crashes on 403.",
			Root: "server.policy.linkerd.io/shop/payments",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/payments", "node//n1"},
		},
		build: func(c *cluster) {
			pair := newMeshPair(c, "linkerd-proxy")
			c.after(time.Minute)
			for _, o := range linkerdObjects(c, "admin") {
				c.create(o)
			}
			c.after(time.Minute)
			pair.webCrashes(c, forbiddenMessage)
		},
	}
}

func negLinkerdAllows() scenario {
	return scenario{
		expect: expectation{
			Name: "linkerd-server-admits-caller",
			Description: "The new Server authorizes web's identity; its " +
				"403 crash is not the policy's.",
			Root: "deployment/shop/web", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"server.policy.linkerd.io/shop/payments"},
		},
		build: func(c *cluster) {
			pair := newMeshPair(c, "linkerd-proxy")
			c.after(time.Minute)
			for _, o := range linkerdObjects(c, "web") {
				c.create(o)
			}
			c.after(time.Minute)
			pair.webCrashes(c, forbiddenMessage)
		},
	}
}

// ciliumIngress admits to payments only pods of the app.
func ciliumIngress(c *cluster, app string) *unstructured.Unstructured {
	return policyObject(c, "cilium.io/v2", "CiliumNetworkPolicy",
		"payments-ingress", map[string]any{
			"endpointSelector": appSelector(c, "payments"),
			"ingress": []any{map[string]any{"fromEndpoints": []any{
				appSelector(c, app)}}},
		})
}

const dropMessage = "error: GET http://payments:8080/charge: dial tcp " +
	"10.96.22.7:8080: i/o timeout"

func ciliumPolicyDrops() scenario {
	return scenario{
		expect: expectation{
			Name: "cilium-policy-drops-caller",
			Description: "A CiliumNetworkPolicy that admits only admin " +
				"pods is created; web crashes on connect timeouts.",
			Root: "ciliumnetworkpolicy.cilium.io/shop/payments-ingress",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/payments", "node//n1"},
		},
		build: func(c *cluster) {
			pair := newMeshPair(c, "")
			c.after(time.Minute)
			c.create(ciliumIngress(c, "admin"))
			c.after(time.Minute)
			pair.webCrashes(c, dropMessage)
		},
	}
}

func negCiliumAllows() scenario {
	return scenario{
		expect: expectation{
			Name: "cilium-policy-admits-caller",
			Description: "The new CiliumNetworkPolicy admits web; its " +
				"connect timeouts are not the policy's.",
			Root: "deployment/shop/web", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{
				"ciliumnetworkpolicy.cilium.io/shop/payments-ingress"},
		},
		build: func(c *cluster) {
			pair := newMeshPair(c, "")
			c.after(time.Minute)
			c.create(ciliumIngress(c, "web"))
			c.after(time.Minute)
			pair.webCrashes(c, dropMessage)
		},
	}
}
