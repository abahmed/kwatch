package architecture

import (
	"fmt"
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// withoutSecretAccess turns deploy.yaml into what deploy-no-secrets.yaml
// must be: no Secret in the ClusterRole's core list and the switch that
// stops the Secret watch.
func withoutSecretAccess(
	t *testing.T, documents []unstructured.Unstructured,
) []unstructured.Unstructured {
	t.Helper()
	out := make([]unstructured.Unstructured, 0, len(documents))
	for _, doc := range documents {
		doc = *doc.DeepCopy()
		switch doc.GetKind() {
		case "ClusterRole":
			dropSecretsRule(t, &doc)
		case "StatefulSet":
			addSecretsOffEnv(t, &doc)
		}
		out = append(out, doc)
	}
	return out
}

func dropSecretsRule(t *testing.T, doc *unstructured.Unstructured) {
	t.Helper()
	rules, _, _ := unstructured.NestedSlice(doc.Object, "rules")
	for _, raw := range rules {
		rule := raw.(map[string]interface{})
		list, found, _ := unstructured.NestedStringSlice(rule, "resources")
		if !found {
			continue
		}
		var kept []interface{}
		for _, resource := range list {
			if resource != "secrets" {
				kept = append(kept, resource)
			}
		}
		rule["resources"] = kept
	}
	if err := unstructured.SetNestedSlice(
		doc.Object, rules, "rules"); err != nil {
		t.Fatal(err)
	}
}

func addSecretsOffEnv(t *testing.T, doc *unstructured.Unstructured) {
	t.Helper()
	containers, _, _ := unstructured.NestedSlice(doc.Object,
		"spec", "template", "spec", "containers")
	first := containers[0].(map[string]interface{})
	env, _ := first["env"].([]interface{})
	var out []interface{}
	for _, entry := range env {
		out = append(out, entry)
		if entry.(map[string]interface{})["name"] == "POD_NAMESPACE" {
			out = append(out, map[string]interface{}{
				"name": "KWATCH_WATCH_SECRETS", "value": "false",
			})
		}
	}
	first["env"] = out
	if err := unstructured.SetNestedSlice(doc.Object, containers,
		"spec", "template", "spec", "containers"); err != nil {
		t.Fatal(err)
	}
}

// deploy-no-secrets.yaml is deploy.yaml with only the Secret access
// removed, so the two cannot drift.
func TestNoSecretsManifestOnlyDiffersBySecretAccess(t *testing.T) {
	main := readManifestFile(t, "../../deploy/deploy.yaml")
	variant := readManifestFile(t, "../../deploy/deploy-no-secrets.yaml")
	want := withoutSecretAccess(t, main)
	if len(want) != len(variant) {
		t.Fatalf("documents = %d, want %d", len(variant), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(want[i].Object, variant[i].Object) {
			t.Errorf("%s %s differs from deploy.yaml beyond the Secret "+
				"access", variant[i].GetKind(), variant[i].GetName())
		}
	}
}

func TestNoSecretsManifestGrantsNoClusterSecretAccess(t *testing.T) {
	grants := manifestGrants(t,
		readManifestFile(t, "../../deploy/deploy-no-secrets.yaml"),
		"kwatch")
	for g := range grants {
		if g.resource == "secrets" && g.namespace == "" {
			t.Errorf("cluster-wide Secret grant %+v", g)
		}
		if g.resource == "secrets" && !licenseGrant(g, "kwatch") &&
			!keySecretGrant(g, "kwatch") {
			t.Errorf("unexpected Secret grant %+v", g)
		}
	}
}

// The raw manifests and the chart isolate the pod by default: ingress to
// the health port from the release namespace only, and to the replica
// port from kwatch's own pods only.
func TestNetworkPolicyIsOnByDefault(t *testing.T) {
	sources := map[string][]unstructured.Unstructured{
		"deploy.yaml": readManifestFile(t, "../../deploy/deploy.yaml"),
		"deploy-no-secrets.yaml": readManifestFile(t,
			"../../deploy/deploy-no-secrets.yaml"),
		"helm": renderHelm(t, "../../deploy/chart",
			"--namespace", "kwatch"),
	}
	for name, documents := range sources {
		policy := findManifestKind(t, documents, "NetworkPolicy")
		ingress, _, _ := unstructured.NestedSlice(policy.Object,
			"spec", "ingress")
		if len(ingress) != 2 {
			t.Errorf("%s: ingress rules = %d, want health and replica",
				name, len(ingress))
			continue
		}
		for i, rule := range ingress {
			from, _ := rule.(map[string]interface{})["from"].([]interface{})
			if len(from) != 1 {
				t.Errorf("%s: rule %d peers = %d, want one", name, i,
					len(from))
			}
		}
		peer := ingress[1].(map[string]interface{})["from"].([]interface{})
		if _, ok := peer[0].(map[string]interface{})["podSelector"]; !ok {
			t.Errorf("%s: the replica port is open beyond kwatch's pods",
				name)
		}
		if policy.GetNamespace() != "kwatch" {
			t.Errorf("%s: policy is not in the release namespace", name)
		}
	}
}

func TestNetworkPolicyCanBeTurnedOff(t *testing.T) {
	documents := renderHelm(t, "../../deploy/chart", "--namespace",
		"kwatch", "--set", "networkPolicy.enabled=false")
	for _, doc := range documents {
		if doc.GetKind() == "NetworkPolicy" {
			t.Fatal("networkPolicy.enabled=false still renders a policy")
		}
	}
}

func TestNetworkPolicyAppendsExtraEgress(t *testing.T) {
	documents := renderHelm(t, "../../deploy/chart", "--namespace",
		"kwatch", "--set-json",
		`networkPolicy.extraEgress=[{"ports":`+
			`[{"protocol":"TCP","port":8443}]}]`)
	policy := findManifestKind(t, documents, "NetworkPolicy")
	egress, _, _ := unstructured.NestedSlice(policy.Object, "spec", "egress")
	last := egress[len(egress)-1].(map[string]interface{})
	ports := last["ports"].([]interface{})
	got := ports[0].(map[string]interface{})["port"]
	if fmt.Sprint(got) != "8443" {
		t.Errorf("last egress port = %v, want the extraEgress rule", got)
	}
}
