package kube

import (
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// maxTargets bounds the objects one tool object is linked to.
const maxTargets = 64

// A Target is a kind of a tool whose status lists the objects it is
// acting on at this moment, on purpose: a chaos experiment lists the
// pods it injected a fault into, an upgrade plan the nodes it is
// upgrading. The objects are linked by Disrupts, so the failure of a
// listed object is explained by the tool's object, which it names.
type Target struct {
	// Kinds are the kinds of the tool's object, lower-cased.
	Kinds []inventory.Kind
	// On is the kind of the listed objects: a pod or a node.
	On inventory.Kind
	// List is the status path of the list.
	List []string
	// IDAt is the field of an entry that holds the object's name.
	// Unset, the entry is the name.
	IDAt string
	// PhaseAt and Phase keep only the entries whose PhaseAt field is
	// Phase. Unset, every entry counts.
	PhaseAt, Phase string
	// Words says who it is, in plain English; the object's name follows.
	Words string
}

// targetOf is the Target for a kind of an API group.
func targetOf(group string, kind inventory.Kind) (Target, bool) {
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		for _, t := range tool.Targets {
			for _, k := range t.Kinds {
				if k == kind {
					return t, true
				}
			}
		}
	}
	return Target{}, false
}

// DisruptorWords says who a tool's object is, when it is a kind that
// lists targets: "chaos experiment db-kill".
func DisruptorWords(id inventory.EntityID) (string, bool) {
	t, ok := targetOf(id.Group, id.Kind)
	if !ok {
		return "", false
	}
	return t.Words + " " + id.Name, true
}

// targetRelations adds the Disrupts relations of a tool's object.
func targetRelations(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
	rel relations,
) {
	t, ok := targetOf(group, kind)
	if !ok {
		return
	}
	entries := nestedList(u.Object, append([]string{"status"}, t.List...))
	count := 0
	for _, entry := range entries {
		id, ok := t.target(entry)
		if !ok {
			continue
		}
		if count++; count > maxTargets {
			return
		}
		rel.add(inventory.Disrupts, id)
	}
}

// target is the object an entry of the list names, when the entry
// counts.
func (t Target) target(entry any) (inventory.EntityID, bool) {
	name, _ := entry.(string)
	if m, isMap := entry.(map[string]any); isMap {
		if t.PhaseAt != "" {
			if phase, _ := m[t.PhaseAt].(string); phase != t.Phase {
				return inventory.EntityID{}, false
			}
		}
		name, _ = m[t.IDAt].(string)
	}
	if t.On == KindNode {
		return inventory.CoreID(KindNode, "", name), name != ""
	}
	// A pod's id is "namespace/name", or "namespace/name/container".
	parts := strings.Split(name, "/")
	if len(parts) < 2 || len(parts) > 3 || parts[0] == "" ||
		parts[1] == "" {
		return inventory.EntityID{}, false
	}
	return inventory.CoreID(KindPod, parts[0], parts[1]), true
}
