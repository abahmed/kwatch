package kube

import (
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var editedAt = time.Date(2026, 9, 29, 10, 10, 0, 0, time.UTC)

func dataWrite(op metav1.ManagedFieldsOperationType, raw string,
	at time.Time) metav1.ManagedFieldsEntry {
	t := metav1.NewTime(at)
	return metav1.ManagedFieldsEntry{
		Manager: "bob", Operation: op, Time: &t,
		FieldsType: "FieldsV1", FieldsV1: &metav1.FieldsV1{Raw: []byte(raw)},
	}
}

func secretWith(entries ...metav1.ManagedFieldsEntry) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "s", Namespace: "ns", ManagedFields: entries,
		CreationTimestamp: metav1.NewTime(editedAt.Add(-time.Hour)),
	}, Data: map[string][]byte{"k": []byte("v")}}
}

func TestDataEditedIsTheLatestWriteOfValues(t *testing.T) {
	older := dataWrite(metav1.ManagedFieldsOperationApply,
		`{"f:data":{"f:k":{}}}`, editedAt.Add(-time.Minute))
	newer := dataWrite(metav1.ManagedFieldsOperationUpdate,
		`{"f:binaryData":{}}`, editedAt)
	label := dataWrite(metav1.ManagedFieldsOperationUpdate,
		`{"f:metadata":{"f:labels":{"f:data":{}}}}`,
		editedAt.Add(time.Hour))
	got := editTimeOf(secretWith(older, newer, label), dataFields)
	if !got.Equal(editedAt) {
		t.Errorf("edited = %v, want %v (labels are not values)", got,
			editedAt)
	}
}

func TestDataEditedIgnoresCreationAndSubresources(t *testing.T) {
	s := secretWith(dataWrite(metav1.ManagedFieldsOperationUpdate,
		`{"f:data":{}}`, editedAt.Add(-time.Hour+time.Second)))
	if got := editTimeOf(s, dataFields); !got.IsZero() {
		t.Errorf("creation write dated as an edit: %v", got)
	}
	sub := dataWrite(metav1.ManagedFieldsOperationUpdate,
		`{"f:data":{}}`, editedAt)
	sub.Subresource = "status"
	if got := editTimeOf(secretWith(sub), dataFields); !got.IsZero() {
		t.Errorf("subresource write dated as an edit: %v", got)
	}
}

func TestTransformKeepsOnlyTheEditTime(t *testing.T) {
	s := secretWith(dataWrite(metav1.ManagedFieldsOperationUpdate,
		`{"f:data":{"f:k":{}}}`, editedAt))
	s.Annotations = map[string]string{
		annotationDataEdited: "2001-01-01T00:00:00Z"}
	out, err := trimTransform(NewDigester([]byte("k")))(s)
	if err != nil {
		t.Fatal(err)
	}
	got := out.(*corev1.Secret)
	for _, e := range got.ManagedFields {
		if e.FieldsV1 != nil {
			t.Fatal("field sets kept in the cache")
		}
	}
	if edited := editTimeOf(got, dataFields); !edited.Equal(editedAt) {
		t.Errorf("edited after trim = %v, want %v (spoof replaced)",
			edited, editedAt)
	}
	desc, _ := SecretSchema{}.Describe(got)
	if v := desc.Attributes[AttrDataEdited]; !v.AsTime().Equal(editedAt) {
		t.Errorf("attribute = %v", v)
	}
}

func TestNoEditTimeWithoutManagedFields(t *testing.T) {
	desc, _ := SecretSchema{}.Describe(secretWith())
	if _, ok := desc.Attributes[AttrDataEdited]; ok {
		t.Error("an unknown edit time was invented")
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{
		Name: "c", ManagedFields: []metav1.ManagedFieldsEntry{dataWrite(
			metav1.ManagedFieldsOperationUpdate, `{"f:data":{}}`,
			editedAt)}}}
	d, _ := ConfigMapSchema{}.Describe(cm)
	if v := d.Attributes[AttrDataEdited]; !v.AsTime().Equal(editedAt) {
		t.Errorf("configmap attribute = %v", v)
	}
}
