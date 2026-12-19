package kube

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A Use is a kind of a tool whose object depends on another object by
// its spec: a Certificate on its issuer, an ExternalSecret on its
// store, a Kustomization on its source. The object it names is the
// shared cause of every object that fails because of it, so it is
// linked as a reference (the "uses" relation) and the explanation walks
// from the failing tool object to it.
type Use struct {
	// Kind is the kind of the tool's object, lower-cased.
	Kind inventory.Kind
	// Name is the spec path of the used object's name. The watch keeps
	// a spec field only when it is a scalar or under a key named like
	// a reference (watchplan_transform.go keepSpecField): every path
	// of a Use is under a "...Ref" key.
	Name []string
	// Targets are the kinds the used object may be, lower-cased. The
	// kind the object names must be one of them: a reference to any
	// other kind is no use. A kind named "Cluster*" has no namespace
	// (clusterScoped).
	Targets []inventory.Kind
	// KindAt is the spec path of the used object's kind. Unset, or
	// empty in the object, the used object is of kind Default.
	KindAt []string
	// Default is the kind of the used object when the spec names none.
	// Unset, a spec without a kind names no used object.
	Default inventory.Kind
	// Group is the API group of the used object. Unset, it is the
	// tool's own group.
	Group string
	// GroupAt is the spec path of the used object's group. Unset, or
	// empty in the object, it is Group.
	GroupAt []string
	// NamespaceAt is the spec path of the used object's namespace.
	// Unset, or empty in the object, it is the tool object's own.
	NamespaceAt []string
}

// GroupOf is the API group of the objects u may name, for the tool.
func (u Use) GroupOf(tool Tool) string {
	if u.Group != "" {
		return u.Group
	}
	return tool.Group
}

// usedID is the object a tool's object depends on, when its kind has a
// Use and the spec names one of its kinds.
func usedID(
	group string, kind inventory.Kind, obj *unstructured.Unstructured,
) (inventory.EntityID, bool) {
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		for _, use := range tool.Uses {
			if use.Kind != kind {
				continue
			}
			if id, ok := use.resolve(tool, obj); ok {
				return id, true
			}
		}
	}
	return inventory.EntityID{}, false
}

// resolve names the used object of obj.
func (u Use) resolve(
	tool Tool, obj *unstructured.Unstructured,
) (inventory.EntityID, bool) {
	name := specString(obj, u.Name, "")
	target := KindFor(specString(obj, u.KindAt, string(u.Default)))
	if name == "" || !containsKind(u.Targets, target) {
		return inventory.EntityID{}, false
	}
	group := GroupFor(specString(obj, u.GroupAt, u.GroupOf(tool)))
	namespace := specString(obj, u.NamespaceAt, obj.GetNamespace())
	if clusterScoped(group, target) {
		namespace = ""
	}
	return inventory.NewEntityID(group, target, namespace, name), true
}

func containsKind(kinds []inventory.Kind, kind inventory.Kind) bool {
	for _, k := range kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// toolRelations are the relations a tool's object has by its kind: the
// object it makes (Produces) and the object it depends on (References).
func toolRelations(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
	rel relations,
) {
	if made, ok := producedID(group, kind, u); ok {
		rel.add(inventory.Produces, made)
	}
	if used, ok := usedID(group, kind, u); ok {
		rel.add(inventory.References, used)
	}
}
