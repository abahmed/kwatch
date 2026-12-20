package kube

import (
	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A CSIReference says that a CSI driver's volumes name an object of the
// tool, in the namespace of the pod, by a volume attribute: the pod uses
// that object, and a mount that fails for want of it is explained by it.
type CSIReference struct {
	// Driver is the CSI driver's name, as a pod volume spells it.
	Driver string
	// Attribute is the key of the volume attribute that holds the name.
	Attribute string
	// Kind is the kind of the object, in the tool's API group.
	Kind inventory.Kind
}

// secretsStore is the Secrets Store CSI driver. It mounts the secrets a
// SecretProviderClass names into the pod; the class has no status of its
// own, so only its existence is evidence (the driver's own error, in the
// pod's FailedMount event, says what else went wrong).
var secretsStore = Tool{
	Name: "Secrets Store CSI driver", Group: "secrets-store.csi.x-k8s.io",
	CSIRefs: []CSIReference{{Driver: "secrets-store.csi.k8s.io",
		Attribute: "secretProviderClass", Kind: "secretproviderclass"}},
}

// csiReferences are the objects the CSI volumes of a pod name.
func csiReferences(pod *corev1.Pod) []inventory.EntityID {
	var out []inventory.EntityID
	for _, volume := range pod.Spec.Volumes {
		csi := volume.CSI
		if csi == nil {
			continue
		}
		for _, tool := range Tools {
			for _, ref := range tool.CSIRefs {
				name := csi.VolumeAttributes[ref.Attribute]
				if ref.Driver == csi.Driver && name != "" {
					out = append(out, inventory.NewEntityID(
						GroupFor(tool.Group), ref.Kind, pod.Namespace,
						name))
				}
			}
		}
	}
	return out
}
