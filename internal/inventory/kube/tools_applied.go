package kube

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A ResourceList is a kind of a tool whose status lists, one object
// with group, kind, namespace and name each, what it applied.
type ResourceList struct {
	Kind inventory.Kind
	List []string
}

// A ReleaseSpec is a kind of a tool whose spec installs a Helm release:
// releaseName (by default "<targetNamespace>-<name>", or the object's
// name) in targetNamespace (by default the object's).
type ReleaseSpec struct {
	Kind inventory.Kind
}

// appliedKinds are the listed objects an application is linked to: the
// ones whose failure makes it unhealthy.
var appliedKinds = map[inventory.Kind]bool{
	KindDeployment: true, KindStatefulSet: true, KindDaemonSet: true,
	KindCronJob: true, KindJob: true, "rollout": true,
	"application": true,
}

// applies reports a kind of tool object that is linked by Applies.
func applies(group string, kind inventory.Kind) bool {
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		for _, l := range tool.Managed {
			if l.Kind == kind {
				return true
			}
		}
		for _, r := range tool.Installs {
			if r.Kind == kind {
				return true
			}
		}
	}
	return false
}

// IsApplier reports a GitOps object that is linked to what it applied.
func IsApplier(id inventory.EntityID) bool {
	return applies(id.Group, id.Kind)
}

// appliedRelations adds the Applies relations of a tool's object.
func appliedRelations(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
	rel relations,
) {
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		for _, l := range tool.Managed {
			if l.Kind == kind {
				rel.add(inventory.Applies, listed(u, l.List)...)
			}
		}
		for _, r := range tool.Installs {
			if r.Kind == kind {
				rel.add(inventory.Applies, installed(u))
			}
		}
	}
}

// listed are the objects of appliedKinds in the status list, bounded
// by maxTargets.
func listed(
	u *unstructured.Unstructured, list []string,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, entry := range nestedList(
		u.Object, append([]string{"status"}, list...)) {
		m, ok := entry.(map[string]any)
		if !ok || !appliedKinds[KindFor(str(m, "kind"))] ||
			str(m, "name") == "" {
			continue
		}
		out = append(out, inventory.NewEntityID(GroupFor(str(m, "group")),
			KindFor(str(m, "kind")), str(m, "namespace"), str(m, "name")))
		if len(out) == maxTargets {
			break
		}
	}
	return out
}

// installed is the Helm release a ReleaseSpec object installs.
func installed(u *unstructured.Unstructured) inventory.EntityID {
	target := specString(u, []string{"targetNamespace"}, "")
	name := u.GetName()
	if target != "" {
		name = target + "-" + name
	} else {
		target = u.GetNamespace()
	}
	return HelmReleaseID(target,
		specString(u, []string{"releaseName"}, name))
}

// keepUsedRefs copies the reference fields of a Use and of a release
// spec into a status-only copy of u: a path such as spec.chart.spec
// is otherwise dropped with its parent.
func keepUsedRefs(u, out *unstructured.Unstructured) {
	gvk := u.GroupVersionKind()
	kind := KindFor(gvk.Kind)
	for _, tool := range Tools {
		if tool.Group != gvk.Group {
			continue
		}
		for _, use := range tool.Uses {
			if use.Kind != kind {
				continue
			}
			for _, path := range [][]string{
				use.Name, use.KindAt, use.NamespaceAt, use.GroupAt} {
				if len(path) > 0 {
					keepScalar(u, out, append([]string{"spec"}, path...))
				}
			}
		}
	}
}

// presentConditions are conditions that Argo CD writes without a
// status: that the Application has one says it holds.
// (argoproj/argo-cd pkg/apis/application/v1alpha1 ApplicationCondition)
var presentConditions = map[string]bool{
	"ComparisonError": true, "InvalidSpecError": true, "SyncError": true,
}

// withPresence reads an Application's error conditions as True.
func withPresence(
	group string, kind inventory.Kind, read []condition,
) []condition {
	if group != argoGroup || kind != "application" {
		return read
	}
	for i := range read {
		if presentConditions[read[i].Type] && read[i].Status == "" {
			read[i].Status = "True"
		}
	}
	return read
}
