package kube

import (
	"k8s.io/apimachinery/pkg/labels"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Link is one resolved generic link from an entity to a present target.
type Link struct {
	Type inventory.RelationType
	To   inventory.EntityID
	// Inferred marks a medium-confidence link derived from a naming
	// convention rather than a reference field.
	Inferred bool
}

// managerKinds are the controller workloads a field manager name may
// resolve to, in preference order.
var managerKinds = []inventory.Kind{
	KindDeployment, KindStatefulSet, KindDaemonSet,
}

// Links resolves an entity's generic links against the inventory at read
// time. Edges and attributes are stored as candidates; a link is returned
// only when its target is present now, so a missing target never shows up
// and a target created later appears without re-describing the source.
// Selects is resolved from the selector attribute to pods of the same
// namespace, and managed-by from the spec manager name.
func Links(r inventory.Reader, id inventory.EntityID) []Link {
	var out []Link
	for _, relation := range []inventory.RelationType{
		inventory.References, inventory.Serves, inventory.Calls,
	} {
		for _, target := range r.Related(id, relation, inventory.Outgoing) {
			if r.Exists(target) {
				out = append(out, Link{Type: relation, To: target})
			}
		}
	}
	entity, ok := r.Entity(id)
	if !ok {
		return out
	}
	for _, pod := range selectedPods(r, entity) {
		out = append(out, Link{Type: inventory.Selects, To: pod})
	}
	if manager, ok := managerOf(r, entity); ok {
		out = append(out, Link{
			Type: inventory.ManagedBy, To: manager, Inferred: true,
		})
	}
	return out
}

// selectedPods returns the pods in the entity's namespace matching its
// selector. See podsMatching.
func selectedPods(
	r inventory.Reader, e inventory.Entity,
) []inventory.EntityID {
	return podsMatching(r, e.ID.Namespace, entityText(e, AttrSelector))
}

// podsMatching returns the pods of one namespace matching a selector
// text. "<none>" is an empty LabelSelector and selects every pod; an
// absent or unparsable selector selects nothing. A cluster-scoped
// entity (an empty namespace) selects nothing: a selector alone does
// not say which namespaces it spans.
func podsMatching(
	r inventory.Reader, namespace, text string,
) []inventory.EntityID {
	if text == "" || namespace == "" {
		return nil
	}
	selector := labels.Everything()
	if text != "<none>" {
		parsed, err := labels.Parse(text)
		if err != nil {
			return nil
		}
		selector = parsed
	}
	// Only this namespace's pod labels are read, from the model's
	// kind+namespace index, instead of every pod in the cluster.
	podLabels := r.AttributeIn(KindPod, namespace, AttrLabels)
	var out []inventory.EntityID
	for _, id := range r.EntitiesIn(KindPod, namespace) {
		if id.Group != "" {
			continue
		}
		set, err := labels.ConvertSelectorToLabelsMap(
			podLabels[id].AsText())
		if err == nil && selector.Matches(set) {
			out = append(out, id)
		}
	}
	return out
}

// managerOf resolves the spec manager name to a controller workload. A
// workload in the entity's namespace wins; otherwise exactly one match
// elsewhere is required, since an ambiguous name proves nothing.
func managerOf(
	r inventory.Reader, e inventory.Entity,
) (inventory.EntityID, bool) {
	name := entityText(e, AttrManagedBy)
	if name == "" {
		return inventory.EntityID{}, false
	}
	var elsewhere []inventory.EntityID
	for _, kind := range managerKinds {
		local := inventory.CoreID(kind, e.ID.Namespace, name)
		if local != e.ID && e.ID.Namespace != "" && r.Exists(local) {
			return local, true
		}
		for _, id := range r.CoreEntitiesNamed(kind, name) {
			if id != e.ID {
				elsewhere = append(elsewhere, id)
			}
		}
	}
	if len(elsewhere) != 1 {
		return inventory.EntityID{}, false
	}
	return elsewhere[0], true
}

// presentAttribute reads one attribute without snapshotting the
// entity, for loops over many entities. Like Entity followed by
// Attribute, ok is false only when the entity is absent; a present
// entity without the attribute yields the zero Attribute.
func presentAttribute(
	r inventory.Reader, id inventory.EntityID, name string,
) (inventory.Attribute, bool) {
	if attribute, ok := r.Attribute(id, name); ok {
		return attribute, true
	}
	return inventory.Attribute{}, r.Exists(id)
}

func entityText(e inventory.Entity, name string) string {
	attribute, ok := e.Attribute(name)
	if !ok {
		return ""
	}
	return attribute.Value.AsText()
}
