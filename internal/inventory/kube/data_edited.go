package kube

import (
	"encoding/json"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrDataEdited is when a Secret's or ConfigMap's values were last
// written, from the field managers' own record (managedFields). It is
// absent for an object never written after its creation, and when the
// managed fields are not retained: the time is then unknown, never
// guessed. It lets kwatch date an edit made before it started, which no
// informer event tells.
const AttrDataEdited = "data.edited"

// annotationDataEdited carries AttrDataEdited from the informer
// transform, which still sees the field sets of the managed fields, to
// the schemas, which no longer do. It only ever exists in kwatch's
// cache: the transform always replaces whatever the cluster object held
// under this key.
const annotationDataEdited = "kwatch.abahmed.dev/data-edited"

// createSlack is how long after its creation a write still counts as
// the one that created the object: the two times are stamped apart.
const createSlack = 2 * time.Second

// dataFields are the managed-fields keys of an object's values.
var dataFields = []string{"f:data", "f:stringData", "f:binaryData"}

// stampDataEdited records, on a Secret or ConfigMap, when its values
// were last written. It runs in the informer transform before the field
// sets of the managed fields are dropped. Only the time is kept: no
// value, key name or manager leaves the managed fields.
func stampDataEdited(obj metav1.Object) {
	annotations := obj.GetAnnotations()
	_, spoofed := annotations[annotationDataEdited]
	edited := dataEditedFromFields(obj)
	if !spoofed && edited.IsZero() {
		return
	}
	kept := make(map[string]string, len(annotations)+1)
	for key, value := range annotations {
		if key != annotationDataEdited {
			kept[key] = value
		}
	}
	if !edited.IsZero() {
		kept[annotationDataEdited] = edited.UTC().Format(time.RFC3339)
	}
	obj.SetAnnotations(kept)
}

// dataEditedAt is when the values of obj were last written: from the
// field sets when they are still there, else from the transform's stamp.
// It is the zero time when unknown.
func dataEditedAt(obj metav1.Object) time.Time {
	if edited := dataEditedFromFields(obj); !edited.IsZero() {
		return edited
	}
	raw := obj.GetAnnotations()[annotationDataEdited]
	if edited, err := time.Parse(time.RFC3339, raw); err == nil {
		return edited
	}
	return time.Time{}
}

// dataEditedFromFields is the latest time of a write that owns values,
// or zero. The write that created the object is not an edit: a time
// within createSlack of the creation time is dropped.
func dataEditedFromFields(obj metav1.Object) time.Time {
	var latest time.Time
	for _, entry := range obj.GetManagedFields() {
		if entry.Time == nil || !writesData(entry) {
			continue
		}
		if entry.Time.Time.After(latest) {
			latest = entry.Time.Time
		}
	}
	created := obj.GetCreationTimestamp().Time
	if !latest.After(created.Add(createSlack)) {
		return time.Time{}
	}
	return latest
}

// writesData reports whether a managed-fields entry is an update or
// apply of the object itself whose field set owns values.
func writesData(entry metav1.ManagedFieldsEntry) bool {
	switch entry.Operation {
	case metav1.ManagedFieldsOperationUpdate,
		metav1.ManagedFieldsOperationApply:
	default:
		return false
	}
	if entry.Subresource != "" || entry.FieldsV1 == nil {
		return false
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(entry.FieldsV1.Raw, &top) != nil {
		return false
	}
	for _, field := range dataFields {
		if _, ok := top[field]; ok {
			return true
		}
	}
	return false
}

// holdsValues reports whether obj is a kind whose values are digested.
func holdsValues(obj any) bool {
	switch obj.(type) {
	case *corev1.Secret, *corev1.ConfigMap:
		return true
	}
	return false
}

// setDataEdited sets AttrDataEdited when the edit time is known.
func setDataEdited(
	attrs map[string]inventory.Value, obj metav1.Object,
) {
	if edited := dataEditedAt(obj); !edited.IsZero() {
		attrs[AttrDataEdited] = inventory.Time(edited)
	}
}
