package kube_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// meshCluster has pod shop/web (account web) calling Service data/db,
// whose pod has label app=db; both carry the sidecar named.
func meshCluster(t *testing.T, sidecar string) *reachCluster {
	c := newReachCluster(t)
	c.meshPod("shop", "web-0", "web", "10.0.0.5", sidecar,
		map[string]string{"app": "web"})
	c.meshPod("data", "db-0", "db", "10.0.0.9", sidecar,
		map[string]string{"app": "db"})
	c.dbService("data")
	return c
}

func (c *reachCluster) meshPod(
	ns, name, account, ip, sidecar string, labels map[string]string,
) {
	containers := []corev1.Container{{Name: "app"}}
	if sidecar != "" {
		containers = append(containers, corev1.Container{Name: sidecar})
	}
	c.load(kube.PodSchema{}, &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: ns, Labels: labels},
		Spec: corev1.PodSpec{
			ServiceAccountName: account, Containers: containers},
		Status: corev1.PodStatus{PodIP: ip},
	})
}

// object loads a policy object; body is its spec (or specs) fields.
func (c *reachCluster) object(
	apiVersion, kind, ns, name, body string,
) inventory.EntityID {
	c.t.Helper()
	u := &unstructured.Unstructured{}
	require.NoError(c.t, u.UnmarshalJSON([]byte(`{"apiVersion":`+
		strconv.Quote(apiVersion)+`,"kind":`+strconv.Quote(kind)+
		`,"metadata":{"name":"`+name+`","namespace":"`+ns+`"},`+
		body+`}`)))
	group := u.GroupVersionKind().Group
	c.load(kube.NewUnstructuredSchema(group, kind), u)
	return inventory.NewEntityID(group, kube.KindFor(kind), ns, name)
}

// judge asks the product's engine about web's call to db:5432.
func (c *reachCluster) judge(product string) kube.Judgement {
	c.t.Helper()
	for _, e := range kube.PolicyEngines() {
		if e.Product() == product {
			return kube.JudgeCall(c.m, e,
				inventory.CoreID(kube.KindPod, "shop", "web-0"),
				inventory.CoreID(kube.KindService, "data", "db"), 5432)
		}
	}
	c.t.Fatalf("no engine %s", product)
	return kube.Judgement{}
}

// dryRun loads a deny-all AuthorizationPolicy that is not enforced.
func (c *reachCluster) dryRun(ns, name string) {
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "security.istio.io/v1", "kind": "AuthorizationPolicy",
		"spec": map[string]any{}}}
	u.SetNamespace(ns)
	u.SetName(name)
	u.SetAnnotations(map[string]string{"istio.io/dry-run": "true"})
	c.load(kube.NewUnstructuredSchema("security.istio.io",
		"AuthorizationPolicy"), u)
}

// denyAllIngress isolates every pod of the policy's namespace.
var denyAllIngress = networkingv1.NetworkPolicySpec{}
