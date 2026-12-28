package kube

import (
	"encoding/json"
	"time"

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

// annotationDataEdited carries the edit time from the informer
// transform, which still sees the field sets of the managed fields, to
// the schemas, which no longer do. It only ever exists in kwatch's
// cache: the transform always replaces whatever the cluster object held
// under this key.
const annotationDataEdited = "kwatch.abahmed.dev/data-edited"

// createSlack is how long after its creation a write still counts as
// the one that created the object: the two times are stamped apart.
const createSlack = 2 * time.Second

// stampEdited records, on an object of a dated kind (editRules), when
// what kwatch reads of it was last written. It runs in the informer
// transform before the field sets of the managed fields are dropped. Only
// the time is kept: no value, key name or manager leaves the managed
// fields.
func stampEdited(obj metav1.Object, fields []string) {
	annotations := obj.GetAnnotations()
	_, spoofed := annotations[annotationDataEdited]
	edited := editedFromFields(obj, fields)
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

// editTimeOf is when the fields of obj were last written: from the
// field sets when they are still there, else from the transform's stamp.
// It is the zero time when unknown.
func editTimeOf(obj metav1.Object, fields []string) time.Time {
	if edited := editedFromFields(obj, fields); !edited.IsZero() {
		return edited
	}
	raw := obj.GetAnnotations()[annotationDataEdited]
	if edited, err := time.Parse(time.RFC3339, raw); err == nil {
		return edited
	}
	return time.Time{}
}

// editedFromFields is the latest time of a write that owns one of fields,
// or zero. The write that created the object is not an edit: a time
// within createSlack of the creation time is dropped.
func editedFromFields(obj metav1.Object, fields []string) time.Time {
	var latest time.Time
	for _, entry := range obj.GetManagedFields() {
		if entry.Time == nil || !writesOne(entry, fields) {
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

// writesOne reports whether a managed-fields entry is an update or
// apply of the object itself whose field set owns one of fields.
func writesOne(entry metav1.ManagedFieldsEntry, fields []string) bool {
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
	if json.Unmarshal(entry.FieldsV1.GetRawBytes(), &top) != nil {
		return false
	}
	for _, field := range fields {
		if _, ok := top[field]; ok {
			return true
		}
	}
	return false
}

// setDataEdited sets AttrDataEdited when the edit time is known.
func setDataEdited(
	attrs map[string]inventory.Value, obj metav1.Object,
) {
	if edited := editTimeOf(obj, dataFields); !edited.IsZero() {
		attrs[AttrDataEdited] = inventory.Time(edited)
	}
}
