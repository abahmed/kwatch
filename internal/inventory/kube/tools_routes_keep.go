package kube

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// maxRouteEntries bounds the routes and the references of a route that
// a status cache keeps.
const maxRouteEntries = 128

// keepRouteSpec copies what the relations of a tool's route object
// read into a status-only copy of u: for each route only its lists of
// references, and of each reference only its name, namespace and kind.
// The watch drops a spec list otherwise, and the rest of a route (its
// match rule, its load-balancing options) is large and unused.
func keepRouteSpec(u, out *unstructured.Unstructured) {
	gvk := u.GroupVersionKind()
	r, ok := routeOf(GroupFor(gvk.Group), KindFor(gvk.Kind))
	if !ok {
		return
	}
	path := append([]string{"spec"}, r.List...)
	entries := nestedList(u.Object, path)
	kept := make([]any, 0, len(entries))
	for _, entry := range entries {
		if len(kept) == maxRouteEntries {
			break
		}
		m, _ := entry.(map[string]any)
		kept = append(kept, pruneRoute(r, m))
	}
	if len(kept) > 0 {
		_ = unstructured.SetNestedSlice(out.Object, kept, path...)
	}
	for _, scalar := range r.Keep {
		keepScalar(u, out, append([]string{"spec"}, scalar...))
	}
	keepEmptyTLS(u, out)
}

// keepEmptyTLS keeps an empty spec.tls when the route has one, so a
// route that terminates TLS with a certificate resolver (no secretName)
// still reads as https.
func keepEmptyTLS(u, out *unstructured.Unstructured) {
	if _, found, _ := unstructured.NestedFieldNoCopy(
		u.Object, "spec", "tls"); !found {
		return
	}
	if _, kept, _ := unstructured.NestedFieldNoCopy(
		out.Object, "spec", "tls"); kept {
		return
	}
	_ = unstructured.SetNestedMap(out.Object, map[string]any{},
		"spec", "tls")
}

// pruneRoute keeps the reference lists of one route.
func pruneRoute(r Route, route map[string]any) map[string]any {
	kept := map[string]any{}
	if match, ok := route["match"].(string); ok && isScalar(match) {
		// The rule names the host and path the route serves.
		kept["match"] = match
	}
	for _, link := range r.Links {
		refs := nestedList(route, link.List)
		var pruned []any
		for _, ref := range refs {
			if len(pruned) == maxRouteEntries {
				break
			}
			m, _ := ref.(map[string]any)
			pruned = append(pruned, pruneReference(link, m))
		}
		if len(pruned) > 0 {
			_ = unstructured.SetNestedSlice(kept, pruned, link.List...)
		}
	}
	return kept
}

// pruneReference keeps the fields of a reference that name its target.
func pruneReference(link RouteLink, ref map[string]any) map[string]any {
	kept := map[string]any{}
	fields := []string{"name", "namespace"}
	if link.KindField != "" {
		fields = append(fields, link.KindField)
	}
	for _, field := range fields {
		if value, ok := ref[field].(string); ok {
			kept[field] = value
		}
	}
	return kept
}

// keepScalar copies the string at path of u into out.
func keepScalar(u, out *unstructured.Unstructured, path []string) {
	if value, found, _ := unstructured.NestedString(
		u.Object, path...); found {
		_ = unstructured.SetNestedField(out.Object, value, path...)
	}
}
