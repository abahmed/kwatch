package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
)

// startOver makes p new again when its first real failure joins. Until
// then p held only findings on trial, which the digest lists: a setting
// that names a wrong port, say. People were told of no failure, so this
// one gets what a failure that opens an incident gets: the settle time
// to show its cause, and the freedom to move to the incident of it.
func (p *Incident) startOver(now time.Time, joining detection.Finding) {
	if p.State != Open || p.restored || p.Revision != 1 ||
		p.Delivery.SentTier() >= Notify ||
		joining.Advisory || waitsForDigest(joining) || !onTrial(p) {
		return
	}
	p.State, p.Opened, p.Announced = Settling, now, time.Time{}
	p.Revision, p.Digest, p.prevDigest = 0, "", ""
	p.Delivery, p.sent, p.causes = Delivery{}, sentMark{}, causeMemory{}
	p.AnnouncedRoute, p.decided = nil, nil
}

// onTrial reports an incident whose findings are all on trial.
func onTrial(p *Incident) bool {
	found := false
	for key, s := range p.Members {
		if s.Advisory {
			continue
		}
		if !detection.OnTrial(key.Reason) {
			return false
		}
		found = true
	}
	return found
}
