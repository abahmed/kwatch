package scenarios

import (
	"encoding/json"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
)

// The API server dates every write in the managed fields, and kwatch's
// informers keep that date on the objects of a few kinds as an
// annotation (package kube, stampEdited). The simulated cluster does the
// same for a write a scenario makes, so a replay that starts late or
// lists again finds what a real cluster would still say about it.

// editDateAnnotation is where the informer transform leaves the date.
const editDateAnnotation = "kwatch.abahmed.dev/data-edited"

// datedFields are the fields of obj whose last write is dated, or nil.
func datedFields(obj runtime.Object) []string {
	switch o := obj.(type) {
	case *corev1.Secret, *corev1.ConfigMap:
		return []string{"data", "stringData", "binaryData"}
	case *networkingv1.NetworkPolicy, *corev1.Service,
		*corev1.ResourceQuota:
		return []string{"spec"}
	case *unstructured.Unstructured:
		if o.GroupVersionKind().Group == "rbac.authorization.k8s.io" {
			return []string{"rules", "roleRef", "subjects"}
		}
	}
	return nil
}

// dated is obj with the date of the last write of its dated fields: now
// when they differ from old, else the date old has. An object that is
// not dated is returned as it is.
func (c *cluster) dated(old, obj runtime.Object) runtime.Object {
	fields := datedFields(obj)
	if fields == nil {
		return obj
	}
	before, err1 := meta.Accessor(old)
	after, err2 := meta.Accessor(obj.DeepCopyObject())
	if err1 != nil || err2 != nil {
		return obj
	}
	date := before.GetAnnotations()[editDateAnnotation]
	if fieldText(old, fields) != fieldText(obj, fields) {
		date = c.now.UTC().Format(time.RFC3339)
	}
	if date == "" {
		return obj
	}
	annotations := map[string]string{editDateAnnotation: date}
	for key, value := range after.GetAnnotations() {
		if key != editDateAnnotation {
			annotations[key] = value
		}
	}
	after.SetAnnotations(annotations)
	return after.(runtime.Object)
}

// namespaceAge is how long a namespace has been there when a scenario
// adds a rule to it.
const namespaceAge = 30 * 24 * time.Hour

// born is a new object that restricts others, with the creation time an
// API server gives it, in a namespace that was there before it. Any
// other object is returned as it is.
func (c *cluster) born(obj runtime.Object) runtime.Object {
	switch obj.(type) {
	case *networkingv1.NetworkPolicy, *corev1.ResourceQuota,
		*corev1.Service:
	default:
		return obj
	}
	created, err := meta.Accessor(obj.DeepCopyObject())
	if err != nil {
		return obj
	}
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Name:              created.GetNamespace(),
		UID:               types.UID("ns-" + created.GetNamespace()),
		CreationTimestamp: metav1.NewTime(c.start.Add(-namespaceAge))}}
	if _, known := c.objects[objectKey(namespace)]; !known {
		c.list(namespace)
	}
	created.SetCreationTimestamp(metav1.NewTime(c.now))
	return created.(runtime.Object)
}

// fieldText is the JSON of the named top-level fields of obj.
func fieldText(obj runtime.Object, fields []string) string {
	raw, err := json.Marshal(obj)
	if err != nil {
		return ""
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return ""
	}
	text := ""
	for _, field := range fields {
		text += field + "=" + string(top[field]) + ";"
	}
	return text
}
