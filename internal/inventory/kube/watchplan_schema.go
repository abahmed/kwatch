package kube

import (
	"strconv"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// genericSchema adds the generic attributes (generic_attributes.go) to
// every description of the schema it wraps. Values the wrapped schema
// set are kept.
type genericSchema struct {
	Schema
	mode WatchMode
}

// withGenericAttributes wraps s so its entities carry the generic
// attributes and the watch mode.
func withGenericAttributes(s Schema, mode WatchMode) Schema {
	return genericSchema{Schema: s, mode: mode}
}

// Describe implements Schema.
func (s genericSchema) Describe(obj any) (Description, bool) {
	desc, ok := s.Schema.Describe(obj)
	if !ok {
		return desc, false
	}
	if desc.Attributes == nil {
		desc.Attributes = make(map[string]inventory.Value)
	}
	attrs := desc.Attributes
	if accessor, err := meta.Accessor(obj); err == nil {
		setMetadataAttributes(attrs, accessor)
	}
	if u, ok := obj.(*unstructured.Unstructured); ok {
		setStatusAttributes(attrs, u)
	}
	attrs[AttrWatchMode] = inventory.Text(string(s.mode))
	return desc, true
}

// setMetadataAttributes sets generation, deletion and finalizers.
func setMetadataAttributes(
	attrs map[string]inventory.Value, obj metav1.Object,
) {
	setDefault(attrs, AttrGeneration,
		inventory.Number(float64(obj.GetGeneration())))
	deleting := obj.GetDeletionTimestamp()
	setDefault(attrs, AttrDeleting, inventory.Bool(deleting != nil))
	if deleting != nil {
		setDefault(attrs, AttrDeletingSince, inventory.Time(deleting.Time))
	}
	if finalizers := obj.GetFinalizers(); len(finalizers) > 0 {
		setDefault(attrs, AttrFinalizers,
			inventory.Text(evidenceText(strings.Join(finalizers, ","))))
	}
}

// setStatusAttributes sets the phase and observed generation a status
// cache carries.
func setStatusAttributes(
	attrs map[string]inventory.Value, u *unstructured.Unstructured,
) {
	if phase, ok, _ := unstructured.NestedString(
		u.Object, "status", "phase"); ok && phase != "" {
		setDefault(attrs, AttrPhase, inventory.Text(evidenceText(phase)))
	}
	if observed, ok, _ := unstructured.NestedInt64(
		u.Object, "status", "observedGeneration"); ok {
		setDefault(attrs, AttrObservedGen, inventory.Number(float64(observed)))
	}
	if finished, ok := finishedAt(u); ok {
		setDefault(attrs, AttrFinished, inventory.Time(finished))
	}
	setRunMessage(attrs, u)
}

// setRunMessage keeps the message a run-like object states with its
// phase (an Argo Workflow's status.message, "child 'x' failed"): it is
// why the run ended in Error or Failed. Only an object whose phase is
// a failure carries it, so a progress note never reads as a failure.
func setRunMessage(
	attrs map[string]inventory.Value, u *unstructured.Unstructured,
) {
	phase, _, _ := unstructured.NestedString(u.Object, "status", "phase")
	if !runFailedPhases[phase] {
		return
	}
	if message, ok, _ := unstructured.NestedString(
		u.Object, "status", "message"); ok && message != "" {
		setDefault(attrs, AttrMessage, inventory.Text(evidenceText(message)))
	}
}

// runFailedPhases are the phases in which a run-like object failed.
var runFailedPhases = map[string]bool{
	"Failed": true, "Error": true,
}

// runFinishFields are where run-like custom kinds record that a run
// ended: Argo Workflows write finishedAt, Tekton runs and other
// Job-style kinds completionTime, Velero backups completionTimestamp,
// Spark applications terminationTime, and other runs endTime.
var runFinishFields = []string{
	"finishedAt", "completionTime", "completionTimestamp",
	"terminationTime", "endTime"}

// finishedAt is when a run-like object's run ended. An object without
// such a field is long-lived: a failed phase on it is a live failure.
func finishedAt(u *unstructured.Unstructured) (time.Time, bool) {
	for _, field := range runFinishFields {
		raw, ok, _ := unstructured.NestedString(u.Object, "status", field)
		if !ok || raw == "" {
			continue
		}
		if at, err := time.Parse(time.RFC3339, raw); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}

func setDefault(
	attrs map[string]inventory.Value, key string, value inventory.Value,
) {
	if _, ok := attrs[key]; !ok {
		attrs[key] = value
	}
}

// MetadataSchema describes metadata-only objects of one kind: identity,
// owners, generation, deletion and finalizers. Metadata informers do not
// report an object's kind, so the schema is bound to one.
type MetadataSchema struct {
	group string
	kind  inventory.Kind
	// spelling is the Kubernetes Kind as the API writes it.
	spelling string
}

// NewMetadataSchema builds a schema for one Kubernetes Kind of one API
// group ("" for the core group).
func NewMetadataSchema(apiGroup, kubernetesKind string) MetadataSchema {
	return MetadataSchema{
		group: GroupFor(apiGroup), kind: KindFor(kubernetesKind),
		spelling: kubernetesKind,
	}
}

// Kind implements Schema.
func (s MetadataSchema) Kind() inventory.Kind { return s.kind }

// RelationTypes implements Schema.
func (MetadataSchema) RelationTypes() []inventory.RelationType {
	return []inventory.RelationType{inventory.OwnedBy}
}

// Describe implements Schema.
func (s MetadataSchema) Describe(obj any) (Description, bool) {
	m, ok := obj.(*metav1.PartialObjectMetadata)
	if !ok {
		return Description{}, false
	}
	rel := relations{}
	rel.add(inventory.OwnedBy, ownerIDs(m)...)
	return Description{
		ID: inventory.NewEntityID(
			s.group, s.kind, m.GetNamespace(), m.GetName()),
		UID:        string(m.GetUID()),
		Attributes: KindNameAttributes(s.spelling),
		Relations:  rel,
	}, true
}

// Diff implements Schema: a generation increase is a spec change.
func (MetadataSchema) Diff(old, new any) []inventory.FieldChange {
	before, ok1 := old.(*metav1.PartialObjectMetadata)
	after, ok2 := new.(*metav1.PartialObjectMetadata)
	if !ok1 || !ok2 || after.Generation == 0 ||
		before.Generation == after.Generation {
		return nil
	}
	return []inventory.FieldChange{{
		Path:   "spec",
		Before: "generation " + strconv.FormatInt(before.Generation, 10),
		After:  "generation " + strconv.FormatInt(after.Generation, 10),
	}}
}
