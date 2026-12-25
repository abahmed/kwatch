package detectors

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// backoffLife is how long a controller's note outlives EventWindow while
// the controller is still retrying. A controller backs off a refused
// create for longer than EventWindow, so between two tries the event is
// older than the window although the failure goes on.
const backoffLife = EventWindow

// maxNoteLife is the longest a note can count as current.
const maxNoteLife = EventWindow + backoffLife

// noteDeadline is when the note stops counting as current: EventWindow
// after it was written, and for a controller that still lacks pods
// because it cannot create them, one more window, the time its backoff
// takes to come round to another try.
func noteDeadline(e inventory.Entity, note inventory.Note) time.Time {
	life := EventWindow
	if controllerBackingOff(e, note) {
		life = maxNoteLife
	}
	return note.At.Add(life)
}

// controllerBackingOff reports a FailedCreate note of a controller that
// is still short of its pods, so the controller is waiting out a
// backoff before it tries again.
func controllerBackingOff(e inventory.Entity, note inventory.Note) bool {
	if note.Reason != "FailedCreate" {
		return false
	}
	desired, known := desiredReplicas(e)
	ready, _ := number(e, kube.AttrReadyReplicas)
	return known && desired > ready
}

// createOvercome reports a refused create of a controller that has every
// pod it wants by now, ready or not, such as that of a Deployment applied
// a moment before its service account.
func createOvercome(
	ctx detection.Context, e inventory.Entity, note inventory.Note,
) bool {
	if note.Reason != "FailedCreate" || ctx.Model == nil {
		return false
	}
	desired, known := desiredReplicas(e)
	if !known || desired < 1 {
		return false
	}
	alive := 0
	for _, pod := range kube.OwnedPods(ctx.Model, e.ID) {
		p, ok := ctx.Model.Entity(pod)
		if ok && !flag(p, kube.AttrDeleting) &&
			!finishedPhase(text(p, kube.AttrPhase)) {
			alive++
		}
	}
	return alive >= int(desired)
}
