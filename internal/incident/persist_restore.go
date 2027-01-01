package incident

import "time"

// heard reports whether anyone was told of the incident before the
// restart. A held record from before ToldKnown existed was never told.
func (r Record) heard() bool {
	if r.Held && !r.ToldKnown {
		return false
	}
	return !r.Unheard
}

// restoreDefaults fills what an older record left out and undoes what
// never reached delivery: a held announcement restores as settling.
func restoreDefaults(p *Incident, r Record) {
	if !r.PagedKnown && wasAnnounced(p) {
		p.Delivery.MarkPaged()
	}
	if p.AlertKey == "" && wasAnnounced(p) {
		p.AlertKey = alertKey(p.Root, p.Mode)
	}
	if r.Held {
		p.State, p.Announced, p.Digest = Settling, time.Time{}, ""
		p.Scope = ScopeUnknown
	}
	if p.Scope == ScopeUnknown && wasAnnounced(p) {
		p.Scope = ScopeIn
	}
}

// restoreTiers keeps the saved tier as the one of the record and, for an
// announced incident, as the one people last heard, so a rise after the
// restart is still told as one (TierRaised).
func restoreTiers(p *Incident, r Record) {
	p.restoredTier = r.Tier
	if r.heard() && wasAnnounced(p) {
		p.Delivery.sentTier, p.Delivery.sentKnown = r.Tier, true
	}
}
