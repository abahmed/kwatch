package kube

import (
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

// VolumeHolder is what still holds a volume a pod waits for: another
// pod that mounts the same claim from another node, or, when no such
// pod is left, only the node the volume is still attached to.
type VolumeHolder struct {
	// Pod is the pod using the volume; zero for a bare attachment.
	Pod inventory.EntityID
	// Node is the node the volume is attached to.
	Node inventory.EntityID
	// Terminating is a Pod that has been asked to stop.
	Terminating bool
}

// VolumeHolders lists what holds, on a node other than its own, the
// volume a pod's multi-attach error names: only the claim bound to it
// counts, and only one a single node may attach. Pods that share a
// ReadWriteMany or ReadOnlyMany claim hold nothing. Pods that mount the
// claim come first, sorted; only when there are none do the
// VolumeAttachments of its volume name nodes. A volume that names none
// of the pod's claims counts every one a single node may attach. When
// no claim leads to a holder, the attachments of the volume the error
// names, read from the volume itself, name the node.
func VolumeHolders(
	model inventory.Reader, pod inventory.EntityID, volume string,
) []VolumeHolder {
	own := model.Related(pod, inventory.RunsOn, inventory.Outgoing)
	claims := heldClaims(model, pod, volume)
	if holders := holdingPods(model, pod, claims, own); len(holders) > 0 {
		return holders
	}
	if holders := holdingNodes(model, claims, own); len(holders) > 0 {
		return holders
	}
	return namedVolumeNodes(model, volume, own)
}

// namedVolumeNodes are the nodes, other than own, that the attachments
// of the PersistentVolume named volume name. The error names the volume
// whether or not its claim can be read.
func namedVolumeNodes(
	model inventory.Reader, volume string, own []inventory.EntityID,
) []VolumeHolder {
	if volume == "" {
		return nil
	}
	var out []VolumeHolder
	pv := inventory.CoreID(KindPV, "", volume)
	for _, node := range attachedNodes(model, pv) {
		if !sharesNode([]inventory.EntityID{node}, own) {
			out = append(out, VolumeHolder{Node: node})
		}
	}
	return out
}

// heldClaims are the claims pod mounts whose volume one node at a time
// may attach: only the one bound to volume, or named so, when there is
// one; all of them when volume names none of the pod's claims. A claim
// the model does not hold, as when kwatch may not list claims, may be
// one that many nodes share: it counts only when the error names it.
func heldClaims(
	model inventory.Reader, pod inventory.EntityID, volume string,
) []inventory.EntityID {
	var single, named []inventory.EntityID
	for _, claim := range model.Related(
		pod, inventory.Mounts, inventory.Outgoing,
	) {
		if sharedAccess(model, claim) {
			continue
		}
		if model.Exists(claim) {
			single = append(single, claim)
		}
		if volume != "" && (claim.Name == volume ||
			boundTo(model, claim, volume)) {
			named = append(named, claim)
		}
	}
	if len(named) > 0 {
		return named
	}
	return single
}

// sharedAccess reports a claim that many nodes may attach at once.
func sharedAccess(model inventory.Reader, claim inventory.EntityID) bool {
	modes, ok := model.Attribute(claim, AttrAccessModes)
	if !ok {
		return false
	}
	for _, mode := range strings.Split(modes.Value.AsText(), ",") {
		if mode == string(corev1.ReadWriteMany) ||
			mode == string(corev1.ReadOnlyMany) {
			return true
		}
	}
	return false
}

// boundTo reports a claim bound to the volume named volume.
func boundTo(
	model inventory.Reader, claim inventory.EntityID, volume string,
) bool {
	for _, id := range model.Related(
		claim, inventory.References, inventory.Outgoing,
	) {
		if id.Kind == KindPV && id.Name == volume {
			return true
		}
	}
	return false
}

func holdingPods(
	model inventory.Reader, pod inventory.EntityID,
	claims, own []inventory.EntityID,
) []VolumeHolder {
	var out []VolumeHolder
	for _, claim := range claims {
		for _, other := range model.Related(
			claim, inventory.Mounts, inventory.Incoming,
		) {
			if other == pod {
				continue
			}
			if holder, ok := holderOf(model, other, own); ok {
				out = append(out, holder)
			}
		}
	}
	return out
}

// holderOf is pod as a holder of the volume, when it runs on a node
// other than own and is in a state that holds a volume.
func holderOf(
	model inventory.Reader, pod inventory.EntityID, own []inventory.EntityID,
) (VolumeHolder, bool) {
	nodes := model.Related(pod, inventory.RunsOn, inventory.Outgoing)
	if len(nodes) == 0 || sharesNode(nodes, own) {
		return VolumeHolder{}, false
	}
	holder := VolumeHolder{Pod: pod, Node: nodes[0]}
	if e, ok := model.Entity(pod); ok {
		if !mountsVolume(e) {
			return VolumeHolder{}, false
		}
		if deleting, ok := e.Attribute(AttrDeleting); ok {
			holder.Terminating, _ = deleting.Value.AsBool()
		}
	}
	return holder, true
}

// mountsVolume reports a pod that can hold a volume: one that has
// finished (Succeeded, Failed) has let go of it, and one still Pending
// is itself waiting for the volume. A pod with no known phase counts.
func mountsVolume(pod inventory.Entity) bool {
	if phase, ok := pod.Attribute(AttrPhase); ok {
		switch phase.Value.AsText() {
		case "Succeeded", "Failed", "Pending":
			return false
		}
	}
	return true
}

func holdingNodes(
	model inventory.Reader, claims, own []inventory.EntityID,
) []VolumeHolder {
	var out []VolumeHolder
	for _, claim := range claims {
		for _, volume := range model.Related(
			claim, inventory.References, inventory.Outgoing,
		) {
			for _, node := range attachedNodes(model, volume) {
				if !sharesNode([]inventory.EntityID{node}, own) {
					out = append(out, VolumeHolder{Node: node})
				}
			}
		}
	}
	return out
}

// attachedNodes are the nodes the VolumeAttachments of volume name.
func attachedNodes(
	model inventory.Reader, volume inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, attach := range model.Related(
		volume, inventory.References, inventory.Incoming,
	) {
		if attach.Kind == KindVolumeAttachment {
			out = append(out, model.Related(attach, inventory.RunsOn,
				inventory.Outgoing)...)
		}
	}
	return out
}

func sharesNode(a, b []inventory.EntityID) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}
