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

// editedKinds are the kinds whose values pods read.
var editedKinds = []inventory.Kind{kube.KindSecret, kube.KindConfigMap}

// EditedBeforeStart returns a Changed observation for every Secret and
// ConfigMap that was written after the pods that read it started,
// when kwatch holds no change for that write. A kwatch that started late
// never saw the edit as an event, so without this the rollout that
// followed would be blamed instead of the edit. The write time comes
// from the object (kube.AttrDataEdited); an object without one, one
// already changed in found (a downtime change) and one a
// rollout followed (see readersLivedThrough) is left alone: no change
// is invented for an edit the readers did not live through.
func EditedBeforeStart(
	model inventory.Reader, found []inventory.Observation,
	synced func(inventory.Kind) bool, now time.Time,
) []inventory.Observation {
	known := map[inventory.EntityID]bool{}
	for _, observation := range found {
		known[observation.Entity] = true
	}
	var out []inventory.Observation
	for _, kind := range editedKinds {
		if !kindSynced(synced, kind) {
			continue
		}
		for _, id := range model.Entities(kind) {
			edited, ok := unseenEdit(model, id, now)
			if !ok || known[id] || !readersLivedThrough(model, id, edited) {
				continue
			}
			out = append(out, editedChange(model, id, edited, now))
		}
	}
	return out
}

// maxUnseenEditAge is how old an edit may be and still be told as a
// change: an older write is history, not a cause of what fails now.
const maxUnseenEditAge = 7 * 24 * time.Hour

// unseenEdit is the time of the last write to id's values when no
// change in the model covers it.
func unseenEdit(
	model inventory.Reader, id inventory.EntityID, now time.Time,
) (time.Time, bool) {
	if !model.Exists(id) {
		return time.Time{}, false
	}
	attribute, ok := model.Attribute(id, kube.AttrDataEdited)
	if !ok {
		return time.Time{}, false
	}
	edited := attribute.Value.AsTime()
	if edited.IsZero() || edited.After(now) ||
		now.Sub(edited) > maxUnseenEditAge {
		return time.Time{}, false
	}
	// A recorded change dates the write to the second at least.
	if len(model.Changes(id, edited.Truncate(time.Second))) > 0 {
		return time.Time{}, false
	}
	return edited, true
}

// readersLivedThrough reports whether a pod that reads id started
// before at, and no pod started after it under another owner: the old
// pods hold the values from before the write, and any newer pod is a
// replica of the same ReplicaSet (a scale-up), which reads the new
// values and fails because of them. A pod of another owner means a
// rollout since the edit, which kwatch did not see either and which is
// as likely the cause as the edit; the edit is then not told on its own.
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
		case started.Before(at):
			for _, owner := range owners(model, reader) {
				older[owner] = true
			}
		default:
			newer = append(newer, reader)
		}
	}
	for _, pod := range newer {
		if !ownedByAny(owners(model, pod), older) {
			return false
		}
	}
	return len(older) > 0
}

// owners lists what a pod is owned by.
func owners(
	model inventory.Reader, pod inventory.EntityID,
) []inventory.EntityID {
	return model.Related(pod, inventory.OwnedBy, inventory.Outgoing)
}

// ownedByAny reports whether one of owners is in set.
func ownedByAny(
	owners []inventory.EntityID, set map[inventory.EntityID]bool,
) bool {
	for _, owner := range owners {
		if set[owner] {
			return true
		}
	}
	return false
}

// podStart is when a pod's containers started, else when it started or
// was created; zero when none is known.
func podStart(model inventory.Reader, pod inventory.EntityID) time.Time {
	for _, name := range []string{kube.AttrContainersStarted,
		kube.AttrStartTime, kube.AttrCreated} {
		if attribute, ok := model.Attribute(pod, name); ok {
			if t := attribute.Value.AsTime(); !t.IsZero() {
				return t
			}
		}
	}
	return time.Time{}
}

// editedChange is the change that dates an edit at the time the object
// says it was written, received now. The fields say that values changed,
// not which: the key names of the digest are not kept per write.
func editedChange(
	model inventory.Reader, id inventory.EntityID, edited, now time.Time,
) inventory.Observation {
	change := inventory.Change{
		At: edited, Observed: now, Actor: EditedBeforeStartActor,
		Fields: []inventory.FieldChange{{Path: "data", After: "changed"}},
	}
	if digest, ok := model.Attribute(id, kube.AttrDataDigest); ok {
		change.Revision = digest.Value.AsText()
	}
	return inventory.Observation{
		Kind: inventory.Changed, Source: kube.ObservationSource,
		At: now, Entity: id, Change: change,
	}
}
