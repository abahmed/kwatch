package kube

import (
	"bytes"
	"encoding/json"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/abahmed/kwatch/internal/inventory"
)

// API groups of the policies kwatch judges.
const (
	istioGroup   = "security.istio.io"
	linkerdGroup = "policy.linkerd.io"
	ciliumGroup  = "cilium.io"
)

// AttrPolicySpec is a mesh or CNI policy's rules as compact JSON.
// policySkipped marks one that is not enforced; an unreadable one is
// absent, which a judge takes as unknown.
const AttrPolicySpec = "policy.spec"

const (
	policySkipped     = "off"
	maxPolicySpecSize = 8 << 10
	istioDryRun       = "istio.io/dry-run"
)

// meshResources are the policy resources of the meshes and CNIs, as
// group to plural names.
var meshResources = []Resource{
	{Group: istioGroup, Name: "authorizationpolicies"},
	{Group: linkerdGroup, Name: "authorizationpolicies"},
	{Group: linkerdGroup, Name: "meshtlsauthentications"},
	{Group: linkerdGroup, Name: "networkauthentications"},
	{Group: linkerdGroup, Name: "serverauthorizations"},
	{Group: linkerdGroup, Name: "servers"},
	{Group: ciliumGroup, Name: "ciliumclusterwidenetworkpolicies"},
	{Group: ciliumGroup, Name: "ciliumnetworkpolicies"},
}

// MeshPolicyResources are the policy resources kwatch reads when a
// cluster serves them.
func MeshPolicyResources() []Resource {
	return append([]Resource(nil), meshResources...)
}

func isMeshResource(gvr schema.GroupVersionResource) bool {
	for _, r := range meshResources {
		if r.Group == gvr.Group && r.Name == gvr.Resource {
			return true
		}
	}
	return false
}

// IsMeshPolicy reports an entity of a mesh or CNI policy kind.
func IsMeshPolicy(id inventory.EntityID) bool {
	for _, r := range meshResources {
		if r.Group == id.Group && pluralOf(id.Kind) == r.Name {
			return true
		}
	}
	return false
}

// meshTransform keeps a policy's metadata, status and rules. The values
// of matches no judge evaluates (L7, FQDN) are cut to a marker.
func meshTransform(obj any) (any, error) {
	obj, err := TrimToLatestManager(obj)
	u, ok := obj.(*unstructured.Unstructured)
	if err != nil || !ok {
		return obj, err
	}
	out := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": u.GetAPIVersion(), "kind": u.GetKind()}}
	for _, key := range []string{"metadata", "status"} {
		if v, found := u.Object[key]; found {
			out.Object[key] = v
		}
	}
	for _, key := range []string{"spec", "specs"} {
		if v, found := u.Object[key]; found {
			out.Object[key] = cutOpaque(v)
		}
	}
	dropLastApplied(out)
	return out, nil
}

// opaqueKeys hold matches that no judge reads; their presence alone
// makes the rule unknown. "rules" is one only inside Cilium's toPorts.
var opaqueKeys = map[string]bool{
	"methods": true, "notMethods": true, "paths": true, "notPaths": true,
	"hosts": true, "notHosts": true, "when": true, "toFQDNs": true,
	"http": true, "kafka": true, "dns": true, "l7": true,
}

func cutOpaque(value any) any {
	switch v := value.(type) {
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = cutOpaque(v[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if opaqueKeys[key] {
				out[key] = true
				continue
			}
			out[key] = cutOpaque(item)
		}
		return out
	}
	return value
}

// setPolicySpec records the rules of a mesh or CNI policy.
func setPolicySpec(
	id inventory.EntityID, u *unstructured.Unstructured,
	attrs map[string]inventory.Value,
) {
	if !IsMeshPolicy(id) {
		return
	}
	if u.GetAnnotations()[istioDryRun] == "true" || invalidPolicy(u) {
		attrs[AttrPolicySpec] = inventory.Text(policySkipped)
		return
	}
	spec := map[string]any{}
	for _, key := range []string{"spec", "specs"} {
		if v, found := u.Object[key]; found {
			spec[key] = v
		}
	}
	data, err := json.Marshal(cutOpaque(spec))
	if err == nil && len(data) <= maxPolicySpecSize {
		attrs[AttrPolicySpec] = inventory.Text(string(data))
	}
}

// invalidPolicy is a Cilium policy whose Valid condition is False: the
// agent does not enforce it.
func invalidPolicy(u *unstructured.Unstructured) bool {
	for _, c := range unstructuredConditions(u) {
		if strings.EqualFold(c.Type, "Valid") && c.Status == "False" {
			return true
		}
	}
	return false
}

// readSpec decodes a policy entity's rules into out, refusing any field
// out does not declare. enforced is false for one that is not applied;
// ok is false when kwatch cannot read it whole.
func readSpec(e inventory.Entity, out any) (enforced, ok bool) {
	text := entityText(e, AttrPolicySpec)
	if text == policySkipped {
		return false, true
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	return true, text != "" && dec.Decode(out) == nil
}
