package kube

import (
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Attribute names for storage entities.
const (
	AttrRequested   = "storage.requested"
	AttrCapacity    = "storage.capacity"
	AttrAccessModes = "access.modes"
	AttrProvisioner = "provisioner"
	// AttrBindingMode holds a StorageClass volumeBindingMode.
	AttrBindingMode = "binding.mode"
	// AttrDefaultClass is true, and set only then, on the StorageClass
	// the cluster uses for claims that name none (annotation
	// is-default-class "true").
	AttrDefaultClass = "class.default"
	// AttrClassUnset is true, and set only then, on a claim that sets no
	// storage class (neither spec.storageClassName nor the annotation).
	AttrClassUnset = "class.unset"
	// AttrHasSelector is true, and set only then, on a claim with a
	// spec.selector: it binds only to a volume whose labels match.
	AttrHasSelector = "claim.selector"
)

// PVCSchema describes PersistentVolumeClaims.
type PVCSchema struct{}

// Kind implements Schema.
func (PVCSchema) Kind() inventory.Kind { return KindPVC }

// RelationTypes implements Schema.
func (PVCSchema) RelationTypes() []inventory.RelationType {
	return []inventory.RelationType{inventory.References}
}

// Describe implements Schema.
func (PVCSchema) Describe(obj any) (Description, bool) {
	pvc, ok := obj.(*corev1.PersistentVolumeClaim)
	if !ok {
		return Description{}, false
	}
	attrs := map[string]inventory.Value{
		AttrPhase:    inventory.Text(string(pvc.Status.Phase)),
		AttrDeleting: inventory.Bool(pvc.DeletionTimestamp != nil),
		AttrAccessModes: inventory.Text(
			accessModes(pvc.Spec.AccessModes)),
	}
	setDeletion(attrs, pvc)
	if created := pvc.CreationTimestamp; !created.IsZero() {
		attrs[AttrCreated] = inventory.Time(created.Time)
	}
	setQuantity(attrs, AttrRequested,
		pvc.Spec.Resources.Requests.Storage())
	setQuantity(attrs, AttrCapacity, pvc.Status.Capacity.Storage())
	conditions := make([]condition, 0, len(pvc.Status.Conditions))
	for _, c := range pvc.Status.Conditions {
		conditions = append(conditions, condition{
			Type: string(c.Type), Status: string(c.Status),
			Reason: c.Reason, Message: c.Message,
			Since: c.LastTransitionTime.Time,
		})
	}
	setConditions(attrs, conditions)
	rel := relations{}
	rel.add(inventory.References,
		inventory.CoreID(KindPV, "", pvc.Spec.VolumeName))
	if name, named := claimClass(pvc); named {
		rel.add(inventory.References,
			inventory.CoreID(KindStorageClass, "", name))
	} else {
		attrs[AttrClassUnset] = inventory.Bool(true)
	}
	if snap := claimSnapshotSource(pvc); snap != "" {
		attrs[AttrRestoreSnapshot] = inventory.Text(snap)
	}
	if node := claimSelectedNode(pvc); node != "" {
		attrs[AttrSelectedNode] = inventory.Text(node)
	}
	if pvc.Spec.Selector != nil {
		attrs[AttrHasSelector] = inventory.Bool(true)
	}
	return Description{
		ID: objectID(KindPVC, pvc), UID: string(pvc.UID),
		Attributes: attrs, Relations: rel,
	}, true
}

// Diff implements Schema: resize requests.
func (PVCSchema) Diff(old, new any) []inventory.FieldChange {
	before, ok1 := old.(*corev1.PersistentVolumeClaim)
	after, ok2 := new.(*corev1.PersistentVolumeClaim)
	if !ok1 || !ok2 {
		return nil
	}
	b := quantityText(*before.Spec.Resources.Requests.Storage())
	a := quantityText(*after.Spec.Resources.Requests.Storage())
	if b == a {
		return nil
	}
	return []inventory.FieldChange{{
		Path: "spec.resources.requests.storage", Before: b, After: a,
	}}
}

// AttrNFSServer is the host an NFS volume is served from: the host
// only, never a path or a credential.
const AttrNFSServer = "nfs.server"

// PVSchema describes PersistentVolumes.
type PVSchema struct{}

// Kind implements Schema.
func (PVSchema) Kind() inventory.Kind { return KindPV }

// RelationTypes implements Schema.
func (PVSchema) RelationTypes() []inventory.RelationType {
	return []inventory.RelationType{inventory.References}
}

// Describe implements Schema.
func (PVSchema) Describe(obj any) (Description, bool) {
	pv, ok := obj.(*corev1.PersistentVolume)
	if !ok {
		return Description{}, false
	}
	attrs := map[string]inventory.Value{
		AttrPhase: inventory.Text(string(pv.Status.Phase)),
	}
	setDeletion(attrs, pv)
	if pv.Status.Reason != "" {
		attrs[AttrReason] = inventory.Text(pv.Status.Reason)
	}
	if pv.Status.Message != "" {
		attrs[AttrMessage] = inventory.Text(evidenceText(pv.Status.Message))
	}
	setQuantity(attrs, AttrCapacity, pv.Spec.Capacity.Storage())
	if nfs := pv.Spec.NFS; nfs != nil && nfs.Server != "" {
		attrs[AttrNFSServer] = inventory.Text(nfs.Server)
	}
	if terms := pvNodeTerms(pv); terms != "" {
		attrs[AttrNodeTerms] = inventory.Text(terms)
	}
	rel := relations{}
	rel.add(inventory.References, inventory.CoreID(
		KindStorageClass, "", pv.Spec.StorageClassName))
	return Description{
		ID: objectID(KindPV, pv), UID: string(pv.UID),
		Attributes: attrs, Relations: rel,
	}, true
}

// Diff implements Schema.
func (PVSchema) Diff(_, _ any) []inventory.FieldChange { return nil }

// StorageClassSchema describes StorageClasses.
type StorageClassSchema struct{}

// Kind implements Schema.
func (StorageClassSchema) Kind() inventory.Kind { return KindStorageClass }

// RelationTypes implements Schema.
func (StorageClassSchema) RelationTypes() []inventory.RelationType {
	return nil
}

// Describe implements Schema.
func (StorageClassSchema) Describe(obj any) (Description, bool) {
	sc, ok := obj.(*storagev1.StorageClass)
	if !ok {
		return Description{}, false
	}
	attrs := map[string]inventory.Value{
		AttrProvisioner: inventory.Text(sc.Provisioner),
		AttrBindingMode: inventory.Text(bindingMode(sc)),
	}
	if defaultClass(sc) {
		attrs[AttrDefaultClass] = inventory.Bool(true)
	}
	if terms := classNodeTerms(sc); terms != "" {
		attrs[AttrNodeTerms] = inventory.Text(terms)
	}
	return Description{
		ID: objectID(KindStorageClass, sc), UID: string(sc.UID),
		Attributes: attrs,
	}, true
}

// Diff implements Schema.
func (StorageClassSchema) Diff(old, new any) []inventory.FieldChange {
	return storageClassChanges(old, new)
}

// NamespaceSchema describes Namespaces.
type NamespaceSchema struct{}

// Kind implements Schema.
func (NamespaceSchema) Kind() inventory.Kind { return KindNamespace }

// RelationTypes implements Schema.
func (NamespaceSchema) RelationTypes() []inventory.RelationType {
	return nil
}

// Describe implements Schema.
func (NamespaceSchema) Describe(obj any) (Description, bool) {
	ns, ok := obj.(*corev1.Namespace)
	if !ok {
		return Description{}, false
	}
	attrs := map[string]inventory.Value{
		AttrPhase:       inventory.Text(string(ns.Status.Phase)),
		AttrPodSecurity: inventory.Text(podSecurityLabels(ns)),
		AttrLabels:      inventory.Text(labelText(ns.Labels)),
		AttrPodSecurityInvalid: inventory.Text(
			podSecurityIncident(ns.Labels)),
	}
	conditions := make([]condition, 0, len(ns.Status.Conditions))
	for _, c := range ns.Status.Conditions {
		conditions = append(conditions, condition{
			Type: string(c.Type), Status: string(c.Status),
			Reason: c.Reason, Message: c.Message,
			Since: c.LastTransitionTime.Time,
		})
	}
	setConditions(attrs, conditions)
	setDeletion(attrs, ns)
	setNamespaceFinalizers(attrs, ns)
	if !ns.CreationTimestamp.IsZero() {
		// Its bootstrap objects follow it (BootstrapPending).
		attrs[AttrCreated] = inventory.Time(ns.CreationTimestamp.Time)
	}
	return Description{
		ID: objectID(KindNamespace, ns), UID: string(ns.UID),
		Attributes: attrs,
	}, true
}

// Diff implements Schema.
func (NamespaceSchema) Diff(old, new any) []inventory.FieldChange {
	return namespaceChanges(old, new)
}

func accessModes(modes []corev1.PersistentVolumeAccessMode) string {
	out := ""
	for i, mode := range modes {
		if i > 0 {
			out += ","
		}
		out += string(mode)
	}
	return out
}

// bindingMode returns the class's volumeBindingMode; Kubernetes treats an
// unset mode as Immediate.
func bindingMode(sc *storagev1.StorageClass) string {
	if sc.VolumeBindingMode == nil {
		return string(storagev1.VolumeBindingImmediate)
	}
	return string(*sc.VolumeBindingMode)
}
