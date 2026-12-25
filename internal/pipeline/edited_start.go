package pipeline

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// EditedBeforeStartActor attributes an edit kwatch learned of from the
// object itself: the time is the field managers' own, the writer is not
// kept.
const EditedBeforeStartActor = "unknown (edited before kwatch started)"

// editedValues dates the last write of a Secret or ConfigMap that was
// written after the pods that read it started, when kwatch holds no
// change for that write. A kwatch that started late never saw the edit
// as an event, so without this the rollout that followed would be blamed
// instead of the edit. The write time comes from the object
// (kube.AttrDataEdited); an object without one and one a release
// followed (see readersLivedThrough) is left alone: no change is
// invented for an edit the readers did not live through.
func editedValues(m missed, id inventory.EntityID) (inventory.Change, bool) {
	edited, ok := m.unseen(id, kube.AttrDataEdited)
	if !ok || !readersLivedThrough(m.model, id, edited) {
		return inventory.Change{}, false
	}
	change := inventory.Change{At: edited, Fields: []inventory.FieldChange{
		{Path: "data", After: inventory.HiddenValue}}}
	if digest, ok := m.model.Attribute(id, kube.AttrDataDigest); ok {
		change.Revision = digest.Value.AsText()
	}
	return change, true
}

// readersLivedThrough reports whether a pod that reads id, or its
// release, is older than at, and every newer one runs the same as an
// older: the old pods hold the values from before the write, or read
// the new ones when a container of theirs started again; the newer
// pods, of a scale-up or a plain restart, read the new values too. A
// newer pod that runs something else means a release since the edit,
// which is as likely the cause: the edit is told only when that release
// is read back too (rolledOut), so both stand to be weighed.
func readersLivedThrough(
	model inventory.Reader, id inventory.EntityID, at time.Time,
) bool {
	older := map[inventory.EntityID]bool{}
	var newer []inventory.EntityID
	for _, reader := range model.Related(
		id, inventory.References, inventory.Incoming) {
		if reader.Kind != kube.KindPod {
			continue
		}
		started := podStart(model, reader)
		switch {
		case started.IsZero():
		case started.Before(at), releaseBefore(model, reader, at):
			for _, owner := range owners(model, reader) {
				older[owner] = true
			}
		default:
			newer = append(newer, reader)
		}
	}
	released := false
	for _, pod := range newer {
		if ofReadRelease(model, pod, at) {
			released = true
		} else if !ownedByAny(model, owners(model, pod), older) {
			return false
		}
	}
	return released || len(older) > 0
}

// releaseBefore reports a pod of a ReplicaSet made before at: the pod was
// only replaced since (a restart, an eviction), no release did it.
func releaseBefore(
	model inventory.Reader, pod inventory.EntityID, at time.Time,
) bool {
	for _, owner := range owners(model, pod) {
		created, ok := model.Attribute(owner, kube.AttrCreated)
		if ok && owner.Kind == kube.KindReplicaSet &&
			!created.Value.AsTime().IsZero() &&
			created.Value.AsTime().Before(at) {
			return true
		}
	}
	return false
}

// ofReadRelease reports a pod of its workload's newest release when the
// records tell that release from the one before, which was made before
// at.
func ofReadRelease(
	model inventory.Reader, pod inventory.EntityID, at time.Time,
) bool {
	for _, set := range owners(model, pod) {
		for _, workload := range owners(model, set) {
			newest, previous, _ := twoNewest(model, workload)
			made, ok := model.Attribute(previous, kube.AttrCreated)
			if ok && newest == set && made.Value.AsTime().Before(at) {
				return true
			}
		}
	}
	return false
}

// owners lists what a pod is owned by.
func owners(
	model inventory.Reader, pod inventory.EntityID,
) []inventory.EntityID {
	return model.Related(pod, inventory.OwnedBy, inventory.Outgoing)
}

// ownedByAny reports whether one of owners is in set, or runs the same
// pods as one in set.
func ownedByAny(model inventory.Reader,
	owners []inventory.EntityID, set map[inventory.EntityID]bool,
) bool {
	for _, owner := range owners {
		if set[owner] {
			return true
		}
		for other := range set {
			if samePods(model, owner, other) {
				return true
			}
		}
	}
	return false
}

// podStart is when a pod started or was created, else when its newest
// container started; zero when none is known. The container comes last:
// one that crashes on the new values starts again and again after the
// write, in a pod that is older than it.
func podStart(model inventory.Reader, pod inventory.EntityID) time.Time {
	for _, name := range []string{kube.AttrStartTime, kube.AttrCreated,
		kube.AttrContainersStarted} {
		if attribute, ok := model.Attribute(pod, name); ok {
			if t := attribute.Value.AsTime(); !t.IsZero() {
				return t
			}
		}
	}
	return time.Time{}
}
