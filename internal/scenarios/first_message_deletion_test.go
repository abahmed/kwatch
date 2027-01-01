package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection/detectors"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/scorecard"
)

// held reports a first message held on purpose, which the page and
// notify gates leave out.
func (m firstMessage) held() bool {
	return m.bootHeld || m.episodeHeld || m.deletionHeld
}

// stuckDeletionSince reports an incident about its root's own stuck
// deletion that began after the log did: kwatch saw the deletion
// start, so the deletion grace (detectors.DefaultDeletionGrace) is what
// held the message.
func stuckDeletionSince(log replay.Log, p incident.Incident) bool {
	for key, f := range p.Members {
		if key.Entity == p.Root && f.Reason == reasons.StuckDeleting &&
			f.Since.After(log.Start) {
			return true
		}
	}
	return false
}

// deletionHold is the longest a deletion-held message may take: the
// deletion grace plus the notify allowance.
const deletionHold = detectors.DefaultDeletionGrace +
	scorecard.GoalNotifyFirstMessage

// deletionHeldGate gates the first messages the deletion grace held.
func deletionHeldGate(measured []firstMessage) scorecard.Gate {
	var delays []time.Duration
	for _, m := range measured {
		if m.deletionHeld {
			delays = append(delays, m.delay)
		}
	}
	return namedFirstMessageGate(
		"Time to first message (deletion-held)", delays, deletionHold)
}
