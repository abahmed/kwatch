package kube

import (
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrSpecEdited is AttrDataEdited for the objects that rule how others
// run: when the spec of a NetworkPolicy, Service or ResourceQuota, or
// the rules or subjects of an RBAC object, were last written.
const AttrSpecEdited = "spec.edited"

// Managed-fields keys of what kwatch reads of a dated object.
var (
	dataFields = []string{"f:data", "f:stringData", "f:binaryData"}
	specFields = []string{"f:spec"}
	rbacFields = []string{"f:rules", "f:roleRef", "f:subjects"}
)

// editedFields are the fields whose last write is dated on obj, or nil
// for a kind that is not dated. To date another kind, add it here and to
// the recovery of missed changes (pipeline, missedKinds). Kinds that
// controllers write all the time (pods, nodes, leases, webhooks whose
// certificate is injected) are left out: the time says nothing there,
// and reading the field sets of every pod update is not free.
func editedFields(obj any) []string {
	switch o := obj.(type) {
	case *corev1.Secret, *corev1.ConfigMap:
		return dataFields
	case *networkingv1.NetworkPolicy, *corev1.Service,
		*corev1.ResourceQuota:
		return specFields
	case *unstructured.Unstructured:
		if o.GroupVersionKind().Group == "rbac.authorization.k8s.io" {
			return rbacFields
		}
	}
	return nil
}

// setObjectTimes adds when a dated object other than a Secret or
// ConfigMap was created and last edited.
func setObjectTimes(
	attrs map[string]inventory.Value, obj any, meta metav1.Object,
) {
	fields := editedFields(obj)
	if fields == nil || &fields[0] == &dataFields[0] {
		return
	}
	if edited := editTimeOf(meta, fields); !edited.IsZero() {
		attrs[AttrSpecEdited] = inventory.Time(edited)
	}
	if created := meta.GetCreationTimestamp(); !created.IsZero() {
		attrs[AttrCreated] = inventory.Time(created.Time)
	}
}
